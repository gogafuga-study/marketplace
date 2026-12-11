package auth

import (
	"context"
	"time"

	"github.com/gogafuga/marketplace/backend/internal/db/sqlc"
)

type UserStore interface {
	CreateUser(ctx context.Context, arg sqlc.CreateUserParams) (sqlc.CreateUserRow, error)
	GetUserByEmail(ctx context.Context, email string) (sqlc.User, error)
	GetUserByID(ctx context.Context, id int64) (sqlc.GetUserByIDRow, error)
}
type RefreshTokenStore interface {
	CreateRefreshToken(ctx context.Context, arg sqlc.CreateRefreshTokenParams) error
	DeleteRefreshToken(ctx context.Context, tokenHash string) error
	RotateRefreshToken(ctx context.Context, oldHash string, newHash string, expiresAt time.Time) (int64, error)
}
type TokenGenerator interface {
	GenerateAccessToken(userID int64) (string, error)
	GenerateRefreshToken() (string, string, time.Time)
}
type Service struct {
	users         UserStore
	tokens        TokenGenerator
	refreshTokens RefreshTokenStore
}

func NewService(users UserStore, tokens TokenGenerator, redreshToken RefreshTokenStore) *Service {
	service := Service{
		users:         users,
		tokens:        tokens,
		refreshTokens: redreshToken,
	}
	return &service
}
