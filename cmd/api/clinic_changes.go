package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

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

// Lock the tenant and actor so ownership and role cannot change during a write.
func lockClinic(tx *gorm.DB, m tenant.Membership) error {
	return managedClinics(tx, m).Select("tenants.id").Where("tenants.id = ?", m.TenantID).
		Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.Tenant{}).Error
}

var errDoctorHours = errors.New("Clinic hours conflict with existing doctor schedules")

func writeClinicError(c *gin.Context, err error) {
	var pgErr interface{ SQLState() string }
	switch {
	case errors.Is(err, errDoctorHours):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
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
		member := currentManager(c)
		var raw json.RawMessage
		if !decodeStrictJSON(c, &raw) {
			return
		}
		patch, err := parseClinicPatch(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		var result clinicResponse
		err = db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {

			if err := lockClinic(tx, member); err != nil {
				return err
			}
			// Touch the profile even when only its opening hours changed.
			patch.columns["updated_at"] = gorm.Expr("statement_timestamp()")
			if err := tx.Table("tenants").Where("id = ?", member.TenantID).Updates(patch.columns).Error; err != nil {
				return err
			}
			if len(patch.hours) > 0 {
				var days []int16
				for i := range patch.hours {
					patch.hours[i].TenantID = member.TenantID
					days = append(days, patch.hours[i].DayOfWeek)
				}
				if err := tx.Clauses(clause.OnConflict{
					Columns:   []clause.Column{{Name: "tenant_id"}, {Name: "day_of_week"}},
					DoUpdates: clause.AssignmentColumns([]string{"open_time", "close_time", "is_open"}),
				}).Create(&patch.hours).Error; err != nil {
					return err
				}
				var conflicts int64
				err := tx.Table("doctor_schedules s").
					Joins("JOIN doctors d ON d.id = s.doctor_id").
					Joins("JOIN tenant_opening_hours h ON h.tenant_id = d.tenant_id AND h.day_of_week = s.day_of_week").
					Where("d.tenant_id = ? AND d.deleted_at IS NULL AND s.is_active AND s.day_of_week IN ?", member.TenantID, days).
					Where("NOT h.is_open OR s.start_time < h.open_time OR s.end_time > h.close_time").
					Count(&conflicts).Error
				if err != nil {
					return err
				}
				if conflicts > 0 {
					return errDoctorHours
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
		member := currentManager(c)
		err := db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			if err := lockClinic(tx, member); err != nil {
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
