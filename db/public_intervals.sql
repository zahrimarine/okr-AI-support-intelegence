WITH vessels AS (SELECT DISTINCT vessel_id FROM public.ai_okr_public_trips WHERE run_name='route-history-v1'),
logs AS MATERIALIZED (
 SELECT i.id,i.ksuid,i.daily_logs_id,i.shipment_leg_item_id,i.datetime,i.shipment_ids,i.vessel_bbm_rob,i.vessel_bbm_rob_mu,
   d.vessel_id,d.shipment_leg_id,d.standard_ae_liter_per_hour,
   lag(i.datetime) OVER seq previous_at,lag(i.vessel_bbm_rob) OVER seq previous_rob,lag(i.vessel_bbm_rob_mu) OVER seq previous_unit,
   min(i.datetime) OVER (PARTITION BY i.shipment_leg_item_id) first_at,
   lead(i.id) OVER seq IS NULL is_latest
 FROM public.daily_logs d JOIN vessels v ON v.vessel_id=d.vessel_id
 JOIN public.daily_log_items i ON i.daily_logs_id=d.id AND i.deleted_at IS NULL
 WHERE d.deleted_at IS NULL AND i.shipment_leg_item_id IS NOT NULL
 WINDOW seq AS (PARTITION BY i.shipment_leg_item_id ORDER BY i.datetime,i.sequence_number,i.id)
), periods AS (
 SELECT x.*,max(to_datetime) OVER(PARTITION BY daily_log_item_id ORDER BY from_datetime,x.id ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING) prior_end
 FROM public.downtimes x JOIN logs l ON l.id=x.daily_log_item_id WHERE x.deleted_at IS NULL
), downtime AS (
 SELECT l.id,sum(extract(epoch FROM to_datetime-from_datetime)/3600) hours,array_agg(activity ORDER BY from_datetime) reasons,
 bool_or(to_datetime<=from_datetime OR from_datetime<l.previous_at OR to_datetime>l.datetime OR from_datetime<prior_end) invalid
 FROM periods x JOIN logs l ON l.id=x.daily_log_item_id GROUP BY l.id
), orders AS (
 SELECT p.id po_id,l.shipment_leg_item_id leg,l.datetime linked_at,p.purchase_order_date ordered,p.status,i.actual_supply_date received,i.quantity,i.actual_quantity
 FROM public.purchase_order_items i JOIN public.purchase_orders p ON p.id=i.purchase_order_id JOIN logs l ON l.id=i.daily_log_items_id AND l.vessel_id=i.vessel_id
 WHERE p.purchase_order_type='Bunker' AND p.status IN ('Sent','Partially Delivered','Delivered','Completed')
), soundings AS (
 SELECT l.shipment_leg_item_id leg,l.datetime linked_at,s.sounding_date,s.sounding_type,s.quantity_transferred,s.quantity_transferred_mu,s.quantity_usage,s.quantity_usage_mu
 FROM public.sounding_reports s JOIN logs l ON l.id=s.daily_log_item_id AND l.vessel_id=s.vessel_id WHERE s.deleted_at IS NULL
), po AS (
 SELECT l.id,count(distinct p.po_id) orders,
 sum(p.actual_quantity) FILTER(WHERE p.received>l.previous_at AND p.received<=l.datetime) received,
 sum(greatest(0,p.quantity-CASE WHEN p.received<=l.datetime THEN coalesce(p.actual_quantity,0) ELSE 0 END)) FILTER(WHERE p.status IN('Sent','Partially Delivered')) pending
 FROM logs l JOIN orders p ON p.leg=l.shipment_leg_item_id AND p.linked_at<=l.datetime AND p.ordered<=l.datetime GROUP BY l.id
), sr AS (
 SELECT l.id,count(*) FILTER(WHERE s.sounding_type='Transfer In') in_count,
 sum(s.quantity_transferred) FILTER(WHERE s.sounding_type='Transfer In' AND s.sounding_date>l.previous_at AND s.quantity_transferred_mu IN('L','Liter')) in_l,
 sum(s.quantity_transferred) FILTER(WHERE s.sounding_type='Transfer Out' AND s.sounding_date>l.previous_at AND s.quantity_transferred_mu IN('L','Liter')) out_l,
 sum(s.quantity_usage) FILTER(WHERE s.sounding_type='Usage' AND s.sounding_date>l.previous_at AND s.quantity_usage_mu IN('L','Liter')) used
 FROM logs l JOIN soundings s ON s.leg=l.shipment_leg_item_id AND s.linked_at<=l.datetime AND s.sounding_date<=l.datetime GROUP BY l.id
), signals AS (
 SELECT 'LEG-'||j.id AS leg_id,l.ksuid log_id,v.ksuid vessel_id,v.type||'/'||v.boat_rated_power||v.boat_rated_power_mu comparison_class,
  t.id shipment_leg_id,t.name trip_name,j.id shipment_leg_item_id,l.daily_logs_id daily_log_id,l.id daily_log_item_id,l.is_latest,
  CASE WHEN a.leg_item_id IS NULL THEN 'historical' ELSE 'simulation' END data_origin,
  j.from_port_id,j.to_port_id,l.shipment_ids,l.vessel_id vessel_db_id,l.previous_at interval_start,v.name vessel,l.datetime as_of,
  origin.name from_port,dest.name to_port,CASE WHEN j.distance_value_mu='NM' THEN j.distance_value END distance_nm,
  coalesce(a.load_state,'Unknown') load_state,
  CASE WHEN l.previous_unit IN ('L','Liter') THEN l.previous_rob END previous_rob_l,
  CASE WHEN l.vessel_bbm_rob_mu IN ('L','Liter') THEN l.vessel_bbm_rob END rob_l,
  extract(epoch FROM l.datetime-l.previous_at)/3600 elapsed_h,extract(epoch FROM l.datetime-l.first_at)/3600 observed_h,
  coalesce(dt.invalid,false) downtime_invalid,coalesce(dt.hours,0) downtime_h,coalesce(dt.reasons,'{}') downtime_reasons,
  CASE WHEN j.target_bbm_cons_mu IN ('Liter','L') THEN j.target_bbm_cons/nullif(extract(epoch FROM j.target_duration)/3600,0) END target_sailing_lph,
  l.standard_ae_liter_per_hour target_standby_lph,a.reserve_l,
  CASE WHEN a.leg_item_id IS NOT NULL THEN greatest(0,extract(epoch FROM (j.target_duration-(l.datetime-l.first_at)))/3600) END eta_to_refuel_h,
  CASE WHEN a.leg_item_id IS NOT NULL THEN 6 END po_lead_h,CASE WHEN a.leg_item_id IS NOT NULL THEN 2 END transfer_lead_h,
  coalesce(po.received,0) po_received_l,coalesce(po.pending,0) po_pending_l,coalesce(po.orders,0) po_count,
  coalesce(sr.in_count,0) transfer_in_count,coalesce(sr.in_l,0) transfer_in_l,coalesce(sr.out_l,0) transfer_out_l,sr.used reported_usage_l
 FROM logs l JOIN public.shipment_legs_items j ON j.id=l.shipment_leg_item_id
 JOIN public.shipment_legs t ON t.id=j.shipment_leg_id AND t.id=l.shipment_leg_id AND t.vessel_id=l.vessel_id AND t.deleted_at IS NULL
 JOIN public.vessel_profiles v ON v.id=l.vessel_id JOIN public.port_profiles origin ON origin.id=j.from_port_id JOIN public.port_profiles dest ON dest.id=j.to_port_id
 LEFT JOIN public.ai_okr_public_legs a ON a.leg_item_id=j.id LEFT JOIN downtime dt ON dt.id=l.id LEFT JOIN po ON po.id=l.id LEFT JOIN sr ON sr.id=l.id
)
SELECT coalesce(json_agg(signals ORDER BY shipment_leg_id,as_of,daily_log_item_id),'[]'::json) FROM signals;
