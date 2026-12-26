package main

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files/v2"
)

//go:embed testdata/clinic.json
var clinicExample json.RawMessage

//go:embed testdata/doctor.json
var doctorExample json.RawMessage

func registerSwagger(r *gin.Engine) {
	docs := r.Group("/swagger")
	docs.GET("", func(c *gin.Context) { c.Redirect(http.StatusFound, "/swagger/") })
	index := func(c *gin.Context) {
		c.Data(200, "text/html; charset=utf-8", []byte(swaggerIndex))
	}
	docs.GET("/", index)
	docs.GET("/index.html", index)
	for _, asset := range []string{"swagger-ui.css", "swagger-ui-bundle.js"} {
		docs.GET("/"+asset, func(c *gin.Context) {
			c.FileFromFS(asset, http.FS(swaggerFiles.FS))
		})
	}

	spec := openAPISpec()
	docs.GET("/openapi.json", func(c *gin.Context) { c.JSON(200, spec) })
}

const swaggerIndex = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Medi Queue API</title>
<link rel="stylesheet" href="./swagger-ui.css">
</head>
<body>
<div id="swagger-ui"></div>
<script src="./swagger-ui-bundle.js"></script>
<script>
SwaggerUIBundle({
    dom_id: "#swagger-ui",
    url: "./openapi.json",
    validatorUrl: null,
    persistAuthorization: false
});
</script>
</body>
</html>`

func openAPISpec() gin.H {
	schemes := gin.H{"Bearer": gin.H{"type": "http", "scheme": "bearer", "bearerFormat": "JWT", "description": "Paste the access token without the Bearer prefix."}}
	security := []gin.H{{"Bearer": []string{}}}
	return gin.H{
		"openapi": "3.0.3",
		"info": gin.H{"title": "Medi Queue API", "version": "v1",
			"description": "Authorize, call GET /api/v1/me to sync your account, then GET /api/v1/tenants to find the clinic id. Writes affect the configured database."},
		"components": gin.H{"securitySchemes": schemes},
		"security":   security,
		"paths":      swaggerPaths(),
	}
}

func swaggerPaths() map[string]gin.H {
	paths := make(map[string]gin.H)
	add := func(method, path, tag, summary string, example any, queries ...gin.H) {
		if paths[path] == nil {
			paths[path] = gin.H{}
			var params []gin.H
			if strings.Contains(path, "{user_id}") {
				params = append(params, gin.H{"in": "path", "name": "user_id", "required": true, "schema": gin.H{"type": "string", "format": "uuid"}})
			}
			for _, id := range []string{"tenant_id", "doctor_id", "holiday_id"} {
				if strings.Contains(path, "{"+id+"}") {
					params = append(params, gin.H{"in": "path", "name": id, "required": true, "schema": gin.H{"type": "integer", "minimum": 1}})
				}
			}
			if len(params) > 0 {
				paths[path]["parameters"] = params
			}
		}
		code := "200"
		switch method {
		case "post":
			code = "201"
		case "delete":
			code = "204"
		}
		responses := gin.H{code: gin.H{"description": "Success"}}
		op := gin.H{"tags": []string{tag}, "summary": summary, "responses": responses}
		if path == "/healthz" {
			op["security"] = []gin.H{}
		} else {
			responses["401"] = gin.H{"description": "Missing or invalid access token"}
			responses["403"] = gin.H{"description": "Access denied"}
			responses["default"] = gin.H{"description": "Request failed"}
		}
		if example != nil {
			op["requestBody"] = gin.H{"required": true, "content": gin.H{"application/json": gin.H{
				"schema": gin.H{"type": "object"}, "example": example,
			}}}
		}
		if len(queries) > 0 {
			op["parameters"] = queries
		}
		paths[path][method] = op
	}
	query := func(name string, schema gin.H) gin.H {
		return gin.H{"in": "query", "name": name, "schema": schema}
	}
	const tenants = "/api/v1/tenants"
	const clinic = tenants + "/{tenant_id}"
	const doctors = clinic + "/doctors"
	const doctorPath = doctors + "/{doctor_id}"
	const holidays = doctorPath + "/holidays"

	add("get", "/healthz", "System", "Check API health", nil)
	add("get", "/api/v1/me", "Account", "Sync and read the current user", nil)
	add("get", "/api/v1/me/profile", "Account", "Read own profile after GET /me", nil)
	add("patch", "/api/v1/me/profile", "Account", "Update own profile", gin.H{"first_name": "Alex", "last_name": "Lee", "phone_number": "0812345678", "date_of_birth": "1990-01-01", "gender": "male", "address": "Bangkok", "profile_image_url": "https://example.org/avatar.jpg"})
	paging := []gin.H{query("page", gin.H{"type": "integer", "minimum": 1}), query("limit", gin.H{"type": "integer", "minimum": 1, "maximum": 100, "default": 20})}
	add("get", "/api/v1/users", "Users", "List users by membership including unassigned accounts (Super Admin)", nil, paging...)
	add("get", clinic+"/users", "Users", "List clinic members including suspended members", nil, paging...)
	add("post", clinic+"/users", "Users", "Add an existing account to the clinic with role 2, 3 or 4", gin.H{"user_id": "00000000-0000-4000-8000-000000000001", "role_id": 3})
	add("patch", clinic+"/users/{user_id}", "Users", "Edit clinic member, role or active status", gin.H{"first_name": "Alex", "last_name": "Lee", "phone_number": "0812345678", "role_id": 4, "is_active": true})
	add("get", tenants, "Clinics", "List all clinics (Super Admin) or own clinics (Clinic Admin)", nil)
	add("post", tenants, "Clinics", "Create clinic (users.role_id = 1 or 2)", clinicExample)
	add("get", clinic+"/me", "Clinics", "Read my management role", nil)
	add("get", clinic, "Clinics", "Read clinic", nil)
	add("patch", clinic, "Clinics", "Update clinic", gin.H{"phone_number": "021234568"})
	add("delete", clinic, "Clinics", "Archive clinic", nil)
	add("get", "/api/v1/specialties", "Doctors", "List active specialties", nil)
	add("get", doctors, "Doctors", "Search doctors", nil,
		query("page", gin.H{"type": "integer", "minimum": 1, "default": 1}),
		query("limit", gin.H{"type": "integer", "minimum": 1, "maximum": 100, "default": 10}),
		query("search", gin.H{"type": "string"}),
		query("specialty_id", gin.H{"type": "integer", "minimum": 1}),
		query("is_active", gin.H{"type": "boolean"}))
	add("post", doctors, "Doctors", "Create doctor", doctorExample)
	add("get", doctorPath, "Doctors", "Read doctor", nil)
	add("patch", doctorPath, "Doctors", "Update doctor", gin.H{"consultation_fee": 600})
	add("delete", doctorPath, "Doctors", "Archive doctor", nil)
	add("get", doctorPath+"/schedules", "Schedules", "Read weekly schedule", nil)
	add("put", doctorPath+"/schedules", "Schedules", "Replace entire weekly schedule", gin.H{
		"schedules": []gin.H{{"day_of_week": 1, "start_time": "09:00", "end_time": "12:00", "slot_duration": 20, "is_active": true, "breaks": []gin.H{}}},
	})
	add("get", holidays, "Holidays", "List holidays", nil,
		query("from", gin.H{"type": "string", "format": "date-time"}),
		query("to", gin.H{"type": "string", "format": "date-time"}))
	add("post", holidays, "Holidays", "Create holiday", gin.H{
		"start_at": "2027-01-04T09:00:00+07:00", "end_at": "2027-01-04T12:00:00+07:00", "holiday_type": "training",
	})
	add("patch", holidays+"/{holiday_id}", "Holidays", "Update holiday", gin.H{"reason": "Training"})
	add("delete", holidays+"/{holiday_id}", "Holidays", "Remove holiday", nil)
	return paths
}
