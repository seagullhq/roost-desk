package databases

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"roost-desk/internal/services"
)

func TestStatements(t *testing.T) {
	pg, my := dialects["postgres"], dialects["mysql"]
	tab := table{Schema: "s", Name: `we"ird`, columns: []column{{Name: "id", Key: 1}, {Name: "a`b"}}}
	str := func(s string) *string { return &s }

	// names are quoted, values never written into the query
	q, v, err := selectRows(pg, tab, []filter{{"a`b", "contains", "x'; DROP TABLE t;--"}, {"id", "gt", "1"}}, "id", true, 10, 20)
	want := `SELECT "id", "a` + "`" + `b" FROM "s"."we""ird" WHERE strpos(lower("a` + "`" + `b"::text), lower($1)) > 0 AND "id" > $2 ORDER BY "id" DESC LIMIT 11 OFFSET 20`
	if err != nil || q != want || len(v) != 2 {
		t.Fatal(q, v, err)
	}
	if q, _, _ := selectRows(my, tab, nil, "", false, 1, 0); !strings.Contains(q, "`a``b`") {
		t.Fatal(q)
	}
	// only known columns and operators
	for _, bad := range []filter{{"nope", "eq", ""}, {"id", "; --", ""}} {
		if _, _, err := selectRows(pg, tab, []filter{bad}, "", false, 1, 0); err == nil {
			t.Error("accepted", bad)
		}
	}
	if _, _, err := selectRows(pg, tab, nil, "id; --", false, 1, 0); err == nil {
		t.Error("sort accepted")
	}
	// a row is identified by the whole primary key only
	for _, key := range []map[string]*string{nil, {"a`b": str("1")}, {"id": nil}} {
		if _, _, err := deleteRow(pg, tab, key); err == nil {
			t.Error("delete without key", key)
		}
	}
	if _, _, err := deleteRow(pg, table{columns: []column{{Name: "x"}}}, map[string]*string{}); err == nil {
		t.Error("delete without primary key")
	}
	q, v, err = updateRow(my, tab, map[string]*string{"id": str("1")}, map[string]*string{"a`b": nil}, map[string]*string{"a`b": str("new")})
	if err != nil || q != "UPDATE `s`.`we\"ird` SET `a``b` = ? WHERE CAST(`id` AS CHAR) = ? AND `a``b` IS NULL" || len(v) != 2 {
		t.Fatal(q, v, err)
	}
	if got := firstWord(" -- note\n /* c */ (select 1)"); got != "SELECT" {
		t.Fatal(got)
	}
}

type oneTarget struct{ engine string }

func (o oneTarget) Databases(context.Context) ([]services.DatabaseTarget, error) { return nil, nil }
func (o oneTarget) DatabaseEndpoint(context.Context, string, string) (services.DatabaseEndpoint, error) {
	return services.DatabaseEndpoint{Engine: o.engine, Addresses: []string{"127.0.0.1"}}, nil
}

type guard struct{}

func (guard) Require(h http.HandlerFunc) http.HandlerFunc      { return h }
func (guard) RequireAdmin(h http.HandlerFunc) http.HandlerFunc { return h }
func (guard) User(r *http.Request) string                      { return r.Header.Get("X-User") }

// TestLive runs against real servers on this machine, only when asked:
// ROOST_TEST_POSTGRES / ROOST_TEST_MYSQL hold "user:password:database" of a
// throwaway server on the default port.
func TestLive(t *testing.T) {
	for engine, env := range map[string]string{"postgres": "ROOST_TEST_POSTGRES", "mysql": "ROOST_TEST_MYSQL"} {
		t.Run(engine, func(t *testing.T) {
			login := strings.SplitN(os.Getenv(env), ":", 3)
			if len(login) != 3 {
				t.Skip(env + " not set")
			}
			d := dialects[engine]
			admin, err := open(d, "127.0.0.1", login[0], login[1], login[2])
			if err != nil {
				t.Fatal(err)
			}
			defer admin.Close()
			schema := "public"
			setup := []string{"DROP TABLE IF EXISTS roost_test", `CREATE TABLE roost_test (id bigint PRIMARY KEY, name text, at timestamptz DEFAULT now(), blob bytea, n numeric(30,10), ok boolean, doc jsonb)`}
			if engine == "mysql" {
				schema = login[2]
				setup[1] = `CREATE TABLE roost_test (id bigint PRIMARY KEY, name text, at timestamp DEFAULT current_timestamp, ` + "`blob`" + ` blob, n decimal(30,10), ok boolean, doc json)`
			}
			for _, q := range setup {
				if _, err := admin.Exec(q); err != nil {
					t.Fatal(err)
				}
			}
			defer admin.Exec("DROP TABLE roost_test")

			s := New(oneTarget{engine})
			s.open = func(d dialect, a, u, p, db string) (*sql.DB, error) { return open(d, a, u, p, db) }
			mux := http.NewServeMux()
			s.Routes(mux, guard{})
			token := ""
			do := func(want int, method, path, user string, body any) string {
				t.Helper()
				b, _ := json.Marshal(body)
				r := httptest.NewRequest(method, path, strings.NewReader(string(b)))
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("X-User", user)
				r.Header.Set(Header, token)
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, r)
				if w.Code != want {
					t.Fatalf("%s %s %s: got %d %s, want %d", method, path, b, w.Code, w.Body, want)
				}
				return w.Body.String()
			}
			cred := map[string]string{"service": "s", "container": "c", "user": login[0], "password": "wrong", "database": login[2]}
			do(403, "POST", "/api/database/session", "ann", cred)
			cred["password"] = login[1]
			var answer struct{ Token string }
			json.Unmarshal([]byte(do(200, "POST", "/api/database/session", "ann", cred)), &answer)
			token = answer.Token
			// the session belongs to who opened it
			do(409, "GET", "/api/database/tables", "bob", nil)
			if got := do(200, "GET", "/api/database/tables", "ann", nil); !strings.Contains(got, "roost_test") {
				t.Fatal(got)
			}

			target := map[string]any{"schema": schema, "table": "roost_test"}
			with := func(more map[string]any) map[string]any {
				for k, v := range target {
					more[k] = v
				}
				return more
			}
			do(204, "POST", "/api/database/row", "ann", with(map[string]any{"set": map[string]any{"id": "9007199254740993", "name": "O'Brien", "n": "12345678901234567890.0000000001", "ok": "1", "doc": `{"a":1}`}}))
			do(204, "POST", "/api/database/row", "ann", with(map[string]any{"set": map[string]any{"id": "2", "name": nil}}))
			read := func(filters ...filter) string {
				return do(200, "POST", "/api/database/rows", "ann", with(map[string]any{"filters": filters, "sort": "id", "desc": true, "limit": 10}))
			}
			got := read(filter{"name", "contains", "o'br"})
			if !strings.Contains(got, "9007199254740993") || !strings.Contains(got, "12345678901234567890.0000000001") || strings.Contains(got, `{"v":"2"}`) {
				t.Fatal(got)
			}
			for _, f := range []filter{{"id", "eq", "2"}, {"name", "null", ""}, {"id", "lt", "100"}} {
				if got := read(f); !strings.Contains(got, `[{"v":"2"},{"v":null}`) {
					t.Fatal(f, got)
				}
			}
			key := map[string]any{"id": "2"}
			do(204, "PUT", "/api/database/row", "ann", with(map[string]any{"key": key, "old": map[string]any{"name": nil}, "set": map[string]any{"name": "two"}}))
			// changed meanwhile
			do(412, "PUT", "/api/database/row", "ann", with(map[string]any{"key": key, "old": map[string]any{"name": nil}, "set": map[string]any{"name": "lost"}}))
			// the same value again is still one row
			do(204, "PUT", "/api/database/row", "ann", with(map[string]any{"key": key, "old": map[string]any{"name": "two"}, "set": map[string]any{"name": "two"}}))
			do(400, "PUT", "/api/database/row", "ann", with(map[string]any{"key": key, "set": map[string]any{"id": "x"}}))

			query := func(want int, q string, write bool) string {
				return do(want, "POST", "/api/database/query", "ann", map[string]any{"sql": q, "write": write})
			}
			if got := query(200, "SELECT name FROM roost_test WHERE id = 2", false); !strings.Contains(got, "two") {
				t.Fatal(got)
			}
			// nothing changes without write, whatever the statement
			for _, q := range []string{"DELETE FROM roost_test", "DROP TABLE roost_test", "WITH x AS (SELECT 1) DELETE FROM roost_test", "SELECT 1; DELETE FROM roost_test", "COMMIT"} {
				b, _ := json.Marshal(map[string]any{"sql": q, "write": false})
				r := httptest.NewRequest("POST", "/api/database/query", strings.NewReader(string(b)))
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("X-User", "ann")
				r.Header.Set(Header, token)
				mux.ServeHTTP(httptest.NewRecorder(), r)
				if got := query(200, "SELECT count(*) FROM roost_test", false); !strings.Contains(got, `"2"`) {
					t.Fatal("changed by", q, got)
				}
			}
			if got := query(200, "UPDATE roost_test SET name = 'w' WHERE id = 2", true); !strings.Contains(got, `"affected":1`) {
				t.Fatal(got)
			}
			do(204, "DELETE", "/api/database/row", "ann", with(map[string]any{"key": key}))
			do(412, "DELETE", "/api/database/row", "ann", with(map[string]any{"key": key}))
			do(204, "DELETE", "/api/database/session", "ann", nil)
			do(409, "GET", "/api/database/tables", "ann", nil)
		})
	}
}
