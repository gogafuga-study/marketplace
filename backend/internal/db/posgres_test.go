package db

import (
	"context"
	"testing"
	"time"

	"github.com/gogafuga/marketplace/backend/internal/config"
	"github.com/stretchr/testify/require"
)

func TestConnectDBAppliesConfiguredTimeouts(t *testing.T) {
	// Creating a pool is lazy, so this test does not need a running PostgreSQL.
	pool, err := ConnectDB(context.Background(), config.PostgresConfig{
		DSN:            "postgres://test:test@127.0.0.1:1/test?sslmode=disable",
		ConnectTimeout: 2 * time.Second,
		QueryTimeout:   1500 * time.Millisecond,
	})
	require.NoError(t, err)
	defer pool.Close()
	cfg := pool.Config()
	require.Equal(t, 2*time.Second, cfg.ConnConfig.ConnectTimeout)
	require.Equal(t, "1500", cfg.ConnConfig.RuntimeParams["statement_timeout"])
}

func TestConnectDBRejectsInvalidDSN(t *testing.T) {
	pool, err := ConnectDB(context.Background(), config.PostgresConfig{DSN: "postgres://%"})
	require.Error(t, err)
	require.Nil(t, pool)
}
