package main

import (
	"log"
	"os"

	"blog-api/config"
	"blog-api/routes"

	"github.com/gin-gonic/gin"
)

func main() {
	config.LoadEnv()

	if mode := os.Getenv("GIN_MODE"); mode != "" {
		gin.SetMode(mode)
	}

	config.ConnectDatabase()

	router := routes.SetupRouter()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8081"
	}

	log.Printf("Starting Blog Management API on port %s...", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
