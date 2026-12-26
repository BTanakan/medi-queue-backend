ALTER TABLE public.tenants
    ADD COLUMN clinic_code TEXT,
    ADD COLUMN clinic_type TEXT,
    ADD COLUMN license_number TEXT,
    ADD COLUMN description TEXT,
    ADD COLUMN phone_number TEXT,
    ADD COLUMN email TEXT,
    ADD COLUMN logo_url TEXT,
    ADD COLUMN address_line TEXT,
    ADD COLUMN subdistrict TEXT,
    ADD COLUMN district TEXT,
    ADD COLUMN province TEXT,
    ADD COLUMN postal_code TEXT,
    ADD COLUMN latitude DOUBLE PRECISION CHECK (latitude BETWEEN -90 AND 90),
    ADD COLUMN longitude DOUBLE PRECISION CHECK (longitude BETWEEN -180 AND 180),
    ADD COLUMN timezone TEXT NOT NULL DEFAULT 'Asia/Bangkok',
    ADD COLUMN is_active BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN note TEXT;

CREATE UNIQUE INDEX tenants_clinic_code_key ON public.tenants (lower(clinic_code));

CREATE TABLE public.tenant_opening_hours (
    tenant_id INTEGER NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
    day_of_week SMALLINT NOT NULL CHECK (day_of_week BETWEEN 1 AND 7),
    open_time TIME,
    close_time TIME,
    is_open BOOLEAN NOT NULL,
    PRIMARY KEY (tenant_id, day_of_week),
    CHECK (
        (is_open AND open_time IS NOT NULL AND close_time IS NOT NULL AND open_time < close_time)
        OR (NOT is_open AND open_time IS NULL AND close_time IS NULL)
    )
);
ALTER TABLE public.tenant_opening_hours ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON public.tenant_opening_hours FROM anon, authenticated;
