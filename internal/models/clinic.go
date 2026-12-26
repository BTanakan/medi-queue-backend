package models

import "time"

type Doctor struct {
	ID        int32   `json:"id" gorm:"primaryKey;autoIncrement"`
	UserID    string  `json:"user_id" gorm:"type:uuid;not null;unique"`
	TenantID  int32   `json:"tenant_id" gorm:"not null"`
	Specialty *string `json:"specialty"`
	Timestamps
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
	ID           int32  `json:"id" gorm:"primaryKey;autoIncrement"`
	DoctorID     int32  `json:"doctor_id" gorm:"not null"`
	DayOfWeek    int32  `json:"day_of_week" gorm:"not null"`
	StartTime    string `json:"start_time" gorm:"type:time;not null"`
	EndTime      string `json:"end_time" gorm:"type:time;not null"`
	SlotDuration int32  `json:"slot_duration" gorm:"not null"`
	IsActive     *bool  `json:"is_active" gorm:"default:true"`
	Timestamps
}

type DoctorHoliday struct {
	ID       int32     `json:"id" gorm:"primaryKey;autoIncrement"`
	DoctorID int32     `json:"doctor_id" gorm:"not null"`
	StartAt  time.Time `json:"start_at" gorm:"not null"`
	EndAt    time.Time `json:"end_at" gorm:"not null"`
	Reason   *string   `json:"reason"`
	Timestamps
}
