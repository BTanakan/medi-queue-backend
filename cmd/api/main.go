package main

import (
	"errors"
	"log"
	"net/http"
	"os"

	"medi-queue-backend/internal/database"
	"medi-queue-backend/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if err := godotenv.Load(".env.local"); err != nil && !os.IsNotExist(err) {
		return errors.New("could not load .env.local")
	}
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found")
	}

	authMiddleware, err := middleware.NewAuth0Middleware(
		os.Getenv("AUTH0_DOMAIN"),
		os.Getenv("AUTH0_AUDIENCE"),
	)
	if err != nil {
		return err
	}

	if url := os.Getenv("DATABASE_URL"); url != "" {
		db, err := database.Open(url)
		if err != nil {
			return err
		}
		pool, err := db.DB()
		if err != nil {
			return err
		}
		defer pool.Close()
		log.Println("PostgreSQL connected")
	} else {
		log.Println("DATABASE_URL is unset, running without PostgreSQL")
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

	return r.Run(":8080")
}
