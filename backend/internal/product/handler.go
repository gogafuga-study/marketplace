package product

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type Handler struct {
	logger  *zap.Logger
	service *Service
}

type ProductRequest struct {
	CategoryID  int64  `json:"category_id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Price       int64  `json:"price"`
}

type productResponse struct {
	ID          int64     `json:"id"`
	SellerID    int64     `json:"seller_id"`
	CategoryID  int64     `json:"category_id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Price       int64     `json:"price"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type imageResponse struct {
	ID          int64     `json:"id"`
	ProductID   int64     `json:"product_id"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	CreatedAt   time.Time `json:"created_at"`
	URL         string    `json:"url,omitempty"`
}

type listResponse struct {
	Items           []productResponse `json:"items"`
	CorrectedSearch string            `json:"corrected_search,omitempty"`
}

func NewHandler(service *Service, logger *zap.Logger) *Handler {
	handler := Handler{
		service: service,
		logger:  logger.Named("product"),
	}
	return &handler
}

func (h *Handler) Create(c *gin.Context) {
	var req ProductRequest
	sellerID, find := c.Get("user_id")
	if !find {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "продавец не авторизирован"})
		return
	}
	id, ok := sellerID.(int64)
	if !ok {
		h.logger.Error("некорректный тип user_id в контексте", zap.String("operation", "Create"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path))
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	err := c.ShouldBindJSON(&req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "некорректный json"})
		return
	}
	product, err := h.service.Create(c.Request.Context(), id, ProductInput{
		CategoryID:  req.CategoryID,
		Title:       req.Title,
		Description: req.Description,
		Price:       req.Price,
	})
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrCategoryNotFound) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "Create"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "не удалось создать товар"})
		return
	}
	productRes := productResponse{
		ID:          product.ID,
		SellerID:    product.SellerID,
		CategoryID:  product.CategoryID,
		Title:       product.Title,
		Description: product.Description,
		Price:       product.Price,
		CreatedAt:   product.CreatedAt.Time,
		UpdatedAt:   product.UpdatedAt.Time,
	}
	c.JSON(http.StatusCreated, productRes)
}

func (h *Handler) GetByID(c *gin.Context) {
	productID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить id товара"})
		return
	}
	product, err := h.service.GetByID(c.Request.Context(), productID)
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrProductNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "товар не найден"})
			return
		}
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "GetByID"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	productResp := productResponse{
		ID:          product.ID,
		SellerID:    product.SellerID,
		CategoryID:  product.CategoryID,
		Title:       product.Title,
		Description: product.Description,
		Price:       product.Price,
		CreatedAt:   product.CreatedAt.Time,
		UpdatedAt:   product.UpdatedAt.Time,
	}
	c.JSON(http.StatusOK, productResp)
}

func (h *Handler) ListProducts(c *gin.Context) {
	search := c.Query("q")
	categoryID, err := strconv.ParseInt(c.DefaultQuery("category_id", "0"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить category_id"})
		return
	}
	minPrice, err := strconv.ParseInt(c.DefaultQuery("min_price", "0"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить min_price"})
		return
	}
	maxPrice, err := strconv.ParseInt(c.DefaultQuery("max_price", "0"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить max_price"})
		return
	}
	sort := c.DefaultQuery("sort", "newest")
	limit, err := strconv.ParseInt(c.DefaultQuery("limit", "20"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить limit"})
		return
	}
	offset, err := strconv.ParseInt(c.DefaultQuery("offset", "0"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить offset"})
		return
	}
	listProducts, err := h.service.ListProducts(c.Request.Context(), ListInput{
		Limit:      int32(limit),
		Offset:     int32(offset),
		Search:     search,
		CategoryID: categoryID,
		MinPrice:   minPrice,
		MaxPrice:   maxPrice,
		Sort:       sort,
	})
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		h.logger.Error("ошибка обработки запроса", zap.String("operation", "ListProducts"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	var listProductResp = make([]productResponse, 0, len(listProducts.Items))
	for i := range listProducts.Items {
		productResp := productResponse{
			ID:          listProducts.Items[i].ID,
			SellerID:    listProducts.Items[i].SellerID,
			CategoryID:  listProducts.Items[i].CategoryID,
			Title:       listProducts.Items[i].Title,
			Description: listProducts.Items[i].Description,
			Price:       listProducts.Items[i].Price,
			CreatedAt:   listProducts.Items[i].CreatedAt.Time,
			UpdatedAt:   listProducts.Items[i].UpdatedAt.Time,
		}
		listProductResp = append(listProductResp, productResp)
	}
	c.JSON(http.StatusOK, listResponse{
		Items:           listProductResp,
		CorrectedSearch: listProducts.CorrectedSearch,
	})
}

func (h *Handler) UpdateProduct(c *gin.Context) {
	var req ProductRequest
	userID, find := c.Get("user_id")
	if !find {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "пользователь не найден"})
		return
	}
	sellerID, ok := userID.(int64)
	if !ok {
		h.logger.Error("некорректный тип user_id в контексте", zap.String("operation", "UpdateProduct"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path))
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	productID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить id товара"})
		return
	}
	err = c.ShouldBindJSON(&req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "некорректный json"})
		return
	}
	product, err := h.service.UpdateProduct(c.Request.Context(), productID, sellerID, ProductInput{
		CategoryID:  req.CategoryID,
		Title:       req.Title,
		Description: req.Description,
		Price:       req.Price,
	})
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrCategoryNotFound) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrProductNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "UpdateProduct"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "не удалось обновить товар"})
		return
	}
	productResp := productResponse{
		ID:          product.ID,
		SellerID:    product.SellerID,
		CategoryID:  product.CategoryID,
		Title:       product.Title,
		Description: product.Description,
		Price:       product.Price,
		CreatedAt:   product.CreatedAt.Time,
		UpdatedAt:   product.UpdatedAt.Time,
	}
	c.JSON(http.StatusOK, productResp)
}

func (h *Handler) DeleteProduct(c *gin.Context) {
	userID, find := c.Get("user_id")
	if !find {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "не авторизирован"})
		return
	}
	sellerID, ok := userID.(int64)
	if !ok {
		h.logger.Error("некорректный тип user_id в контексте", zap.String("operation", "DeleteProduct"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path))
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	productID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить id товара"})
		return
	}
	err = h.service.DeleteProduct(c.Request.Context(), productID, sellerID)
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrUnauthorized) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrProductNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "DeleteProduct"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "не удалось удалить товар"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) UploadImage(c *gin.Context) {
	var sizeErr *http.MaxBytesError
	userID, find := c.Get("user_id")
	if !find {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "не авторизирован"})
		return
	}
	sellerID, ok := userID.(int64)
	if !ok {
		h.logger.Error("некорректный тип user_id в контексте", zap.String("operation", "UploadImage"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path))
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	productID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить id товара"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 6*1024*1024)
	fileHeader, err := c.FormFile("image")
	if err != nil {
		if errors.As(err, &sizeErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "размер запроса превышает 6 МиБ"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось прочитать изображение"})
		return
	}
	file, err := fileHeader.Open()
	if err != nil {
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "UploadImage"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	defer file.Close()
	productImage, err := h.service.UploadImage(
		c.Request.Context(),
		productID,
		sellerID,
		UploadImageInput{
			Reader: file,
			Size:   fileHeader.Size,
		})
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrProductNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "UploadImage"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "не удалось загрузить изображение"})
		return
	}

	productResp := imageResponse{
		ID:          productImage.ID,
		ProductID:   productImage.ProductID,
		ContentType: productImage.ContentType,
		SizeBytes:   productImage.SizeBytes,
		CreatedAt:   productImage.CreatedAt.Time,
	}
	c.JSON(http.StatusCreated, productResp)
}

func (h *Handler) ListImages(c *gin.Context) {
	var imageResp = make([]imageResponse, 0)
	productID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить id товара"})
		return
	}
	images, err := h.service.ListImages(c.Request.Context(), productID)
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrProductNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "ListImages"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	for _, image := range images {
		imageResp = append(imageResp, imageResponse{
			ID:          image.ID,
			ProductID:   image.ProductID,
			ContentType: image.ContentType,
			SizeBytes:   image.SizeBytes,
			CreatedAt:   image.CreatedAt,
			URL:         image.URL,
		})
	}
	c.JSON(http.StatusOK, imageResp)
}

func (h *Handler) DeleteImage(c *gin.Context) {
	userID, find := c.Get("user_id")
	if !find {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "не авторизирован"})
		return
	}
	sellerID, ok := userID.(int64)
	if !ok {
		h.logger.Error("некорректный тип user_id в контексте", zap.String("operation", "DeleteImage"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path))
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	productID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить id товара"})
		return
	}
	imageID, err := strconv.ParseInt(c.Param("image_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить id картинки товара"})
		return
	}
	if imageID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "image_id должен быть больше нуля"})
		return
	}
	err = h.service.DeleteImage(c.Request.Context(), productID, imageID, sellerID)
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrImageNotFound) || errors.Is(err, ErrProductNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "DeleteImage"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) ListMyProducts(c *gin.Context) {
	sellerID, find := c.Get("user_id")
	if !find {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "продавец не авторизирован"})
		return
	}
	id, ok := sellerID.(int64)
	if !ok {
		h.logger.Error("некорректный тип user_id в контексте", zap.String("operation", "ListMyProducts"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path))
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	limit, err := strconv.ParseInt(c.DefaultQuery("limit", "20"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить limit"})
		return
	}
	offset, err := strconv.ParseInt(c.DefaultQuery("offset", "0"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить offset"})
		return
	}
	products, err := h.service.ListProductsBySeller(c.Request.Context(), id, int32(limit), int32(offset))
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "ListMyProducts"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	var productResp = make([]productResponse, 0, len(products))
	for _, product := range products {
		productResp = append(productResp, productResponse{
			ID:          product.ID,
			SellerID:    product.SellerID,
			CategoryID:  product.CategoryID,
			Title:       product.Title,
			Description: product.Description,
			Price:       product.Price,
			CreatedAt:   product.CreatedAt.Time,
			UpdatedAt:   product.UpdatedAt.Time,
		})
	}
	c.JSON(http.StatusOK, productResp)
}

func (h *Handler) AddFavorite(c *gin.Context) {
	userID, find := c.Get("user_id")
	if !find {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "пользователь не авторизирован"})
		return
	}
	id, ok := userID.(int64)
	if !ok {
		h.logger.Error("некорректный тип user_id", zap.String("operation", "AddFavorite"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path))
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	productID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить id товара"})
		return
	}
	err = h.service.AddFavorite(c.Request.Context(), id, productID)
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrProductNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "AddFavorite"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) DeleteFavorite(c *gin.Context) {
	userID, find := c.Get("user_id")
	if !find {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "пользователь не авторизирован"})
		return
	}
	id, ok := userID.(int64)
	if !ok {
		h.logger.Error("некорректный тип user_id", zap.String("operation", "DeleteFavorite"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path))
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	productID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить id товара"})
		return
	}
	err = h.service.DeleteFavorite(c.Request.Context(), id, productID)
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "DeleteFavorite"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) ListFavorites(c *gin.Context) {
	userID, find := c.Get("user_id")
	if !find {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "пользователь не авторизирован"})
		return
	}
	id, ok := userID.(int64)
	if !ok {
		h.logger.Error("некорректный тип user_id", zap.String("operation", "ListFavorites"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path))
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	limit, err := strconv.ParseInt(c.DefaultQuery("limit", "20"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить limit"})
		return
	}
	offset, err := strconv.ParseInt(c.DefaultQuery("offset", "0"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не удалось получить offset"})
		return
	}
	products, err := h.service.ListFavorites(c.Request.Context(), id, int32(limit), int32(offset))
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		h.logger.Error("ошибка обработки запроса", zap.String("operation", "ListFavorites"), zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}
	var productsResp = make([]productResponse, 0, len(products))
	for _, product := range products {
		productsResp = append(productsResp, productResponse{
			ID:          product.ID,
			SellerID:    product.SellerID,
			CategoryID:  product.CategoryID,
			Title:       product.Title,
			Description: product.Description,
			Price:       product.Price,
			CreatedAt:   product.CreatedAt.Time,
			UpdatedAt:   product.UpdatedAt.Time,
		})
	}
	c.JSON(http.StatusOK, productsResp)
}
