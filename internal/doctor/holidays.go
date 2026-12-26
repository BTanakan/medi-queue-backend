package doctor

import (
	"encoding/json"
	"time"

	"medi-queue-backend/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm/clause"
)

func listHolidays(r *request) (any, error) {
	if r.member.RoleID == models.RolePatient {
		return nil, forbidden
	}
	q := r.db.Where("doctor_id = ?", r.doc.ID)
	var from time.Time
	if s := r.c.Query("from"); s != "" {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil, invalid("Invalid from timestamp")
		}
		from = t
		q = q.Where("end_at > ?", t)
	}
	if s := r.c.Query("to"); s != "" {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil || !from.Before(t) {
			return nil, invalid("Invalid to timestamp")
		}
		q = q.Where("start_at < ?", t)
	}
	var rows []models.DoctorHoliday
	if !r.owner() && r.member.RoleID != models.RoleClinicAdmin {
		q = q.Select("id,doctor_id,start_at,end_at")
	}
	if err := q.Order("start_at,id").Find(&rows).Error; err != nil {
		return nil, err
	}
	return gin.H{"holidays": rows}, nil
}

func saveHoliday(r *request) (any, error) {
	h := models.DoctorHoliday{DoctorID: r.doc.ID, HolidayType: "other"}
	if s := r.c.Param("holiday_id"); s != "" {
		id, err := positive(s)
		if err != nil {
			return nil, err
		}
		if err := r.db.Where("doctor_id = ?", r.doc.ID).Take(&h, id).Error; err != nil {
			return nil, err
		}
	}
	var fields map[string]json.RawMessage
	if err := r.decode(&fields); err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return nil, invalid("Empty holiday")
	}
	for k, v := range fields {
		var dest any
		switch k {
		case "start_at":
			dest = &h.StartAt
		case "end_at":
			dest = &h.EndAt
		case "holiday_type":
			dest = &h.HolidayType
		case "reason":
			dest = &h.Reason
		default:
			return nil, invalid("Unknown holiday field")
		}
		if (k != "reason" && string(v) == "null") || json.Unmarshal(v, dest) != nil {
			return nil, invalid("Invalid " + k)
		}
	}
	if h.StartAt.IsZero() || !h.StartAt.Before(h.EndAt) {
		return nil, invalid("Invalid holiday interval")
	}
	switch h.HolidayType {
	case "vacation", "sick_leave", "personal_leave", "training", "other":
	default:
		return nil, invalid("Invalid holiday_type")
	}
	var n int64
	if err := r.db.Model(&models.DoctorHoliday{}).Where("doctor_id = ? AND id <> ? AND start_at < ? AND end_at > ?", r.doc.ID, h.ID, h.EndAt, h.StartAt).Count(&n).Error; err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, conflict("Overlapping holidays")
	}
	if err := r.bookings().Where("start_at < ? AND end_at > ?", h.EndAt, h.StartAt).Count(&n).Error; err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, conflict("Holiday conflicts with an appointment")
	}
	if h.ID == 0 {
		return &h, r.db.Create(&h).Error
	}
	err := r.db.Model(&h).Where("doctor_id = ?", r.doc.ID).Clauses(clause.Returning{}).
		Select("StartAt", "EndAt", "HolidayType", "Reason").Updates(&h).Error
	return h, err
}

func removeHoliday(r *request) (any, error) {
	id, err := positive(r.c.Param("holiday_id"))
	if err != nil {
		return nil, err
	}
	res := r.db.Where("doctor_id = ? AND id = ?", r.doc.ID, id).Delete(&models.DoctorHoliday{})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, problem{404, "Holiday not found"}
	}
	return nil, nil
}
