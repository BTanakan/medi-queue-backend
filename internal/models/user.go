package models

import "time"

type User struct {
	ID        string  `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	Auth0Sub  string  `json:"auth0_sub" gorm:"column:auth0_sub;not null;unique"`
	Email     *string `json:"email"`
	FirstName *string `json:"first_name"`
	LastName  *string `json:"last_name"`
	RoleID    *int32  `json:"role_id" gorm:"type:integer"`
	Timestamps
}

type UserDetail struct {
	ID              int32      `json:"id" gorm:"primaryKey;autoIncrement"`
	UserID          string     `json:"user_id" gorm:"type:uuid;not null;unique"`
	FirstName       *string    `json:"first_name"`
	LastName        *string    `json:"last_name"`
	PhoneNumber     *string    `json:"phone_number"`
	DateOfBirth     *time.Time `json:"date_of_birth" gorm:"type:date"`
	Gender          *string    `json:"gender"`
	ProfileImageURL *string    `json:"profile_image_url"`
	Address         *string    `json:"address"`
	Timestamps
}
