package models

import "time"

type User struct {
	ID        string    `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	Auth0Sub  string    `json:"auth0_sub" gorm:"column:auth0_sub;not null;unique"`
	Email     *string   `json:"email"`
	FirstName *string   `json:"first_name"`
	LastName  *string   `json:"last_name"`
	RoleID    *int32    `json:"role_id" gorm:"type:integer"`
	CreatedAt time.Time `json:"created_at" gorm:"->;default:now()"`
	UpdatedAt time.Time `json:"updated_at" gorm:"->;default:now()"`
}
