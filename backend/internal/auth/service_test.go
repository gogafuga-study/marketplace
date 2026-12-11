package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/gogafuga/marketplace/backend/internal/db/sqlc"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestRegister_EmptyEmail(t *testing.T) {
	users := NewMockUserStore(t)
	token := NewMockTokenGenerator(t)
	refreshTokens := NewMockRefreshTokenStore(t)
	service := NewService(users, token, refreshTokens)
	_, err := service.Register(context.Background(), RegisterInput{
		Email:    "",
		Username: "gogafuga",
		Password: "12345678",
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("ожидали %s, получили: %v", ErrInvalidInput, err)
	}
}

func TestRegister_EmailAlreadyExists(t *testing.T) {
	users := NewMockUserStore(t)
	token := NewMockTokenGenerator(t)
	refreshTokens := NewMockRefreshTokenStore(t)
	service := NewService(users, token, refreshTokens)
	users.EXPECT().CreateUser(mock.Anything, mock.Anything).Return(sqlc.CreateUserRow{}, &pgconn.PgError{
		Code:           "23505",
		ConstraintName: "users_email_key",
	}).Once()
	_, err := service.Register(context.Background(), RegisterInput{
		Email:    "daniasrania400@gmail.com",
		Username: "gogafuga",
		Password: "12345678",
	})
	if !errors.Is(err, ErrEmailAlreadyExists) {
		t.Fatalf("ожидали %s, получили: %v", ErrEmailAlreadyExists, err)
	}
}

func TestRegister_Success(t *testing.T) {
	var input RegisterInput
	var expectedUser sqlc.CreateUserRow
	expectedUser.ID = 10
	expectedUser.Email = "daniasrania400@gmail.com"
	expectedUser.Username = "gogafuga"
	users := NewMockUserStore(t)
	token := NewMockTokenGenerator(t)
	refreshTokens := NewMockRefreshTokenStore(t)
	service := NewService(users, token, refreshTokens)
	input.Email = "  Daniasrania400@gmail.coM"
	input.Username = " gogafuga   "
	input.Password = "12345678"
	matches := func(arg sqlc.CreateUserParams) bool {
		err := bcrypt.CompareHashAndPassword([]byte(arg.PasswordHash), []byte(input.Password))
		return arg.Email == "daniasrania400@gmail.com" && arg.Username == "gogafuga" && err == nil
	}
	users.EXPECT().CreateUser(mock.Anything, mock.MatchedBy(matches)).Return(expectedUser, nil).Once()
	user, err := service.Register(context.Background(), RegisterInput{
		Email:    input.Email,
		Username: input.Username,
		Password: input.Password,
	})
	if err != nil {
		t.Fatalf("получили: %v", err)
	}
	if user != expectedUser {
		t.Fatalf("ожидали пользователя %+v, получили: %+v", expectedUser, user)
	}
}

func TestLogin_UserNotFound(t *testing.T) {
	var input LoginInput
	input.Email = "daniasrania400@gmail.com"
	input.Password = "12345678"
	users := NewMockUserStore(t)
	token := NewMockTokenGenerator(t)
	refreshTokens := NewMockRefreshTokenStore(t)
	service := NewService(users, token, refreshTokens)
	users.EXPECT().GetUserByEmail(mock.Anything, input.Email).Return(sqlc.User{}, pgx.ErrNoRows).Once()
	_, err := service.Login(context.Background(), LoginInput{
		Email:    input.Email,
		Password: input.Password,
	})
	if !errors.Is(err, ErrInvalidLogin) {
		t.Fatalf("ожидали %v, получили: %v", ErrInvalidLogin, err)
	}
}

func TestLogin_WrongPassword(t *testing.T) {
	var input LoginInput
	var user sqlc.User
	input.Email = "daniasrania400@gmail.com"
	input.Password = "12345678"
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	user.ID = 10
	user.PasswordHash = string(passwordHash)
	users := NewMockUserStore(t)
	token := NewMockTokenGenerator(t)
	refreshTokens := NewMockRefreshTokenStore(t)
	service := NewService(users, token, refreshTokens)
	users.EXPECT().GetUserByEmail(mock.Anything, input.Email).Return(user, nil).Once()
	input.Password = "123456789"
	_, err = service.Login(context.Background(), LoginInput{
		Email:    input.Email,
		Password: input.Password,
	})
	if !errors.Is(err, ErrInvalidLogin) {
		t.Fatalf("ожидали %v, получили: %v", ErrInvalidLogin, err)
	}
}

func TestLogin_Success(t *testing.T) {
	var input LoginInput
	var user sqlc.User
	testToken := "test-access-token"
	testRefreshToken := "test-refresh-token"
	testTokenHash := "test-refresh-token-hash"
	expiresAt := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	input.Email = "daniasrania400@gmail.com"
	input.Password = "12345678"
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	user.ID = 10
	user.PasswordHash = string(passwordHash)
	users := NewMockUserStore(t)
	token := NewMockTokenGenerator(t)
	refreshTokens := NewMockRefreshTokenStore(t)
	service := NewService(users, token, refreshTokens)
	users.EXPECT().GetUserByEmail(mock.Anything, input.Email).Return(user, nil).Once()
	token.EXPECT().GenerateAccessToken(user.ID).Return(testToken, nil).Once()
	token.EXPECT().GenerateRefreshToken().Return(testRefreshToken, testTokenHash, expiresAt).Once()
	refreshTokens.EXPECT().CreateRefreshToken(mock.Anything, sqlc.CreateRefreshTokenParams{
		UserID:    user.ID,
		TokenHash: testTokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
	}).Return(nil).Once()
	result, err := service.Login(context.Background(), LoginInput{
		Email:    input.Email,
		Password: input.Password,
	})
	if err != nil {
		t.Fatal(err)
	}
	if testToken != result.AccessToken {
		t.Fatalf("ожидали %v, получили: %v", testToken, result.AccessToken)
	}
	if testRefreshToken != result.RefreshToken {
		t.Fatalf("ожидали refresh-токен %v, получили: %v", testRefreshToken, result.RefreshToken)
	}
}
func TestLogin_TokenGenerationError(t *testing.T) {
	var input LoginInput
	var user sqlc.User
	tokenErr := errors.New("сбой генератора токена")
	input.Email = "daniasrania400@gmail.com"
	input.Password = "12345678"
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	user.ID = 10
	user.PasswordHash = string(passwordHash)
	users := NewMockUserStore(t)
	token := NewMockTokenGenerator(t)
	refreshTokens := NewMockRefreshTokenStore(t)
	service := NewService(users, token, refreshTokens)
	users.EXPECT().GetUserByEmail(mock.Anything, input.Email).Return(user, nil).Once()
	token.EXPECT().GenerateAccessToken(user.ID).Return("", tokenErr).Once()
	result, err := service.Login(context.Background(), LoginInput{
		Email:    input.Email,
		Password: input.Password,
	})
	if result.AccessToken != "" {
		t.Fatal("токен не пустой")
	}
	if !errors.Is(err, tokenErr) {
		t.Fatalf("ожидали %v, получили: %v", tokenErr, err)
	}
}

func TestGetCurrentUser_NotFound(t *testing.T) {
	var user sqlc.User
	user.ID = 1
	users := NewMockUserStore(t)
	token := NewMockTokenGenerator(t)
	refreshTokens := NewMockRefreshTokenStore(t)
	service := NewService(users, token, refreshTokens)
	users.EXPECT().GetUserByID(mock.Anything, user.ID).Return(sqlc.GetUserByIDRow{}, pgx.ErrNoRows).Once()
	_, err := service.GetCurrentUser(context.Background(), user.ID)
	if !errors.Is(err, ErrInvalidLogin) {
		t.Fatalf("ожидали %v, получили: %v", ErrInvalidLogin, err)
	}
}

func TestGetCurrentUser_Success(t *testing.T) {
	var expectedUser sqlc.GetUserByIDRow
	expectedUser.ID = 1
	expectedUser.Email = "daniasrania400@gmail.com"
	expectedUser.Username = "gogafuga"
	users := NewMockUserStore(t)
	token := NewMockTokenGenerator(t)
	refreshTokens := NewMockRefreshTokenStore(t)
	service := NewService(users, token, refreshTokens)
	users.EXPECT().GetUserByID(mock.Anything, expectedUser.ID).Return(expectedUser, nil).Once()
	user, err := service.GetCurrentUser(context.Background(), expectedUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	if user != expectedUser {
		t.Fatalf("ожидали пользователя %+v, получили: %+v", expectedUser, user)
	}
}

func TestGetCurrentUser_DBError(t *testing.T) {
	dbErr := errors.New("бд недоступна")
	var user sqlc.User
	user.ID = 1
	users := NewMockUserStore(t)
	token := NewMockTokenGenerator(t)
	refreshTokens := NewMockRefreshTokenStore(t)
	service := NewService(users, token, refreshTokens)
	users.EXPECT().GetUserByID(mock.Anything, user.ID).Return(sqlc.GetUserByIDRow{}, dbErr).Once()
	_, err := service.GetCurrentUser(context.Background(), user.ID)
	if !errors.Is(err, dbErr) {
		t.Fatalf("ожидали %v, получили: %v", dbErr, err)
	}
}

func TestAccessToken_RoundTrip(t *testing.T) {
	tokenManage := TokenManager{
		secret:    []byte("12345678123456781234567812345678"),
		accessTTL: 15 * time.Minute,
	}
	token, err := tokenManage.GenerateAccessToken(42)
	if err != nil {
		t.Fatal(err)
	}
	getID, err := tokenManage.ParseAccessToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if getID != 42 {
		t.Fatalf("ожидали 42, получили: %v", getID)
	}
}

func TestAccessToken_WrongSecret(t *testing.T) {
	tokenManage1 := TokenManager{
		secret:    []byte("12345678123456781234567812345678"),
		accessTTL: 15 * time.Minute,
	}
	tokenManage2 := TokenManager{
		secret:    []byte("87654321876543218765432187654321"),
		accessTTL: 15 * time.Minute,
	}
	token, err := tokenManage1.GenerateAccessToken(42)
	if err != nil {
		t.Fatal(err)
	}
	getID, err := tokenManage2.ParseAccessToken(token)
	if err == nil {
		t.Fatalf("ожидали ошибку проверки подписи")
	}
	if getID != 0 {
		t.Fatalf("ожидали ID 0, получили: %d", getID)
	}
}

func TestAccessToken_Expired(t *testing.T) {
	tokenManage := TokenManager{
		secret:    []byte("12345678123456781234567812345678"),
		accessTTL: 15 * -time.Minute,
	}
	token, err := tokenManage.GenerateAccessToken(42)
	if err != nil {
		t.Fatal(err)
	}
	getID, err := tokenManage.ParseAccessToken(token)
	if !errors.Is(err, jwt.ErrTokenExpired) {
		t.Fatalf("ожидали истечение срока токена, получили: %v", err)
	}
	if getID != 0 {
		t.Fatalf("ожидали 0, получили: %v", getID)
	}
}

func TestRefreshService(t *testing.T) {
	for _, tc := range []struct {
		name     string
		storeErr error
		expected error
	}{
		{name: "success"},
		{name: "missing or expired", storeErr: pgx.ErrNoRows, expected: ErrInvalidRefreshToken},
		{name: "database failure", storeErr: context.DeadlineExceeded, expected: context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			users := NewMockUserStore(t)
			tokens := NewMockTokenGenerator(t)
			refresh := NewMockRefreshTokenStore(t)
			expires := time.Now().Add(time.Hour)
			tokens.EXPECT().GenerateRefreshToken().Return("new-refresh", "new-hash", expires).Once()
			hash := sha256.Sum256([]byte("old-refresh"))
			refresh.EXPECT().RotateRefreshToken(mock.Anything, hex.EncodeToString(hash[:]), "new-hash", expires).Return(int64(42), tc.storeErr).Once()
			if tc.expected == nil {
				tokens.EXPECT().GenerateAccessToken(int64(42)).Return("new-access", nil).Once()
			}
			result, err := NewService(users, tokens, refresh).Refresh(context.Background(), "old-refresh")
			if tc.expected != nil {
				require.ErrorIs(t, err, tc.expected)
				require.Equal(t, LoginResult{}, result)
			} else {
				require.NoError(t, err)
				require.Equal(t, LoginResult{AccessToken: "new-access", RefreshToken: "new-refresh"}, result)
			}
		})
	}
}

func TestRefreshRejectsEmptyBeforeStorage(t *testing.T) {
	s := NewService(NewMockUserStore(t), NewMockTokenGenerator(t), NewMockRefreshTokenStore(t))
	_, err := s.Refresh(context.Background(), " \t")
	require.ErrorIs(t, err, ErrInvalidRefreshToken)
}

func TestLogoutHashesRefreshAndPropagatesFailure(t *testing.T) {
	for _, storeErr := range []error{nil, context.DeadlineExceeded} {
		refresh := NewMockRefreshTokenStore(t)
		hash := sha256.Sum256([]byte("refresh-token"))
		refresh.EXPECT().DeleteRefreshToken(mock.Anything, hex.EncodeToString(hash[:])).Return(storeErr).Once()
		err := NewService(nil, nil, refresh).Logout(context.Background(), "refresh-token")
		require.ErrorIs(t, err, storeErr)
	}
}

func TestRefreshTokenGeneration(t *testing.T) {
	m := TokenManager{refreshTTL: 7 * 24 * time.Hour}
	before := time.Now()
	token, hash, expires := m.GenerateRefreshToken()
	after := time.Now()
	sum := sha256.Sum256([]byte(token))
	require.NotEmpty(t, token)
	require.Equal(t, hex.EncodeToString(sum[:]), hash)
	require.True(t, !expires.Before(before.Add(m.refreshTTL)) && !expires.After(after.Add(m.refreshTTL)))
	second, _, _ := m.GenerateRefreshToken()
	require.NotEqual(t, token, second)
}

func TestLoginDoesNotReturnTokensWhenRefreshCannotBeSaved(t *testing.T) {
	users := NewMockUserStore(t)
	tokens := NewMockTokenGenerator(t)
	refresh := NewMockRefreshTokenStore(t)
	hash, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	require.NoError(t, err)
	users.EXPECT().GetUserByEmail(mock.Anything, "user@example.com").Return(sqlc.User{ID: 42, PasswordHash: string(hash)}, nil).Once()
	tokens.EXPECT().GenerateAccessToken(int64(42)).Return("access", nil).Once()
	expires := time.Now().Add(time.Hour)
	tokens.EXPECT().GenerateRefreshToken().Return("refresh", "hash", expires).Once()
	refresh.EXPECT().CreateRefreshToken(mock.Anything, sqlc.CreateRefreshTokenParams{UserID: 42, TokenHash: "hash", ExpiresAt: pgtype.Timestamptz{Time: expires, Valid: true}}).Return(context.DeadlineExceeded).Once()
	result, err := NewService(users, tokens, refresh).Login(context.Background(), LoginInput{Email: "user@example.com", Password: "password123"})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Equal(t, LoginResult{}, result)
}
