package category

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gogafuga/marketplace/backend/internal/db/sqlc"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

type failingCategoryStore struct{ err error }

func (s failingCategoryStore) ListCategories(context.Context) ([]sqlc.Category, error) {
	return nil, s.err
}

func TestListLogsInternalErrorWithoutExposingIt(t *testing.T) {
	dbErr := errors.New("database unavailable")
	core, logs := observer.New(zap.ErrorLevel)
	handler := NewHandler(failingCategoryStore{err: dbErr}, zap.New(core))
	router := gin.New()
	router.GET("/api/categories", handler.List)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/categories", nil))
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", response.Code)
	}
	entries := logs.All()
	if len(entries) != 1 {
		t.Fatalf("expected one error log, got %d", len(entries))
	}
	fields := entries[0].ContextMap()
	if fields["error"] != dbErr.Error() || fields["operation"] != "List" || fields["path"] != "/api/categories" {
		t.Fatalf("unexpected log fields: %+v", fields)
	}
	if strings.Contains(response.Body.String(), dbErr.Error()) {
		t.Fatal("internal error exposed in HTTP response")
	}
}
