package middleware

import (
	"errors"
	"net/http"
	"slices"
	"strconv"

	"medi-queue-backend/internal/tenant"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const membershipKey = "tenant_membership"

func CurrentMembership(c *gin.Context) (tenant.Membership, bool) {
	value, _ := c.Get(membershipKey)
	member, ok := value.(tenant.Membership)
	return member, ok
}

// RequireTenant runs after Auth0. A platform role alone grants no clinic access.
func RequireTenant(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		sub := c.GetString("auth0_sub")
		if sub == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Missing subject"})
			return
		}
		id, err := strconv.ParseUint(c.Param("tenant_id"), 10, 31)
		if err != nil || id == 0 {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "Invalid tenant ID"})
			return
		}
		if db == nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "Database unavailable"})
			return
		}
		var member tenant.Membership
		err = tenant.ForSubject(db.WithContext(c.Request.Context()), sub).
			Where("tenant_members.tenant_id = ?", id).Take(&member).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Tenant access denied"})
			return
		}
		if err != nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "Could not verify membership"})
			return
		}
		c.Set(membershipKey, member)
		c.Next()
	}
}

// RequireTenantRole must follow RequireTenant. An empty allowlist denies access.
func RequireTenantRole(allowed ...int32) gin.HandlerFunc {
	return func(c *gin.Context) {
		member, ok := CurrentMembership(c)
		if !ok || !slices.Contains(allowed, member.RoleID) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Insufficient tenant permissions"})
			return
		}
		c.Next()
	}
}
