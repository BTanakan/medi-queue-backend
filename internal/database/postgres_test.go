package database

import (
	"strings"
	"testing"
)

func TestOpenInvalidURL(t *testing.T) {
	db, err := Open("postgresql://postgres:secret@localhost:invalid/postgres")
	if db != nil || err == nil {
		t.Fatal("expected an invalid port to prevent opening the database")
	}
	if strings.Contains(err.Error(), "secret") {
		t.Fatal("connection error exposed the password")
	}
}
