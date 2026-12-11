package auth

import (
	"context"
	"time"

	"github.com/gogafuga/marketplace/backend/internal/db/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRefreshTokenStore struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
}

func NewPostrgresRefreshtokenStore(pool *pgxpool.Pool) *PostgresRefreshTokenStore {
	queries := sqlc.New(pool)
	return &PostgresRefreshTokenStore{
		pool:    pool,
		queries: queries,
	}
}

func (s *PostgresRefreshTokenStore) CreateRefreshToken(ctx context.Context, refreshToken sqlc.CreateRefreshTokenParams) error {
	return s.queries.CreateRefreshToken(ctx, refreshToken)
}

func (s *PostgresRefreshTokenStore) DeleteRefreshToken(ctx context.Context, tokenHash string) error {
	return s.queries.DeleteRefreshToken(ctx, tokenHash)
}

func (s *PostgresRefreshTokenStore) RotateRefreshToken(ctx context.Context, oldHash string, newHash string, expiresAt time.Time) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	queries := s.queries.WithTx(tx)
	userID, err := queries.ConsumeRefreshToken(ctx, oldHash)
	if err != nil {
		return 0, err
	}
	err = queries.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{
		UserID:    userID,
		TokenHash: newHash,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		return 0, err
	}
	err = tx.Commit(ctx)
	if err != nil {
		return 0, err
	}
	return userID, nil
}
