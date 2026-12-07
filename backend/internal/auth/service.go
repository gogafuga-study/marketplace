package auth

import (
	"context"

	"github.com/gogafuga/marketplace/backend/internal/db/sqlc"
)

type UserStore interface {
	CreateUser(ctx context.Context, arg sqlc.CreateUserParams) (sqlc.CreateUserRow, error)
	GetUserByEmail(ctx context.Context, email string) (sqlc.User, error)
	GetUserByID(ctx context.Context, id int64) (sqlc.GetUserByIDRow, error)
}
type AccessTokenGenerator interface {
	GenerateAccessToken(userID int64) (string, error)
}
type Service struct {
	users  UserStore
	tokens AccessTokenGenerator
}

func NewService(users UserStore, tokens AccessTokenGenerator) *Service {
	service := Service{
		users:  users,
		tokens: tokens,
	}
	return &service
}
