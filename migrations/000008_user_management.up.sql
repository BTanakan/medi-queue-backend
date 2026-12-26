ALTER TABLE public.tenant_members
    ADD COLUMN first_name TEXT,
    ADD COLUMN last_name TEXT,
    ADD COLUMN phone_number TEXT,
    ADD COLUMN is_active BOOLEAN NOT NULL DEFAULT true;
