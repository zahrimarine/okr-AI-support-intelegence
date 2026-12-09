\set ON_ERROR_STOP on
WITH trip_shape AS (
 SELECT r.vessel_id,r.shipment_leg_id,count(distinct j.id) legs,count(distinct i.id) items,count(distinct d.id) headers
 FROM public.ai_okr_public_trips r LEFT JOIN public.shipment_legs_items j ON j.shipment_leg_id=r.shipment_leg_id
 LEFT JOIN public.daily_logs d ON d.shipment_leg_id=r.shipment_leg_id LEFT JOIN public.daily_log_items i ON i.daily_logs_id=d.id AND i.shipment_leg_item_id=j.id
 GROUP BY 1,2
)
SELECT vessel_id,count(*) trips,sum(legs) leg_items,sum(items) log_items,min(items) min_items,max(items) max_items,bool_and(headers=1 AND legs BETWEEN 2 AND 5 AND items BETWEEN 20 AND 50) valid FROM trip_shape GROUP BY 1 ORDER BY 1;
DO $check$
BEGIN
 IF EXISTS(SELECT 1 FROM public.ai_okr_public_trips r WHERE (SELECT count(*) FROM public.daily_logs d WHERE d.shipment_leg_id=r.shipment_leg_id)<>1 OR (SELECT count(*) FROM public.shipment_legs_items j WHERE j.shipment_leg_id=r.shipment_leg_id) NOT BETWEEN 2 AND 5 OR (SELECT count(*) FROM public.daily_logs d JOIN public.daily_log_items i ON i.daily_logs_id=d.id WHERE d.shipment_leg_id=r.shipment_leg_id) NOT BETWEEN 20 AND 50) THEN RAISE EXCEPTION 'Struktur trip simulasi tidak valid'; END IF;
 IF EXISTS(SELECT FROM (
  SELECT i.*,lag(i.vessel_bbm_rob) OVER(PARTITION BY r.vessel_id ORDER BY i.datetime,i.id) prev
  FROM public.ai_okr_public_trips r JOIN public.daily_logs d ON d.shipment_leg_id=r.shipment_leg_id JOIN public.daily_log_items i ON i.daily_logs_id=d.id
 ) l JOIN public.shipment_legs_items j ON j.id=l.shipment_leg_item_id JOIN public.daily_logs d ON d.id=l.daily_logs_id
 WHERE j.shipment_leg_id<>d.shipment_leg_id OR j.from_port_id IS NULL OR j.to_port_id IS NULL OR l.vessel_bbm_rob<0 OR abs(l.prev+coalesce((select sum(actual_quantity) from public.purchase_order_items where daily_log_items_id=l.id),0)+coalesce((select sum(quantity_transferred) from public.sounding_reports where daily_log_item_id=l.id and sounding_type='Transfer In'),0)-l.bbm_cons-l.vessel_bbm_rob)>.01
 OR EXISTS(select from unnest(l.shipment_ids) sid left join public.shipments s on s.id=sid where s.id is null or s.vessel_profile_id<>d.vessel_id or s.port_of_loading_id<>j.from_port_id or s.port_of_discharge_id<>j.to_port_id)
 OR EXISTS(select from public.downtimes x where x.daily_log_item_id=l.id and (x.from_datetime<l.datetime-l.duration or x.to_datetime>l.datetime or x.from_datetime>=x.to_datetime))) THEN RAISE EXCEPTION 'Relasi, saldo BBM, atau downtime tidak valid'; END IF;
END $check$;
