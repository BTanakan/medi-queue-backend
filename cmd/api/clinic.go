package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"
	_ "time/tzdata"

	"medi-queue-backend/internal/middleware"
	"medi-queue-backend/internal/models"
	"medi-queue-backend/internal/tenant"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type clinicInput struct {
	TenantName string `json:"tenant_name"`
	models.ClinicProfile
	OpeningHours []models.TenantOpeningHour `json:"opening_hours"`
}

type clinicResponse struct {
	models.Tenant
	OpeningHours []models.TenantOpeningHour `json:"opening_hours"`
	RoleID       int32                      `json:"role_id"`
	RoleName     string                     `json:"role_name"`
}

func validClock(value *string) bool {
	if value == nil || len(*value) != 5 {
		return false
	}
	_, err := time.Parse("15:04", *value)
	return err == nil
}

func (in *clinicInput) validate() error {
	in.TenantName = strings.TrimSpace(in.TenantName)
	if in.TenantName == "" {
		return errors.New("tenant_name is required")
	}
	if in.ClinicCode != nil {
		code := strings.TrimSpace(*in.ClinicCode)
		if code == "" {
			return errors.New("clinic_code cannot be blank")
		}
		in.ClinicCode = &code
	}
	if in.Timezone == "" {
		in.Timezone = "Asia/Bangkok"
	}
	if _, err := time.LoadLocation(in.Timezone); err != nil || in.Timezone == "Local" {
		return errors.New("invalid timezone")
	}
	return in.validateContactAndHours()
}

func (in *clinicInput) validateContactAndHours() error {
	if in.Email != nil && *in.Email != "" {
		addr, err := mail.ParseAddress(*in.Email)
		if err != nil || addr.Address != *in.Email {
			return errors.New("invalid email")
		}
	}
	if in.LogoURL != nil && *in.LogoURL != "" {
		u, err := url.Parse(*in.LogoURL)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return errors.New("invalid logo_url")
		}
	}
	if a := in.Address; a != nil {
		if a.Latitude != nil && (*a.Latitude < -90 || *a.Latitude > 90) {
			return errors.New("invalid address.latitude")
		}
		if a.Longitude != nil && (*a.Longitude < -180 || *a.Longitude > 180) {
			return errors.New("invalid address.longitude")
		}
	}
	seen := [8]bool{}
	for i, h := range in.OpeningHours {
		if h.DayOfWeek < 1 || h.DayOfWeek > 7 || seen[h.DayOfWeek] {
			return fmt.Errorf("opening_hours[%d].day_of_week must be unique and between 1 and 7", i)
		}
		seen[h.DayOfWeek] = true
		if h.IsOpen == nil {
			return fmt.Errorf("opening_hours[%d].is_open is required", i)
		}
		if !*h.IsOpen {
			if h.OpenTime != nil || h.CloseTime != nil {
				return fmt.Errorf("opening_hours[%d] must have null times when closed", i)
			}
		} else if !validClock(h.OpenTime) || !validClock(h.CloseTime) || *h.OpenTime >= *h.CloseTime {
			return fmt.Errorf("opening_hours[%d] requires HH:MM times with open_time before close_time", i)
		}
	}
	return nil
}

func decodeClinicJSON(c *gin.Context, dest any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(dest) != nil || decoder.Decode(new(any)) != io.EOF {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid clinic JSON or unknown field"})
		return false
	}
	return true
}

func createClinic(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		sub := c.GetString("auth0_sub")
		if sub == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Missing subject"})
			return
		}
		if db == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Database unavailable"})
			return
		}
		var in clinicInput
		if !decodeClinicJSON(c, &in) {
			return
		}
		if err := in.validate(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		clinic := models.Tenant{TenantName: in.TenantName, ClinicProfile: in.ClinicProfile}
		err := db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			// Keep the platform role valid until the new membership commits.
			var creator models.User
			if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Select("id").
				Where("auth0_sub = ? AND role_id = ?", sub, models.RoleSuperAdmin).
				Take(&creator).Error; err != nil {
				return err
			}
			if err := tx.Create(&clinic).Error; err != nil {
				return err
			}
			if len(in.OpeningHours) > 0 {
				for i := range in.OpeningHours {
					in.OpeningHours[i].TenantID = clinic.ID
				}
				if err := tx.Create(&in.OpeningHours).Error; err != nil {
					return err
				}
			}
			return tx.Create(&models.TenantMember{
				TenantID: clinic.ID, UserID: creator.ID, RoleID: models.RoleClinicAdmin,
			}).Error
		})
		if err != nil {
			writeClinicError(c, err)
			return
		}
		if in.OpeningHours == nil {
			in.OpeningHours = []models.TenantOpeningHour{}
		}
		c.Header("Location", fmt.Sprintf("/api/v1/tenants/%d", clinic.ID))
		c.JSON(http.StatusCreated, clinicResponse{
			Tenant: clinic, OpeningHours: in.OpeningHours, RoleID: models.RoleClinicAdmin, RoleName: "Clinic Admin",
		})
	}
}

func readClinic(store *gorm.DB, member tenant.Membership) (clinicResponse, error) {
	result := clinicResponse{RoleID: member.RoleID, RoleName: member.RoleName}
	if err := store.Take(&result.Tenant, member.TenantID).Error; err != nil {
		return result, err
	}
	err := store.Scopes(member.Scope).
		Select("day_of_week, is_open, to_char(open_time, 'HH24:MI') AS open_time, to_char(close_time, 'HH24:MI') AS close_time").
		Order("day_of_week").Find(&result.OpeningHours).Error
	return result, err
}

func getClinic(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		member, ok := middleware.CurrentMembership(c)
		if !ok {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		result, err := readClinic(db.WithContext(c.Request.Context()), member)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Could not load clinic"})
			return
		}
		c.JSON(http.StatusOK, result)
	}
}
