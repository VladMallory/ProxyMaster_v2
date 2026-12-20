package main

import (
	"testing"

	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	"github.com/stretchr/testify/require"
)

func TestNewAppEmptyDatabaseURLReturnsError(t *testing.T) {
	t.Parallel()

	_, err := newApp(config.Config{})
	require.ErrorContains(t, err, "открыть базу")
}
