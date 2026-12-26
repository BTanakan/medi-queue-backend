package main

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"medi-queue-backend/internal/models"
)

type userAction func(*gin.Context, *gorm.DB, models.User, int32) (any, error)

var (
	errUserDenied   = errors.New("User access denied")
	errUserConflict = errors.New("Membership already exists or is protected")
	errUserInput    = errors.New("Invalid user fields")
)

func registerUserRoutes(api *gin.RouterGroup, db *gorm.DB) {
	api.GET("/me/profile", userHandler(db, selfProfile))
	api.PATCH("/me/profile", userHandler(db, selfProfile))
	api.GET("/users", userHandler(db, listUsers))
	members := api.Group("/tenants/:tenant_id/users")
	members.GET("", userHandler(db, listUsers))
	members.POST("", userHandler(db, addMember))
	members.PATCH("/:user_id", userHandler(db, updateMember))
}

func userHandler(db *gorm.DB, action userAction) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		sub := c.GetString("auth0_sub")
		if sub == "" {
			c.Status(401)
			return
		}
		var id int32
		if raw := c.Param("tenant_id"); raw != "" {
			n, err := strconv.ParseUint(raw, 10, 31)
			if err != nil || n == 0 {
				c.Status(400)
				return
			}
			id = int32(n)
		}
		if db == nil {
			c.Status(503)
			return
		}
		store := db.WithContext(c.Request.Context())
		var actor models.User
		err := store.Where("auth0_sub = ?", sub).Take(&actor).Error
		var result any
		if err == nil {
			result, err = action(c, store, actor, id)
		} else if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(403, gin.H{"error": "Sync account with GET /me first"})
			return
		}
		switch {
		case c.Writer.Written():
			return
		case err == nil:
			status := 200
			if c.Request.Method == "POST" {
				status = 201
			}
			c.JSON(status, gin.H{"data": result})
		case errors.Is(err, errUserInput):
			c.JSON(400, gin.H{"error": err.Error()})
		case errors.Is(err, errUserDenied):
			c.JSON(403, gin.H{"error": err.Error()})
		case errors.Is(err, gorm.ErrRecordNotFound):
			c.JSON(404, gin.H{"error": "Record not found"})
		case errors.Is(err, errUserConflict):
			c.JSON(409, gin.H{"error": err.Error()})
		default:
			c.JSON(503, gin.H{"error": "User operation failed"})
		}
	}
}

// A platform Super Admin stays read-only even when clinic creation gave them a membership.
func userAccess(db *gorm.DB, actor models.User, id int32, write bool) (models.Tenant, error) {
	var clinic models.Tenant
	if id == 0 {
		if !write && actor.RoleID != nil && *actor.RoleID == models.RoleSuperAdmin {
			return clinic, nil
		}
		return clinic, errUserDenied
	}
	q := db.Select("id", "created_by").Where("id = ?", id)
	if write {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.Take(&clinic).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return clinic, errUserDenied
	}
	if err != nil {
		return clinic, err
	}
	if write {
		if err := db.Clauses(clause.Locking{Strength: "SHARE"}).Take(&actor, "id = ?", actor.ID).Error; err != nil {
			return clinic, err
		}
	}
	if actor.RoleID != nil && *actor.RoleID == models.RoleSuperAdmin {
		if write {
			return clinic, errUserDenied
		}
		return clinic, nil
	}
	var m models.TenantMember
	err = db.Where("tenant_id = ? AND user_id = ?", id, actor.ID).Take(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if clinic.CreatedBy != nil && *clinic.CreatedBy == actor.ID && actor.RoleID != nil && *actor.RoleID == models.RoleClinicAdmin {
			return clinic, nil
		}
		return clinic, errUserDenied
	}
	if err == nil && (!m.IsActive || m.RoleID != models.RoleClinicAdmin) {
		return clinic, errUserDenied
	}
	return clinic, err
}

type userRow struct {
	UserID         string  `json:"user_id"`
	Email          *string `json:"email"`
	FirstName      *string `json:"first_name"`
	LastName       *string `json:"last_name"`
	PhoneNumber    *string `json:"phone_number"`
	TenantID       *int32  `json:"tenant_id"`
	TenantName     *string `json:"tenant_name"`
	RoleID         *int32  `json:"role_id"`
	PlatformRoleID *int32  `json:"platform_role_id,omitempty"`
	IsActive       *bool   `json:"is_active"`
}

func listUsers(c *gin.Context, db *gorm.DB, actor models.User, id int32) (any, error) {
	if _, err := userAccess(db, actor, id, false); err != nil {
		return nil, err
	}
	page, e1 := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, e2 := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if e1 != nil || e2 != nil || page < 1 || page > 1000000 || limit < 1 || limit > 100 {
		return nil, errUserInput
	}
	fields := `users.id AS user_id, users.email, COALESCE(tm.first_name,users.first_name) AS first_name,
 COALESCE(tm.last_name,users.last_name) AS last_name, tm.phone_number, tm.tenant_id,
 t.tenant_name, tm.role_id, tm.is_active`
	q := db.Table("users").Joins("LEFT JOIN tenant_members tm ON tm.user_id = users.id AND tm.tenant_id IN (SELECT id FROM tenants WHERE deleted_at IS NULL)").
		Joins("LEFT JOIN tenants t ON t.id = tm.tenant_id")
	if id != 0 {
		q = q.Where("tm.tenant_id = ?", id)
	} else {
		fields += ", users.role_id AS platform_role_id"
	}
	var rows []userRow
	err := q.Select(fields).Order("users.id, tm.tenant_id").Limit(limit).Offset((page - 1) * limit).Scan(&rows).Error
	return rows, err
}

func addMember(c *gin.Context, db *gorm.DB, actor models.User, id int32) (any, error) {
	var member models.TenantMember
	err := db.Transaction(func(tx *gorm.DB) error {
		if _, err := userAccess(tx, actor, id, true); err != nil {
			return err
		}
		var in struct {
			UserID string `json:"user_id" binding:"uuid"`
			RoleID int32  `json:"role_id" binding:"oneof=2 3 4"`
		}
		if !decodeStrictJSON(c, &in) || binding.Validator.ValidateStruct(&in) != nil {
			return errUserInput
		}
		var account models.User
		if err := tx.Select("id").Take(&account, "id = ?", in.UserID).Error; err != nil {
			return err
		}
		member = models.TenantMember{TenantID: id, UserID: account.ID, RoleID: in.RoleID}
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&member)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errUserConflict
		}
		return nil
	})
	return member, err
}

type memberPatch struct {
	FirstName   *string `json:"first_name" binding:"omitempty,min=1,max=100"`
	LastName    *string `json:"last_name" binding:"omitempty,min=1,max=100"`
	PhoneNumber *string `json:"phone_number" binding:"omitempty,max=32"`
	RoleID      *int32  `json:"role_id" binding:"omitempty,oneof=2 3 4"`
	IsActive    *bool   `json:"is_active"`
}

func updateMember(c *gin.Context, db *gorm.DB, actor models.User, id int32) (any, error) {
	var member models.TenantMember
	err := db.Transaction(func(tx *gorm.DB) error {
		clinic, err := userAccess(tx, actor, id, true)
		if err != nil {
			return err
		}
		in := struct {
			UserID string `json:"-" binding:"uuid"`
			memberPatch
		}{UserID: c.Param("user_id")}
		if !decodeStrictJSON(c, &in) || binding.Validator.ValidateStruct(&in) != nil || binding.Validator.ValidateStruct(&in.memberPatch) != nil || blankName(in.FirstName) || blankName(in.LastName) || in.memberPatch == (memberPatch{}) {
			return errUserInput
		}
		if err := tx.Where("tenant_id = ? AND user_id = ?", id, in.UserID).Take(&member).Error; err != nil {
			return err
		}
		if (member.UserID == actor.ID || (clinic.CreatedBy != nil && member.UserID == *clinic.CreatedBy)) && (in.RoleID != nil || in.IsActive != nil) {
			return errUserConflict
		}
		return tx.Model(&member).Where("tenant_id = ?", id).Clauses(clause.Returning{}).Updates(in.memberPatch).Error
	})
	return member, err
}
