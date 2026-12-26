package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"medi-queue-backend/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var profileClient = &http.Client{
	Timeout:       5 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type profile struct {
	Subject    string  `json:"sub"`
	Email      *string `json:"email"`
	GivenName  *string `json:"given_name"`
	FamilyName *string `json:"family_name"`
}

func fetchProfile(ctx context.Context, client *http.Client, endpoint, authorization, sub string) (profile, int) {
	var p profile
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return p, http.StatusBadGateway
	}
	req.Header.Set("Authorization", authorization)
	res, err := client.Do(req)
	if err != nil {
		return p, http.StatusBadGateway
	}
	defer res.Body.Close()
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return p, http.StatusForbidden
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&p) != nil || p.Subject != sub {
		return profile{}, http.StatusBadGateway
	}
	return p, 0
}

func meHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		sub := c.GetString("auth0_sub")
		if sub == "" {
			c.JSON(401, gin.H{"error": "Missing subject"})
			return
		}
		c.Header("Cache-Control", "no-store")
		if db == nil {
			c.JSON(503, gin.H{"error": "Database unavailable"})
			return
		}
		ctx := c.Request.Context()
		store := db.WithContext(ctx)
		var user models.User
		lookup := func() error { return store.Where("auth0_sub = ?", sub).Take(&user).Error }
		err := lookup()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			p, status := fetchProfile(ctx, profileClient, c.GetString("auth0_userinfo"), c.GetHeader("Authorization"), sub)
			if status != 0 {
				c.JSON(status, gin.H{"error": "Could not verify Auth0 profile"})
				return
			}
			user = models.User{Auth0Sub: sub, Email: p.Email, FirstName: p.GivenName, LastName: p.FamilyName}
			result := store.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "auth0_sub"}}, DoNothing: true}, clause.Returning{}).Create(&user)
			err = result.Error
			// A concurrent first request may have inserted this same subject.
			if err == nil && result.RowsAffected == 0 {
				user = models.User{}
				err = lookup()
			}
		}
		if err != nil {
			c.JSON(503, gin.H{"error": "Could not load user"})
			return
		}
		c.JSON(200, gin.H{"authenticated": true, "sub": sub, "user": user})
	}
}
