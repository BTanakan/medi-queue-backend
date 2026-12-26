package main

import (
	"net/http"

	"medi-queue-backend/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type tenantUser struct {
	ID        string  `json:"id"`
	FirstName *string `json:"first_name"`
	LastName  *string `json:"last_name"`
}

type adminTenant struct {
	ID           int32        `json:"id"`
	TenantName   string       `json:"tenant_name"`
	IsActive     bool         `json:"is_active"`
	CreatedBy    *tenantUser  `json:"created_by"`
	ClinicAdmins []tenantUser `json:"clinic_admins"`
}

func listAdminTenants(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		query := managedClinics(db.WithContext(c.Request.Context()), currentManager(c))
		var rows []struct {
			ID                                   int32
			TenantName                           string
			IsActive                             bool
			CreatorID, CreatorFirst, CreatorLast *string
			AdminID, AdminFirst, AdminLast       *string
		}
		err := query.
			Select(`tenants.id, tenants.tenant_name, tenants.is_active,
 creator.id AS creator_id, creator.first_name AS creator_first, creator.last_name AS creator_last,
 admin.id AS admin_id, admin.first_name AS admin_first, admin.last_name AS admin_last`).
			Joins("LEFT JOIN users creator ON creator.id = tenants.created_by").
			Joins("LEFT JOIN tenant_members tm ON tm.tenant_id = tenants.id AND tm.is_active AND tm.role_id = ?", models.RoleClinicAdmin).
			Joins("LEFT JOIN users admin ON admin.id = tm.user_id").
			Order("tenants.id, tm.id").Scan(&rows).Error
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Could not load clinics"})
			return
		}
		tenants := []adminTenant{}
		for _, row := range rows {
			if len(tenants) == 0 || tenants[len(tenants)-1].ID != row.ID {
				item := adminTenant{ID: row.ID, TenantName: row.TenantName, IsActive: row.IsActive, ClinicAdmins: []tenantUser{}}
				if row.CreatorID != nil {
					item.CreatedBy = &tenantUser{*row.CreatorID, row.CreatorFirst, row.CreatorLast}
				}
				tenants = append(tenants, item)
			}
			if row.AdminID != nil {
				item := &tenants[len(tenants)-1]
				item.ClinicAdmins = append(item.ClinicAdmins, tenantUser{*row.AdminID, row.AdminFirst, row.AdminLast})
			}
		}
		c.JSON(http.StatusOK, gin.H{"tenants": tenants})
	}
}
