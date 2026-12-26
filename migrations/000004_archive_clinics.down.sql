-- Version 3 does not filter archived clinics. Do not expose them on rollback.
LOCK TABLE public.tenants IN ACCESS EXCLUSIVE MODE;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.tenants WHERE deleted_at IS NOT NULL) THEN
        RAISE EXCEPTION 'Resolve archived clinics before reverting the archive migration';
    END IF;
END;
$$;
ALTER TABLE public.tenants
    DROP CONSTRAINT tenants_archive_state,
    DROP COLUMN deleted_by,
    DROP COLUMN deleted_at;
