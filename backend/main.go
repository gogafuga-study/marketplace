package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gogafuga/marketplace/backend/internal/auth"
	"github.com/gogafuga/marketplace/backend/internal/category"
	"github.com/gogafuga/marketplace/backend/internal/config"
	"github.com/gogafuga/marketplace/backend/internal/db"
	"github.com/gogafuga/marketplace/backend/internal/db/sqlc"
	"github.com/gogafuga/marketplace/backend/internal/httpserver"
	"github.com/gogafuga/marketplace/backend/internal/product"
	"github.com/gogafuga/marketplace/backend/internal/search"
	"github.com/gogafuga/marketplace/backend/internal/storage"
	"go.uber.org/zap"
)

func main() {
	logger, err := zap.NewDevelopment()
	if err != nil {
		log.Fatal(err)
	}
	defer logger.Sync()

	cfg, err := config.Load()
	if err != nil {
		logger.Error("не удалось загрузить конфигурацию", zap.Error(err))
		return
	}

	pool, err := db.ConnectDB(context.Background(), cfg.Postgres)
	if err != nil {
		logger.Error("не удалось подключиться к БД", zap.Error(err))
		return
	}
	defer pool.Close()

	logger.Info("подключение к БД установлено")

	minio, err := storage.NewMinIO(cfg.MinIO)
	if err != nil {
		logger.Error("не удалось создать клиент MinIO", zap.Error(err))
		return
	}

	spellChecker := search.NewHunspell("assets/dictionaries/ru/index", 2*time.Second)
	token := auth.NewTokenManager(cfg.JWT)
	service := auth.NewService(sqlc.New(pool), token, auth.NewPostrgresRefreshtokenStore(pool))
	categoryHandler := category.NewHandler(sqlc.New(pool), logger)
	productService := product.NewService(sqlc.New(pool), minio, spellChecker)
	productHandler := product.NewHandler(productService, logger)
	router := httpserver.NewRouter(auth.NewHandler(service, logger), token, categoryHandler, productHandler, logger)
	server := http.Server{
		Addr:         cfg.HTTP.Address,
		Handler:      router,
		ReadTimeout:  cfg.HTTP.ReadTimeout,
		WriteTimeout: cfg.HTTP.WriteTimeout,
		IdleTimeout:  cfg.HTTP.IdleTimeout,
	}

	logger.Info("запуск HTTP-сервера", zap.String("address", cfg.HTTP.Address))

	if err = server.ListenAndServe(); err != nil {
		if errors.Is(err, http.ErrServerClosed) {
			logger.Info("HTTP-сервер остановлен")
		} else {
			logger.Error("ошибка HTTP-сервера", zap.Error(err))
			return
		}
	}
}
