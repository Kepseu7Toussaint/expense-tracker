// Package repository содержит весь SQL-код приложения.
package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	_ "github.com/ncruces/go-sqlite3/driver" // регистрирует драйвер "sqlite3"

	"expense-tracker/migrations"
)

// ErrNotFound возвращается, когда запись не найдена (или принадлежит другому пользователю).
var ErrNotFound = errors.New("запись не найдена")

// Open открывает базу (создавая файл при необходимости) и применяет миграции.
func Open(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("папка для базы: %w", err)
	}

	// DSN: путь к файлу и параметры соединения. SQLite проверяет внешние
	// ключи, только если это включено в каждом соединении.
	dsn := "file:" + (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath() +
		"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("открытие базы: %w", err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// migrate применяет файлы из migrations, которых ещё нет в schema_migrations.
func migrate(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (name TEXT PRIMARY KEY)`); err != nil {
		return fmt.Errorf("таблица миграций: %w", err)
	}
	names, err := fs.Glob(migrations.FS, "*.sql") // имена уже отсортированы
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := applyMigration(db, name); err != nil {
			return fmt.Errorf("миграция %s: %w", name, err)
		}
	}
	return nil
}

func applyMigration(db *sql.DB, name string) error {
	script, err := migrations.FS.ReadFile(name)
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() // после Commit ничего не делает

	var applied bool
	err = tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = ?)`, name).Scan(&applied)
	if err != nil || applied {
		return err
	}
	if _, err := tx.Exec(string(script)); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO schema_migrations (name) VALUES (?)`, name); err != nil {
		return err
	}
	return tx.Commit()
}
