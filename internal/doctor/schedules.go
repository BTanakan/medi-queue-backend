package doctor

import (
	"time"

	"medi-queue-backend/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type interval struct {
	Start string `json:"start_time"`
	End   string `json:"end_time"`
}
type breakInput struct {
	interval
	Reason *string `json:"reason"`
}
type shiftInput struct {
	interval
	Day    int32        `json:"day_of_week"`
	Slot   int32        `json:"slot_duration"`
	Active *bool        `json:"is_active"`
	Breaks []breakInput `json:"breaks"`
}

func (s shiftInput) enabled() bool          { return s.Active == nil || *s.Active }
func (i interval) overlaps(o interval) bool { return i.Start < o.End && o.Start < i.End }
func (i interval) contains(o interval) bool { return i.Start <= o.Start && o.End <= i.End }
func (i interval) valid() bool {
	_, a := time.Parse("15:04", i.Start)
	_, b := time.Parse("15:04", i.End)
	return len(i.Start) == 5 && len(i.End) == 5 && a == nil && b == nil && i.Start < i.End
}

func validateShifts(shifts []shiftInput, opening map[int32]interval) error {
	for i, s := range shifts {
		if s.Day < 1 || s.Day > 7 || !s.valid() || s.Slot < 1 {
			return invalid("Invalid schedule day, HH:MM times or slot_duration")
		}
		if s.enabled() && !opening[s.Day].contains(s.interval) {
			return invalid("Shift is outside clinic opening hours")
		}
		for _, prior := range shifts[:i] {
			if s.enabled() && prior.enabled() && prior.Day == s.Day && s.overlaps(prior.interval) {
				return conflict("Overlapping shifts")
			}
		}
		for j, b := range s.Breaks {
			if !b.valid() || !s.contains(b.interval) {
				return invalid("Break must be within its shift")
			}
			for _, other := range s.Breaks[:j] {
				if b.overlaps(other.interval) {
					return conflict("Overlapping breaks")
				}
			}
		}
	}
	return nil
}

// Compare appointments in the clinic's local time, using half-open intervals.
func fits(shifts []shiftInput, start, end time.Time) bool {
	day := (int32(start.Weekday())+6)%7 + 1
	if start.Year() != end.Year() || start.YearDay() != end.YearDay() {
		return false
	}
	from, to := start.Format("15:04:05.999999999"), end.Format("15:04:05.999999999")
	for _, s := range shifts {
		if !s.enabled() || s.Day != day || from < s.Start+":00" || to > s.End+":00" {
			continue
		}
		free := true
		for _, b := range s.Breaks {
			if from < b.End+":00" && to > b.Start+":00" {
				free = false
				break
			}
		}
		if free {
			return true
		}
	}
	return false
}

func (r *request) replaceSchedules(shifts []shiftInput) error {
	var hours []models.TenantOpeningHour
	if err := r.db.Scopes(r.member.Scope).Where("is_open").Find(&hours).Error; err != nil {
		return err
	}
	opening := map[int32]interval{}
	for _, h := range hours {
		opening[int32(h.DayOfWeek)] = interval{(*h.OpenTime)[:5], (*h.CloseTime)[:5]}
	}
	if err := validateShifts(shifts, opening); err != nil {
		return err
	}
	var appointments []models.Appointment
	if err := r.bookings().Select("start_at,end_at").Where("end_at > now()").Find(&appointments).Error; err != nil {
		return err
	}
	if len(appointments) > 0 {
		var clinic models.Tenant
		if err := r.db.Select("timezone").Take(&clinic, r.member.TenantID).Error; err != nil {
			return err
		}
		zone, err := time.LoadLocation(clinic.Timezone)
		if err != nil {
			return err
		}
		for _, a := range appointments {
			if !fits(shifts, a.StartAt.In(zone), a.EndAt.In(zone)) {
				return conflict("Schedule conflicts with an existing appointment")
			}
		}
	}
	if err := r.db.Where("doctor_id = ?", r.doc.ID).Delete(&models.DoctorSchedule{}).Error; err != nil {
		return err
	}
	if len(shifts) == 0 {
		return nil
	}
	rows := make([]models.DoctorSchedule, len(shifts))
	for i, s := range shifts {
		active := s.enabled()
		rows[i] = models.DoctorSchedule{DoctorID: r.doc.ID, DayOfWeek: s.Day, StartTime: s.Start, EndTime: s.End, SlotDuration: s.Slot, IsActive: &active}
		for _, b := range s.Breaks {
			rows[i].Breaks = append(rows[i].Breaks, models.DoctorBreak{StartTime: b.Start, EndTime: b.End, Reason: b.Reason})
		}
	}
	return r.db.Create(&rows).Error
}

func (r *request) schedules() ([]models.DoctorSchedule, error) {
	var rows []models.DoctorSchedule
	err := r.db.Where("doctor_id = ?", r.doc.ID).Order("day_of_week,start_time").
		Preload("Breaks", func(db *gorm.DB) *gorm.DB { return db.Order("start_time") }).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	for i := range rows {
		s := &rows[i]
		s.StartTime = s.StartTime[:5]
		s.EndTime = s.EndTime[:5]
		for j := range s.Breaks {
			b := &s.Breaks[j]
			b.StartTime = b.StartTime[:5]
			b.EndTime = b.EndTime[:5]
			if !r.owner() && r.member.RoleID != models.RoleClinicAdmin {
				b.Reason = nil
			}
		}
	}
	return rows, nil
}
func getSchedules(r *request) (any, error) {
	if r.member.RoleID == models.RolePatient {
		return nil, forbidden
	}
	rows, err := r.schedules()
	return gin.H{"schedules": rows}, err
}
func putSchedules(r *request) (any, error) {
	var in struct {
		Schedules []shiftInput `json:"schedules"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if in.Schedules == nil {
		return nil, invalid("schedules must be an array")
	}
	if err := r.replaceSchedules(in.Schedules); err != nil {
		return nil, err
	}
	return getSchedules(r)
}
