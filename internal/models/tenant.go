package models

import (
	"time"

	"gorm.io/gorm"
)

// PostgreSQL supplies these timestamps through defaults and update triggers.
type Timestamps struct {
	CreatedAt time.Time `json:"created_at" gorm:"->;default:now()"`
	UpdatedAt time.Time `json:"updated_at" gorm:"->;default:now()"`
}

type Tenant struct {
	CreatedBy  *string        `json:"-" gorm:"type:uuid"`
	ID         int32          `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantName string         `json:"tenant_name" gorm:"not null;unique"`
	DeletedAt  gorm.DeletedAt `json:"-"`
	DeletedBy  *string        `json:"-" gorm:"type:uuid"`
	ClinicProfile
	Timestamps
}

type ClinicProfile struct {
	ClinicCode    *string        `json:"clinic_code"`
	ClinicType    *string        `json:"clinic_type"`
	LicenseNumber *string        `json:"license_number"`
	Description   *string        `json:"description"`
	PhoneNumber   *string        `json:"phone_number"`
	Email         *string        `json:"email"`
	LogoURL       *string        `json:"logo_url"`
	Address       *ClinicAddress `json:"address" gorm:"embedded"`
	Timezone      string         `json:"timezone" gorm:"default:Asia/Bangkok"`
	IsActive      *bool          `json:"is_active" gorm:"default:true"`
	Note          *string        `json:"note"`
}

type ClinicAddress struct {
	AddressLine *string  `json:"address_line"`
	Subdistrict *string  `json:"subdistrict"`
	District    *string  `json:"district"`
	Province    *string  `json:"province"`
	PostalCode  *string  `json:"postal_code"`
	Latitude    *float64 `json:"latitude"`
	Longitude   *float64 `json:"longitude"`
}

type TenantOpeningHour struct {
	TenantID  int32   `json:"-" gorm:"primaryKey;autoIncrement:false"`
	DayOfWeek int16   `json:"day_of_week" gorm:"primaryKey;autoIncrement:false"`
	OpenTime  *string `json:"open_time" gorm:"type:time"`
	CloseTime *string `json:"close_time" gorm:"type:time"`
	IsOpen    *bool   `json:"is_open" gorm:"not null"`
}

// IDs seeded by migration 000002.
const (
	RoleSuperAdmin  int32 = 1
	RoleClinicAdmin int32 = 2
	RoleStaff       int32 = 3
	RoleDoctor      int32 = 4
	RolePatient     int32 = 5
)

type Role struct {
	ID       int32  `json:"id" gorm:"primaryKey;autoIncrement"`
	RoleName string `json:"role_name" gorm:"not null;unique"`
	Timestamps
}

type TenantMember struct {
	FirstName   *string   `json:"first_name"`
	LastName    *string   `json:"last_name"`
	PhoneNumber *string   `json:"phone_number"`
	IsActive    bool      `json:"is_active" gorm:"default:true"`
	ID          int32     `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID    int32     `json:"tenant_id" gorm:"not null;uniqueIndex:tenant_member"`
	UserID      string    `json:"user_id" gorm:"type:uuid;not null;uniqueIndex:tenant_member"`
	RoleID      int32     `json:"role_id" gorm:"not null"`
	CreatedAt   time.Time `json:"created_at" gorm:"->;default:now()"`
}
