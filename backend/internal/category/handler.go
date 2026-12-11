package category

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gogafuga/marketplace/backend/internal/db/sqlc"
	"go.uber.org/zap"
)

type CategoryStore interface {
	ListCategories(ctx context.Context) ([]sqlc.Category, error)
}

type Handler struct {
	logger     *zap.Logger
	categories CategoryStore
}

type categoryResponse struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func NewHandler(categories CategoryStore, logger *zap.Logger) *Handler {
	handler := Handler{
		categories: categories,
		logger:     logger.Named("category"),
	}
	return &handler
}

func (h *Handler) List(c *gin.Context) {
	list, err := h.categories.ListCategories(c.Request.Context())
	if err != nil {
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "List"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "не удалось получить категории"})
		return
	}
	var categories = make([]categoryResponse, 0, len(list))
	for _, row := range list {
		categoryNow := categoryResponse{
			ID:   row.ID,
			Name: row.Name,
		}
		categories = append(categories, categoryNow)
	}
	c.JSON(http.StatusOK, categories)
}
