package models

import (
	"gorm.io/gorm"
	"time"
)

type Doctor struct {
	ID              int32          `json:"id" gorm:"primaryKey;autoIncrement"`
	UserID          *string        `json:"-" gorm:"type:uuid"`
	TenantID        int32          `json:"tenant_id" gorm:"not null"`
	DoctorCode      string         `json:"doctor_code"`
	Title           *string        `json:"title"`
	FirstName       string         `json:"first_name"`
	LastName        string         `json:"last_name"`
	Nickname        *string        `json:"nickname"`
	LicenseNumber   *string        `json:"license_number,omitempty"`
	PhoneNumber     *string        `json:"phone_number,omitempty"`
	Email           *string        `json:"email,omitempty"`
	ProfileImageURL *string        `json:"profile_image_url"`
	Bio             *string        `json:"bio"`
	ConsultationFee *float64       `json:"consultation_fee" gorm:"type:numeric(10,2)"`
	IsActive        bool           `json:"is_active"`
	DeletedAt       gorm.DeletedAt `json:"-"`
	DeletedBy       *string        `json:"-" gorm:"type:uuid"`
	Timestamps
}

type Specialty struct {
	ID            int32   `json:"id"`
	SpecialtyCode string  `json:"specialty_code"`
	NameTH        string  `json:"name_th" gorm:"column:name_th"`
	NameEN        *string `json:"name_en" gorm:"column:name_en"`
}

type DoctorSpecialty struct {
	DoctorID    int32 `json:"-"`
	SpecialtyID int32 `json:"specialty_id"`
	IsPrimary   bool  `json:"is_primary"`
}

type DoctorBreak struct {
	ID         int32   `json:"id"`
	ScheduleID int32   `json:"-"`
	StartTime  string  `json:"start_time" gorm:"type:time"`
	EndTime    string  `json:"end_time" gorm:"type:time"`
	Reason     *string `json:"reason"`
}

type Patient struct {
	ID          int32      `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID    int32      `json:"tenant_id" gorm:"not null;uniqueIndex:tenant_hn"`
	UserID      *string    `json:"user_id" gorm:"type:uuid"`
	HN          string     `json:"hn" gorm:"column:hn;not null;uniqueIndex:tenant_hn"`
	FirstName   string     `json:"first_name" gorm:"not null"`
	LastName    string     `json:"last_name" gorm:"not null"`
	PhoneNumber *string    `json:"phone_number"`
	DateOfBirth *time.Time `json:"date_of_birth" gorm:"type:date"`
	Gender      *string    `json:"gender"`
	Timestamps
}

type Appointment struct {
	ID       int32     `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID int32     `json:"tenant_id" gorm:"not null"`
	UserID   string    `json:"user_id" gorm:"type:uuid;not null"`
	DoctorID int32     `json:"doctor_id" gorm:"not null"`
	StartAt  time.Time `json:"start_at" gorm:"not null"`
	EndAt    time.Time `json:"end_at" gorm:"not null"`
	Status   string    `json:"status" gorm:"not null"`
	Timestamps
}

type DoctorSchedule struct {
	ID           int32         `json:"id" gorm:"primaryKey;autoIncrement"`
	DoctorID     int32         `json:"doctor_id" gorm:"not null"`
	DayOfWeek    int32         `json:"day_of_week" gorm:"not null"`
	StartTime    string        `json:"start_time" gorm:"type:time;not null"`
	EndTime      string        `json:"end_time" gorm:"type:time;not null"`
	SlotDuration int32         `json:"slot_duration" gorm:"not null"`
	IsActive     *bool         `json:"is_active" gorm:"default:true"`
	Breaks       []DoctorBreak `json:"breaks" gorm:"foreignKey:ScheduleID"`
	Timestamps
}

type DoctorHoliday struct {
	ID          int32     `json:"id" gorm:"primaryKey;autoIncrement"`
	DoctorID    int32     `json:"doctor_id" gorm:"not null"`
	StartAt     time.Time `json:"start_at" gorm:"not null"`
	EndAt       time.Time `json:"end_at" gorm:"not null"`
	HolidayType string    `json:"holiday_type" gorm:"default:other"`
	Reason      *string   `json:"reason"`
	Timestamps
}
