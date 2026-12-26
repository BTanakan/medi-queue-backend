LOCK TABLE public.users IN ACCESS EXCLUSIVE MODE;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.users WHERE role_id IS NOT NULL) THEN
        RAISE EXCEPTION 'Remove platform role assignments before reverting to UUID role IDs';
    END IF;
END;
$$;

ALTER TABLE public.users
    DROP CONSTRAINT users_role_fk,
    DROP CONSTRAINT users_platform_role,
    ALTER COLUMN role_id TYPE UUID USING NULL::uuid;

DROP TABLE public.doctor_holidays, public.doctor_schedules, public.appointments;
DROP TABLE public.patients, public.doctors, public.user_details, public.tenant_members;
DROP TABLE public.tenants, public.roles;
DROP FUNCTION public.medi_set_updated_at();
