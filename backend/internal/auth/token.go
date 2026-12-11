package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/gogafuga/marketplace/backend/internal/config"
	"github.com/golang-jwt/jwt/v5"
)

type TokenManager struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
}

func NewTokenManager(cfg config.JWTConfig) *TokenManager {
	secret := []byte(cfg.Secret)
	accessTTL := cfg.AccessTTL
	refreshTTL := cfg.RefreshTTL
	token := TokenManager{
		secret:     secret,
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
	}
	return &token
}

func (t *TokenManager) GenerateAccessToken(userID int64) (string, error) {
	timeNow := time.Now()
	claims := jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(userID, 10),
		IssuedAt:  jwt.NewNumericDate(timeNow),
		ExpiresAt: jwt.NewNumericDate(timeNow.Add(t.accessTTL)),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	strToken, err := token.SignedString(t.secret)
	if err != nil {
		return "", fmt.Errorf("%w:подпись access-токена", err)
	}
	return strToken, nil
}

func (t *TokenManager) ParseAccessToken(tokenString string) (int64, error) {
	var claims jwt.RegisteredClaims
	secret := func(token *jwt.Token) (any, error) {
		return t.secret, nil
	}
	token, err := jwt.ParseWithClaims(
		tokenString,
		&claims,
		secret,
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return 0, err
	}
	if token.Valid == false {
		return 0, errors.New("недействительный токен")
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil {
		return 0, errors.New("не удалось преобразовать id в число")
	}
	if id <= 0 {
		return 0, errors.New("недействительный токен")
	}
	return id, nil
}

func (t *TokenManager) GenerateRefreshToken() (string, string, time.Time) {
	token := rand.Text()
	hash := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(hash[:])
	expiresAt := time.Now().Add(t.refreshTTL)
	return token, tokenHash, expiresAt
}
