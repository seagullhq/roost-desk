package databases

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maxRows  = 500
	maxCell  = 64 * 1024
	maxBytes = 4 << 20 // of the values of one answer
)

// cell is a value as text. Truncated and binary values can only be looked at.
type cell struct {
	Value     *string `json:"v"`                // nil: NULL
	Binary    int     `json:"binary,omitempty"` // size of a value that isn't text
	Truncated bool    `json:"cut,omitempty"`
}

type result struct {
	Columns []string `json:"columns"`
	Rows    [][]cell `json:"rows"`
	More    bool     `json:"more"` // there are further rows
}

func read(rows *sql.Rows, limit int) (result, error) {
	defer rows.Close()
	out := result{Rows: [][]cell{}}
	var err error
	if out.Columns, err = rows.Columns(); err != nil {
		return out, err
	}
	if out.Columns == nil {
		out.Columns = []string{}
	}
	raw := make([]sql.RawBytes, len(out.Columns))
	dest := make([]any, len(raw))
	for i := range raw {
		dest[i] = &raw[i]
	}
	size := 0
	for rows.Next() {
		if len(out.Rows) >= limit || size > maxBytes {
			out.More = true
			break
		}
		if err := rows.Scan(dest...); err != nil {
			return out, err
		}
		row := make([]cell, len(raw))
		for i, b := range raw {
			switch {
			case b == nil:
			case !utf8.Valid(b):
				row[i].Binary = len(b)
				s := ""
				row[i].Value = &s
			default:
				s := string(b)
				if len(s) > maxCell {
					s, row[i].Truncated = strings.ToValidUTF8(s[:maxCell], ""), true
				}
				row[i].Value = &s
				size += len(s)
			}
		}
		out.Rows = append(out.Rows, row)
	}
	return out, rows.Err()
}

type column struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
	Default  string `json:"default"`
	Key      int    `json:"key"` // position in the primary key, 0 if not part of it
}

type table struct {
	Schema, Name string
	columns      []column
}

var errNoTable = errors.New("table not found")

// describe reads the columns of a table. Only names it returns are ever written
// into a query.
func describe(ctx context.Context, db *sql.DB, d dialect, schema, name string) (table, error) {
	t := table{Schema: schema, Name: name}
	rows, err := db.QueryContext(ctx, d.columns, schema, name)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	for rows.Next() {
		var c column
		if err := rows.Scan(&c.Name, &c.Type, &c.Nullable, &c.Default, &c.Key); err != nil {
			return t, err
		}
		t.columns = append(t.columns, c)
	}
	if err := rows.Err(); err != nil {
		return t, err
	}
	if len(t.columns) == 0 {
		return t, errNoTable
	}
	return t, nil
}

func (t table) has(name string) bool {
	return slices.ContainsFunc(t.columns, func(c column) bool { return c.Name == name })
}

// key lists the columns of the primary key, in its order.
func (t table) key() []string {
	var keys []column
	for _, c := range t.columns {
		if c.Key > 0 {
			keys = append(keys, c)
		}
	}
	slices.SortFunc(keys, func(a, b column) int { return a.Key - b.Key })
	out := make([]string, len(keys))
	for i, c := range keys {
		out[i] = c.Name
	}
	return out
}

func (t table) from(d dialect) string { return d.quote(t.Schema) + "." + d.quote(t.Name) }

type filter struct {
	Column string `json:"column"`
	Op     string `json:"op"`
	Value  string `json:"value"`
}

// builder collects the values of a query; they are never written into it.
type builder struct {
	d      dialect
	t      table
	values []any
}

func (b *builder) mark(v any) string {
	b.values = append(b.values, v)
	return b.d.mark(len(b.values))
}

func (b *builder) column(name string) (string, error) {
	if !b.t.has(name) {
		return "", fmt.Errorf("unknown column %q", name)
	}
	return b.d.quote(name), nil
}

// equals compares a column with a value as shown by the panel, or with NULL.
func (b *builder) equals(name string, value *string) (string, error) {
	c, err := b.column(name)
	if err != nil {
		return "", err
	}
	if value == nil {
		return c + " IS NULL", nil
	}
	return b.d.text(c) + " = " + b.mark(*value), nil
}

func (b *builder) condition(f filter) (string, error) {
	c, err := b.column(f.Column)
	if err != nil {
		return "", err
	}
	switch f.Op {
	case "null":
		return c + " IS NULL", nil
	case "notnull":
		return c + " IS NOT NULL", nil
	case "eq":
		return b.d.text(c) + " = " + b.mark(f.Value), nil
	case "ne":
		return b.d.text(c) + " <> " + b.mark(f.Value), nil
	case "contains": // no wildcards: the value is looked for as it is
		if b.d.port == 3306 {
			return "LOCATE(LOWER(" + b.mark(f.Value) + "), LOWER(" + b.d.text(c) + ")) > 0", nil
		}
		return "strpos(lower(" + b.d.text(c) + "), lower(" + b.mark(f.Value) + ")) > 0", nil
	case "gt":
		return c + " > " + b.mark(f.Value), nil
	case "lt":
		return c + " < " + b.mark(f.Value), nil
	}
	return "", fmt.Errorf("unknown filter %q", f.Op)
}

func (b *builder) where(filters []filter) (string, error) {
	var parts []string
	for _, f := range filters {
		c, err := b.condition(f)
		if err != nil {
			return "", err
		}
		parts = append(parts, c)
	}
	if parts == nil {
		return "", nil
	}
	return " WHERE " + strings.Join(parts, " AND "), nil
}

// match identifies one row by its primary key, and by the values it must still have.
func (b *builder) match(key, old map[string]*string) (string, error) {
	primary := b.t.key()
	if len(primary) == 0 || len(key) != len(primary) {
		return "", errors.New("rows can be changed only in a table with a primary key")
	}
	var parts []string
	for _, name := range primary {
		value, ok := key[name]
		if !ok || value == nil {
			return "", errors.New("the primary key of the row is incomplete")
		}
		c, err := b.equals(name, value)
		if err != nil {
			return "", err
		}
		parts = append(parts, c)
	}
	for _, name := range sorted(old) {
		c, err := b.equals(name, old[name])
		if err != nil {
			return "", err
		}
		parts = append(parts, c)
	}
	return " WHERE " + strings.Join(parts, " AND "), nil
}

func sorted(m map[string]*string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func value(v *string) any {
	if v == nil {
		return nil
	}
	return *v
}

func selectRows(d dialect, t table, filters []filter, sort string, desc bool, limit, offset int) (string, []any, error) {
	b := &builder{d: d, t: t}
	var columns []string
	for _, c := range t.columns {
		columns = append(columns, d.quote(c.Name))
	}
	where, err := b.where(filters)
	if err != nil {
		return "", nil, err
	}
	var order []string
	if sort != "" {
		c, err := b.column(sort)
		if err != nil {
			return "", nil, err
		}
		if desc {
			c += " DESC"
		}
		order = append(order, c)
	}
	// the key makes the order, and so the pages, stable
	for _, name := range t.key() {
		if name != sort {
			order = append(order, d.quote(name))
		}
	}
	query := "SELECT " + strings.Join(columns, ", ") + " FROM " + t.from(d) + where
	if order != nil {
		query += " ORDER BY " + strings.Join(order, ", ")
	}
	// one more row tells whether there is a next page
	return fmt.Sprintf("%s LIMIT %d OFFSET %d", query, limit+1, offset), b.values, nil
}

func updateRow(d dialect, t table, key, old, set map[string]*string) (string, []any, error) {
	b := &builder{d: d, t: t}
	var parts []string
	for _, name := range sorted(set) {
		c, err := b.column(name)
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, c+" = "+b.mark(value(set[name])))
	}
	if parts == nil {
		return "", nil, errors.New("nothing to change")
	}
	// a changed column must still have the value that was read
	read := map[string]*string{}
	for name := range set {
		if v, ok := old[name]; ok && !slices.Contains(t.key(), name) {
			read[name] = v
		}
	}
	where, err := b.match(key, read)
	if err != nil {
		return "", nil, err
	}
	return "UPDATE " + t.from(d) + " SET " + strings.Join(parts, ", ") + where, b.values, nil
}

func deleteRow(d dialect, t table, key map[string]*string) (string, []any, error) {
	b := &builder{d: d, t: t}
	where, err := b.match(key, nil)
	if err != nil {
		return "", nil, err
	}
	return "DELETE FROM " + t.from(d) + where, b.values, nil
}

// insertRow leaves out the columns that aren't given, so their default applies.
func insertRow(d dialect, t table, set map[string]*string) (string, []any, error) {
	b := &builder{d: d, t: t}
	var columns, marks []string
	for _, name := range sorted(set) {
		c, err := b.column(name)
		if err != nil {
			return "", nil, err
		}
		columns, marks = append(columns, c), append(marks, b.mark(value(set[name])))
	}
	if columns == nil {
		if d.port == 3306 {
			return "INSERT INTO " + t.from(d) + " () VALUES ()", nil, nil
		}
		return "INSERT INTO " + t.from(d) + " DEFAULT VALUES", nil, nil
	}
	return "INSERT INTO " + t.from(d) + " (" + strings.Join(columns, ", ") + ") VALUES (" + strings.Join(marks, ", ") + ")", b.values, nil
}

var errChanged = errors.New("the row was changed or removed meanwhile: reload and try again")

// change runs a statement that must touch exactly one row, or nothing.
func change(ctx context.Context, db *sql.DB, query string, values []any) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, query, values...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errors.Join(errChanged, err)
	}
	return tx.Commit()
}

// firstWord of a statement, after its comments, in capitals.
func firstWord(query string) string {
	for {
		query = strings.TrimLeft(query, " \t\r\n(")
		if rest, ok := strings.CutPrefix(query, "--"); ok {
			_, query, _ = strings.Cut(rest, "\n")
		} else if rest, ok := strings.CutPrefix(query, "/*"); ok {
			_, query, _ = strings.Cut(rest, "*/")
		} else {
			break
		}
	}
	end := strings.IndexFunc(query, func(r rune) bool { return r < 'A' || r > 'z' })
	if end < 0 {
		end = len(query)
	}
	return strings.ToUpper(query[:end])
}

var reading = []string{"SELECT", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "WITH", "TABLE", "VALUES"}

type queryResult struct {
	result
	Affected *int64 `json:"affected,omitempty"`
}

// run executes a statement typed by the user. Without write it runs in a read-only
// transaction that is rolled back: the real limit stays what the database user may do.
func run(ctx context.Context, db *sql.DB, d dialect, query string, write bool) (queryResult, error) {
	var out queryResult
	word := firstWord(query)
	if !write {
		// MariaDB and MySQL end a read-only transaction by themselves before statements
		// that change the structure, so these are refused first
		if d.port == 3306 && !slices.Contains(reading, word) {
			return out, errors.New("this statement may change data: allow changes to run it")
		}
		tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return out, err
		}
		defer tx.Rollback()
		rows, err := tx.QueryContext(ctx, query)
		if err != nil {
			return out, err
		}
		out.result, err = read(rows, maxRows)
		return out, err
	}
	if !slices.Contains(reading, word) && !strings.Contains(strings.ToUpper(query), "RETURNING") {
		res, err := db.ExecContext(ctx, query)
		if err != nil {
			return out, err
		}
		n, _ := res.RowsAffected()
		out.result, out.Affected = result{Columns: []string{}, Rows: [][]cell{}}, &n
		return out, nil
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return out, err
	}
	out.result, err = read(rows, maxRows)
	return out, err
}
