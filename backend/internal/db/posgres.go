package db

import (
	"context"
	"fmt"

	"github.com/gogafuga/marketplace/backend/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

func ConnectDB(ctx context.Context, cfg config.PostgresConfig) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("ошибка создания пула: %w", err)
	}

	return pool, nil
}
