package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"medi-queue-backend/internal/database"

	"github.com/joho/godotenv"
)

func TestClinicMigration(t *testing.T) {
	if os.Getenv("TEST_POSTGRES") != "1" {
		t.Skip("set TEST_POSTGRES=1 to test migrations in a temporary schema")
	}
	_ = godotenv.Load("../../.env.local")
	_ = godotenv.Load("../../.env")
	db, err := database.Open(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	// Redirect the migration's qualified names, including its trigger SQL.
	schema := fmt.Sprintf("clinic_test_%d", time.Now().UnixNano())
	exec := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(strings.ReplaceAll(sql, "public.", schema+".")); err != nil {
			t.Fatal(err)
		}
	}
	apply := func(file string) {
		t.Helper()
		sql, err := os.ReadFile("../../migrations/" + file + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		exec(string(sql))
	}
	exec("CREATE SCHEMA " + schema + "; SET LOCAL search_path = " + schema + ", pg_catalog")
	apply("000001_create_users.up")
	exec("INSERT INTO users (auth0_sub) VALUES ('test|doctor')")
	apply("000002_create_clinic_tables.up")
	exec(`
		INSERT INTO tenants (tenant_name) VALUES ('A'), ('B');
		INSERT INTO tenant_members (tenant_id, user_id, role_id)
		    SELECT 1, id, 4 FROM users UNION ALL SELECT 2, id, 5 FROM users;
		INSERT INTO user_details (user_id) SELECT id FROM users;
		INSERT INTO doctors (tenant_id, user_id) SELECT 1, id FROM users;
		INSERT INTO patients (tenant_id, hn, first_name, last_name)
		    VALUES (1, 'HN1', 'Test', 'A'), (2, 'HN1', 'Test', 'B');
		INSERT INTO appointments (tenant_id, user_id, doctor_id, start_at, end_at, status)
		    SELECT 1, id, 1, now(), now() + interval '1 hour', 'booked' FROM users;
		INSERT INTO doctor_schedules (doctor_id, day_of_week, start_time, end_time, slot_duration)
		    VALUES (1, 1, '09:00', '17:00', 30);
		INSERT INTO doctor_holidays (doctor_id, start_at, end_at)
		    VALUES (1, now(), now() + interval '1 day');
		UPDATE users SET role_id = 1;
		UPDATE users SET role_id = NULL;
		DO $$
		BEGIN
		    IF (SELECT count(*) FROM roles) <> 5 OR (SELECT count(*) FROM tenant_members) <> 2 THEN
		        RAISE EXCEPTION 'Missing role or membership';
		    END IF;
		    BEGIN
		        UPDATE users SET role_id = 2;
		        RAISE EXCEPTION 'Accepted clinic role at platform level';
		    EXCEPTION WHEN check_violation THEN NULL;
		    END;
		    BEGIN
		        UPDATE tenant_members SET role_id = 1;
		        RAISE EXCEPTION 'Accepted platform role in clinic';
		    EXCEPTION WHEN check_violation THEN NULL;
		    END;
		    BEGIN
		        INSERT INTO tenant_members (tenant_id, user_id, role_id) SELECT 1, id, 3 FROM users;
		        RAISE EXCEPTION 'Accepted duplicate member';
		    EXCEPTION WHEN unique_violation THEN NULL;
		    END;
		    BEGIN
		        UPDATE patients SET tenant_id = 1 WHERE tenant_id = 2;
		        RAISE EXCEPTION 'Accepted duplicate HN';
		    EXCEPTION WHEN unique_violation THEN NULL;
		    END;
		    BEGIN
		        UPDATE appointments SET tenant_id = 2;
		        RAISE EXCEPTION 'Accepted doctor from another tenant';
		    EXCEPTION WHEN foreign_key_violation THEN NULL;
		    END;
		END;
		$$;`)
	apply("000003_clinic_profile.up")
	apply("000004_archive_clinics.up")
	apply("000005_doctor_management.up")
	apply("000006_allow_user_roles.up")
	exec(`
		DO $$
		DECLARE role_num integer;
		BEGIN
		    FOR role_num IN 1..5 LOOP
		        UPDATE users SET role_id = role_num;
		    END LOOP;
		    BEGIN
		        UPDATE users SET role_id = -1;
		        RAISE EXCEPTION 'Accepted unknown role';
		    EXCEPTION WHEN foreign_key_violation THEN NULL;
		    END;
		    UPDATE users SET role_id = NULL;
		END $$;
	`)
	apply("000007_add_tenant_created_by.up")
	apply("000008_user_management.up")
	apply("000008_user_management.down")
	apply("000007_add_tenant_created_by.down")
	apply("000006_allow_user_roles.down")
	exec(`
		DO $$
		BEGIN
		    UPDATE users SET role_id = 2;
		    RAISE EXCEPTION 'Rollback did not restore users_platform_role';
		EXCEPTION WHEN check_violation THEN NULL;
		END $$;
	`)
	apply("000005_doctor_management.down")
	apply("000004_archive_clinics.down")
	exec("INSERT INTO tenant_opening_hours (tenant_id, day_of_week, is_open) VALUES (1, 7, false)")
	apply("000003_clinic_profile.down")
	apply("000002_create_clinic_tables.down")
	var restored bool
	err = tx.QueryRow("SELECT pg_typeof(role_id) = 'uuid'::regtype FROM users WHERE auth0_sub = 'test|doctor'").Scan(&restored)
	if err != nil || !restored {
		t.Fatalf("failed to restore original user and UUID column: %v", err)
	}
}
