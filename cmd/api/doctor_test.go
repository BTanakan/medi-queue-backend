package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestDoctorsPostgres(t *testing.T) {
	tx := clinicDB(t)
	exec := func(sql string) {
		t.Helper()
		if err := tx.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO tenants (tenant_name) VALUES ('A'),('B');
 INSERT INTO users (auth0_sub) VALUES ('admin'),('doctor'),('patient'),('staff');
 UPDATE users SET role_id=1 WHERE auth0_sub='admin';
 INSERT INTO tenant_members (tenant_id,user_id,role_id)
 SELECT 1,id,CASE auth0_sub WHEN 'admin' THEN 2 WHEN 'doctor' THEN 4 WHEN 'staff' THEN 3 ELSE 5 END FROM users;
 INSERT INTO tenant_members (tenant_id,user_id,role_id) SELECT 2,id,2 FROM users WHERE auth0_sub='admin';
 INSERT INTO tenant_opening_hours (tenant_id,day_of_week,open_time,close_time,is_open) VALUES (1,1,'09:00','18:00',true);`)
	sub := "admin"
	r := gin.New()
	registerTenantRoutes(r.Group("/api/v1", func(c *gin.Context) { c.Set("auth0_sub", sub) }), tx)
	call := func(method, path, body string, status int, want any) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, status, w.Body)
		}
		if want != nil {
			if err := json.Unmarshal(w.Body.Bytes(), want); err != nil {
				t.Fatal(err)
			}
		}
	}
	var catalog struct {
		Data []struct {
			ID   int
			Name string `json:"name_th"`
		}
	}
	call("GET", "/specialties", "", 200, &catalog)
	if len(catalog.Data) != 10 || catalog.Data[0].Name == "" {
		t.Fatal("bad catalog")
	}
	raw, err := os.ReadFile("testdata/doctor.json")
	if err != nil {
		t.Fatal(err)
	}
	base := "/tenants/1/doctors"
	body := string(raw)
	call("POST", base, strings.Replace(body, "09:00", "08:00", 1), 400, nil)
	call("POST", base, strings.Replace(body, "[1, 2]", "[1, 99]", 1), 400, nil)
	var out struct {
		ID          int
		Linked      bool `json:"is_account_linked"`
		Specialties []struct {
			ID      int
			Primary bool `json:"is_primary"`
		}
		Schedules []struct {
			Start  string `json:"start_time"`
			Breaks []struct{ Reason string }
		}
	}
	call("POST", base, body, 201, &out)
	if out.ID == 0 || out.Linked || len(out.Specialties) != 2 || !out.Specialties[0].Primary || len(out.Schedules) != 1 || out.Schedules[0].Start != "09:00" || len(out.Schedules[0].Breaks) != 1 {
		t.Fatalf("bad response %+v", out)
	}
	path := fmt.Sprintf("%s/%d", base, out.ID)
	call("PATCH", "/tenants/1", `{"opening_hours":[{"day_of_week":1,"is_open":false}]}`, 409, nil)
	call("POST", base, body, 409, nil)
	call("GET", strings.Replace(path, "tenants/1", "tenants/2", 1), "", 404, nil)
	var list struct {
		Data       []map[string]any
		Pagination struct{ Total int }
	}
	call("GET", base+"?search=สมชาย&specialty_id=2&is_active=true&limit=10", "", 200, &list)
	if len(list.Data) != 1 || list.Pagination.Total != 1 {
		t.Fatal("bad list")
	}
	call("PATCH", path, `{"doctor_code":"ABC"}`, 400, nil)
	call("PATCH", path, `{"user_id":null}`, 400, nil)
	var doc map[string]any
	call("PATCH", path, `{"first_name":"Test","consultation_fee":0,"specialty_ids":[2],"primary_specialty_id":2}`, 200, &doc)
	if doc["first_name"] != "Test" || doc["consultation_fee"] != float64(0) || len(doc["specialties"].([]any)) != 1 {
		t.Fatalf("bad patch %+v", doc)
	}
	sub = "patient"
	var public map[string]any
	call("GET", path, "", 200, &public)
	if public["email"] != nil || public["license_number"] != nil || public["schedules"] != nil {
		t.Fatal("private data visible")
	}
	call("PATCH", path, `{"bio":"test"}`, 403, nil)
	sub = "doctor"
	call("PATCH", path, `{"bio":"test"}`, 403, nil)
	exec("UPDATE doctors SET user_id=(SELECT id FROM users WHERE auth0_sub='doctor')")
	call("PATCH", path, `{"bio":"test"}`, 200, nil)
	call("PATCH", path, `{"consultation_fee":1}`, 403, nil)
	call("DELETE", path, "", 403, nil)
	hours := path + "/schedules"
	call("PUT", hours, `{"schedules":[]}`, 200, nil)
	call("PUT", hours, `{"schedules":[{"day_of_week":1,"start_time":"09:00","end_time":"17:00","slot_duration":30,"breaks":[]}]}`, 200, nil)
	call("GET", hours, "", 200, nil)
	holidays := path + "/holidays"
	period := `{"start_at":"2099-01-01T09:00:00+07:00","end_at":"2099-01-01T12:00:00+07:00","holiday_type":"training","reason":"private"}`
	var h struct {
		ID     int
		Reason string
	}
	call("POST", holidays, period, 201, &h)
	call("POST", holidays, period, 409, nil)
	holiday := fmt.Sprintf("%s/%d", holidays, h.ID)
	call("PATCH", holiday, `{"reason":"updated"}`, 200, &h)
	if h.Reason != "updated" {
		t.Fatal("bad holiday update")
	}
	sub = "staff"
	var leaves struct{ Holidays []struct{ Reason *string } }
	call("GET", holidays, "", 200, &leaves)
	if len(leaves.Holidays) != 1 || leaves.Holidays[0].Reason != nil {
		t.Fatal("leave reason leaked")
	}
	call("DELETE", holiday, "", 403, nil)
	sub = "admin"
	call("DELETE", holiday, "", 204, nil)
	exec(`INSERT INTO appointments(tenant_id,user_id,doctor_id,start_at,end_at,status)
 SELECT 1,users.id,doctors.id,'2099-01-01 10:00+07','2099-01-01 10:30+07','booked' FROM users CROSS JOIN doctors WHERE users.auth0_sub='patient'`)
	call("POST", holidays, period, 409, nil)
	call("PUT", hours, `{"schedules":[]}`, 409, nil)
	call("DELETE", path, "", 409, nil)
	exec("UPDATE appointments SET status='cancelled'")
	call("DELETE", path, "", 204, nil)
	call("GET", path, "", 404, nil)
	call("GET", base, "", 200, &list)
	if list.Pagination.Total != 0 || len(list.Data) != 0 {
		t.Fatal("archived doctor visible")
	}
}
