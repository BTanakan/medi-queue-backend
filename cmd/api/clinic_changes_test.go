package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"medi-queue-backend/internal/models"

	"github.com/gin-gonic/gin"
)

func TestClinicPatchFields(t *testing.T) {
	for _, body := range []string{
		`{}`, `null`, `{"tenant_name":" "}`, `{"tenant_name":null}`, `{"clinic_code":"new"}`,
		`{"clinic_type":"new"}`, `{"license_number":"new"}`, `{"timezone":"UTC"}`,
		`{"role_id":1}`, `{"id":1}`, `{"deleted_at":null}`, `{"is_active":null}`,
		`{"email":"bad"}`, `{"note":123}`, `{"address":{"latitude":120}}`,
		`{"address":{"tenant_id":1}}`, `{"opening_hours":[]}`,
		`{"opening_hours":[{"day_of_week":1,"is_open":true}]}`,
	} {
		if _, err := parseClinicPatch(json.RawMessage(body)); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
}

func TestClinicChangesPostgres(t *testing.T) {
	tx := clinicDB(t)
	seed := func(row any) {
		t.Helper()
		if err := tx.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	role := models.RoleSuperAdmin
	creatorRole := models.RoleClinicAdmin
	creator := models.User{Auth0Sub: "test|creator", RoleID: &creatorRole}
	manager := models.User{Auth0Sub: "test|manager", RoleID: &creatorRole}
	other := models.User{Auth0Sub: "test|other", RoleID: &role}
	seed(&creator)
	seed(&manager)
	seed(&other)
	sub := creator.Auth0Sub
	r := gin.New()
	registerTenantRoutes(r.Group("/api/v1", func(c *gin.Context) { c.Set("auth0_sub", sub) }), tx)
	body, err := os.ReadFile("testdata/clinic.json")
	if err != nil {
		t.Fatal(err)
	}
	var created clinicResponse
	if err := json.Unmarshal(postClinic(t, r, string(body), 201).Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/v1/tenants/%d", created.ID)
	seed(&models.TenantMember{TenantID: created.ID, UserID: manager.ID, RoleID: models.RoleClinicAdmin})
	seed(&models.Patient{TenantID: created.ID, HN: "test", FirstName: "A", LastName: "B"})
	seed(&models.Tenant{TenantName: "Taken"})

	request := func(method, body string, status int) clinicResponse {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s got %d, want %d: %s", method, w.Code, status, w.Body)
		}
		var result clinicResponse
		if status == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		if status == 204 && w.Body.Len() != 0 {
			t.Error("expected no content")
		}
		return result
	}
	sub = other.Auth0Sub
	request("GET", "", 200)
	request("PATCH", `{"is_active":true}`, 200)
	sub = manager.Auth0Sub
	request("DELETE", "", 403)
	request("PATCH", `{"is_active":false}`, 403)
	request("GET", "", 403)
	sub = creator.Auth0Sub
	request("PATCH", `{"license_number":"123","note":"unauthorized"}`, 400)
	request("PATCH", `{"tenant_name":"Taken"}`, 409)
	updated := request("PATCH", `{
		"tenant_name":" Renamed ", "email":null, "address":{"province":"New","latitude":0},
		"opening_hours":[{"day_of_week":6,"is_open":false,"open_time":null,"close_time":null}]
	}`, 200)
	if updated.TenantName != "Renamed" || updated.Email != nil || updated.Note == nil || *updated.Note != *created.Note ||
		updated.Address == nil || *updated.Address.Latitude != 0 || *updated.Address.Province != "New" ||
		*updated.Address.District != *created.Address.District || !updated.UpdatedAt.After(created.UpdatedAt) {
		t.Fatalf("incorrect partial update: %+v", updated)
	}
	if len(updated.OpeningHours) != 7 || *updated.OpeningHours[5].IsOpen || updated.OpeningHours[5].OpenTime != nil ||
		*updated.OpeningHours[0].OpenTime != "09:00" {
		t.Fatal("hours changed outside the selected day")
	}
	sub = creator.Auth0Sub
	request("PATCH", `{"is_active":false}`, 200)
	if *request("GET", "", 200).IsActive {
		t.Fatal("status change was not persisted")
	}
	request("PATCH", `{"is_active":true}`, 200)
	request("DELETE", "", 204)
	request("GET", "", 403)
	request("PATCH", `{"is_active":true}`, 403)
	request("DELETE", "", 403)
	checkGET(t, r, path+"/me", 403, nil)
	var list struct{ Tenants []any }
	checkGET(t, r, "/api/v1/tenants", 200, &list)
	if len(list.Tenants) != 0 {
		t.Fatal("archived clinic still visible")
	}
	var archived models.Tenant
	if err := tx.Unscoped().First(&archived, created.ID).Error; err != nil || !archived.DeletedAt.Valid ||
		archived.DeletedBy == nil || *archived.DeletedBy != creator.ID || *archived.IsActive {
		t.Fatalf("incorrect archive state: %v", err)
	}
	var count int64
	if err := tx.Model(&models.Patient{}).Where("tenant_id = ?", created.ID).Count(&count).Error; err != nil || count != 1 {
		t.Fatal("missing patient history")
	}
}
