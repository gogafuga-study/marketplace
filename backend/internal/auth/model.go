package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/gogafuga/marketplace/backend/internal/db/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/crypto/bcrypt"
)

type RegisterInput struct {
	Email    string
	Username string
	Password string
}
type LoginInput struct {
	Email    string
	Password string
}
type LoginResult struct {
	AccessToken  string
	RefreshToken string
}

func (s *Service) Register(ctx context.Context, input RegisterInput) (sqlc.CreateUserRow, error) {
	var pgErr *pgconn.PgError
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.Username = strings.TrimSpace(input.Username)
	input.Password = strings.TrimSpace(input.Password)
	err := ValidateRegisterInput(input)
	if err != nil {
		return sqlc.CreateUserRow{}, err
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return sqlc.CreateUserRow{}, fmt.Errorf("ошибка хеширования пароля: %w", err)
	}
	user, err := s.users.CreateUser(ctx, sqlc.CreateUserParams{
		Email:        input.Email,
		Username:     input.Username,
		PasswordHash: string(passwordHash),
	})
	if err != nil {
		if errors.As(err, &pgErr) {
			if pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
				return sqlc.CreateUserRow{}, ErrEmailAlreadyExists
			}
		}
		return sqlc.CreateUserRow{}, fmt.Errorf("ошибка создания пользователя: %w", err)
	}
	return user, nil
}

func ValidateRegisterInput(input RegisterInput) error {
	if strings.Contains(input.Password, " ") {
		return fmt.Errorf("%w: password не должен содержать пробелы", ErrInvalidInput)
	}
	if input.Email == "" {
		return fmt.Errorf("%w: email не может быть пустым", ErrInvalidInput)
	}
	if input.Password == "" {
		return fmt.Errorf("%w: password не может быть пустым", ErrInvalidInput)
	}
	if input.Username == "" {
		return fmt.Errorf("%w: username не может быть пустым", ErrInvalidInput)
	}
	lenUsrName := utf8.RuneCountInString(input.Username)
	lenPassw := utf8.RuneCountInString(input.Password)
	if lenUsrName < 2 || lenUsrName > 50 {
		return fmt.Errorf("%w: username слишком короткий/длинный. От 2 до 50 символов", ErrInvalidInput)
	}
	if lenPassw < 8 {
		return fmt.Errorf("%w: password слишком короткий. Минимум 8 символов", ErrInvalidInput)
	}
	if len(input.Password) > 72 {
		return fmt.Errorf("%w: password не должен превышать 72 байта", ErrInvalidInput)
	}
	address, err := mail.ParseAddress(input.Email)
	if err != nil {
		return fmt.Errorf("%w: ожидается user@example.com", ErrInvalidInput)
	}
	if address.Address != input.Email {
		return fmt.Errorf("%w: email должен содержать только адрес", ErrInvalidInput)
	}
	return nil
}

func (s *Service) Login(ctx context.Context, input LoginInput) (LoginResult, error) {
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.Password = strings.TrimSpace(input.Password)
	if input.Email == "" {
		return LoginResult{}, fmt.Errorf("%w: email не может быть пустым", ErrInvalidLogin)
	}
	if input.Password == "" {
		return LoginResult{}, fmt.Errorf("%w: password не может быть пустым", ErrInvalidLogin)
	}
	user, err := s.users.GetUserByEmail(ctx, input.Email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LoginResult{}, ErrInvalidLogin
		}
		return LoginResult{}, fmt.Errorf("поиск пользователя при входе: %w", err)
	}
	err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.Password))
	if err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return LoginResult{}, fmt.Errorf("%w: неверный пароль", ErrInvalidLogin)
		}
		return LoginResult{}, errors.New("повреждненный хеш")
	}
	token, err := s.tokens.GenerateAccessToken(user.ID)
	if err != nil {
		return LoginResult{}, fmt.Errorf("создание access-токена: %w", err)
	}
	refreshToken, tokenHash, expiresAt := s.tokens.GenerateRefreshToken()
	err = s.refreshTokens.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{
		UserID:    user.ID,
		TokenHash: tokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		return LoginResult{}, fmt.Errorf("создание refresh-токена: %w", err)
	}
	login := LoginResult{
		AccessToken:  token,
		RefreshToken: refreshToken,
	}
	return login, nil
}

func (s *Service) GetCurrentUser(ctx context.Context, userId int64) (sqlc.GetUserByIDRow, error) {
	userID, err := s.users.GetUserByID(ctx, userId)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.GetUserByIDRow{}, ErrInvalidLogin
		}
		return sqlc.GetUserByIDRow{}, err
	}
	return userID, nil
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (LoginResult, error) {
	if strings.TrimSpace(refreshToken) == "" {
		return LoginResult{}, ErrInvalidRefreshToken
	}
	hash := sha256.Sum256([]byte(refreshToken))
	oldHash := hex.EncodeToString(hash[:])
	newRefreshToken, newHash, expiresAt := s.tokens.GenerateRefreshToken()
	userID, err := s.refreshTokens.RotateRefreshToken(ctx, oldHash, newHash, expiresAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LoginResult{}, ErrInvalidRefreshToken
		}
		return LoginResult{}, fmt.Errorf("ошибка бд: %w", err)
	}
	newToken, err := s.tokens.GenerateAccessToken(userID)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{
		AccessToken:  newToken,
		RefreshToken: newRefreshToken,
	}, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	hash := sha256.Sum256([]byte(refreshToken))
	tokenHash := hex.EncodeToString(hash[:])
	err := s.refreshTokens.DeleteRefreshToken(ctx, tokenHash)
	if err != nil {
		return err
	}
	return nil
}
