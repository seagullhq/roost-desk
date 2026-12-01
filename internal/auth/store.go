package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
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

// argonParams is the Argon2id cost. Each row keeps its own, so it can be raised later.
type argonParams struct {
	time   uint32 // iterations
	memory uint32 // KiB
}

// above the minimum of https://auth.pilcrowonpaper.com/passwords (16 MiB, 3 iterations)
var defaultParams = argonParams{time: 3, memory: 32 * 1024}

type Store struct {
	db     *sql.DB
	params argonParams // cost of new passwords
}

func OpenStore(dir string) (*Store, error) {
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
		iterations INTEGER NOT NULL,
		memory     INTEGER NOT NULL DEFAULT 0
	)`)
	if err == nil {
		err = addMemoryColumn(db)
	}
	if err == nil {
		_, err = db.Exec(sessionSchema)
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, params: defaultParams}, nil
}

// addMemoryColumn upgrades databases of versions that used PBKDF2: their rows get
// memory 0, which marks the old algorithm.
func addMemoryColumn(db *sql.DB) error {
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('users') WHERE name = 'memory'`).Scan(&n); err != nil || n > 0 {
		return err
	}
	_, err := db.Exec(`ALTER TABLE users ADD COLUMN memory INTEGER NOT NULL DEFAULT 0`)
	return err
}

// derive computes the hash of a password: Argon2id, or PBKDF2 for old rows (memory 0).
// Argon2 needs a lot of memory: callers hash one password at a time.
func derive(password string, salt []byte, p argonParams) ([]byte, error) {
	if p.memory == 0 {
		return pbkdf2.Key(sha256.New, password, salt, int(p.time), sha256.Size)
	}
	return argon2.IDKey([]byte(password), salt, p.time, p.memory, 1, sha256.Size), nil
}

func checkPassword(password string) error {
	if n := utf8.RuneCountInString(password); n < minPassword || len(password) > maxPassword {
		return errPassword
	}
	return nil
}

func (s *Store) hash(password string) (salt, hash []byte, err error) {
	salt = make([]byte, 16)
	rand.Read(salt)
	hash, err = derive(password, salt, s.params)
	return salt, hash, err
}

func (s *Store) count() (n int, err error) {
	err = s.db.QueryRow(`SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Store) get(name string) (user, error) {
	u := user{Name: name}
	err := s.db.QueryRow(`SELECT role FROM users WHERE name = ?`, name).Scan(&u.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return user{}, errNoUser
	}
	return u, err
}

func (s *Store) list() ([]user, error) {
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

func (s *Store) create(name, password, role string) error {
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
	res, err := s.db.Exec(`INSERT INTO users (name, role, salt, hash, iterations, memory) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (name) DO NOTHING`, name, role, salt, hash, s.params.time, s.params.memory)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(errExists, err)
	}
	return nil
}

func (s *Store) setPassword(name, password string) error {
	if err := checkPassword(password); err != nil {
		return err
	}
	return s.saveHash(name, password)
}

func (s *Store) saveHash(name, password string) error {
	salt, hash, err := s.hash(password)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE users SET salt = ?, hash = ?, iterations = ?, memory = ? WHERE name = ?`,
		salt, hash, s.params.time, s.params.memory, name)
	return err
}

func (s *Store) delete(name string) error {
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
func (s *Store) verify(name, password string) (user, bool, error) {
	var (
		u          = user{Name: name}
		salt, want []byte
		params     = s.params
	)
	err := s.db.QueryRow(`SELECT role, salt, hash, iterations, memory FROM users WHERE name = ?`, name).
		Scan(&u.Role, &salt, &want, &params.time, &params.memory)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return user{}, false, err
	}
	found := err == nil
	got, err := derive(password, salt, params)
	if err != nil {
		return user{}, false, err
	}
	if !found || subtle.ConstantTimeCompare(got, want) != 1 {
		return user{}, false, nil
	}
	// the password is known only now: replace an old or weaker hash
	if params != s.params {
		if err := s.saveHash(name, password); err != nil {
			log.Println("password upgrade:", err) // the login is still valid
		}
	}
	return u, true, nil
}

// DB is shared with the services.
func (s *Store) DB() *sql.DB { return s.db }
