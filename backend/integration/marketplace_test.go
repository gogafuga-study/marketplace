//go:build integration

// Run from the project root: sudo docker compose --profile test run --build --rm tests
// Build the local MinIO image first if the main stack has never been built.

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gogafuga/marketplace/backend/internal/auth"
	"github.com/gogafuga/marketplace/backend/internal/category"
	"github.com/gogafuga/marketplace/backend/internal/config"
	"github.com/gogafuga/marketplace/backend/internal/db"
	"github.com/gogafuga/marketplace/backend/internal/db/sqlc"
	"github.com/gogafuga/marketplace/backend/internal/httpserver"
	"github.com/gogafuga/marketplace/backend/internal/product"
	"github.com/gogafuga/marketplace/backend/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/pressly/goose/v3"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.uber.org/zap"
)

type noSuggestions struct{}

func (noSuggestions) Suggest(context.Context, string) ([]string, error) { return nil, nil }

func startContainer(t *testing.T, req testcontainers.ContainerRequest) testcontainers.Container {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{ContainerRequest: req, Started: true})
	testcontainers.CleanupContainer(t, c)
	require.NoError(t, err)
	return c
}

func TestMarketplace(t *testing.T) {
	oldRegisterer, oldGatherer := prometheus.DefaultRegisterer, prometheus.DefaultGatherer
	registry := prometheus.NewRegistry()
	prometheus.DefaultRegisterer, prometheus.DefaultGatherer = registry, registry
	t.Cleanup(func() { prometheus.DefaultRegisterer, prometheus.DefaultGatherer = oldRegisterer, oldGatherer })
	ctx := context.Background()
	pg := startContainer(t, testcontainers.ContainerRequest{
		Image: "postgres:17", ExposedPorts: []string{"5432/tcp"},
		Env:        map[string]string{"POSTGRES_USER": "test", "POSTGRES_PASSWORD": "test-password", "POSTGRES_DB": "marketplace_test"},
		WaitingFor: wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(90 * time.Second),
	})
	host, err := pg.Host(ctx)
	require.NoError(t, err)
	port, err := pg.MappedPort(ctx, "5432/tcp")
	require.NoError(t, err)
	dsn := fmt.Sprintf("postgres://test:test-password@%s/marketplace_test?sslmode=disable", net.JoinHostPort(host, port.Port()))
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	require.NoError(t, pool.Ping(ctx))
	t.Run("statement timeout cancels slow SQL", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		limitedPool, err := db.ConnectDB(ctx, config.PostgresConfig{
			DSN:            dsn,
			ConnectTimeout: 2 * time.Second,
			QueryTimeout:   100 * time.Millisecond,
		})
		require.NoError(t, err)
		defer limitedPool.Close()
		var setting string
		require.NoError(t, limitedPool.QueryRow(ctx, "SHOW statement_timeout").Scan(&setting))
		require.Equal(t, "100ms", setting)
		_, err = limitedPool.Exec(ctx, "SELECT pg_sleep(2)")
		var pgErr *pgconn.PgError
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, "57014", pgErr.Code)
		require.Contains(t, pgErr.Message, "statement timeout")
		require.NoError(t, ctx.Err(), "PostgreSQL must cancel the query before the context deadline")
		var value int
		require.NoError(t, limitedPool.QueryRow(ctx, "SELECT 1").Scan(&value))
		require.Equal(t, 1, value)
	})
	db := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("postgres"))
	require.NoError(t, goose.UpContext(ctx, db, "../migrations"))
	// Applying migrations twice must not destroy or duplicate existing data.
	require.NoError(t, goose.UpContext(ctx, db, "../migrations"))
	imageName := os.Getenv("MINIO_TEST_IMAGE")
	if imageName == "" {
		imageName = "marketplace-minio:local"
	}
	mc := startContainer(t, testcontainers.ContainerRequest{
		Image: imageName, ExposedPorts: []string{"9000/tcp"}, Cmd: []string{"server", "/data"},
		Env:        map[string]string{"MINIO_ROOT_USER": "test-access", "MINIO_ROOT_PASSWORD": "test-secret-password"},
		WaitingFor: wait.ForHTTP("/minio/health/ready").WithPort("9000/tcp").WithStartupTimeout(90 * time.Second),
	})
	mh, err := mc.Host(ctx)
	require.NoError(t, err)
	mp, err := mc.MappedPort(ctx, "9000/tcp")
	require.NoError(t, err)
	endpoint := net.JoinHostPort(mh, mp.Port())
	raw, err := minio.New(endpoint, &minio.Options{Creds: credentials.NewStaticV4("test-access", "test-secret-password", ""), Secure: false})
	require.NoError(t, err)
	require.NoError(t, raw.MakeBucket(ctx, "test-images", minio.MakeBucketOptions{Region: "us-east-1"}))
	images, err := storage.NewMinIO(config.MinIOConfig{Endpoint: endpoint, PublicEndpoint: endpoint, Region: "us-east-1", AccessKey: "test-access", SecretKey: "test-secret-password", Bucket: "test-images", OperationTimeout: 5 * time.Second})
	require.NoError(t, err)
	queries := sqlc.New(pool)
	refreshStore := auth.NewPostrgresRefreshtokenStore(pool)
	tokens := auth.NewTokenManager(config.JWTConfig{Secret: "test-signing-key-with-at-least-32-bytes", AccessTTL: time.Minute, RefreshTTL: time.Hour})
	service := auth.NewService(queries, tokens, refreshStore)
	productService := product.NewService(queries, images, noSuggestions{})
	gin.SetMode(gin.TestMode)
	router := httpserver.NewRouter(auth.NewHandler(service, zap.NewNop()), tokens, category.NewHandler(queries, zap.NewNop()), product.NewHandler(productService, zap.NewNop()), zap.NewNop())
	request := func(method, path string, body any, token string) *httptest.ResponseRecorder {
		t.Helper()
		var reader io.Reader
		if body != nil {
			data, e := json.Marshal(body)
			require.NoError(t, e)
			reader = bytes.NewReader(data)
		}
		req := httptest.NewRequest(method, path, reader)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}
	decode := func(response *httptest.ResponseRecorder, target any) {
		t.Helper()
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), target))
	}
	ownerInput := map[string]any{"email": "owner@example.com", "username": "owner", "password": "password123"}
	result := request("POST", "/api/auth/register", ownerInput, "")
	require.Equal(t, 201, result.Code, result.Body.String())
	var owner struct {
		ID int64 `json:"id"`
	}
	decode(result, &owner)
	ownerInput["email"] = "other@example.com"
	ownerInput["username"] = "other"
	result = request("POST", "/api/auth/register", ownerInput, "")
	require.Equal(t, 201, result.Code)
	login := func(email string) auth.LoginResult {
		t.Helper()
		pair, e := service.Login(ctx, auth.LoginInput{Email: email, Password: "password123"})
		require.NoError(t, e)
		return pair
	}
	ownerPair := login("owner@example.com")
	otherPair := login("other@example.com")
	t.Run("registration and invalid credentials", func(t *testing.T) {
		require.Equal(t, 409, request("POST", "/api/auth/register", ownerInput, "").Code)
		for _, email := range []string{"owner@example.com", "missing@example.com"} {
			require.Equal(t, 401, request("POST", "/api/auth/login", map[string]string{"email": email, "password": "wrong-password"}, "").Code)
		}
		result := request("GET", "/api/auth/me", nil, ownerPair.AccessToken)
		require.Equal(t, 200, result.Code)
		require.NotContains(t, result.Body.String(), "password")
	})
	input := product.ProductInput{CategoryID: 1, Title: "Красивые платья", Description: "Зелёные наряды для праздника", Price: 100}
	t.Run("creation requires authorization and valid data", func(t *testing.T) {
		require.Equal(t, 401, request("POST", "/api/products", map[string]any{"title": "Телефон"}, "").Code)
		require.Equal(t, 400, request("POST", "/api/products", map[string]any{"category_id": 1, "title": "x", "description": "Описание", "price": 0}, ownerPair.AccessToken).Code)
	})
	first, err := productService.Create(ctx, owner.ID, input)
	require.NoError(t, err)
	input.Title = "Телефон"
	input.Description = "Рабочий аппарат"
	input.Price = 200
	second, err := productService.Create(ctx, owner.ID, input)
	require.NoError(t, err)
	input.Title = "Ноутбук"
	input.CategoryID = 2
	input.Price = 300
	third, err := productService.Create(ctx, owner.ID, input)
	require.NoError(t, err)
	t.Run("owner permissions", func(t *testing.T) {
		path := fmt.Sprintf("/api/products/%d", first.ID)
		body := map[string]any{"category_id": 1, "title": "Новое название", "description": "Новое описание", "price": 500}
		require.Equal(t, 403, request("PUT", path, body, otherPair.AccessToken).Code)
		require.Equal(t, 403, request("DELETE", path, nil, otherPair.AccessToken).Code)
		got, e := queries.GetProductByID(ctx, first.ID)
		require.NoError(t, e)
		require.Equal(t, "Красивые платья", got.Title)
	})
	t.Run("my products are scoped to current account", func(t *testing.T) {
		result := request("GET", "/api/products/mine?limit=1&offset=1", nil, ownerPair.AccessToken)
		require.Equal(t, 200, result.Code)
		var mine []struct {
			ID       int64 `json:"id"`
			SellerID int64 `json:"seller_id"`
		}
		decode(result, &mine)
		require.Len(t, mine, 1)
		require.Equal(t, owner.ID, mine[0].SellerID)
		require.Equal(t, second.ID, mine[0].ID)
		result = request("GET", "/api/products/mine", nil, otherPair.AccessToken)
		require.Equal(t, 200, result.Code)
		decode(result, &mine)
		require.Empty(t, mine)
	})
	t.Run("search filters sorting and pagination", func(t *testing.T) {
		base := sqlc.ListProductsParams{Limit: 20, Sort: "newest"}
		cases := []struct {
			name   string
			change func(*sqlc.ListProductsParams)
			want   []int64
		}{
			{"word forms", func(p *sqlc.ListProductsParams) { p.Search = "платье" }, []int64{first.ID}},
			{"case insensitive", func(p *sqlc.ListProductsParams) { p.Search = "ТЕЛЕФОН" }, []int64{second.ID}},
			{"partial title", func(p *sqlc.ListProductsParams) { p.Search = "елеф" }, []int64{second.ID}},
			{"description", func(p *sqlc.ListProductsParams) { p.Search = "праздник" }, []int64{first.ID}},
			{"category", func(p *sqlc.ListProductsParams) { p.CategoryID = 2 }, []int64{third.ID}},
			{"inclusive price range", func(p *sqlc.ListProductsParams) { p.MinPrice = 100; p.MaxPrice = 200; p.Sort = "price_asc" }, []int64{first.ID, second.ID}},
			{"combined filters", func(p *sqlc.ListProductsParams) {
				p.Search = "телефон"
				p.CategoryID = 1
				p.MinPrice = 200
				p.MaxPrice = 200
			}, []int64{second.ID}},
			{"combined filters exclude", func(p *sqlc.ListProductsParams) { p.Search = "телефон"; p.CategoryID = 2 }, []int64{}},
			{"pagination", func(p *sqlc.ListProductsParams) { p.Limit = 1; p.Offset = 1; p.Sort = "price_desc" }, []int64{second.ID}},
			{"injection is text", func(p *sqlc.ListProductsParams) { p.Search = "' OR 1=1 --" }, []int64{}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				p := base
				tc.change(&p)
				got, e := queries.ListProducts(ctx, p)
				require.NoError(t, e)
				ids := make([]int64, 0, len(got))
				for _, item := range got {
					ids = append(ids, item.ID)
				}
				require.Equal(t, tc.want, ids)
			})
		}
	})
	t.Run("favorites are idempotent and belong to account", func(t *testing.T) {
		path := fmt.Sprintf("/api/products/%d/favorite", first.ID)
		for range 2 {
			require.Equal(t, 204, request("POST", path, nil, ownerPair.AccessToken).Code)
		}
		var favorites []sqlc.Product
		result := request("GET", "/api/favorites", nil, ownerPair.AccessToken)
		require.Equal(t, 200, result.Code)
		decode(result, &favorites)
		require.Len(t, favorites, 1)
		result = request("GET", "/api/favorites", nil, otherPair.AccessToken)
		decode(result, &favorites)
		require.Empty(t, favorites)
		for range 2 {
			require.Equal(t, 204, request("DELETE", path, nil, ownerPair.AccessToken).Code)
		}
	})
	t.Run("images upload signed URL and deletion", func(t *testing.T) {
		var pngData bytes.Buffer
		require.NoError(t, png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 2, 2))))
		upload := func(token string) *httptest.ResponseRecorder {
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			part, e := writer.CreateFormFile("image", "test.png")
			require.NoError(t, e)
			_, e = part.Write(pngData.Bytes())
			require.NoError(t, e)
			require.NoError(t, writer.Close())
			req := httptest.NewRequest("POST", fmt.Sprintf("/api/products/%d/images", first.ID), &body)
			req.Header.Set("Content-Type", writer.FormDataContentType())
			req.Header.Set("Authorization", "Bearer "+token)
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			return res
		}
		require.Equal(t, 403, upload(otherPair.AccessToken).Code)
		result := upload(ownerPair.AccessToken)
		require.Equal(t, 201, result.Code, result.Body.String())
		var uploaded struct {
			ID int64 `json:"id"`
		}
		decode(result, &uploaded)
		list, e := productService.ListImages(ctx, first.ID)
		require.NoError(t, e)
		require.Len(t, list, 1)
		response, e := http.Get(list[0].URL)
		require.NoError(t, e)
		data, e := io.ReadAll(response.Body)
		response.Body.Close()
		require.NoError(t, e)
		require.Equal(t, 200, response.StatusCode)
		require.Equal(t, pngData.Bytes(), data)
		records, e := queries.ListProductImages(ctx, first.ID)
		require.NoError(t, e)
		require.Len(t, records, 1)
		require.NoError(t, productService.DeleteImage(ctx, first.ID, uploaded.ID, owner.ID))
		_, e = raw.StatObject(ctx, "test-images", records[0].ObjectKey, minio.StatObjectOptions{})
		require.Equal(t, "NoSuchKey", minio.ToErrorResponse(e).Code)
		list, e = productService.ListImages(ctx, first.ID)
		require.NoError(t, e)
		require.Empty(t, list)
		// Product deletion removes both the object and metadata.
		result = upload(ownerPair.AccessToken)
		require.Equal(t, 201, result.Code)
		records, e = queries.ListProductImages(ctx, first.ID)
		require.NoError(t, e)
		require.NoError(t, productService.DeleteProduct(ctx, first.ID, owner.ID))
		_, e = queries.GetProductByID(ctx, first.ID)
		require.ErrorIs(t, e, pgx.ErrNoRows)
		_, e = raw.StatObject(ctx, "test-images", records[0].ObjectKey, minio.StatObjectOptions{})
		require.Equal(t, "NoSuchKey", minio.ToErrorResponse(e).Code)
	})
	t.Run("refresh rotation rollback and concurrency", func(t *testing.T) {
		insert := func(hash string, expires time.Time) {
			t.Helper()
			_, e := pool.Exec(ctx, "INSERT INTO refresh_tokens(user_id,token_hash,expires_at) VALUES ($1,$2,$3)", owner.ID, hash, expires)
			require.NoError(t, e)
		}
		insert("old", time.Now().Add(time.Hour))
		insert("existing", time.Now().Add(time.Hour))
		_, e := refreshStore.RotateRefreshToken(ctx, "old", "existing", time.Now().Add(time.Hour))
		require.Error(t, e)
		var count int
		require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM refresh_tokens WHERE token_hash='old'").Scan(&count))
		require.Equal(t, 1, count, "failed insert must roll back consuming old token")
		id, e := refreshStore.RotateRefreshToken(ctx, "old", "new", time.Now().Add(time.Hour))
		require.NoError(t, e)
		require.Equal(t, owner.ID, id)
		_, e = refreshStore.RotateRefreshToken(ctx, "old", "again", time.Now().Add(time.Hour))
		require.ErrorIs(t, e, pgx.ErrNoRows)
		insert("expired", time.Now().Add(-time.Hour))
		_, e = refreshStore.RotateRefreshToken(ctx, "expired", "never", time.Now().Add(time.Hour))
		require.ErrorIs(t, e, pgx.ErrNoRows)
		insert("concurrent", time.Now().Add(time.Hour))
		results := make(chan error, 2)
		var wg sync.WaitGroup
		for i := range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, e := refreshStore.RotateRefreshToken(ctx, "concurrent", fmt.Sprintf("rotated-%d", i), time.Now().Add(time.Hour))
				results <- e
			}()
		}
		wg.Wait()
		close(results)
		success, missing := 0, 0
		for e := range results {
			if e == nil {
				success++
			} else if errors.Is(e, pgx.ErrNoRows) {
				missing++
			} else {
				t.Fatal(e)
			}
		}
		require.Equal(t, 1, success)
		require.Equal(t, 1, missing)
	})
	t.Run("refresh and logout HTTP lifecycle", func(t *testing.T) {
		result := request("POST", "/api/auth/refresh", map[string]string{"refresh_token": ownerPair.RefreshToken}, "")
		require.Equal(t, 200, result.Code)
		var pair struct {
			Access  string `json:"access_token"`
			Refresh string `json:"refresh_token"`
		}
		decode(result, &pair)
		require.NotEmpty(t, pair.Access)
		require.NotEqual(t, ownerPair.RefreshToken, pair.Refresh)
		require.Equal(t, 401, request("POST", "/api/auth/refresh", map[string]string{"refresh_token": ownerPair.RefreshToken}, "").Code)
		for range 2 {
			require.Equal(t, 204, request("POST", "/api/auth/logout", map[string]string{"refresh_token": pair.Refresh}, "").Code)
		}
		require.Equal(t, 401, request("POST", "/api/auth/refresh", map[string]string{"refresh_token": pair.Refresh}, "").Code)
	})
}
