package doctor

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"medi-queue-backend/internal/middleware"
	"medi-queue-backend/internal/models"
	"medi-queue-backend/internal/tenant"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type request struct {
	c      *gin.Context
	db     *gorm.DB
	member tenant.Membership
	doc    models.Doctor
}
type action func(*request) (any, error)
type problem struct {
	status  int
	message string
}

func (p problem) Error() string { return p.message }
func invalid(s string) error    { return problem{400, s} }
func conflict(s string) error   { return problem{409, s} }

var forbidden = problem{403, "Insufficient doctor permissions"}

func Register(api, clinic *gin.RouterGroup, db *gorm.DB) {
	api.GET("/specialties", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if db == nil {
			c.JSON(503, gin.H{"error": "Database unavailable"})
			return
		}
		var items []models.Specialty
		if err := db.WithContext(c.Request.Context()).Where("is_active").Order("id").Find(&items).Error; err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, gin.H{"data": items})
	})
	group := clinic.Group("/doctors")
	group.GET("", handle(db, list))
	group.POST("", middleware.RequireTenantRole(models.RoleClinicAdmin), handle(db, create))
	d := group.Group("/:doctor_id")
	d.GET("", handle(db, detail))
	d.PATCH("", handle(db, patch))
	d.DELETE("", middleware.RequireTenantRole(models.RoleClinicAdmin), handle(db, archive))
	d.GET("/schedules", handle(db, getSchedules))
	d.PUT("/schedules", handle(db, putSchedules))
	d.GET("/holidays", handle(db, listHolidays))
	d.POST("/holidays", handle(db, saveHoliday))
	d.PATCH("/holidays/:holiday_id", handle(db, saveHoliday))
	d.DELETE("/holidays/:holiday_id", handle(db, removeHoliday))
}

func positive(s string) (int32, error) {
	n, err := strconv.ParseUint(s, 10, 31)
	if err != nil || n == 0 {
		return 0, invalid("Expected a positive integer")
	}
	return int32(n), nil
}

func (r *request) owner() bool {
	return r.member.RoleID == models.RoleDoctor && r.doc.UserID != nil && *r.doc.UserID == r.member.UserID
}

func handle(db *gorm.DB, fn action) gin.HandlerFunc {
	return func(c *gin.Context) {
		member, ok := middleware.CurrentMembership(c)
		if !ok || member.RoleID < models.RoleClinicAdmin || member.RoleID > models.RolePatient {
			fail(c, forbidden)
			return
		}
		write := c.Request.Method != http.MethodGet
		if write && member.RoleID != models.RoleClinicAdmin && member.RoleID != models.RoleDoctor {
			fail(c, forbidden)
			return
		}
		var result any
		run := func(tx *gorm.DB) error {
			r := &request{c: c, db: tx, member: member}
			if write {
				// Keep the clinic, membership and role stable until commit.
				var current tenant.Membership
				err := tenant.ForSubject(tx, c.GetString("auth0_sub")).Where("tenant_members.tenant_id = ?", member.TenantID).
					Clauses(clause.Locking{Strength: "SHARE"}).Take(&current).Error
				if errors.Is(err, gorm.ErrRecordNotFound) || current.RoleID != member.RoleID && err == nil {
					return forbidden
				}
				if err != nil {
					return err
				}
				r.member = current
			}
			if s := c.Param("doctor_id"); s != "" {
				id, err := positive(s)
				if err != nil {
					return err
				}
				q := tx.Scopes(member.Scope)
				// All modifications for one doctor serialize on this row.
				if write {
					q = q.Clauses(clause.Locking{Strength: "UPDATE"})
				}
				if member.RoleID == models.RolePatient {
					q = q.Where("is_active")
				}
				if err := q.Take(&r.doc, id).Error; err != nil {
					return err
				}
				if write && member.RoleID != models.RoleClinicAdmin && !r.owner() {
					return forbidden
				}
			}
			var err error
			result, err = fn(r)
			return err
		}
		store := db.WithContext(c.Request.Context())
		var err error
		if write {
			err = store.Transaction(run)
		} else {
			err = run(store)
		}
		if err != nil {
			fail(c, err)
			return
		}
		switch c.Request.Method {
		case http.MethodDelete:
			c.Status(204)
		case http.MethodPost:
			c.JSON(201, result)
		default:
			c.JSON(200, result)
		}
	}
}

func fail(c *gin.Context, err error) {
	var p problem
	var pg interface{ SQLState() string }
	switch {
	case errors.As(err, &p):
	case errors.Is(err, gorm.ErrRecordNotFound):
		p = problem{404, "Record not found"}
	case errors.As(err, &pg) && pg.SQLState() == "23505":
		p = problem{409, "Duplicate doctor code, license or specialty"}
	default:
		p = problem{503, "Doctor service unavailable"}
	}
	c.AbortWithStatusJSON(p.status, gin.H{"error": p.message})
}

func (r *request) decode(v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(r.c.Writer, r.c.Request.Body, 512<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil || dec.Decode(new(any)) != io.EOF {
		return invalid("Invalid JSON or unsupported field")
	}
	return nil
}

// An appointment is occupied unless explicitly cancelled or completed.
func (r *request) bookings() *gorm.DB {
	return r.db.Model(&models.Appointment{}).Scopes(r.member.Scope).
		Where("doctor_id = ? AND lower(status) NOT IN ('cancelled','canceled','completed','no_show')", r.doc.ID)
}
