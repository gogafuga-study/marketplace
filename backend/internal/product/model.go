package product

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gogafuga/marketplace/backend/internal/db/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type ProductInput struct {
	CategoryID  int64
	Title       string
	Description string
	Price       int64
}

type UploadImageInput struct {
	Reader io.Reader
	Size   int64
}

type ImageResult struct {
	ID          int64
	ProductID   int64
	ContentType string
	SizeBytes   int64
	CreatedAt   time.Time
	URL         string
}

type ListInput struct {
	Limit      int32
	Offset     int32
	Search     string
	CategoryID int64
	MinPrice   int64
	MaxPrice   int64
	Sort       string
}

type ListResult struct {
	Items           []sqlc.Product
	CorrectedSearch string
}

func (s *Service) Create(ctx context.Context, sellerID int64, input ProductInput) (sqlc.Product, error) {
	var pgErr *pgconn.PgError
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	err := validateProductInput(input)
	if err != nil {
		return sqlc.Product{}, err
	}
	product, err := s.products.CreateProduct(ctx, sqlc.CreateProductParams{
		SellerID:    sellerID,
		CategoryID:  input.CategoryID,
		Title:       input.Title,
		Description: input.Description,
		Price:       input.Price,
	})
	if err != nil {
		if errors.As(err, &pgErr) {
			if pgErr.Code == "23503" && pgErr.ConstraintName == "products_category_id_fkey" {
				return sqlc.Product{}, ErrCategoryNotFound
			}
		}
		return sqlc.Product{}, fmt.Errorf("ошибка создания товара : %w", err)
	}
	return product, nil
}

func validateProductInput(input ProductInput) error {
	if input.CategoryID <= 0 {
		return fmt.Errorf("%w : category_id должен быть больше нуля", ErrInvalidInput)
	}
	if input.Price <= 0 {
		return fmt.Errorf("%w : цена не может быть отрицательной", ErrInvalidInput)
	}
	lenTitle := utf8.RuneCountInString(input.Title)
	lenDescription := utf8.RuneCountInString(input.Description)
	if lenTitle < 2 || lenTitle > 150 {
		return fmt.Errorf("%w : title допустимо от 2 до 150 символов", ErrInvalidInput)
	}
	if lenDescription < 1 || lenDescription > 5000 {
		return fmt.Errorf("%w : description допустимо от 1 до 5000 символов", ErrInvalidInput)
	}
	return nil
}

func (s *Service) GetByID(ctx context.Context, id int64) (sqlc.Product, error) {
	if id <= 0 {
		return sqlc.Product{}, fmt.Errorf("%w: id должно быть больше нуля", ErrInvalidInput)
	}
	product, err := s.products.GetProductByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Product{}, ErrProductNotFound
		}
		return sqlc.Product{}, fmt.Errorf("ошибка поиска товара : %w", err)
	}
	return product, nil
}

func (s *Service) ListProducts(ctx context.Context, input ListInput) (ListResult, error) {
	if input.Limit < 1 || input.Limit > 100 {
		return ListResult{}, fmt.Errorf("%w: limit должно быть от 1 до 100 включительно", ErrInvalidInput)
	}
	if input.Offset < 0 {
		return ListResult{}, fmt.Errorf("%w: offset должно быть неотрицательным", ErrInvalidInput)
	}
	if input.CategoryID < 0 {
		return ListResult{}, fmt.Errorf("%w: category_id должно быть неотрицательным", ErrInvalidInput)
	}
	if input.MinPrice < 0 || input.MaxPrice < 0 || (input.MaxPrice > 0 && input.MinPrice > input.MaxPrice) {
		return ListResult{}, fmt.Errorf("%w: minPrice и maxPrice должны быть неотрицательными и maxPrice не меньше minPrice", ErrInvalidInput)
	}
	if input.Sort != "newest" && input.Sort != "price_asc" && input.Sort != "price_desc" {
		return ListResult{}, fmt.Errorf("%w: разрешены в sort только : newest,price_asc,price_desc", ErrInvalidInput)
	}
	products, err := s.products.ListProducts(ctx, sqlc.ListProductsParams{
		Limit:      input.Limit,
		Offset:     input.Offset,
		Search:     input.Search,
		CategoryID: input.CategoryID,
		MinPrice:   input.MinPrice,
		MaxPrice:   input.MaxPrice,
		Sort:       input.Sort,
	})
	if err != nil {
		return ListResult{}, fmt.Errorf("ошибка вывода каталога : %w", err)
	}

	if input.Search != "" && input.Offset == 0 && len(products) == 0 {
		suggestions, err := s.suggester.Suggest(ctx, input.Search)
		if err != nil {
			return ListResult{}, err
		}
		for _, suggestion := range suggestions {
			searchInput := input
			searchInput.Search = suggestion
			listSearch, err := s.products.ListProducts(ctx, sqlc.ListProductsParams{
				Limit:      searchInput.Limit,
				Offset:     searchInput.Offset,
				Search:     searchInput.Search,
				CategoryID: searchInput.CategoryID,
				MinPrice:   searchInput.MinPrice,
				MaxPrice:   searchInput.MaxPrice,
				Sort:       searchInput.Sort,
			})
			if err != nil {
				return ListResult{}, err
			}
			if len(listSearch) > 0 {
				return ListResult{
					Items:           listSearch,
					CorrectedSearch: suggestion,
				}, nil
			}
		}
	}
	return ListResult{
		Items: products,
	}, nil
}

func (s *Service) UpdateProduct(ctx context.Context, productID int64, sellerID int64, input ProductInput) (sqlc.Product, error) {
	var pgErr *pgconn.PgError
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	err := validateProductInput(input)
	if err != nil {
		return sqlc.Product{}, err
	}
	product, err := s.GetByID(ctx, productID)
	if err != nil {
		return sqlc.Product{}, err
	}
	if sellerID != product.SellerID {
		return sqlc.Product{}, fmt.Errorf("%w:выбран не тот товар", ErrForbidden)
	}
	upProduct, err := s.products.UpdateProduct(ctx, sqlc.UpdateProductParams{
		ID:          productID,
		SellerID:    sellerID,
		CategoryID:  input.CategoryID,
		Title:       input.Title,
		Description: input.Description,
		Price:       input.Price,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Product{}, ErrProductNotFound
		}
		if errors.As(err, &pgErr) {
			if pgErr.Code == "23503" && pgErr.ConstraintName == "products_category_id_fkey" {
				return sqlc.Product{}, ErrCategoryNotFound
			}
		}
		return sqlc.Product{}, err
	}
	return upProduct, nil
}

func (s *Service) DeleteProduct(ctx context.Context, productID int64, sellerID int64) error {
	product, err := s.GetByID(ctx, productID)
	if err != nil {
		return err
	}
	if product.SellerID != sellerID {
		return ErrForbidden
	}
	images, err := s.products.ListProductImages(ctx, productID)
	if err != nil {
		return err
	}
	for _, image := range images {
		err := s.images.Delete(ctx, image.ObjectKey)
		if err != nil {
			return err
		}
	}
	rows, err := s.products.DeleteProduct(ctx, sqlc.DeleteProductParams{
		ID:       product.ID,
		SellerID: product.SellerID,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrProductNotFound
	}
	return nil
}

func (s *Service) UploadImage(ctx context.Context, productID int64, sellerID int64, input UploadImageInput) (sqlc.ProductImage, error) {
	if input.Reader == nil {
		return sqlc.ProductImage{}, fmt.Errorf("%w: не передано содержимое файла", ErrInvalidInput)
	}
	if input.Size <= 0 || input.Size > 5*1024*1024 {
		return sqlc.ProductImage{}, fmt.Errorf("%w: размер изображения должен быть от 1 байта до 5 МиБ", ErrInvalidInput)
	}
	product, err := s.GetByID(ctx, productID)
	if err != nil {
		return sqlc.ProductImage{}, err
	}
	if product.SellerID != sellerID {
		return sqlc.ProductImage{}, ErrForbidden
	}
	reader := io.LimitReader(input.Reader, 5*1024*1024+1)
	data, err := io.ReadAll(reader)
	if err != nil {
		return sqlc.ProductImage{}, err
	}
	if len(data) > 5*1024*1024 || len(data) == 0 {
		return sqlc.ProductImage{}, ErrInvalidInput
	}
	contentType := http.DetectContentType(data)
	if contentType != "image/jpeg" && contentType != "image/png" {
		return sqlc.ProductImage{}, fmt.Errorf("%w: допустимы только JPEG и PNG", ErrInvalidInput)
	}
	randName := rand.Text()
	objectKey := fmt.Sprintf("products/%d/%s", productID, randName)
	err = s.images.Upload(ctx, objectKey, bytes.NewReader(data), int64(len(data)), contentType)
	if err != nil {
		return sqlc.ProductImage{}, err
	}
	productImage, err := s.products.CreateProductImage(ctx, sqlc.CreateProductImageParams{
		ProductID:   productID,
		ObjectKey:   objectKey,
		ContentType: contentType,
		SizeBytes:   int64(len(data)),
	})
	if err != nil {
		cleanUpErr := s.images.Delete(context.WithoutCancel(ctx), objectKey)
		return sqlc.ProductImage{}, errors.Join(err, cleanUpErr)
	}
	return productImage, nil
}

func (s *Service) ListImages(ctx context.Context, productID int64) ([]ImageResult, error) {
	_, err := s.GetByID(ctx, productID)
	if err != nil {
		return []ImageResult{}, err
	}
	productImages, err := s.products.ListProductImages(ctx, productID)
	if err != nil {
		return []ImageResult{}, err
	}
	var imageResult = make([]ImageResult, 0, len(productImages))
	for _, productImage := range productImages {
		url, err := s.images.PresignedURL(ctx, productImage.ObjectKey, 15*time.Minute)
		if err != nil {
			return []ImageResult{}, err
		}
		imageResult = append(imageResult, ImageResult{
			ID:          productImage.ID,
			ProductID:   productImage.ProductID,
			ContentType: productImage.ContentType,
			SizeBytes:   productImage.SizeBytes,
			CreatedAt:   productImage.CreatedAt.Time,
			URL:         url,
		})
	}
	return imageResult, nil
}

func (s *Service) DeleteImage(ctx context.Context, productID int64, imageID int64, sellerID int64) error {
	product, err := s.GetByID(ctx, productID)
	if err != nil {
		return err
	}
	if product.SellerID != sellerID {
		return ErrForbidden
	}
	imageProduct, err := s.products.GetProductImageByID(ctx, sqlc.GetProductImageByIDParams{
		ID:        imageID,
		ProductID: productID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrImageNotFound
		}
		return err
	}
	err = s.images.Delete(ctx, imageProduct.ObjectKey)
	if err != nil {
		return err
	}
	rows, err := s.products.DeleteProductImage(ctx, sqlc.DeleteProductImageParams{
		ID:        imageID,
		ProductID: productID,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrImageNotFound
	}
	return nil
}

func (s *Service) ListProductsBySeller(ctx context.Context, sellerID int64, limit, offset int32) ([]sqlc.Product, error) {
	if limit < 1 || limit > 100 {
		return []sqlc.Product{}, fmt.Errorf("%w: limit должно быть от 1 до 100 включительно", ErrInvalidInput)
	}
	if offset < 0 {
		return []sqlc.Product{}, fmt.Errorf("%w: offset должно быть неотрицательным", ErrInvalidInput)
	}
	products, err := s.products.ListProductsBySeller(ctx, sqlc.ListProductsBySellerParams{
		SellerID: sellerID,
		Limit:    limit,
		Offset:   offset,
	})
	if err != nil {
		return []sqlc.Product{}, err
	}
	return products, nil
}

func (s *Service) AddFavorite(ctx context.Context, userID, productID int64) error {
	_, err := s.GetByID(ctx, productID)
	if err != nil {
		return err
	}
	err = s.products.AddFavorite(ctx, sqlc.AddFavoriteParams{
		UserID:    userID,
		ProductID: productID,
	})
	if err != nil {
		return err
	}
	return nil
}

func (s *Service) DeleteFavorite(ctx context.Context, userID, productID int64) error {
	if productID <= 0 {
		return ErrInvalidInput
	}
	err := s.products.DeleteFavorite(ctx, sqlc.DeleteFavoriteParams{
		UserID:    userID,
		ProductID: productID,
	})
	if err != nil {
		return err
	}
	return nil
}

func (s *Service) ListFavorites(ctx context.Context, userID int64, limit, offset int32) ([]sqlc.Product, error) {
	if limit < 1 || limit > 100 {
		return []sqlc.Product{}, fmt.Errorf("%w: limit должно быть от 1 до 100 включительно", ErrInvalidInput)
	}
	if offset < 0 {
		return []sqlc.Product{}, fmt.Errorf("%w: offset должно быть неотрицательным", ErrInvalidInput)
	}
	products, err := s.products.ListFavorites(ctx, sqlc.ListFavoritesParams{
		UserID: userID,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return []sqlc.Product{}, err
	}
	return products, nil
}
