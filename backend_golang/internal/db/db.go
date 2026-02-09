package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "modernc.org/sqlite"
)

type DB struct {
	SQL *sql.DB
}

type User struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	CreatedAt string `json:"created_at"`
}

func Open(dbPath string, migrationsDir string) (*DB, error) {
	abs, err := filepath.Abs(dbPath)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return nil, err
	}
	sqlDB, err := sql.Open("sqlite", abs)
	if err != nil {
		return nil, err
	}
	if err := runMigrations(sqlDB, migrationsDir); err != nil {
		return nil, err
	}
	return &DB{SQL: sqlDB}, nil
}

func runMigrations(db *sql.DB, migrationsDir string) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS migrations (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		applied_at TEXT NOT NULL DEFAULT (datetime('now'))
	);`)
	if err != nil {
		return err
	}

	rows, err := db.Query("SELECT name FROM migrations ORDER BY name ASC")
	if err != nil {
		return err
	}
	defer rows.Close()

	applied := map[string]struct{}{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		applied[name] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".sql") {
			files = append(files, name)
		}
	}
	sort.Strings(files)

	for _, name := range files {
		if _, ok := applied[name]; ok {
			continue
		}
		content, err := os.ReadFile(filepath.Join(migrationsDir, name))
		if err != nil {
			return err
		}
		if _, err := db.Exec(string(content)); err != nil {
			return err
		}
		if _, err := db.Exec("INSERT INTO migrations (name) VALUES (?)", name); err != nil {
			return err
		}
	}

	return nil
}

func ListUsers(db *DB) ([]User, error) {
	rows, err := db.SQL.Query("SELECT id, name, email, created_at FROM users ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func GetUser(db *DB, id int64) (*User, error) {
	row := db.SQL.QueryRow("SELECT id, name, email, created_at FROM users WHERE id = ?", id)
	var u User
	if err := row.Scan(&u.ID, &u.Name, &u.Email, &u.CreatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

func CreateUser(db *DB, name, email string) (*User, error) {
	res, err := db.SQL.Exec("INSERT INTO users (name, email) VALUES (?, ?)", name, email)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return GetUser(db, id)
}

func UpdateUser(db *DB, id int64, name, email string) (*User, error) {
	_, err := db.SQL.Exec("UPDATE users SET name = ?, email = ? WHERE id = ?", name, email, id)
	if err != nil {
		return nil, err
	}
	return GetUser(db, id)
}

func DeleteUser(db *DB, id int64) error {
	_, err := db.SQL.Exec("DELETE FROM users WHERE id = ?", id)
	return err
}
