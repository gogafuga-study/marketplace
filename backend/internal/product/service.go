package product

import (
	"context"
	"io"
	"time"

	"github.com/gogafuga/marketplace/backend/internal/db/sqlc"
)

type ProductStore interface {
	CreateProduct(ctx context.Context, arg sqlc.CreateProductParams) (sqlc.Product, error)
	GetProductByID(ctx context.Context, id int64) (sqlc.Product, error)
	UpdateProduct(ctx context.Context, arg sqlc.UpdateProductParams) (sqlc.Product, error)
	ListProducts(ctx context.Context, arg sqlc.ListProductsParams) ([]sqlc.Product, error)
	DeleteProduct(ctx context.Context, arg sqlc.DeleteProductParams) (int64, error)
	CreateProductImage(ctx context.Context, arg sqlc.CreateProductImageParams) (sqlc.ProductImage, error)
	ListProductImages(ctx context.Context, productID int64) ([]sqlc.ProductImage, error)
	DeleteProductImage(ctx context.Context, arg sqlc.DeleteProductImageParams) (int64, error)
	GetProductImageByID(ctx context.Context, arg sqlc.GetProductImageByIDParams) (sqlc.ProductImage, error)
	ListProductsBySeller(ctx context.Context, arg sqlc.ListProductsBySellerParams) ([]sqlc.Product, error)
	AddFavorite(ctx context.Context, arg sqlc.AddFavoriteParams) error
	DeleteFavorite(ctx context.Context, arg sqlc.DeleteFavoriteParams) error
	ListFavorites(ctx context.Context, arg sqlc.ListFavoritesParams) ([]sqlc.Product, error)
}

type SearchSuggester interface {
	Suggest(ctx context.Context, word string) ([]string, error)
}

type ImageStore interface {
	Upload(ctx context.Context, objectKey string, reader io.Reader, size int64, contentType string) error
	Delete(ctx context.Context, objectKey string) error
	PresignedURL(ctx context.Context, objectKey string, expires time.Duration) (string, error)
}

type Service struct {
	products  ProductStore
	images    ImageStore
	suggester SearchSuggester
}

func NewService(productStore ProductStore, image ImageStore, suggester SearchSuggester) *Service {
	service := Service{
		products:  productStore,
		images:    image,
		suggester: suggester,
	}
	return &service
}
