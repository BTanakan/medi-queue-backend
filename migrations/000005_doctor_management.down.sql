-- The old schema requires one linked account per doctor globally.
ALTER TABLE public.doctors ALTER COLUMN user_id SET NOT NULL,
    ADD CONSTRAINT doctors_user_id_key UNIQUE (user_id);
DROP TABLE public.doctor_breaks, public.doctor_specialties, public.specialties;
ALTER TABLE public.doctor_schedules DROP CONSTRAINT valid_shift;
ALTER TABLE public.doctor_holidays DROP COLUMN holiday_type;
ALTER TABLE public.doctors
    DROP CONSTRAINT doctors_tenant_id_user_id_key,
    DROP COLUMN doctor_code, DROP COLUMN title, DROP COLUMN first_name, DROP COLUMN last_name,
    DROP COLUMN nickname, DROP COLUMN license_number, DROP COLUMN phone_number, DROP COLUMN email,
    DROP COLUMN profile_image_url, DROP COLUMN bio, DROP COLUMN consultation_fee,
    DROP COLUMN is_active, DROP COLUMN deleted_at, DROP COLUMN deleted_by;
