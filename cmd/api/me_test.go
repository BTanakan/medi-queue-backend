package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"medi-queue-backend/internal/database"
	"medi-queue-backend/internal/middleware"
	"medi-queue-backend/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"gorm.io/gorm/logger"
)

func TestMissingBearer(t *testing.T) {
	auth, err := middleware.NewAuth0Middleware("example.invalid", "api")
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET("/me", auth, meHandler(nil))
	for _, header := range []string{"", "Bearer", "Basic x", "Bearer "} {
		req := httptest.NewRequest("GET", "/me", nil)
		req.Header.Set("Authorization", header)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != 401 {
			t.Errorf("got %d", w.Code)
		}
	}
}

func TestRejectWrongSubject(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"sub":"other"}`) }))
	defer s.Close()
	if _, status := fetchProfile(context.Background(), s.Client(), s.URL, "Bearer test", "expected"); status != 502 {
		t.Fatal(status)
	}
}

func TestMePostgres(t *testing.T) {
	if os.Getenv("TEST_POSTGRES") != "1" {
		t.Skip("set TEST_POSTGRES=1 to run against migrated database")
	}
	godotenv.Load("../../.env.local")
	godotenv.Load("../../.env")
	db, err := database.Open(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	db.Logger = logger.Discard
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	sub := fmt.Sprintf("test|%d", time.Now().UnixNano())
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Error("missing token")
		}
		fmt.Fprintf(w, `{"sub":%q,"email":"test@example.invalid","given_name":"First","family_name":"Last","role_id":"ignored"}`, sub)
	}))
	defer s.Close()
	router := gin.New()
	router.GET("/me", func(c *gin.Context) { c.Set("auth0_sub", sub); c.Set("auth0_userinfo", s.URL) }, meHandler(tx))
	var id string
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest("GET", "/me", nil)
		req.Header.Set("Authorization", "Bearer test")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		var result struct {
			User          models.User
			Sub           string
			Authenticated bool
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatal(w.Code)
		}
		u := result.User
		if !result.Authenticated || result.Sub != sub || u.Auth0Sub != sub || u.ID == "" || u.CreatedAt.IsZero() || u.RoleID != nil || u.Email == nil || *u.Email != "test@example.invalid" || u.FirstName == nil || *u.FirstName != "First" || u.LastName == nil || *u.LastName != "Last" {
			t.Fatal("unexpected user")
		}
		if i == 1 && id != u.ID {
			t.Fatal("user changed")
		}
		id = u.ID
	}
	s.Close()
	if calls != 1 {
		t.Fatal("profile requests", calls)
	}
}
