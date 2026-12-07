package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gogafuga/marketplace/backend/internal/db/sqlc"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/mock"
	"golang.org/x/crypto/bcrypt"
)

func TestRegister_EmptyEmail(t *testing.T) {
	users := NewMockUserStore(t)
	token := NewMockAccessTokenGenerator(t)
	service := NewService(users, token)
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
	token := NewMockAccessTokenGenerator(t)
	service := NewService(users, token)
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
	token := NewMockAccessTokenGenerator(t)
	service := NewService(users, token)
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
	token := NewMockAccessTokenGenerator(t)
	service := NewService(users, token)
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
	token := NewMockAccessTokenGenerator(t)
	service := NewService(users, token)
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
	input.Email = "daniasrania400@gmail.com"
	input.Password = "12345678"
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	user.ID = 10
	user.PasswordHash = string(passwordHash)
	users := NewMockUserStore(t)
	token := NewMockAccessTokenGenerator(t)
	service := NewService(users, token)
	users.EXPECT().GetUserByEmail(mock.Anything, input.Email).Return(user, nil).Once()
	token.EXPECT().GenerateAccessToken(user.ID).Return(testToken, nil).Once()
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
	token := NewMockAccessTokenGenerator(t)
	service := NewService(users, token)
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
	token := NewMockAccessTokenGenerator(t)
	service := NewService(users, token)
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
	token := NewMockAccessTokenGenerator(t)
	service := NewService(users, token)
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
	token := NewMockAccessTokenGenerator(t)
	service := NewService(users, token)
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
