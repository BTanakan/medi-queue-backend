package main

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"medi-queue-backend/internal/models"
)

type profilePatch struct {
	FirstName       *string `json:"first_name" binding:"omitempty,min=1,max=100"`
	LastName        *string `json:"last_name" binding:"omitempty,min=1,max=100"`
	PhoneNumber     *string `json:"phone_number" binding:"omitempty,max=32"`
	DateOfBirth     *string `json:"date_of_birth"`
	Gender          *string `json:"gender" binding:"omitempty,max=64"`
	ProfileImageURL *string `json:"profile_image_url" binding:"omitempty,max=2048,http_url"`
	Address         *string `json:"address" binding:"omitempty,max=1000"`
}

func (p profilePatch) detail(uid string) (models.UserDetail, error) {
	d := models.UserDetail{UserID: uid, FirstName: p.FirstName, LastName: p.LastName, PhoneNumber: p.PhoneNumber, Gender: p.Gender, ProfileImageURL: p.ProfileImageURL, Address: p.Address}
	if p == (profilePatch{}) || binding.Validator.ValidateStruct(&p) != nil || blankName(p.FirstName) || blankName(p.LastName) {
		return d, errUserInput
	}
	if p.DateOfBirth != nil {
		date, err := time.Parse(time.DateOnly, *p.DateOfBirth)
		if err != nil || date.Year() < 1 || date.After(time.Now()) {
			return d, errUserInput
		}
		d.DateOfBirth = &date
	}
	return d, nil
}

func blankName(s *string) bool { return s != nil && strings.TrimSpace(*s) == "" }

func selfProfile(c *gin.Context, db *gorm.DB, actor models.User, _ int32) (any, error) {
	var result struct {
		UserID          string  `json:"user_id"`
		Email           *string `json:"email"`
		FirstName       *string `json:"first_name"`
		LastName        *string `json:"last_name"`
		PhoneNumber     *string `json:"phone_number"`
		DateOfBirth     *string `json:"date_of_birth"`
		Gender          *string `json:"gender"`
		ProfileImageURL *string `json:"profile_image_url"`
		Address         *string `json:"address"`
	}
	read := func(tx *gorm.DB) error {
		return tx.Table("users").Select(`users.id AS user_id, users.email,
 COALESCE(d.first_name,users.first_name) AS first_name, COALESCE(d.last_name,users.last_name) AS last_name,
 d.phone_number, to_char(d.date_of_birth,'YYYY-MM-DD') AS date_of_birth, d.gender,d.profile_image_url,d.address`).
			Joins("LEFT JOIN user_details d ON d.user_id=users.id").Where("users.id = ?", actor.ID).Take(&result).Error
	}
	if c.Request.Method == "GET" {
		err := read(db)
		return result, err
	}
	var in profilePatch
	if !decodeStrictJSON(c, &in) {
		return nil, errUserInput
	}
	detail, err := in.detail(actor.ID)
	if err != nil {
		return nil, err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		if in.FirstName != nil || in.LastName != nil {
			if err := tx.Model(&actor).Updates(models.User{FirstName: in.FirstName, LastName: in.LastName}).Error; err != nil {
				return err
			}
		}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}}, DoNothing: true}).Create(&models.UserDetail{UserID: actor.ID}).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.UserDetail{}).Where("user_id = ?", actor.ID).Updates(detail).Error; err != nil {
			return err
		}
		return read(tx)
	})
	return result, err
}
