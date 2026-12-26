package main

import (
	"fmt"

	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestProfileFields(t *testing.T) {
	for _, value := range []string{"2030-02-31", "not-a-date", "2999-01-01"} {
		if _, err := (profilePatch{DateOfBirth: &value}).detail("id"); err == nil {
			t.Fatal(value)
		}
	}
	date := "2000-02-29"
	if _, err := (profilePatch{DateOfBirth: &date}).detail("id"); err != nil {
		t.Fatal(err)
	}
}

func TestUsersPostgres(t *testing.T) {
	db := clinicDB(t)
	if err := db.Exec(`INSERT INTO users(auth0_sub,role_id,email) VALUES
 ('super',1,null),('owner',2,null),('admin',null,null),('staff',3,'staff@example.org'),('doctor',4,null),('new',null,null);
 INSERT INTO tenants(tenant_name,created_by) SELECT 'One',id FROM users WHERE auth0_sub='owner';
 INSERT INTO tenants(tenant_name) VALUES ('Two');
 INSERT INTO tenant_members(tenant_id,user_id,role_id)
 SELECT 1,id,CASE auth0_sub WHEN 'staff' THEN 3 WHEN 'doctor' THEN 4 ELSE 2 END FROM users WHERE auth0_sub!='new';
 INSERT INTO tenant_members(tenant_id,user_id,role_id) SELECT 2,id,3 FROM users WHERE auth0_sub='staff'`).Error; err != nil {
		t.Fatal(err)
	}
	var staff string
	if err := db.Raw("SELECT id FROM users WHERE auth0_sub='staff'").Scan(&staff).Error; err != nil {
		t.Fatal(err)
	}
	var uid string
	if err := db.Raw("SELECT id FROM users WHERE auth0_sub='new'").Scan(&uid).Error; err != nil {
		t.Fatal(err)
	}
	sub := "super"
	r := gin.New()
	registerAPIRoutes(r, func(c *gin.Context) { c.Set("auth0_sub", sub) }, db)
	call := func(method, path, body string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s %s got %d want %d %s", sub, method, path, w.Code, status, w.Body)
		}
		return w.Body.String()
	}
	const members = "/tenants/1/users"
	const profile = "/me/profile"
	target := members + "/" + staff
	add := fmt.Sprintf(`{"user_id":%q,"role_id":3}`, uid)
	call("GET", "/users", "", 200)
	call("GET", members, "", 200)
	call("POST", members, add, 403)
	call("PATCH", target, `{"role_id":4}`, 403)
	for _, s := range []string{"super", "staff", "doctor", "owner", "admin"} {
		sub = s
		call("GET", profile, "", 200)
		call("PATCH", profile, `{"role_id":1}`, 400)
		call("PATCH", profile, `{"first_name":"Local","date_of_birth":"1990-01-01"}`, 200)
		if !strings.Contains(call("PATCH", profile, `{"address":"private"}`, 200), "1990-01-01") {
			t.Fatal("lost profile fields")
		}
		if s == "staff" || s == "doctor" {
			call("GET", members, "", 403)
			call("POST", members, add, 403)
			call("PATCH", target, `{"role_id":2}`, 403)
		}
	}
	call("GET", "/users", "", 403)
	call("GET", "/tenants/2/users", "", 403)
	call("PATCH", "/tenants/2/users/"+staff, `{"is_active":false}`, 403)
	call("PATCH", target, `{"role_id":1}`, 400)
	call("PATCH", target, `{"first_name":"Alias","role_id":4,"is_active":false}`, 200)
	rows := call("GET", members, "", 200)
	if strings.Contains(rows, "private") || !strings.Contains(rows, "Alias") || !strings.Contains(rows, `"is_active":false`) {
		t.Fatal(rows)
	}
	sub = "staff"
	call("GET", "/tenants/1/doctors", "", 403)
	call("GET", "/tenants/2/doctors", "", 200)
	if strings.Contains(call("GET", profile, "", 200), "Alias") {
		t.Fatal("shared name changed")
	}
	sub = "owner"
	call("POST", members, fmt.Sprintf(`{"user_id":%q,"role_id":2}`, staff), 409)
	call("POST", members, fmt.Sprintf(`{"user_id":%q,"role_id":1}`, uid), 400)
	call("POST", members, `{"user_id":"00000000-0000-4000-8000-000000000001","role_id":3}`, 404)
	call("POST", members, add, 201)
	call("POST", members, add, 409)
	sub = "new"
	call("GET", "/tenants/1/doctors", "", 200)
	call("GET", "/tenants/2/doctors", "", 403)
}
