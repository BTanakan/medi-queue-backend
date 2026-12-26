ALTER TABLE public.doctors
    DROP CONSTRAINT doctors_user_id_key,
    ALTER COLUMN user_id DROP NOT NULL,
    ADD COLUMN doctor_code TEXT,
    ADD COLUMN title TEXT,
    ADD COLUMN first_name TEXT,
    ADD COLUMN last_name TEXT,
    ADD COLUMN nickname TEXT,
    ADD COLUMN license_number TEXT,
    ADD COLUMN phone_number TEXT,
    ADD COLUMN email TEXT,
    ADD COLUMN profile_image_url TEXT,
    ADD COLUMN bio TEXT,
    ADD COLUMN consultation_fee NUMERIC(10,2) CHECK (consultation_fee >= 0),
    ADD COLUMN is_active BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN deleted_at TIMESTAMPTZ,
    ADD COLUMN deleted_by UUID REFERENCES public.users(id),
    ADD UNIQUE (tenant_id, user_id),
    ADD UNIQUE (tenant_id, license_number);

-- Preserve existing profiles and the original free-text specialty on upgrade.
UPDATE public.doctors d SET doctor_code = 'DOC-' || d.id,
    first_name = coalesce(u.first_name, ''), last_name = coalesce(u.last_name, '')
FROM public.users u WHERE d.user_id = u.id;
ALTER TABLE public.doctors
    ALTER COLUMN doctor_code SET NOT NULL,
    ALTER COLUMN first_name SET NOT NULL,
    ALTER COLUMN last_name SET NOT NULL;
CREATE UNIQUE INDEX doctors_code_key ON public.doctors (tenant_id, lower(doctor_code));

CREATE TABLE public.specialties (
    id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    specialty_code TEXT NOT NULL UNIQUE,
    name_th TEXT NOT NULL,
    name_en TEXT,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TRIGGER set_updated_at BEFORE UPDATE ON public.specialties
    FOR EACH ROW EXECUTE FUNCTION public.medi_set_updated_at();
INSERT INTO public.specialties (specialty_code, name_th, name_en) VALUES
    ('GENERAL','เวชปฏิบัติทั่วไป','General Practice'),
    ('INTERNAL','อายุรกรรม','Internal Medicine'),
    ('PEDIATRICS','กุมารเวชกรรม','Pediatrics'),
    ('DERMATOLOGY','ตจวิทยา','Dermatology'),
    ('ORTHOPEDICS','ศัลยกรรมกระดูกและข้อ','Orthopedics'),
    ('DENTISTRY','ทันตกรรมทั่วไป','General Dentistry'),
    ('ORTHODONTICS','ทันตกรรมจัดฟัน','Orthodontics'),
    ('ENDODONTICS','ทันตกรรมรักษารากฟัน','Endodontics'),
    ('CARDIOLOGY','อายุรศาสตร์โรคหัวใจ','Cardiology'),
    ('OPHTHALMOLOGY','จักษุวิทยา','Ophthalmology');

CREATE TABLE public.doctor_specialties (
    doctor_id INTEGER NOT NULL REFERENCES public.doctors(id) ON DELETE CASCADE,
    specialty_id INTEGER NOT NULL REFERENCES public.specialties(id),
    is_primary BOOLEAN NOT NULL DEFAULT false,
    PRIMARY KEY (doctor_id, specialty_id)
);
CREATE UNIQUE INDEX doctor_one_primary ON public.doctor_specialties(doctor_id) WHERE is_primary;

ALTER TABLE public.doctor_schedules
    ADD CONSTRAINT valid_shift CHECK (day_of_week BETWEEN 1 AND 7 AND start_time < end_time);
CREATE TABLE public.doctor_breaks (
    id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    schedule_id INTEGER NOT NULL REFERENCES public.doctor_schedules(id) ON DELETE CASCADE,
    start_time TIME NOT NULL,
    end_time TIME NOT NULL,
    reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (start_time < end_time)
);
CREATE INDEX doctor_breaks_schedule_idx ON public.doctor_breaks(schedule_id, start_time);
CREATE TRIGGER set_updated_at BEFORE UPDATE ON public.doctor_breaks
    FOR EACH ROW EXECUTE FUNCTION public.medi_set_updated_at();

ALTER TABLE public.doctor_holidays ADD COLUMN holiday_type TEXT NOT NULL DEFAULT 'other'
    CHECK (holiday_type IN ('vacation','sick_leave','personal_leave','training','other'));

ALTER TABLE public.specialties ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.doctor_specialties ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.doctor_breaks ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON public.specialties, public.doctor_specialties, public.doctor_breaks FROM anon, authenticated;
