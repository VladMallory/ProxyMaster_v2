package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	platform "github.com/VladMallory/ProxyMaster_v2/internal/platform/postgres"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run() error {
	command := "status"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	db, err := platform.Open(ctx, config.LoadDatabaseURL())
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	switch command {
	case "up":
		return up(ctx, db)
	case "status":
		return status(ctx, db)
	case "down":
		return down(ctx, db)
	case "version":
		return version(ctx, db)
	default:
		return fmt.Errorf(
			"неизвестная команда %q, доступно: up, status, down, version",
			command,
		)
	}
}

func up(ctx context.Context, db *sql.DB) error {
	if err := platform.Migrate(ctx, db); err != nil {
		return err
	}

	current, target, err := platform.Version(ctx, db)
	if err != nil {
		return err
	}

	fmt.Printf("схема обновлена: версия %d из %d\n", current, target)

	return nil
}

func status(ctx context.Context, db *sql.DB) error {
	items, err := platform.Status(ctx, db)
	if err != nil {
		return err
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ВЕРСИЯ\tФАЙЛ\tСТАТУС\tПРИМЕНЕНА")

	for _, item := range items {
		state := "ожидает"
		appliedAt := "-"
		if item.Applied {
			state = "применена"
			appliedAt = item.AppliedAt.Format(time.RFC3339)
		}

		fmt.Fprintf(w, "%d\t%s\t%s\t%s\n", item.Version, item.Name, state, appliedAt)
	}

	return w.Flush()
}

func down(ctx context.Context, db *sql.DB) error {
	version, name, err := platform.Down(ctx, db)
	if err != nil {
		return err
	}

	fmt.Printf("откачена миграция %d (%s)\n", version, name)

	return nil
}

func version(ctx context.Context, db *sql.DB) error {
	current, target, err := platform.Version(ctx, db)
	if err != nil {
		return err
	}

	fmt.Printf("текущая версия: %d, последняя в коде: %d\n", current, target)

	return nil
}
