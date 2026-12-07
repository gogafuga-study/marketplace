package httpserver

import (
	"github.com/gin-gonic/gin"
	"github.com/gogafuga/marketplace/backend/internal/auth"
	"github.com/gogafuga/marketplace/backend/internal/category"
	"github.com/gogafuga/marketplace/backend/internal/product"
)

func NewRouter(authHandler *auth.Handler, tokenParser auth.AccessTokenParser, categoryHandler *category.Handler, productHandler *product.Handler) *gin.Engine {
	r := gin.Default()
	r.POST("/api/auth/register", authHandler.Register)
	r.POST("/api/auth/login", authHandler.Login)
	r.GET("/api/auth/me", auth.AuthMiddleware(tokenParser), authHandler.Me)
	r.GET("/api/categories", categoryHandler.List)
	r.POST("/api/products", auth.AuthMiddleware(tokenParser), productHandler.Create)
	r.GET("/api/products/:id", productHandler.GetByID)
	r.GET("/api/products", productHandler.ListProducts)
	r.PUT("/api/products/:id", auth.AuthMiddleware(tokenParser), productHandler.UpdateProduct)
	r.DELETE("/api/products/:id", auth.AuthMiddleware(tokenParser), productHandler.DeleteProduct)
	r.POST("/api/products/:id/images", auth.AuthMiddleware(tokenParser), productHandler.UploadImage)
	r.GET("/api/products/:id/images", productHandler.ListImages)
	r.DELETE("/api/products/:id/images/:image_id", auth.AuthMiddleware(tokenParser), productHandler.DeleteImage)
	r.GET("/api/products/mine", auth.AuthMiddleware(tokenParser), productHandler.ListMyProducts)
	r.POST("/api/products/:id/favorite", auth.AuthMiddleware(tokenParser), productHandler.AddFavorite)
	r.DELETE("/api/products/:id/favorite", auth.AuthMiddleware(tokenParser), productHandler.DeleteFavorite)
	r.GET("/api/favorites", auth.AuthMiddleware(tokenParser), productHandler.ListFavorites)
	return r
}
