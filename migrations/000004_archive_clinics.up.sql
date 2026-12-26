ALTER TABLE public.tenants
    ADD COLUMN deleted_at TIMESTAMPTZ,
    ADD COLUMN deleted_by UUID REFERENCES public.users(id),
    ADD CONSTRAINT tenants_archive_state CHECK (
        (deleted_at IS NULL AND deleted_by IS NULL)
        OR (deleted_at IS NOT NULL AND deleted_by IS NOT NULL AND NOT is_active)
    );
