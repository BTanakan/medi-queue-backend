package doctor

import (
	"bytes"
	"encoding/json"
	"math"
	"net/mail"
	"net/url"
	"slices"
	"strings"

	"medi-queue-backend/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type profileInput struct {
	Code      string       `json:"doctor_code"`
	License   *string      `json:"license_number"`
	Title     *string      `json:"title"`
	First     string       `json:"first_name"`
	Last      string       `json:"last_name"`
	Nickname  *string      `json:"nickname"`
	Phone     *string      `json:"phone_number"`
	Email     *string      `json:"email"`
	Image     *string      `json:"profile_image_url"`
	Bio       *string      `json:"bio"`
	Fee       *float64     `json:"consultation_fee"`
	Active    *bool        `json:"is_active"`
	IDs       []int32      `json:"specialty_ids"`
	Primary   int32        `json:"primary_specialty_id"`
	Schedules []shiftInput `json:"schedules"`
}

func (p *profileInput) validate() error {
	if p.Email != nil {
		a, e := mail.ParseAddress(*p.Email)
		if e != nil || a.Address != *p.Email {
			return invalid("Invalid email")
		}
	}
	if p.Image != nil {
		u, e := url.Parse(*p.Image)
		if e != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return invalid("Invalid profile_image_url")
		}
	}
	if p.Fee != nil {
		cents := *p.Fee * 100
		if cents < 0 || cents > 9999999999 || math.Abs(cents-math.Round(cents)) > 0.00001 {
			return invalid("Invalid consultation_fee")
		}
	}
	return nil
}

func (r *request) setSpecialties(ids []int32, primary int32) error {
	if primary <= 0 || !slices.Contains(ids, primary) || len(ids) > 1000 {
		return invalid("Select a primary specialty from specialty_ids")
	}
	var n int64
	if err := r.db.Model(&models.Specialty{}).Where("is_active AND id IN ?", ids).Count(&n).Error; err != nil {
		return err
	}
	if n != int64(len(ids)) {
		return invalid("Specialties must be unique and active")
	}
	if err := r.db.Where("doctor_id = ?", r.doc.ID).Delete(&models.DoctorSpecialty{}).Error; err != nil {
		return err
	}
	rows := make([]models.DoctorSpecialty, len(ids))
	for i, id := range ids {
		rows[i] = models.DoctorSpecialty{DoctorID: r.doc.ID, SpecialtyID: id, IsPrimary: id == primary}
	}
	return r.db.Create(&rows).Error
}

func create(r *request) (any, error) {
	var p profileInput
	if err := r.decode(&p); err != nil {
		return nil, err
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	d := models.Doctor{TenantID: r.member.TenantID, DoctorCode: strings.TrimSpace(p.Code), Title: p.Title,
		FirstName: strings.TrimSpace(p.First), LastName: strings.TrimSpace(p.Last), Nickname: p.Nickname,
		LicenseNumber: p.License, PhoneNumber: p.Phone, Email: p.Email, ProfileImageURL: p.Image, Bio: p.Bio,
		ConsultationFee: p.Fee, IsActive: p.Active == nil || *p.Active}
	if d.FirstName == "" || d.LastName == "" || d.DoctorCode == "" {
		return nil, invalid("doctor_code, first_name and last_name are required")
	}
	if d.LicenseNumber != nil {
		s := strings.TrimSpace(*d.LicenseNumber)
		if s == "" {
			return nil, invalid("Invalid license_number")
		}
		d.LicenseNumber = &s
	}
	if err := r.db.Create(&d).Error; err != nil {
		return nil, err
	}
	r.doc = d
	if err := r.setSpecialties(p.IDs, p.Primary); err != nil {
		return nil, err
	}
	if len(p.Schedules) > 0 {
		if err := r.replaceSchedules(p.Schedules); err != nil {
			return nil, err
		}
	}
	return detail(r)
}

func patch(r *request) (any, error) {
	var raw json.RawMessage
	if err := r.decode(&raw); err != nil {
		return nil, err
	}
	var p profileInput
	var fields map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&p) != nil || json.Unmarshal(raw, &fields) != nil || len(fields) == 0 {
		return nil, invalid("Invalid profile patch")
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	allowed := map[string]any{"nickname": p.Nickname, "phone_number": p.Phone, "email": p.Email, "profile_image_url": p.Image, "bio": p.Bio}
	if r.member.RoleID == models.RoleClinicAdmin {
		allowed["title"] = p.Title
		allowed["first_name"] = strings.TrimSpace(p.First)
		allowed["last_name"] = strings.TrimSpace(p.Last)
		allowed["consultation_fee"] = p.Fee
		allowed["is_active"] = p.Active
	}
	updates := map[string]any{}
	specialties := false
	for k := range fields {
		if k == "specialty_ids" || k == "primary_specialty_id" {
			if r.member.RoleID != models.RoleClinicAdmin {
				return nil, forbidden
			}
			specialties = true
			continue
		}
		v, ok := allowed[k]
		if !ok {
			if r.owner() {
				return nil, forbidden
			}
			return nil, invalid("Field cannot be changed: " + k)
		}
		if v == "" || (k == "is_active" && p.Active == nil) {
			return nil, invalid("Missing value for " + k)
		}
		updates[k] = v
	}
	if specialties {
		if err := r.setSpecialties(p.IDs, p.Primary); err != nil {
			return nil, err
		}
	}
	updates["updated_at"] = gorm.Expr("statement_timestamp()")
	if err := r.db.Table("doctors").Where("tenant_id = ? AND id = ?", r.member.TenantID, r.doc.ID).Updates(updates).Error; err != nil {
		return nil, err
	}
	if err := r.db.Scopes(r.member.Scope).Take(&r.doc, r.doc.ID).Error; err != nil {
		return nil, err
	}
	return detail(r)
}

func archive(r *request) (any, error) {
	var n int64
	if err := r.bookings().Where("end_at > now()").Count(&n).Error; err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, conflict("Doctor has upcoming appointments")
	}
	return nil, r.db.Model(&r.doc).Scopes(r.member.Scope).Updates(map[string]any{
		"is_active": false, "deleted_by": r.member.UserID, "deleted_at": gorm.Expr("statement_timestamp()"),
	}).Error
}

type specialtyView struct {
	models.Specialty
	DoctorID  int32 `json:"-"`
	IsPrimary bool  `json:"is_primary"`
}

type profile struct {
	models.Doctor
	Linked      *bool           `json:"is_account_linked,omitempty"`
	Specialties []specialtyView `json:"specialties"`
}

func (r *request) profiles(docs []models.Doctor) ([]profile, error) {
	items := make([]profile, len(docs))
	if len(docs) == 0 {
		return items, nil
	}
	indices := map[int32]int{}
	ids := make([]int32, len(docs))
	for i, d := range docs {
		ids[i] = d.ID
		indices[d.ID] = i
		linked := d.UserID != nil
		items[i] = profile{Doctor: d, Specialties: []specialtyView{}}
		if r.member.RoleID == models.RolePatient {
			items[i].PhoneNumber = nil
			items[i].Email = nil
			items[i].LicenseNumber = nil
		} else {
			items[i].Linked = &linked
		}
	}
	var specs []specialtyView
	err := r.db.Table("doctor_specialties ds").Select("s.id,s.specialty_code,s.name_th,s.name_en,ds.doctor_id,ds.is_primary").
		Joins("JOIN specialties s ON s.id=ds.specialty_id").Where("ds.doctor_id IN ?", ids).
		Order("ds.is_primary DESC,s.id").Scan(&specs).Error
	if err != nil {
		return nil, err
	}
	for _, s := range specs {
		i := indices[s.DoctorID]
		items[i].Specialties = append(items[i].Specialties, s)
	}
	return items, nil
}

func detail(r *request) (any, error) {
	items, err := r.profiles([]models.Doctor{r.doc})
	if err != nil {
		return nil, err
	}
	if r.member.RoleID == models.RolePatient {
		return items[0], nil
	}
	shifts, err := r.schedules()
	return struct {
		profile
		Schedules []models.DoctorSchedule `json:"schedules"`
	}{items[0], shifts}, err
}

func list(r *request) (any, error) {
	page, e := positive(r.c.DefaultQuery("page", "1"))
	if e != nil {
		return nil, e
	}
	limit, e := positive(r.c.DefaultQuery("limit", "10"))
	if e != nil || limit > 100 {
		return nil, invalid("limit must be 1 to 100")
	}
	q := r.db.Model(&models.Doctor{}).Where("tenant_id = ?", r.member.TenantID)
	if r.member.RoleID == models.RolePatient {
		q = q.Where("is_active")
	}
	if s := strings.TrimSpace(r.c.Query("search")); s != "" {
		q = q.Where("strpos(lower(concat_ws(' ',doctor_code,first_name,last_name,nickname)),lower(?)) > 0", s)
	}
	if s := r.c.Query("specialty_id"); s != "" {
		id, err := positive(s)
		if err != nil {
			return nil, err
		}
		q = q.Where("id IN (SELECT doctor_id FROM doctor_specialties WHERE specialty_id = ?)", id)
	}
	if s := r.c.Query("is_active"); s != "" {
		if s != "true" && s != "false" {
			return nil, invalid("Invalid is_active")
		}
		q = q.Where("is_active = ?", s == "true")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, err
	}
	var docs []models.Doctor
	if err := q.Order("id").Offset(int(page-1) * int(limit)).Limit(int(limit)).Find(&docs).Error; err != nil {
		return nil, err
	}
	rows, err := r.profiles(docs)
	return gin.H{"data": rows, "pagination": gin.H{"page": page, "limit": limit, "total": total, "total_pages": (total + int64(limit) - 1) / int64(limit)}}, err
}
