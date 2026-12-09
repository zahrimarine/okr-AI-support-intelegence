-- Run after loading the demo into the local Barging database.
BEGIN READ ONLY;
DO $$
DECLARE t text; different boolean;
BEGIN
    FOREACH t IN ARRAY ARRAY['vessel_owner_profiles','vessel_profiles','port_profiles','vessel_daily_logs',
        'shipment_legs','shipment_legs_items','daily_logs','daily_log_items','downtimes',
        'purchase_orders','purchase_order_items','sounding_reports'] LOOP
        WITH columns AS (
            SELECT n.nspname, a.attnum, a.attname, a.atttypid, a.atttypmod, a.attnotnull,a.attidentity
            FROM pg_attribute a JOIN pg_class c ON a.attrelid=c.oid JOIN pg_namespace n ON n.oid=c.relnamespace
            WHERE c.relname=t AND n.nspname IN ('public','ai_okr_barging') AND a.attnum>0 AND NOT a.attisdropped
        ), projection AS (
            SELECT nspname,jsonb_agg(to_jsonb(columns)-'nspname'-'attnum' ORDER BY attnum) AS cols FROM columns GROUP BY nspname
        )
        SELECT count(*)<>2 OR count(DISTINCT cols)<>1 INTO different FROM projection;
        IF different THEN RAISE EXCEPTION 'Column signature mismatch for %',t; END IF;
        IF EXISTS (
            SELECT FROM pg_constraint src
            JOIN pg_class source_target ON source_target.oid=src.confrelid
            LEFT JOIN pg_constraint demo ON demo.conrelid=to_regclass(format('ai_okr_barging.%I',t))
                 AND demo.conname=src.conname AND demo.contype='f'
            WHERE src.conrelid=to_regclass(format('public.%I',t)) AND src.contype='f'
              AND (demo.oid IS NULL OR demo.conkey IS DISTINCT FROM src.conkey OR demo.confkey IS DISTINCT FROM src.confkey
                   OR demo.confrelid IS DISTINCT FROM coalesce(to_regclass(format('ai_okr_barging.%I',source_target.relname)),src.confrelid))
        ) THEN RAISE EXCEPTION 'Foreign key mismatch for %',t; END IF;
    END LOOP;
    IF EXISTS (SELECT FROM ai_okr_barging.daily_log_items l JOIN ai_okr_barging.daily_logs d ON d.id=l.daily_logs_id
               JOIN ai_okr_barging.shipment_legs_items i ON i.id=l.shipment_leg_item_id
               WHERE i.shipment_leg_id IS DISTINCT FROM d.shipment_leg_id)
        THEN RAISE EXCEPTION 'Inconsistent trip parent'; END IF;
    IF EXISTS (SELECT FROM ai_okr_barging.sounding_reports s LEFT JOIN ai_okr_barging.daily_log_items l ON s.daily_log_item_id=l.id
               WHERE l.id IS NULL) THEN RAISE EXCEPTION 'Orphan sounding'; END IF;
    IF (SELECT count(*) FROM ai_okr_barging.leg_assumptions WHERE scenario_code ~ '^L[0-9]+$') < 18
        THEN RAISE EXCEPTION 'Incomplete demo cases'; END IF;
END $$;
SELECT (SELECT count(*) FROM ai_okr_barging.vessel_profiles) AS vessels,
       (SELECT count(*) FROM ai_okr_barging.shipment_legs) AS trips,
       (SELECT count(*) FROM ai_okr_barging.shipment_legs_items) AS leg_items,
       (SELECT count(*) FROM ai_okr_barging.daily_logs) AS daily_logs,
       (SELECT count(*) FROM ai_okr_barging.daily_log_items) AS log_items,
       (SELECT count(*) FROM ai_okr_barging.downtimes) AS downtimes;
COMMIT;
