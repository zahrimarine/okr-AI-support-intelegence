-- Included inside public_seed.sql's local-only, advisory-locked transaction.
-- Only the registered fixture and its explicitly tagged business records are writable.
CREATE TEMP TABLE fuel_plan ON COMMIT DROP AS
WITH base AS (
 SELECT i.id,i.datetime,i.sequence_number,r.vessel_id,r.trip_index,r.shipment_leg_id,j.id leg,
   a.load_state,a.reserve_l,d.standard_ae_liter_per_hour standby,
   j.target_bbm_cons / (extract(epoch FROM j.target_duration)/3600) sailing,
   extract(epoch FROM j.target_duration)/3600 planned_h,
   extract(epoch FROM i.duration)/3600 hours,
   coalesce((SELECT sum(extract(epoch FROM x.to_datetime-x.from_datetime)/3600)
      FROM downtimes x WHERE x.daily_log_item_id=i.id AND x.deleted_at IS NULL),0) idle,
   EXISTS(SELECT FROM purchase_order_items pi JOIN purchase_orders po ON po.id=pi.purchase_order_id
     WHERE pi.daily_log_items_id=i.id AND po.tags @> ARRAY['AI-OKR-SIM'])
   OR EXISTS(SELECT FROM sounding_reports s WHERE s.daily_log_item_id=i.id
     AND s.sounding_type='Transfer In' AND s.tags @> ARRAY['AI-OKR-SIM']) receipt,
   EXISTS(SELECT FROM sounding_reports s WHERE s.daily_log_item_id=i.id
     AND s.sounding_type='Usage' AND s.tags @> ARRAY['AI-OKR-SIM']) usage_report
 FROM ai_okr_public_trips r JOIN daily_logs d ON d.shipment_leg_id=r.shipment_leg_id AND d.vessel_id=r.vessel_id
 JOIN daily_log_items i ON i.daily_logs_id=d.id JOIN shipment_legs_items j ON j.id=i.shipment_leg_item_id AND j.shipment_leg_id=r.shipment_leg_id
 JOIN ai_okr_public_legs a ON a.leg_item_id=j.id
 WHERE r.run_name='route-history-v1' AND i.tags @> ARRAY['AI-OKR-SIM']::varchar[]
), indexed AS (
 SELECT b.*,row_number() OVER(PARTITION BY leg ORDER BY datetime,id) k,
  min(leg) OVER(PARTITION BY shipment_leg_id) first_leg,
  extract(epoch FROM datetime-min(datetime) OVER(PARTITION BY leg))/3600 observed_h,
  sum(receipt::int) OVER(PARTITION BY vessel_id ORDER BY datetime,id) block
 FROM base b
), scenarios AS (
 SELECT x.*,CASE WHEN k=4 AND leg=first_leg AND trip_index=30
     THEN CASE vessel_id WHEN 317 THEN 1.42 WHEN 320 THEN 0.72 WHEN 390 THEN 1.35 END
     ELSE 1+(CASE load_state WHEN 'Laden' THEN .018 ELSE -.018 END)
       +((vessel_id*7+trip_index*11+sequence_number*17)%23-11)*.003 END multiplier,
   min(sequence_number) FILTER(WHERE usage_report AND k>1) OVER(PARTITION BY shipment_leg_id) first_usage
 FROM indexed x
), burns AS (
 SELECT s.*,round(CASE WHEN k=1 THEN hours*standby ELSE
   ((hours-idle)*sailing+idle*standby)*multiplier END,2) burn,
   vessel_id=320 AND trip_index=29 AND sequence_number=first_usage AS mismatched_usage
 FROM scenarios s
), balances AS (
 SELECT b.*,sum(burn) OVER(PARTITION BY vessel_id ORDER BY datetime,id) consumed
 FROM burns b
), blocks AS (
 SELECT b.*,coalesce(round(max(consumed) FILTER(WHERE receipt)
   OVER(PARTITION BY vessel_id,block),-2),0) topped_up
 FROM balances b
), requirements AS (
 SELECT b.*,greatest(0,planned_h-observed_h) * burn / hours AS remaining_burn,
   reserve_l+consumed-topped_up+greatest(0,planned_h-observed_h)*burn/hours AS required_opening
 FROM blocks b
), levels AS (
 SELECT r.*,ceil(greatest(max(required_opening) OVER(PARTITION BY vessel_id)*1.06,
   reserve_l*3.5)/100)*100 AS opening
 FROM requirements r
)
SELECT l.*,opening+topped_up-consumed AS rob,
 topped_up-lag(topped_up,1,0::numeric) OVER(PARTITION BY vessel_id ORDER BY datetime,id) AS received,
 0::numeric AS deferred FROM levels l;

-- One planned late bunker delivery. Defer part of a receipt to the next recorded
-- delivery. Select a feasible block with a unique tightest ETA and a positive ROB.
-- Both deliveries stay positive and only one snapshot crosses the reserve forecast.
WITH ranked AS (
 SELECT p.*,rob-reserve_l-remaining_burn AS headroom,
  row_number() OVER(PARTITION BY vessel_id,block ORDER BY rob-reserve_l-remaining_burn,id) pos
 FROM fuel_plan p WHERE k>1
), windows AS (
 SELECT vessel_id,block,min(headroom) first_margin,min(headroom) FILTER(WHERE pos=2) second_margin,
  max(trip_index) trip_index FROM ranked GROUP BY 1,2
), possible AS (
 SELECT w.*,ceil((first_margin+least(150,(second_margin-first_margin)/2))/10)*10 AS shift
 FROM windows w WHERE second_margin-first_margin>40 AND first_margin>0
), chosen AS (
 SELECT c.* FROM possible c
 WHERE EXISTS(SELECT FROM fuel_plan f WHERE f.vessel_id=c.vessel_id AND f.block=c.block+1)
 AND (SELECT max(received) FROM fuel_plan f WHERE f.vessel_id=c.vessel_id AND f.block=c.block)>c.shift+100
 AND (SELECT min(rob-reserve_l) FROM fuel_plan f WHERE f.vessel_id=c.vessel_id AND f.block=c.block)>c.shift
 ORDER BY trip_index DESC,vessel_id,block DESC LIMIT 1
)
UPDATE fuel_plan f SET deferred=c.shift FROM chosen c WHERE f.vessel_id=c.vessel_id AND f.block=c.block;

CREATE TEMP TABLE calibrated ON COMMIT DROP AS
SELECT id,round(rob-deferred,2) rob,burn,round(burn/hours,2) rate,
 received-deferred+lag(deferred,1,0::numeric) OVER(PARTITION BY vessel_id ORDER BY datetime,id) received,
 CASE WHEN mismatched_usage THEN round(burn*1.35,2) ELSE burn END reported_usage
FROM fuel_plan;
CREATE UNIQUE INDEX ON calibrated(id);

DO $$ BEGIN
 IF (SELECT count(*) FROM calibrated)<>(SELECT count(*) FROM daily_log_items i JOIN daily_logs d ON d.id=i.daily_logs_id
  JOIN ai_okr_public_trips t ON t.shipment_leg_id=d.shipment_leg_id WHERE run_name='route-history-v1')
 OR EXISTS(SELECT FROM calibrated WHERE rob<0 OR received<0 OR burn<=0)
 OR (SELECT count(*) FROM fuel_plan WHERE k>1 AND (multiplier<.85 OR multiplier>1.15))<>3
 OR (SELECT count(*) FROM fuel_plan WHERE mismatched_usage)<>1
 OR (SELECT count(*) FROM fuel_plan WHERE k>1 AND rob-deferred-reserve_l<=remaining_burn)<>1
 THEN RAISE EXCEPTION 'Profil simulasi atau jumlah skenario tidak sesuai'; END IF;
END $$;

UPDATE daily_log_items i SET bbm_cons=c.burn,vessel_bbm_avg_cons=c.rate,vessel_bbm_rob=c.rob,vessel_bbm_supply_trf=c.received
FROM calibrated c WHERE i.id=c.id AND (i.bbm_cons,i.vessel_bbm_avg_cons,i.vessel_bbm_rob,i.vessel_bbm_supply_trf)
 IS DISTINCT FROM (c.burn,c.rate,c.rob,c.received);
UPDATE sounding_reports s SET bbm_rob_quantity=c.rob,
 quantity_transferred=CASE WHEN s.sounding_type='Transfer In' THEN c.received ELSE s.quantity_transferred END,
 quantity_usage=CASE WHEN s.sounding_type='Usage' THEN c.reported_usage ELSE s.quantity_usage END
FROM calibrated c WHERE s.daily_log_item_id=c.id AND s.tags @> ARRAY['AI-OKR-SIM']
 AND (s.bbm_rob_quantity IS DISTINCT FROM c.rob OR (s.sounding_type='Transfer In' AND s.quantity_transferred IS DISTINCT FROM c.received)
 OR (s.sounding_type='Usage' AND s.quantity_usage IS DISTINCT FROM c.reported_usage));
UPDATE purchase_order_items pi SET quantity=c.received,actual_quantity=c.received,bbm_rob_before=c.rob-c.received,bbm_rob_after=c.rob
FROM calibrated c,purchase_orders po WHERE pi.daily_log_items_id=c.id AND po.id=pi.purchase_order_id
 AND po.tags @> ARRAY['AI-OKR-SIM'] AND (pi.quantity,pi.actual_quantity,pi.bbm_rob_before,pi.bbm_rob_after)
 IS DISTINCT FROM (c.received,c.received,c.rob-c.received,c.rob);
UPDATE purchase_orders po SET quantity=p.total,total_quantity_vessel=p.total
FROM (SELECT pi.purchase_order_id,sum(pi.quantity) total FROM purchase_order_items pi
 JOIN calibrated c ON c.id=pi.daily_log_items_id GROUP BY 1) p
WHERE po.id=p.purchase_order_id AND po.tags @> ARRAY['AI-OKR-SIM']
 AND (po.quantity,po.total_quantity_vessel) IS DISTINCT FROM (p.total,p.total);
