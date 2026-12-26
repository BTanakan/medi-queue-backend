package tenant

import (
	"medi-queue-backend/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Membership is resolved from the authenticated subject, never from a client role.
type Membership struct {
	TenantID   int32  `json:"tenant_id"`
	TenantName string `json:"tenant_name"`
	UserID     string `json:"user_id"`
	RoleID     int32  `json:"role_id"`
	RoleName   string `json:"role_name"`
}

func ForSubject(db *gorm.DB, sub string) *gorm.DB {
	return db.Model(&models.TenantMember{}).
		Select("tenant_members.tenant_id, tenants.tenant_name, tenant_members.user_id, tenant_members.role_id, roles.role_name").
		Joins("JOIN users ON users.id = tenant_members.user_id").
		Joins("JOIN tenants ON tenants.id = tenant_members.tenant_id AND tenants.deleted_at IS NULL").
		Joins("JOIN roles ON roles.id = tenant_members.role_id").
		Where("users.auth0_sub = ? AND tenant_members.is_active", sub)
}

// Scope filters reads, updates and deletes on tables with a tenant_id column.
// Inserts must set TenantID from the membership explicitly.
func (m Membership) Scope(db *gorm.DB) *gorm.DB {
	return db.Where(clause.Eq{
		Column: clause.Column{Table: clause.CurrentTable, Name: "tenant_id"},
		Value:  m.TenantID,
	})
}

// DoctorScope filters schedules and holidays, which have no tenant_id of their own.
func (m Membership) DoctorScope(db *gorm.DB) *gorm.DB {
	return db.Where("doctor_id IN (SELECT id FROM doctors WHERE tenant_id = ?)", m.TenantID)
}
