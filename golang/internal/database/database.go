// Package database хранит пользователей в SQLite.
package database

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"vpf11/userserver/internal/models"
	"vpf11/userserver/internal/utils"

	_ "modernc.org/sqlite"
)

// DB — соединение с файлом users.db.
type DB struct {
	db *sql.DB
}

// Open открывает SQLite-файл и создаёт таблицы, если их ещё нет.
func Open(path string) (*DB, error) {
	sqlDB, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1)
	if _, err := sqlDB.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		sqlDB.Close()
		return nil, err
	}
	if _, err := sqlDB.Exec(`PRAGMA busy_timeout = 5000`); err != nil {
		sqlDB.Close()
		return nil, err
	}
	store := &DB{db: sqlDB}
	if err := store.ensureSchema(); err != nil {
		sqlDB.Close()
		return nil, err
	}
	return store, nil
}

// Close закрывает соединение с базой.
func (d *DB) Close() error {
	return d.db.Close()
}

func (d *DB) ensureSchema() error {
	_, err := d.db.Exec(`
		CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			tags TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS passwords (
			user_id INTEGER PRIMARY KEY,
			salt BLOB NOT NULL,
			password_hash BLOB NOT NULL,
			FOREIGN KEY (user_id) REFERENCES users(id)
		);
	`)
	return err
}

// AddUser сохраняет пользователя и возвращает его id.
func (d *DB) AddUser(name string, tags []string) (int64, error) {
	if err := utils.RequireName(name); err != nil {
		return 0, err
	}
	payload, err := utils.Marshal(utils.CopyTags(tags))
	if err != nil {
		return 0, err
	}

	tx, err := d.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	res, err := tx.Exec(
		`INSERT INTO users (name, tags) VALUES (?, ?)`,
		name, string(payload),
	)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

// GetUserByID возвращает пользователя. Если записи нет, результат nil, nil.
func (d *DB) GetUserByID(id int64) (*models.User, error) {
	if err := utils.RequireUserID(id); err != nil {
		return nil, err
	}
	return d.fetchUser(`SELECT id, name, tags FROM users WHERE id = ?`, id)
}

// GetUserByName возвращает первую запись с таким именем.
// Если записей нет, результат nil, nil.
func (d *DB) GetUserByName(name string) (*models.User, error) {
	return d.fetchUser(
		`SELECT id, name, tags FROM users WHERE name = ? ORDER BY id LIMIT 1`,
		name,
	)
}

func (d *DB) fetchUser(query string, arg any) (*models.User, error) {
	var user models.User
	var tagsJSON string
	err := d.db.QueryRow(query, arg).Scan(&user.ID, &user.Name, &tagsJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(tagsJSON), &user.Tags); err != nil {
		return nil, err
	}
	if user.Tags == nil {
		user.Tags = []string{}
	}
	return &user, nil
}

// StorePassword записывает соль и PBKDF2-HMAC-SHA256.
// Исходный пароль в базу не попадает. Повторный вызов заменяет хеш.
func (d *DB) StorePassword(userID int64, password string) error {
	if err := utils.RequireUserID(userID); err != nil {
		return err
	}
	salt, sum, err := utils.HashPassword(password)
	if err != nil {
		return err
	}

	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var exists int
	err = tx.QueryRow(`SELECT 1 FROM users WHERE id = ?`, userID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("user %d does not exist", userID)
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(`
		INSERT INTO passwords (user_id, salt, password_hash)
		VALUES (?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			salt = excluded.salt,
			password_hash = excluded.password_hash
	`, userID, salt, sum)
	if err != nil {
		return err
	}
	return tx.Commit()
}
