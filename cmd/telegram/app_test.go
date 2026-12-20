package main

import (
	"context"
	"testing"
	"time"

	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	"github.com/stretchr/testify/require"
)

func TestRunWorkersStopsAndWaits(t *testing.T) {
	t.Parallel()

	const count = 2
	started := make(chan struct{}, count)
	canceled := make(chan struct{}, count)
	release := make(chan struct{})

	workers := make([]func(context.Context), 0, count)
	for range count {
		workers = append(workers, func(ctx context.Context) {
			started <- struct{}{}
			<-ctx.Done()
			canceled <- struct{}{}
			<-release
		})
	}

	stop := runWorkers(context.Background(), workers)
	for range count {
		<-started
	}

	stopped := make(chan struct{})
	go func() {
		stop()
		close(stopped)
	}()

	for range count {
		<-canceled
	}

	select {
	case <-stopped:
		t.Fatal("stop вернулся до завершения воркеров")
	default:
	}

	close(release)

	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("stop не дождался завершения воркеров")
	}
}

func TestNewAppEmptyDatabaseURLReturnsError(t *testing.T) {
	t.Parallel()

	_, err := newApp(config.Config{})
	require.ErrorContains(t, err, "открыть базу")
}
