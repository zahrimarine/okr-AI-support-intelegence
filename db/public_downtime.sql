-- Three visible, valid downtime examples in trip 28 of the registered fixture.
-- The surrounding seed transaction checks locality and holds an advisory lock.
WITH logs AS (
 SELECT r.vessel_id,r.shipment_leg_id,i.id,i.datetime,i.duration,
 row_number() OVER(PARTITION BY i.shipment_leg_item_id ORDER BY i.datetime,i.id) k
 FROM ai_okr_public_trips r JOIN daily_logs d ON d.shipment_leg_id=r.shipment_leg_id
 JOIN daily_log_items i ON i.daily_logs_id=d.id
 WHERE r.run_name='route-history-v1' AND r.trip_index=28
 AND i.tags @> ARRAY['AI-OKR-SIM']::varchar[] AND i.deleted_at IS NULL
), candidates AS (
 SELECT l.*,row_number() OVER(PARTITION BY vessel_id ORDER BY duration DESC,id) rank
 FROM logs l WHERE k>1 AND duration>=interval '4 hours'
 AND NOT EXISTS(SELECT FROM downtimes dt WHERE dt.daily_log_item_id=l.id
   AND dt.deleted_at IS NULL AND dt.activity NOT LIKE 'OKR downtime demo%')
)
INSERT INTO downtimes(ksuid,daily_log_item_id,activity,from_datetime,to_datetime,sequence_number,created_at,updated_at)
SELECT ksuid(),id,'OKR downtime demo - '||CASE vessel_id
 WHEN 317 THEN 'Menunggu pasang' WHEN 320 THEN 'Pemeriksaan mesin'
 ELSE 'Menunggu antrean alur' END,
 datetime-least(interval '6 hours',duration*.6),datetime,1,datetime,datetime
FROM candidates c WHERE rank=1 AND NOT EXISTS(SELECT FROM downtimes dt
 WHERE dt.daily_log_item_id=c.id AND dt.activity LIKE 'OKR downtime demo%' AND dt.deleted_at IS NULL);

DO $$ BEGIN
 IF (SELECT count(*) FROM downtimes dt JOIN daily_log_items i ON i.id=dt.daily_log_item_id
 JOIN daily_logs d ON d.id=i.daily_logs_id JOIN ai_okr_public_trips r ON r.shipment_leg_id=d.shipment_leg_id
 WHERE run_name='route-history-v1' AND trip_index=28 AND activity LIKE 'OKR downtime demo%' AND dt.deleted_at IS NULL)<>3
 THEN RAISE EXCEPTION 'Tiga contoh downtime belum lengkap'; END IF;
END $$;
