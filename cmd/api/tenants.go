package main

import (
	"net/http"

	"medi-queue-backend/internal/middleware"
	"medi-queue-backend/internal/models"
	"medi-queue-backend/internal/tenant"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func registerTenantRoutes(api *gin.RouterGroup, db *gorm.DB) {
	api.POST("/tenants", createClinic(db))
	api.GET("/tenants", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		sub := c.GetString("auth0_sub")
		if sub == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Missing subject"})
			return
		}
		if db == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Database unavailable"})
			return
		}
		var memberships []tenant.Membership
		err := tenant.ForSubject(db.WithContext(c.Request.Context()), sub).
			Order("tenant_members.tenant_id").Find(&memberships).Error
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Could not load memberships"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"tenants": memberships})
	})

	clinic := api.Group("/tenants/:tenant_id", middleware.RequireTenant(db))
	admin := clinic.Group("", middleware.RequireTenantRole(models.RoleClinicAdmin))
	admin.GET("", getClinic(db))
	admin.PATCH("", updateClinic(db))
	admin.DELETE("", deleteClinic(db))
	clinic.GET("/me", func(c *gin.Context) {
		member, ok := middleware.CurrentMembership(c)
		if !ok {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.JSON(http.StatusOK, member)
	})
}
