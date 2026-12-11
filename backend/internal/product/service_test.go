package product

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/gogafuga/marketplace/backend/internal/db/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func validProductInput() ProductInput {
	return ProductInput{CategoryID: 1, Title: "Телефон", Description: "Рабочий телефон", Price: 100}
}

func TestCreateValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*ProductInput)
	}{
		{"category", func(i *ProductInput) { i.CategoryID = 0 }},
		{"zero price", func(i *ProductInput) { i.Price = 0 }},
		{"negative price", func(i *ProductInput) { i.Price = -1 }},
		{"blank title", func(i *ProductInput) { i.Title = "  " }},
		{"long title", func(i *ProductInput) { i.Title = strings.Repeat("я", 151) }},
		{"blank description", func(i *ProductInput) { i.Description = " \t" }},
		{"long description", func(i *ProductInput) { i.Description = strings.Repeat("я", 5001) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := NewMockProductStore(t)
			input := validProductInput()
			tc.change(&input)
			_, err := NewService(store, nil, nil).Create(context.Background(), 7, input)
			require.ErrorIs(t, err, ErrInvalidInput)
		})
	}
}

func TestCreateNormalizesAndPreservesSeller(t *testing.T) {
	store := NewMockProductStore(t)
	input := validProductInput()
	input.Title = "  Телефон  "
	input.Description = " Рабочий телефон "
	expected := sqlc.Product{ID: 10, SellerID: 7, Title: "Телефон"}
	store.EXPECT().CreateProduct(mock.Anything, sqlc.CreateProductParams{SellerID: 7, CategoryID: 1, Title: "Телефон", Description: "Рабочий телефон", Price: 100}).Return(expected, nil).Once()
	got, err := NewService(store, nil, nil).Create(context.Background(), 7, input)
	require.NoError(t, err)
	require.Equal(t, expected, got)
}

func TestProductStoreErrors(t *testing.T) {
	dbErr := errors.New("database unavailable")
	for _, tc := range []struct {
		name                  string
		source, errorExpected error
	}{
		{"missing category", &pgconn.PgError{Code: "23503", ConstraintName: "products_category_id_fkey"}, ErrCategoryNotFound},
		{"other database error", dbErr, dbErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := NewMockProductStore(t)
			store.EXPECT().CreateProduct(mock.Anything, mock.Anything).Return(sqlc.Product{}, tc.source).Once()
			_, err := NewService(store, nil, nil).Create(context.Background(), 7, validProductInput())
			require.ErrorIs(t, err, tc.errorExpected)
		})
	}
	t.Run("missing product", func(t *testing.T) {
		store := NewMockProductStore(t)
		store.EXPECT().GetProductByID(mock.Anything, int64(10)).Return(sqlc.Product{}, pgx.ErrNoRows).Once()
		_, err := NewService(store, nil, nil).GetByID(context.Background(), 10)
		require.ErrorIs(t, err, ErrProductNotFound)
	})
	t.Run("get database failure", func(t *testing.T) {
		store := NewMockProductStore(t)
		store.EXPECT().GetProductByID(mock.Anything, int64(10)).Return(sqlc.Product{}, dbErr).Once()
		_, err := NewService(store, nil, nil).GetByID(context.Background(), 10)
		require.ErrorIs(t, err, dbErr)
	})
}

func TestNonOwnerCannotChangeProduct(t *testing.T) {
	for _, name := range []string{"update", "delete", "upload", "delete image"} {
		t.Run(name, func(t *testing.T) {
			store := NewMockProductStore(t)
			images := NewMockImageStore(t)
			store.EXPECT().GetProductByID(mock.Anything, int64(10)).Return(sqlc.Product{ID: 10, SellerID: 7}, nil).Once()
			s := NewService(store, images, nil)
			ctx := context.Background()
			var err error
			switch name {
			case "update":
				_, err = s.UpdateProduct(ctx, 10, 8, validProductInput())
			case "delete":
				err = s.DeleteProduct(ctx, 10, 8)
			case "upload":
				_, err = s.UploadImage(ctx, 10, 8, UploadImageInput{Reader: strings.NewReader("x"), Size: 1})
			case "delete image":
				err = s.DeleteImage(ctx, 10, 3, 8)
			}
			require.ErrorIs(t, err, ErrForbidden)
		})
	}
}

func TestCatalogValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*ListInput)
	}{
		{"zero limit", func(i *ListInput) { i.Limit = 0 }},
		{"large limit", func(i *ListInput) { i.Limit = 101 }},
		{"negative offset", func(i *ListInput) { i.Offset = -1 }},
		{"negative category", func(i *ListInput) { i.CategoryID = -1 }},
		{"negative minimum", func(i *ListInput) { i.MinPrice = -1 }},
		{"negative maximum", func(i *ListInput) { i.MaxPrice = -1 }},
		{"reversed range", func(i *ListInput) { i.MinPrice = 100; i.MaxPrice = 50 }},
		{"invalid sort", func(i *ListInput) { i.Sort = "price; DROP TABLE products" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := NewMockProductStore(t)
			input := ListInput{Limit: 20, Sort: "newest"}
			tc.change(&input)
			_, err := NewService(store, nil, nil).ListProducts(context.Background(), input)
			require.ErrorIs(t, err, ErrInvalidInput)
		})
	}
}

func TestCatalogCorrectionPreservesFilters(t *testing.T) {
	store := NewMockProductStore(t)
	spell := NewMockSearchSuggester(t)
	input := ListInput{Search: "телфон", Limit: 10, CategoryID: 2, MinPrice: 100, Sort: "price_asc"}
	params := sqlc.ListProductsParams{Search: input.Search, Limit: 10, CategoryID: 2, MinPrice: 100, Sort: "price_asc"}
	store.EXPECT().ListProducts(mock.Anything, params).Return(nil, nil).Once()
	spell.EXPECT().Suggest(mock.Anything, input.Search).Return([]string{"тефлон", "телефон"}, nil).Once()
	params.Search = "тефлон"
	store.EXPECT().ListProducts(mock.Anything, params).Return(nil, nil).Once()
	expected := []sqlc.Product{{ID: 10}}
	params.Search = "телефон"
	store.EXPECT().ListProducts(mock.Anything, params).Return(expected, nil).Once()
	result, err := NewService(store, nil, spell).ListProducts(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, expected, result.Items)
	require.Equal(t, "телефон", result.CorrectedSearch)
}

func TestCatalogLaterPageDoesNotCorrect(t *testing.T) {
	store := NewMockProductStore(t)
	spell := NewMockSearchSuggester(t)
	store.EXPECT().ListProducts(mock.Anything, sqlc.ListProductsParams{Limit: 20, Offset: 20, Search: "телфон", Sort: "newest"}).Return(nil, nil).Once()
	_, err := NewService(store, nil, spell).ListProducts(context.Background(), ListInput{Limit: 20, Offset: 20, Search: "телфон", Sort: "newest"})
	require.NoError(t, err)
}

func TestUploadImageChecksActualBytes(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"empty", nil}, {"not image", []byte("not a photograph")}, {"larger than declared", bytes.Repeat([]byte("x"), 5*1024*1024+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := NewMockProductStore(t)
			images := NewMockImageStore(t)
			store.EXPECT().GetProductByID(mock.Anything, int64(10)).Return(sqlc.Product{ID: 10, SellerID: 7}, nil).Once()
			_, err := NewService(store, images, nil).UploadImage(context.Background(), 10, 7, UploadImageInput{Reader: bytes.NewReader(tc.data), Size: 1})
			require.ErrorIs(t, err, ErrInvalidInput)
		})
	}
}

func TestUploadImageCleansObjectAfterDatabaseFailure(t *testing.T) {
	store := NewMockProductStore(t)
	images := NewMockImageStore(t)
	dbErr := errors.New("metadata insert failed")
	cleanupErr := errors.New("cleanup failed")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	data := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 40)...)
	store.EXPECT().GetProductByID(mock.Anything, int64(10)).Return(sqlc.Product{ID: 10, SellerID: 7}, nil).Once()
	var key string
	images.EXPECT().Upload(mock.Anything, mock.Anything, mock.Anything, int64(len(data)), "image/png").RunAndReturn(func(_ context.Context, k string, r io.Reader, _ int64, _ string) error {
		key = k
		b, err := io.ReadAll(r)
		require.NoError(t, err)
		require.Equal(t, data, b)
		require.True(t, strings.HasPrefix(k, "products/10/"))
		return nil
	}).Once()
	store.EXPECT().CreateProductImage(mock.Anything, mock.MatchedBy(func(p sqlc.CreateProductImageParams) bool {
		return p.ProductID == 10 && p.ObjectKey == key && p.SizeBytes == int64(len(data)) && p.ContentType == "image/png"
	})).RunAndReturn(func(context.Context, sqlc.CreateProductImageParams) (sqlc.ProductImage, error) {
		cancel()
		return sqlc.ProductImage{}, dbErr
	}).Once()
	images.EXPECT().Delete(mock.Anything, mock.Anything).RunAndReturn(func(c context.Context, k string) error {
		require.NoError(t, c.Err())
		require.Equal(t, key, k)
		return cleanupErr
	}).Once()
	_, err := NewService(store, images, nil).UploadImage(ctx, 10, 7, UploadImageInput{Reader: bytes.NewReader(data), Size: int64(len(data))})
	require.ErrorIs(t, err, dbErr)
	require.ErrorIs(t, err, cleanupErr)
}

func TestDeleteProductStopsWhenStorageFails(t *testing.T) {
	store := NewMockProductStore(t)
	images := NewMockImageStore(t)
	storageErr := errors.New("storage unavailable")
	store.EXPECT().GetProductByID(mock.Anything, int64(10)).Return(sqlc.Product{ID: 10, SellerID: 7}, nil).Once()
	store.EXPECT().ListProductImages(mock.Anything, int64(10)).Return([]sqlc.ProductImage{{ObjectKey: "photo"}}, nil).Once()
	images.EXPECT().Delete(mock.Anything, "photo").Return(storageErr).Once()
	require.ErrorIs(t, NewService(store, images, nil).DeleteProduct(context.Background(), 10, 7), storageErr)
}

func TestListImagesReturnsMetadataAndTemporaryURL(t *testing.T) {
	store := NewMockProductStore(t)
	images := NewMockImageStore(t)
	store.EXPECT().GetProductByID(mock.Anything, int64(10)).Return(sqlc.Product{ID: 10}, nil).Once()
	store.EXPECT().ListProductImages(mock.Anything, int64(10)).Return([]sqlc.ProductImage{{ID: 3, ProductID: 10, ObjectKey: "photo", ContentType: "image/png", SizeBytes: 8}}, nil).Once()
	images.EXPECT().PresignedURL(mock.Anything, "photo", 15*time.Minute).Return("https://example.test/signed", nil).Once()
	result, err := NewService(store, images, nil).ListImages(context.Background(), 10)
	require.NoError(t, err)
	require.Len(t, result, 1)
	require.Equal(t, int64(3), result[0].ID)
	require.Equal(t, "https://example.test/signed", result[0].URL)
}

func TestDeleteImageUsesBothIDsAndStopsOnMissingImage(t *testing.T) {
	store := NewMockProductStore(t)
	images := NewMockImageStore(t)
	store.EXPECT().GetProductByID(mock.Anything, int64(10)).Return(sqlc.Product{ID: 10, SellerID: 7}, nil).Once()
	store.EXPECT().GetProductImageByID(mock.Anything, sqlc.GetProductImageByIDParams{ID: 3, ProductID: 10}).Return(sqlc.ProductImage{}, pgx.ErrNoRows).Once()
	require.ErrorIs(t, NewService(store, images, nil).DeleteImage(context.Background(), 10, 3, 7), ErrImageNotFound)
}
