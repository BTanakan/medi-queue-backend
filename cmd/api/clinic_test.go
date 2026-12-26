package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"medi-queue-backend/internal/models"

	"github.com/gin-gonic/gin"
)

func postClinic(t *testing.T, r http.Handler, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tenants", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != status {
		t.Fatalf("POST tenants: got %d, want %d: %s", w.Code, status, w.Body)
	}
	return w
}

func TestClinicInput(t *testing.T) {
	for _, body := range []string{
		`{"tenant_name":"  "}`,
		`{"tenant_name":"A","timezone":"Not/AZone"}`,
		`{"tenant_name":"A","address":{"longitude":182}}`,
		`{"tenant_name":"A","email":"invalid"}`,
		`{"tenant_name":"A","opening_hours":[{"day_of_week":0,"is_open":false}]}`,
		`{"tenant_name":"A","opening_hours":[{"day_of_week":1,"is_open":false},{"day_of_week":1,"is_open":false}]}`,
		`{"tenant_name":"A","opening_hours":[{"day_of_week":1,"is_open":true}]}`,
		`{"tenant_name":"A","opening_hours":[{"day_of_week":1,"is_open":false,"open_time":"07:00"}]}`,
		`{"tenant_name":"A","opening_hours":[{"day_of_week":1,"is_open":true,"open_time":"18:00","close_time":"09:00"}]}`,
	} {
		var in clinicInput
		if err := json.Unmarshal([]byte(body), &in); err != nil {
			t.Fatal(err)
		}
		if in.validate() == nil {
			t.Errorf("accepted %s", body)
		}
	}
}

func TestCreateClinicPostgres(t *testing.T) {
	tx := clinicDB(t)
	payload, err := os.ReadFile("testdata/clinic.json")
	if err != nil {
		t.Fatal(err)
	}
	body := string(payload)
	role := models.RoleClinicAdmin
	superRole := models.RoleSuperAdmin
	super := models.User{Auth0Sub: "test|super", RoleID: &superRole}
	admin := models.User{Auth0Sub: "test|admin", RoleID: &role}
	regular := models.User{Auth0Sub: "test|regular"}
	for _, user := range []*models.User{&admin, &regular, &super} {
		if err := tx.Create(user).Error; err != nil {
			t.Fatal(err)
		}
	}
	var sub string
	r := gin.New()
	registerTenantRoutes(r.Group("/api/v1", func(c *gin.Context) { c.Set("auth0_sub", sub) }), tx)
	postClinic(t, r, body, 401)
	const listPath = "/api/v1/tenants"
	checkGET(t, r, listPath, 401, nil)
	checkGET(t, r, "/api/v1/admin/tenants", 404, nil)
	sub = regular.Auth0Sub
	postClinic(t, r, body, 403)
	for _, roleID := range []int32{models.RoleStaff, models.RoleDoctor, models.RolePatient} {
		if err := tx.Model(&regular).Update("role_id", roleID).Error; err != nil {
			t.Fatal(err)
		}
		checkGET(t, r, listPath, 403, nil)
		postClinic(t, r, body, 403)
	}
	sub = admin.Auth0Sub
	postClinic(t, r, `{"tenant_name":"spoof","role_id":1}`, 400)
	postClinic(t, r, `{"tenant_name":"spoof","user_id":"other"}`, 400)
	postClinic(t, r, body+"{}", 400)
	checkGET(t, r, listPath, 200, nil)
	w := postClinic(t, r, body, 201)
	var created clinicResponse
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/v1/tenants/%d", created.ID)
	if created.ID <= 0 || w.Header().Get("Location") != path || created.RoleID != models.RoleClinicAdmin {
		t.Fatal("missing clinic or membership in creation response")
	}

	sub = super.Auth0Sub
	var result struct{ Tenants []adminTenant }
	checkGET(t, r, listPath, 200, &result)
	if len(result.Tenants) != 1 {
		t.Fatalf("unexpected tenants: %+v", result)
	}
	item := result.Tenants[0]
	if item.ID != created.ID || item.CreatedBy == nil || item.CreatedBy.ID != admin.ID || len(item.ClinicAdmins) != 1 || item.ClinicAdmins[0].ID != admin.ID {
		t.Fatalf("unexpected clinic: %+v", item)
	}
	postClinic(t, r, `{"tenant_name":"Platform clinic"}`, 201)
	sub = admin.Auth0Sub
	checkGET(t, r, listPath, 200, &result)
	if len(result.Tenants) != 1 || result.Tenants[0].ID != created.ID {
		t.Fatal("clinic list leaked a different owner")
	}
	var original, stored map[string]any
	if err := json.Unmarshal(payload, &original); err != nil {
		t.Fatal(err)
	}
	checkGET(t, r, path, 200, &stored)
	for key, want := range original {
		if got, ok := stored[key]; !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", key, got, want)
		}
	}
	postClinic(t, r, strings.Replace(body, "CLN-001", "CLN-002", 1), 409)
	postClinic(t, r, strings.Replace(strings.Replace(body, "คลินิกสุขใจ", "Other", 1), "CLN-001", "cln-001", 1), 409)
	if err := tx.Create(&models.TenantMember{TenantID: created.ID, UserID: regular.ID, RoleID: models.RolePatient}).Error; err != nil {
		t.Fatal(err)
	}
	sub = regular.Auth0Sub
	checkGET(t, r, path, 403, nil)
	sub = admin.Auth0Sub
	w = postClinic(t, r, `{"tenant_name":"Inactive","is_active":false}`, 201)
	var inactive clinicResponse
	if err := json.Unmarshal(w.Body.Bytes(), &inactive); err != nil || inactive.IsActive == nil || *inactive.IsActive || inactive.Timezone != "Asia/Bangkok" {
		t.Fatal("incorrect defaults or lost explicit false")
	}

	// Force the last insert to fail in the isolated schema after hours were written.
	if err := tx.Exec("ALTER TABLE tenant_members ADD CHECK (false) NOT VALID").Error; err != nil {
		t.Fatal(err)
	}
	postClinic(t, r, `{"tenant_name":"Rollback","opening_hours":[{"day_of_week":1,"is_open":false}]}`, 503)
	for model, want := range map[any]int64{&models.Tenant{}: 3, &models.TenantOpeningHour{}: 7, &models.TenantMember{}: 4} {
		var count int64
		if err := tx.Model(model).Count(&count).Error; err != nil || count != want {
			t.Fatalf("%T: got %d, expected %d: %v", model, count, want, err)
		}
	}
}
