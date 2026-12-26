package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"medi-queue-backend/internal/database"
	"medi-queue-backend/internal/middleware"
	"medi-queue-backend/internal/models"
	"medi-queue-backend/internal/tenant"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"gorm.io/gorm"
)

func checkGET(t *testing.T, r http.Handler, path string, status int, result any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != status {
		t.Fatalf("%s: got %d, want %d", path, w.Code, status)
	}
	if result != nil {
		if err := json.Unmarshal(w.Body.Bytes(), result); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTenantGuards(t *testing.T) {
	r := gin.New()
	registerTenantRoutes(r.Group("/unverified"), nil)
	checkGET(t, r, "/unverified/tenants", 401, nil)
	checkGET(t, r, "/unverified/tenants/1/me", 401, nil)

	api := r.Group("/api", func(c *gin.Context) { c.Set("auth0_sub", "test|member") })
	registerTenantRoutes(api, nil)
	for _, id := range []string{"0", "-1", "abc", "2147483648"} {
		checkGET(t, r, "/api/tenants/"+id+"/me", 400, nil)
	}
	checkGET(t, r, "/api/tenants/1/me", 503, nil)
	checkGET(t, r, "/api/tenants", 503, nil)
	api.GET("/no-membership", middleware.RequireTenantRole(models.RoleClinicAdmin))
	checkGET(t, r, "/api/no-membership", 403, nil)
}

func clinicDB(t *testing.T) *gorm.DB {
	t.Helper()
	if os.Getenv("TEST_POSTGRES") != "1" {
		t.Skip("set TEST_POSTGRES=1 to run clinic API tests")
	}
	_ = godotenv.Load("../../.env.local")
	_ = godotenv.Load("../../.env")
	db, err := database.Open(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	t.Cleanup(func() { tx.Rollback() })

	// Keep all fixture data and identity sequences outside the live schema.
	schema := fmt.Sprintf("tenant_api_test_%d", time.Now().UnixNano())
	if err := tx.Exec("CREATE SCHEMA " + schema + "; SET LOCAL search_path = " + schema + ", pg_catalog").Error; err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"000001_create_users", "000002_create_clinic_tables", "000003_clinic_profile", "000004_archive_clinics"} {
		sql, err := os.ReadFile("../../migrations/" + name + ".up.sql")
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Exec(strings.ReplaceAll(string(sql), "public.", schema+".")).Error; err != nil {
			t.Fatal(err)
		}
	}
	return tx
}

func TestTenantAccessPostgres(t *testing.T) {
	tx := clinicDB(t)
	create := func(row any) {
		t.Helper()
		if err := tx.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	member := models.User{Auth0Sub: "test|member"}
	platform := models.RoleSuperAdmin
	admin := models.User{Auth0Sub: "test|platform", RoleID: &platform}
	create(&member)
	create(&admin)
	create(&models.UserDetail{UserID: member.ID})
	create(&[]models.Tenant{{TenantName: "A"}, {TenantName: "B"}, {TenantName: "C"}})
	create(&[]models.TenantMember{
		{TenantID: 1, UserID: member.ID, RoleID: models.RoleClinicAdmin},
		{TenantID: 2, UserID: member.ID, RoleID: models.RolePatient},
		{TenantID: 3, UserID: admin.ID, RoleID: models.RoleStaff},
	})
	create(&[]models.Patient{
		{TenantID: 1, HN: "A1", FirstName: "Test", LastName: "A"},
		{TenantID: 2, HN: "B1", FirstName: "Test", LastName: "B"},
	})
	var role models.Role
	if err := tx.First(&role, models.RoleClinicAdmin).Error; err != nil || role.RoleName != "Clinic Admin" {
		t.Fatalf("unexpected role: %v, %v", role, err)
	}

	sub := member.Auth0Sub
	r := gin.New()
	api := r.Group("/api", func(c *gin.Context) { c.Set("auth0_sub", sub) })
	registerTenantRoutes(api, tx)
	// A test-only handler exercises the role check and the tenant scope together.
	api.GET("/tenants/:tenant_id/patients", middleware.RequireTenant(tx),
		middleware.RequireTenantRole(models.RoleClinicAdmin), func(c *gin.Context) {
			m, _ := middleware.CurrentMembership(c)
			var records []models.Patient
			if err := tx.Scopes(m.Scope).Find(&records).Error; err != nil {
				t.Fatal(err)
			}
			c.JSON(200, records)
		})
	var list struct{ Tenants []tenant.Membership }
	checkGET(t, r, "/api/tenants", 200, &list)
	if len(list.Tenants) != 2 || list.Tenants[0].TenantName != "A" || list.Tenants[1].TenantName != "B" {
		t.Fatal("incorrect membership list")
	}
	var current tenant.Membership
	checkGET(t, r, "/api/tenants/2/me", 200, &current)
	if current.RoleName != "Patient" || current.UserID != member.ID || current.TenantID != 2 {
		t.Fatal("wrong membership")
	}
	var records []models.Patient
	checkGET(t, r, "/api/tenants/1/patients", 200, &records)
	if len(records) != 1 || records[0].HN != "A1" {
		t.Fatal("tenant filter failed")
	}
	checkGET(t, r, "/api/tenants/2/patients?role_id=2&tenant_id=1", 403, nil)
	checkGET(t, r, "/api/tenants/3/me", 403, nil)
	checkGET(t, r, "/api/tenants/999/me", 403, nil)
	sub = admin.Auth0Sub
	checkGET(t, r, "/api/tenants/1/me", 403, nil)
	sub = "test|unknown"
	checkGET(t, r, "/api/tenants", 200, &list)
	if list.Tenants == nil || len(list.Tenants) != 0 {
		t.Fatal("expected empty membership list")
	}
}

func TestScheduleModelsPostgres(t *testing.T) {
	tx := clinicDB(t)
	user := models.User{Auth0Sub: "test|doctor"}
	clinic := models.Tenant{TenantName: "Clinic"}
	if err := tx.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Create(&clinic).Error; err != nil {
		t.Fatal(err)
	}
	doctor := models.Doctor{UserID: user.ID, TenantID: clinic.ID}
	if err := tx.Create(&doctor).Error; err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC()
	end := start.Add(time.Hour)
	rows := []any{
		&models.DoctorSchedule{DoctorID: doctor.ID, DayOfWeek: 1, StartTime: "09:00", EndTime: "12:00", SlotDuration: 30},
		&models.DoctorHoliday{DoctorID: doctor.ID, StartAt: end, EndAt: end.Add(time.Hour)},
		&models.Appointment{DoctorID: doctor.ID, UserID: user.ID, TenantID: clinic.ID, StartAt: start, EndAt: end, Status: "booked"},
	}
	for _, row := range rows {
		if err := tx.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	access := tenant.Membership{TenantID: clinic.ID}
	var schedule models.DoctorSchedule
	if err := tx.Scopes(access.DoctorScope).First(&schedule).Error; err != nil {
		t.Fatal(err)
	}
	if schedule.StartTime != "09:00:00" || schedule.IsActive == nil || !*schedule.IsActive || schedule.CreatedAt.IsZero() {
		t.Fatalf("unexpected schedule: %+v", schedule)
	}
	other := tenant.Membership{TenantID: clinic.ID + 1}
	for _, table := range []any{&models.DoctorSchedule{}, &models.DoctorHoliday{}} {
		var count int64
		if err := tx.Model(table).Scopes(other.DoctorScope).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("unexpected cross-clinic result for %T: count=%d err=%v", table, count, err)
		}
	}
}
