CREATE TABLE IF NOT EXISTS public.barito_verification (
 feedback_id bigint PRIMARY KEY REFERENCES public.barito_feedback(id) ON DELETE CASCADE,
 finding_key text NOT NULL, finding_type text NOT NULL,
 route text NOT NULL, vessel_id bigint NOT NULL,
 date_from date, date_until date,
 CHECK ((date_from IS NULL) = (date_until IS NULL)),
 CHECK (date_from <= date_until)
);
