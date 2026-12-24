package platform

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// migrationsFS содержит SQL-миграции внутри бинаря: в Docker файлы рядом с
// бинарём не копируются, а миграции должны накатываться всегда.
//
//go:embed migrations/*.sql
var migrationsFS embed.FS

// MigrationStatus описание одной миграции для CLI и проверок.
type MigrationStatus struct {
	Version   int64
	Name      string
	Applied   bool
	AppliedAt time.Time
}

// Migrate применяет все ещё не выполненные миграции.
func Migrate(ctx context.Context, db *sql.DB) error {
	provider, err := newProvider(db)
	if err != nil {
		return err
	}

	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("миграции: применить: %w", err)
	}

	return nil
}

// Status возвращает список миграций с отметкой, какие уже применены.
func Status(ctx context.Context, db *sql.DB) ([]MigrationStatus, error) {
	provider, err := newProvider(db)
	if err != nil {
		return nil, err
	}

	statuses, err := provider.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("миграции: статус: %w", err)
	}

	out := make([]MigrationStatus, 0, len(statuses))
	for _, status := range statuses {
		out = append(out, MigrationStatus{
			Version:   status.Source.Version,
			Name:      filepath.Base(status.Source.Path),
			Applied:   status.State == goose.StateApplied,
			AppliedAt: status.AppliedAt,
		})
	}

	return out, nil
}

// Down откатывает одну последнюю применённую миграцию.
func Down(ctx context.Context, db *sql.DB) (int64, string, error) {
	provider, err := newProvider(db)
	if err != nil {
		return 0, "", err
	}

	result, err := provider.Down(ctx)
	if err != nil {
		return 0, "", fmt.Errorf("миграции: откатить: %w", err)
	}

	return result.Source.Version, filepath.Base(result.Source.Path), nil
}

// Version возвращает текущую версию схемы и последнюю доступную в коде.
func Version(ctx context.Context, db *sql.DB) (int64, int64, error) {
	provider, err := newProvider(db)
	if err != nil {
		return 0, 0, err
	}

	current, target, err := provider.GetVersions(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("миграции: версия: %w", err)
	}

	return current, target, nil
}

func newProvider(db *sql.DB) (*goose.Provider, error) {
	locker, err := lock.NewPostgresSessionLocker(
		// Ждём чужую миграцию секундами, а не стандартными пятью: при
		// одновременном старте бота и host_manager второй не должен висеть.
		lock.WithLockTimeout(1, 60),
		lock.WithUnlockTimeout(1, 15),
	)
	if err != nil {
		return nil, fmt.Errorf("миграции: блокировка: %w", err)
	}

	// Goose ищет файлы в корне переданной файловой системы, поэтому убираем
	// префикс каталога migrations.
	migrationsDir, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return nil, fmt.Errorf("миграции: файлы: %w", err)
	}

	provider, err := goose.NewProvider(
		goose.DialectPostgres,
		db,
		migrationsDir,
		goose.WithSessionLocker(locker),
		goose.WithDisableGlobalRegistry(true),
		goose.WithLogger(goose.NopLogger()),
	)
	if err != nil {
		return nil, fmt.Errorf("миграции: провайдер: %w", err)
	}

	return provider, nil
}
