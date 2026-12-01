package databases

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// dialect is what differs between the engines.
type dialect struct {
	name string
	port int
	// connector for one database user at an address
	connect func(address, user, password, database string) (driver.Connector, error)
	quote   func(string) string
	// placeholder of the n-th value, from 1
	mark func(n int) string
	// text is the expression of a column as text
	text func(column string) string
	// tables: schema, name, kind, estimated rows (-1: unknown)
	tables string
	// columns of (schema, table): name, type, nullable, default, position in the primary key (0: not in it)
	columns string
}

var dialects = map[string]dialect{
	"postgres": {
		name: "PostgreSQL", port: 5432,
		connect: func(address, user, password, database string) (driver.Connector, error) {
			// the values are set on the parsed configuration: nothing is read from a string.
			// The traffic never leaves the server (the bridge of the container), so no TLS
			config, err := pgx.ParseConfig("host=127.0.0.1 sslmode=disable")
			if err != nil {
				return nil, err
			}
			config.Host, config.Port, config.User, config.Password, config.Database = address, 5432, user, password, database
			config.Fallbacks = nil
			config.ConnectTimeout = 8 * time.Second
			return stdlib.GetConnector(*config), nil
		},
		quote: func(s string) string { return pgx.Identifier{s}.Sanitize() },
		mark:  func(n int) string { return "$" + strconv.Itoa(n) },
		text:  func(c string) string { return c + "::text" },
		tables: `SELECT n.nspname, c.relname, CASE WHEN c.relkind IN ('v','m') THEN 'view' ELSE 'table' END, c.reltuples::bigint
			FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE c.relkind IN ('r','p','v','m','f') AND n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
			AND has_schema_privilege(n.oid, 'USAGE') ORDER BY 1, 2`,
		columns: `SELECT a.attname, format_type(a.atttypid, a.atttypmod), NOT a.attnotnull, COALESCE(pg_get_expr(d.adbin, d.adrelid), ''),
			COALESCE(array_position(i.indkey::int2[], a.attnum) + 1 - array_lower(i.indkey::int2[], 1), 0)
			FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
			LEFT JOIN pg_attrdef d ON d.adrelid = c.oid AND d.adnum = a.attnum
			LEFT JOIN pg_index i ON i.indrelid = c.oid AND i.indisprimary
			WHERE n.nspname = $1 AND c.relname = $2 ORDER BY a.attnum`,
	},
	"mysql": {
		name: "MariaDB / MySQL", port: 3306,
		connect: func(address, user, password, database string) (driver.Connector, error) {
			config := mysql.NewConfig()
			config.Net, config.Addr = "tcp", net.JoinHostPort(address, "3306")
			config.User, config.Passwd, config.DBName = user, password, database
			config.Timeout = 8 * time.Second
			// updates report the rows found, not only the ones whose values differ
			config.ClientFoundRows = true
			// off by default, and kept so: several statements at once, local files
			config.MultiStatements, config.AllowAllFiles, config.AllowCleartextPasswords = false, false, false
			return mysql.NewConnector(config)
		},
		quote: func(s string) string { return "`" + strings.ReplaceAll(s, "`", "``") + "`" },
		mark:  func(int) string { return "?" },
		text:  func(c string) string { return "CAST(" + c + " AS CHAR)" },
		tables: `SELECT TABLE_SCHEMA, TABLE_NAME, CASE WHEN TABLE_TYPE = 'VIEW' THEN 'view' ELSE 'table' END, COALESCE(TABLE_ROWS, -1)
			FROM information_schema.TABLES
			WHERE TABLE_SCHEMA NOT IN ('information_schema','performance_schema','mysql','sys') ORDER BY 1, 2`,
		columns: `SELECT c.COLUMN_NAME, c.COLUMN_TYPE, c.IS_NULLABLE = 'YES', COALESCE(c.COLUMN_DEFAULT, ''), COALESCE(k.ORDINAL_POSITION, 0)
			FROM information_schema.COLUMNS c LEFT JOIN information_schema.KEY_COLUMN_USAGE k
			ON k.TABLE_SCHEMA = c.TABLE_SCHEMA AND k.TABLE_NAME = c.TABLE_NAME AND k.COLUMN_NAME = c.COLUMN_NAME AND k.CONSTRAINT_NAME = 'PRIMARY'
			WHERE c.TABLE_SCHEMA = ? AND c.TABLE_NAME = ? ORDER BY c.ORDINAL_POSITION`,
	},
}

func open(d dialect, address, user, password, database string) (*sql.DB, error) {
	c, err := d.connect(address, user, password, database)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	db := sql.OpenDB(c)
	db.SetMaxOpenConns(3)
	db.SetConnMaxIdleTime(time.Minute)
	return db, nil
}
