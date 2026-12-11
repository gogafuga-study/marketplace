package auth

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type AccessTokenParser interface {
	ParseAccessToken(tokenString string) (int64, error)
}

type Handler struct {
	logger  *zap.Logger
	service *Service
}

type registerRequest struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type userResponse struct {
	ID       int64  `json:"id"`
	Email    string `json:"email"`
	Username string `json:"username"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginResponse struct {
	Access_token string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

func NewHandler(service *Service, logger *zap.Logger) *Handler {
	handler := Handler{
		service: service,
		logger:  logger.Named("auth"),
	}
	return &handler
}

func (h *Handler) Register(c *gin.Context) {
	var req registerRequest

	err := c.ShouldBindJSON(&req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "некорректный json"})
		return
	}
	user, err := h.service.Register(c.Request.Context(), RegisterInput{
		Email:    req.Email,
		Username: req.Username,
		Password: req.Password,
	})
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrEmailAlreadyExists) {
			c.JSON(http.StatusConflict, gin.H{"error": "email уже зарегистрирован"})
			return
		}
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "Register"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "не удалось создать пользователя"})
		return
	}
	createdUser := userResponse{
		ID:       user.ID,
		Email:    user.Email,
		Username: user.Username,
	}
	c.JSON(http.StatusCreated, createdUser)
}

func (h *Handler) Login(c *gin.Context) {
	var req loginRequest
	err := c.ShouldBindJSON(&req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "некорректный json"})
		return
	}
	resultLogin, err := h.service.Login(c.Request.Context(), LoginInput{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		if errors.Is(err, ErrInvalidLogin) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			return
		}
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "Login"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "не удалось войти"})
		return
	}
	loginResponse := loginResponse{
		Access_token: resultLogin.AccessToken,
		RefreshToken: resultLogin.RefreshToken,
	}
	c.JSON(http.StatusOK, loginResponse)
}

func AuthMiddleware(parser AccessTokenParser) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "не авторизован"})
			return
		}
		parts := strings.Fields(header)
		if len(parts) != 2 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "не авторизован"})
			return
		}
		if !strings.EqualFold(parts[0], "Bearer") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "не авторизован"})
			return
		}
		userID, err := parser.ParseAccessToken(parts[1])
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "не авторизован"})
			return
		}
		c.Set("user_id", userID)
		c.Next()
	}
}

func (h *Handler) Me(c *gin.Context) {
	userID, find := c.Get("user_id")
	if !find {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "не авторизован"})
		return
	}
	id, ok := userID.(int64)
	if !ok {
		h.logger.Error("некорректный тип user_id", zap.String("operation", "Me"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path))
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	user, err := h.service.GetCurrentUser(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, ErrInvalidLogin) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "не авторизован"})
			return
		}
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "Me"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	responseUser := userResponse{
		ID:       user.ID,
		Email:    user.Email,
		Username: user.Username,
	}
	c.JSON(http.StatusOK, responseUser)
}

func (h *Handler) Refresh(c *gin.Context) {
	var req loginResponse
	err := c.ShouldBindJSON(&req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "некорректный json"})
		return
	}
	loginRes, err := h.service.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		if errors.Is(err, ErrInvalidRefreshToken) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "недействительный refresh-токен"})
			return
		}
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "Refresh"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "не удалось обновить токены"})
		return
	}
	c.JSON(http.StatusOK, loginResponse{
		Access_token: loginRes.AccessToken,
		RefreshToken: loginRes.RefreshToken,
	})
}

func (h *Handler) Logout(c *gin.Context) {
	var req loginResponse
	err := c.ShouldBindJSON(&req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "некорректный json"})
		return
	}
	err = h.service.Logout(c.Request.Context(), req.RefreshToken)
	if err != nil {
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "Logout"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "не удалось обновить токены"})
		return
	}
	c.Status(http.StatusNoContent)
}
