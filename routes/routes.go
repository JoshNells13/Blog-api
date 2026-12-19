package routes

import (
	"net/http"

	"blog-api/controllers"
	"blog-api/middleware"

	"github.com/gin-gonic/gin"
)

func SetupRouter() *gin.Engine {
	r := gin.Default()

	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": "Endpoint not found",
		})
	})

	api := r.Group("/api/v1")
	{
		api.GET("/health", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{
				"success": true,
				"message": "Blog Management API is running",
			})
		})

		auth := api.Group("/auth")
		{
			auth.POST("/register", controllers.Register)
			auth.POST("/login", controllers.Login)

		}

		posts := api.Group("/posts")
		{
			posts.GET("", middleware.OptionalAuthMiddleware(), controllers.GetPosts)
			posts.GET("/:id", middleware.OptionalAuthMiddleware(), controllers.GetPostDetail)
			posts.POST("", middleware.AuthMiddleware(), controllers.CreatePost)
			posts.PUT("/:id", middleware.AuthMiddleware(), controllers.UpdatePost)
			posts.DELETE("/:id", middleware.AuthMiddleware(), controllers.DeletePost)
		}

		categories := api.Group("/categories")
		{
			categories.GET("", controllers.GetCategories)
			categories.GET("/:id", controllers.GetCategoryByID)

			adminCategories := categories.Group("")
			adminCategories.Use(middleware.AuthMiddleware(), middleware.AdminOnly())
			{
				adminCategories.POST("", controllers.CreateCategory)
				adminCategories.PUT("/:id", controllers.UpdateCategory)
				adminCategories.DELETE("/:id", controllers.DeleteCategory)
			}
		}

		users := api.Group("/users")
		{
			users.GET("/", middleware.AuthMiddleware(), controllers.GetUsers)
			users.GET("/me", middleware.AuthMiddleware(), controllers.GetProfile)
			users.GET("/:id", middleware.AuthMiddleware(), controllers.GetUserById)
		}
	}

	return r
}
