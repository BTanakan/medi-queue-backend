package main

import (
	"errors"
	"net/http"
	"strconv"

	"medi-queue-backend/internal/doctor"
	"medi-queue-backend/internal/middleware"
	"medi-queue-backend/internal/models"
	"medi-queue-backend/internal/tenant"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func registerTenantRoutes(api *gin.RouterGroup, db *gorm.DB) {
	manage := api.Group("/tenants", requireClinicManager(db))
	manage.POST("", createClinic(db))
	manage.GET("", listAdminTenants(db))
	manage.GET("/:tenant_id", getClinic(db))
	manage.PATCH("/:tenant_id", updateClinic(db))
	manage.DELETE("/:tenant_id", deleteClinic(db))
	manage.GET("/:tenant_id/me", func(c *gin.Context) {
		c.JSON(http.StatusOK, currentManager(c))
	})

	clinic := api.Group("/tenants/:tenant_id", middleware.RequireTenant(db))
	registerUserRoutes(api, db)
	doctor.Register(api, clinic, db)
}

// Management access is separate from membership in clinical services.
func currentManager(c *gin.Context) tenant.Membership {
	return c.MustGet("clinic_manager").(tenant.Membership)
}

func managedClinics(db *gorm.DB, m tenant.Membership) *gorm.DB {
	return db.Model(&models.Tenant{}).
		Joins("JOIN users actor ON actor.id = ? AND actor.role_id = ?", m.UserID, m.RoleID).
		Where("(actor.role_id = ? OR (actor.role_id = ? AND tenants.created_by = actor.id))", models.RoleSuperAdmin, models.RoleClinicAdmin)
}

func requireClinicManager(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		sub := c.GetString("auth0_sub")
		if sub == "" {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		var idValue int32
		if raw := c.Param("tenant_id"); raw != "" {
			id, err := strconv.ParseUint(raw, 10, 31)
			if err != nil || id == 0 {
				c.AbortWithStatus(http.StatusBadRequest)
				return
			}
			idValue = int32(id)
		}
		if db == nil {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		store := db.WithContext(c.Request.Context())
		var m tenant.Membership
		err := store.Model(&models.User{}).Select("users.id AS user_id, users.role_id, roles.role_name").
			Joins("JOIN roles ON roles.id = users.role_id").
			Where("users.auth0_sub = ? AND users.role_id IN ?", sub, []int32{models.RoleSuperAdmin, models.RoleClinicAdmin}).Take(&m).Error
		m.TenantID = idValue
		if err == nil && m.TenantID != 0 {
			var clinic models.Tenant
			err = managedClinics(store, m).Select("tenants.tenant_name").Where("tenants.id = ?", m.TenantID).Take(&clinic).Error
			m.TenantName = clinic.TenantName
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Clinic access denied"})
			return
		}
		if err != nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "Could not verify clinic access"})
			return
		}
		c.Set("clinic_manager", m)
		c.Next()
	}
}
