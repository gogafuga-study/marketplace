package main

import (
	"context"
	"errors"
	"fmt"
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
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(cfg.HTTP.Address)
	fmt.Println(cfg.HTTP.ReadTimeout)

	pool, err := db.ConnectDB(context.Background(), cfg.Postgres)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	fmt.Println("успешное подключение к БД")

	minio, err := storage.NewMinIO(cfg.MinIO)
	if err != nil {
		log.Fatal(err)
	}

	spellChecker := search.NewHunspell("assets/dictionaries/ru/index", 2*time.Second)
	token := auth.NewTokenManager(cfg.JWT)
	service := auth.NewService(sqlc.New(pool), token)
	categoryHandler := category.NewHandler(sqlc.New(pool))
	productService := product.NewService(sqlc.New(pool), minio, spellChecker)
	productHandler := product.NewHandler(productService)
	router := httpserver.NewRouter(auth.NewHandler(service), token, categoryHandler, productHandler)
	server := http.Server{
		Addr:         cfg.HTTP.Address,
		Handler:      router,
		ReadTimeout:  cfg.HTTP.ReadTimeout,
		WriteTimeout: cfg.HTTP.WriteTimeout,
		IdleTimeout:  cfg.HTTP.IdleTimeout,
	}

	if err = server.ListenAndServe(); err != nil {
		if errors.Is(err, http.ErrServerClosed) {
			log.Print(err)
		} else {
			log.Fatal(err)
		}
	}
}
