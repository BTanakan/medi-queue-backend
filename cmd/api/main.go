package main

import (
	"log"
	"net/http"
	"os"

	"medi-queue-backend/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found")
	}

	authMiddleware, err := middleware.NewAuth0Middleware(
		os.Getenv("AUTH0_DOMAIN"),
		os.Getenv("AUTH0_AUDIENCE"),
	)
	if err != nil {
		log.Fatal(err)
	}

	r := gin.Default()

	// Public API
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
		})
	})

	// Protected API
	api := r.Group("/api/v1")
	api.Use(authMiddleware)

	api.GET("/me", func(c *gin.Context) {
		sub, _ := c.Get("auth0_sub")

		c.JSON(http.StatusOK, gin.H{
			"authenticated": true,
			"sub":           sub,
		})
	})

	if err := r.Run(":8080"); err != nil {
		log.Fatal(err)
	}
}
