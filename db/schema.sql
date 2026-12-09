BEGIN;
CREATE SCHEMA IF NOT EXISTS ai_okr_barging;
SET LOCAL search_path = ai_okr_barging, pg_catalog;

-- Copy metadata only, with independent sequences for legacy SERIAL defaults.
DO $$
DECLARE
    names text[] := ARRAY['vessel_owner_profiles','vessel_profiles','vessel_daily_logs','port_profiles',
        'shipment_legs','shipment_legs_items','daily_logs','daily_log_items','downtimes',
        'purchase_orders','purchase_order_items','sounding_reports'];
    t text;
    fk record;
    definition text;
BEGIN
    FOREACH t IN ARRAY names LOOP
        IF to_regclass(format('ai_okr_barging.%I',t)) IS NULL THEN
            EXECUTE format('CREATE TABLE %I (LIKE public.%I INCLUDING ALL)',t,t);
            IF pg_get_serial_sequence(format('public.%I',t),'id') IS NOT NULL AND
               (SELECT attidentity='' FROM pg_attribute WHERE attrelid=to_regclass(format('public.%I',t)) AND attname='id') THEN
                EXECUTE format('CREATE SEQUENCE %I OWNED BY %I.id',t||'_demo_seq',t);
                EXECUTE format('ALTER TABLE %I ALTER COLUMN id SET DEFAULT nextval(%L)',t,'ai_okr_barging.'||t||'_demo_seq');
            END IF;
        END IF;
    END LOOP;
    FOR fk IN SELECT c.conname, src.relname AS src, dst.relname AS dst, pg_get_constraintdef(c.oid) AS def
        FROM pg_constraint c JOIN pg_class src ON src.oid=c.conrelid JOIN pg_class dst ON dst.oid=c.confrelid
        WHERE c.connamespace='public'::regnamespace AND c.contype='f' AND src.relname=ANY(names)
    LOOP
        IF NOT EXISTS (SELECT FROM pg_constraint WHERE conrelid=to_regclass(format('ai_okr_barging.%I',fk.src)) AND conname=fk.conname) THEN
            definition:=fk.def;
            IF fk.dst=ANY(names) THEN
                definition:=replace(definition,'REFERENCES public.','REFERENCES ai_okr_barging.');
            END IF;
            EXECUTE format('ALTER TABLE %I ADD CONSTRAINT %I %s',fk.src,fk.conname,definition);
        END IF;
    END LOOP;
END $$;

CREATE TABLE IF NOT EXISTS leg_assumptions (
    shipment_leg_item_id bigint PRIMARY KEY REFERENCES shipment_legs_items(id),
    scenario_code text UNIQUE NOT NULL,
    load_state text NOT NULL CHECK(load_state IN ('Ballast','Laden')),
    reserve_l numeric NOT NULL CHECK(reserve_l>0),
    eta_to_refuel_h numeric CHECK(eta_to_refuel_h>=0),
    po_lead_h numeric NOT NULL CHECK(po_lead_h>=0),
    transfer_lead_h numeric NOT NULL CHECK(transfer_lead_h>=0)
);
COMMIT;
