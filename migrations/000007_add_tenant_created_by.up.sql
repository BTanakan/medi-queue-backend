ALTER TABLE public.tenants ADD COLUMN created_by UUID REFERENCES public.users(id) ON DELETE SET NULL;
