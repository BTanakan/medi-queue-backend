CREATE TABLE public.roles (
    id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    role_name VARCHAR NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- Reserve ID 1 for the only platform-wide role.
    CONSTRAINT roles_platform_role CHECK ((id = 1) = (role_name = 'Super Admin'))
);

INSERT INTO public.roles (role_name) VALUES
    ('Super Admin'),
    ('Clinic Admin'),
    ('Staff / Receptionist'),
    ('Doctor / Dentist'),
    ('Patient');

-- Version 1 had no role catalog. Never silently discard a legacy UUID.
LOCK TABLE public.users IN ACCESS EXCLUSIVE MODE;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.users WHERE role_id IS NOT NULL) THEN
        RAISE EXCEPTION 'Map existing users.role_id UUIDs before migrating';
    END IF;
END;
$$;

ALTER TABLE public.users
    ALTER COLUMN role_id TYPE INTEGER USING NULL::integer,
    ADD CONSTRAINT users_role_fk FOREIGN KEY (role_id) REFERENCES public.roles(id),
    ADD CONSTRAINT users_platform_role CHECK (role_id = 1);

CREATE TABLE public.tenants (
    id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_name VARCHAR NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE public.tenant_members (
    id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id INTEGER NOT NULL REFERENCES public.tenants(id),
    user_id UUID NOT NULL REFERENCES public.users(id),
    role_id INTEGER NOT NULL REFERENCES public.roles(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, user_id),
    CONSTRAINT tenant_members_clinic_role CHECK (role_id <> 1)
);
CREATE INDEX tenant_members_user_idx ON public.tenant_members (user_id);

CREATE TABLE public.user_details (
    id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id UUID NOT NULL UNIQUE REFERENCES public.users(id),
    first_name VARCHAR,
    last_name VARCHAR,
    phone_number VARCHAR,
    date_of_birth DATE,
    gender VARCHAR,
    profile_image_url VARCHAR,
    address VARCHAR,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE public.doctors (
    id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id UUID NOT NULL UNIQUE REFERENCES public.users(id),
    tenant_id INTEGER NOT NULL REFERENCES public.tenants(id),
    specialty VARCHAR,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);

CREATE TABLE public.patients (
    id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id INTEGER NOT NULL REFERENCES public.tenants(id),
    user_id UUID REFERENCES public.users(id),
    hn VARCHAR NOT NULL,
    first_name VARCHAR NOT NULL,
    last_name VARCHAR NOT NULL,
    phone_number VARCHAR,
    date_of_birth DATE,
    gender VARCHAR,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, hn)
);
CREATE INDEX patients_user_idx ON public.patients (user_id);

CREATE TABLE public.appointments (
    id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id INTEGER NOT NULL REFERENCES public.tenants(id),
    user_id UUID NOT NULL REFERENCES public.users(id),
    doctor_id INTEGER NOT NULL,
    start_at TIMESTAMPTZ NOT NULL,
    end_at TIMESTAMPTZ NOT NULL,
    status VARCHAR NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, doctor_id) REFERENCES public.doctors(tenant_id, id),
    CHECK (end_at > start_at)
);
CREATE INDEX appointments_doctor_idx ON public.appointments (tenant_id, doctor_id, start_at);
CREATE INDEX appointments_user_idx ON public.appointments (user_id, start_at);

CREATE TABLE public.doctor_schedules (
    id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    doctor_id INTEGER NOT NULL REFERENCES public.doctors(id),
    day_of_week INTEGER NOT NULL,
    start_time TIME NOT NULL,
    end_time TIME NOT NULL,
    slot_duration INTEGER NOT NULL CHECK (slot_duration > 0),
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX doctor_schedules_day_idx ON public.doctor_schedules (doctor_id, day_of_week);

CREATE TABLE public.doctor_holidays (
    id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    doctor_id INTEGER NOT NULL REFERENCES public.doctors(id),
    start_at TIMESTAMPTZ NOT NULL,
    end_at TIMESTAMPTZ NOT NULL,
    reason VARCHAR,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (end_at > start_at)
);
CREATE INDEX doctor_holidays_start_idx ON public.doctor_holidays (doctor_id, start_at);

CREATE FUNCTION public.medi_set_updated_at() RETURNS trigger
LANGUAGE plpgsql SET search_path = '' AS $$
BEGIN
    NEW.updated_at := statement_timestamp();
    RETURN NEW;
END;
$$;

DO $$
DECLARE
    tbl TEXT;
BEGIN
    FOREACH tbl IN ARRAY ARRAY[
        'roles', 'tenants', 'tenant_members', 'user_details', 'doctors',
        'patients', 'appointments', 'doctor_schedules', 'doctor_holidays'
    ] LOOP
        EXECUTE format('ALTER TABLE public.%I ENABLE ROW LEVEL SECURITY', tbl);
        EXECUTE format('REVOKE ALL ON public.%I FROM anon, authenticated', tbl);
        IF tbl <> 'tenant_members' THEN
            EXECUTE format('CREATE TRIGGER set_updated_at BEFORE UPDATE ON public.%I
                FOR EACH ROW EXECUTE FUNCTION public.medi_set_updated_at()', tbl);
        END IF;
    END LOOP;
END;
$$;
