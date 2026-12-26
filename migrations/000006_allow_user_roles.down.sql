-- Refuse rollback if it would require clearing existing role assignments.
ALTER TABLE public.users ADD CONSTRAINT users_platform_role CHECK (role_id = 1);
