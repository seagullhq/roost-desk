package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"unicode/utf8"

	_ "modernc.org/sqlite" // pure Go: the binary stays static with CGO_ENABLED=0
)

const (
	roleAdmin = "admin"
	roleUser  = "user"

	minPassword = 10
	maxPassword = 256
)

var (
	userName = regexp.MustCompile(`^[a-z0-9._-]{1,32}$`)

	errUserName = errors.New("user name: 1 to 32 characters among a-z, 0-9, dot, dash, underscore")
	errPassword = errors.New("password: 10 to 256 characters")
	errRole     = errors.New("role must be admin or user")
	errExists   = errors.New("this user already exists")
	errNoUser   = errors.New("user not found")
)

type user struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

type store struct {
	db         *sql.DB
	iterations int // PBKDF2 cost for new passwords; each row keeps its own
}

func openStore(dir string) (*store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	// create the file first so that only the service can read the password hashes
	path := filepath.Join(dir, "roost-desk.db")
	f, err := os.OpenFile(path, os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	f.Close()

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer: no "database is locked" errors
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS users (
		name       TEXT PRIMARY KEY,
		role       TEXT NOT NULL CHECK (role IN ('admin', 'user')),
		salt       BLOB NOT NULL,
		hash       BLOB NOT NULL,
		iterations INTEGER NOT NULL
	)`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &store{db: db, iterations: 600_000}, nil
}

func checkPassword(password string) error {
	if n := utf8.RuneCountInString(password); n < minPassword || len(password) > maxPassword {
		return errPassword
	}
	return nil
}

func (s *store) hash(password string) (salt, hash []byte, err error) {
	salt = make([]byte, 16)
	rand.Read(salt)
	hash, err = pbkdf2.Key(sha256.New, password, salt, s.iterations, sha256.Size)
	return salt, hash, err
}

func (s *store) count() (n int, err error) {
	err = s.db.QueryRow(`SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

func (s *store) get(name string) (user, error) {
	u := user{Name: name}
	err := s.db.QueryRow(`SELECT role FROM users WHERE name = ?`, name).Scan(&u.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return user{}, errNoUser
	}
	return u, err
}

func (s *store) list() ([]user, error) {
	rows, err := s.db.Query(`SELECT name, role FROM users ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []user{}
	for rows.Next() {
		var u user
		if err := rows.Scan(&u.Name, &u.Role); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *store) create(name, password, role string) error {
	if !userName.MatchString(name) {
		return errUserName
	}
	if role != roleAdmin && role != roleUser {
		return errRole
	}
	if err := checkPassword(password); err != nil {
		return err
	}
	salt, hash, err := s.hash(password)
	if err != nil {
		return err
	}
	res, err := s.db.Exec(`INSERT INTO users (name, role, salt, hash, iterations) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (name) DO NOTHING`, name, role, salt, hash, s.iterations)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(errExists, err)
	}
	return nil
}

func (s *store) setPassword(name, password string) error {
	if err := checkPassword(password); err != nil {
		return err
	}
	salt, hash, err := s.hash(password)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE users SET salt = ?, hash = ?, iterations = ? WHERE name = ?`, salt, hash, s.iterations, name)
	return err
}

func (s *store) delete(name string) error {
	res, err := s.db.Exec(`DELETE FROM users WHERE name = ?`, name)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(errNoUser, err)
	}
	return nil
}

// verify reports whether the password is right. An unknown user costs the same time,
// so the response doesn't reveal which names exist.
func (s *store) verify(name, password string) (user, bool, error) {
	var (
		u          = user{Name: name}
		salt, want []byte
		iterations = s.iterations
	)
	err := s.db.QueryRow(`SELECT role, salt, hash, iterations FROM users WHERE name = ?`, name).
		Scan(&u.Role, &salt, &want, &iterations)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return user{}, false, err
	}
	found := err == nil
	got, err := pbkdf2.Key(sha256.New, password, salt, iterations, sha256.Size)
	if err != nil {
		return user{}, false, err
	}
	if !found || subtle.ConstantTimeCompare(got, want) != 1 {
		return user{}, false, nil
	}
	return u, true, nil
}
