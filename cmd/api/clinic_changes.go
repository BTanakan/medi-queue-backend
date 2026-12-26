package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"medi-queue-backend/internal/middleware"
	"medi-queue-backend/internal/models"
	"medi-queue-backend/internal/tenant"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type clinicPatch struct {
	columns map[string]any
	hours   []models.TenantOpeningHour
}

// Keep the keys to distinguish omitted properties from explicit nulls.
func parseClinicPatch(raw json.RawMessage) (clinicPatch, error) {
	var fields map[string]any
	var in clinicInput
	patch := clinicPatch{columns: make(map[string]any)}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&in) != nil || json.Unmarshal(raw, &fields) != nil || len(fields) == 0 {
		return patch, errors.New("expected a non-empty object of editable clinic fields")
	}
	if err := in.validateContactAndHours(); err != nil {
		return patch, err
	}
	for key, value := range fields {
		switch key {
		case "tenant_name":
			name := strings.TrimSpace(in.TenantName)
			if name == "" {
				return patch, errors.New("tenant_name cannot be blank")
			}
			patch.columns[key] = name
		case "description", "phone_number", "email", "logo_url", "note":
			patch.columns[key] = value
		case "is_active":
			if in.IsActive == nil {
				return patch, errors.New("is_active must be a boolean")
			}
			patch.columns[key] = *in.IsActive
		case "address":
			address, _ := value.(map[string]any)
			if len(address) == 0 {
				return patch, errors.New("address must contain at least one field")
			}
			for field, v := range address {
				switch field {
				case "address_line", "subdistrict", "district", "province", "postal_code", "latitude", "longitude":
					patch.columns[field] = v
				default:
					return patch, errors.New("invalid address field")
				}
			}
		case "opening_hours":
			if len(in.OpeningHours) == 0 {
				return patch, errors.New("opening_hours must contain at least one day")
			}
			patch.hours = in.OpeningHours
		default:
			return patch, fmt.Errorf("field %s cannot be updated", key)
		}
	}
	return patch, nil
}

// Recheck and lock the membership and platform role for the duration of a write.
func lockClinic(tx *gorm.DB, m tenant.Membership, platformOnly bool) error {
	q := tx.Model(&models.Tenant{}).Select("tenants.id").
		Joins("JOIN tenant_members tm ON tm.tenant_id = tenants.id").
		Where("tenants.id = ? AND tm.user_id = ? AND tm.role_id = ?", m.TenantID, m.UserID, models.RoleClinicAdmin)
	if platformOnly {
		q = q.Joins("JOIN users ON users.id = tm.user_id AND users.role_id = ?", models.RoleSuperAdmin)
	}
	return q.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.Tenant{}).Error
}

func writeClinicError(c *gin.Context, err error) {
	var pgErr interface{ SQLState() string }
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusForbidden, gin.H{"error": "Clinic access denied"})
	case errors.As(err, &pgErr) && pgErr.SQLState() == "23505":
		c.JSON(http.StatusConflict, gin.H{"error": "Tenant name or clinic code already exists"})
	default:
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Could not save clinic"})
	}
}

func updateClinic(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		member, ok := middleware.CurrentMembership(c)
		if !ok {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		var raw json.RawMessage
		if !decodeClinicJSON(c, &raw) {
			return
		}
		patch, err := parseClinicPatch(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		var result clinicResponse
		err = db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			_, changeStatus := patch.columns["is_active"]
			if err := lockClinic(tx, member, changeStatus); err != nil {
				return err
			}
			// Touch the profile even when only its opening hours changed.
			patch.columns["updated_at"] = gorm.Expr("statement_timestamp()")
			if err := tx.Table("tenants").Where("id = ?", member.TenantID).Updates(patch.columns).Error; err != nil {
				return err
			}
			if len(patch.hours) > 0 {
				for i := range patch.hours {
					patch.hours[i].TenantID = member.TenantID
				}
				if err := tx.Clauses(clause.OnConflict{
					Columns:   []clause.Column{{Name: "tenant_id"}, {Name: "day_of_week"}},
					DoUpdates: clause.AssignmentColumns([]string{"open_time", "close_time", "is_open"}),
				}).Create(&patch.hours).Error; err != nil {
					return err
				}
			}
			var readErr error
			result, readErr = readClinic(tx, member)
			return readErr
		})
		if err != nil {
			writeClinicError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

func deleteClinic(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		member, ok := middleware.CurrentMembership(c)
		if !ok {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		err := db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			if err := lockClinic(tx, member, true); err != nil {
				return err
			}
			return tx.Model(&models.Tenant{}).Where("id = ?", member.TenantID).
				Updates(map[string]any{
					"deleted_at": gorm.Expr("statement_timestamp()"),
					"deleted_by": member.UserID,
					"is_active":  false,
				}).Error
		})
		if err != nil {
			writeClinicError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}
