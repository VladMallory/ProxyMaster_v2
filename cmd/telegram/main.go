package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/VladMallory/ProxyMaster_v2/internal/config"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	application, err := newApp(config.Load())
	if err != nil {
		return fmt.Errorf("запуск приложения: %w", err)
	}

	defer func() {
		if err := application.db.Close(); err != nil {
			log.Printf("закрытие базы: %v", err)
		}
	}()

	application.run(ctx)

	return nil
}
