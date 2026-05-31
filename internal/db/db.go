// Package db отвечает за подключение к PostgreSQL и применение миграций.
package db

import (
	"database/sql"
	"embed"
	"fmt"
	"sort"
	"time"

	_ "github.com/lib/pq" // драйвер PostgreSQL
	"github.com/sirupsen/logrus"
)

// Connect открывает пул соединений с PostgreSQL и проверяет его доступность.
func Connect(dsn string, log *logrus.Logger) (*sql.DB, error) {
	conn, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	conn.SetMaxOpenConns(20)
	conn.SetMaxIdleConns(10)
	conn.SetConnMaxLifetime(5 * time.Minute)

	// База в docker-compose может стартовать чуть позже приложения — даём ретраи.
	const attempts = 10
	for i := 1; i <= attempts; i++ {
		if err = conn.Ping(); err == nil {
			log.Info("подключение к БД установлено")
			return conn, nil
		}
		log.Warnf("БД недоступна (попытка %d/%d): %v", i, attempts, err)
		time.Sleep(time.Duration(i) * time.Second)
	}

	return nil, fmt.Errorf("ping db after %d attempts: %w", attempts, err)
}

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Migrate применяет все ещё не выполненные миграции из каталога migrations
// по возрастанию имени файла. Применённые миграции фиксируются в таблице
// schema_migrations, поэтому повторный запуск безопасен.
func Migrate(conn *sql.DB, log *logrus.Logger) error {
	if _, err := conn.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("read migrations dir: %w", err)
	}

	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		var exists bool
		if err := conn.QueryRow(
			`SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = $1)`, name,
		).Scan(&exists); err != nil {
			return fmt.Errorf("check migration %s: %w", name, err)
		}
		if exists {
			continue
		}

		content, err := migrationFiles.ReadFile("migrations/" + name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}

		tx, err := conn.Begin()
		if err != nil {
			return fmt.Errorf("begin tx for %s: %w", name, err)
		}
		if _, err := tx.Exec(string(content)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
		if _, err := tx.Exec(
			`INSERT INTO schema_migrations (version) VALUES ($1)`, name,
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", name, err)
		}

		log.Infof("миграция применена: %s", name)
	}

	return nil
}
