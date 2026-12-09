WITH po AS (
 SELECT i.daily_log_items_id log_id,jsonb_agg(jsonb_build_object('id',p.id,'kind','PO','quantity',i.actual_quantity,
 'before',i.bbm_rob_before,'ordered',p.purchase_order_number,'at',i.actual_supply_date) ORDER BY i.id) entries
 FROM public.purchase_order_items i JOIN public.purchase_orders p ON i.purchase_order_id=p.id
 WHERE p.purchase_order_type='Bunker' GROUP BY i.daily_log_items_id
), sr AS (
 SELECT daily_log_item_id log_id,jsonb_agg(jsonb_build_object('id',id,'kind',sounding_type,
 'quantity',CASE WHEN sounding_type='Usage' THEN quantity_usage ELSE quantity_transferred END,'at',sounding_date) ORDER BY id) entries
 FROM public.sounding_reports WHERE deleted_at IS NULL GROUP BY daily_log_item_id
), dt AS (
 SELECT daily_log_item_id log_id,string_agg(activity,', ' ORDER BY from_datetime) reason,
 sum(extract(epoch FROM to_datetime-from_datetime)/3600) hours FROM public.downtimes WHERE deleted_at IS NULL GROUP BY daily_log_item_id
), legs AS (
 SELECT j.*,row_number() OVER (PARTITION BY shipment_leg_id ORDER BY id) leg_number
 FROM public.shipment_legs_items j
)
SELECT t.id,t.name,v.id,v.name,v.type,p.departure,p.completed_at,p.reserve_l,p.wait_h,p.po_lead_h,
 CASE WHEN lower(v.capacities_fuel_mu)='kl' THEN v.capacities_fuel*1000 WHEN lower(v.capacities_fuel_mu) IN ('l','liter') THEN v.capacities_fuel END,
 d.standard_me_liter_per_hour,d.standard_ae_liter_per_hour,j.id,j.leg_number,orig.code,dest.code,orig.name,dest.name,j.operator_time_type,
 extract(epoch FROM j.target_duration)/3600,j.distance_value,
 i.id,i.sequence_number,i.datetime,i.status,extract(epoch FROM i.duration)/3600,
 CASE WHEN i.bbm_cons_mu IN ('Liter','L') THEN i.bbm_cons END,
 CASE WHEN i.vessel_bbm_rob_mu IN ('Liter','L') THEN i.vessel_bbm_rob END,
 coalesce(dt.reason,''),coalesce(dt.hours,0),coalesce(po.entries,'[]')||coalesce(sr.entries,'[]'),d.id,
 coalesce((SELECT string_agg(s.code, ', ' ORDER BY links.pos)
           FROM unnest(i.shipment_ids) WITH ORDINALITY links(id,pos)
           JOIN public.shipments s ON s.id=links.id),'')
FROM public.barito_plan p JOIN public.shipment_legs t ON t.id=p.trip_id
JOIN public.vessel_profiles v ON v.id=t.vessel_id JOIN public.daily_logs d ON d.shipment_leg_id=t.id AND d.deleted_at IS NULL
JOIN legs j ON j.shipment_leg_id=t.id JOIN public.port_profiles orig ON orig.id=j.from_port_id
JOIN public.port_profiles dest ON dest.id=j.to_port_id JOIN public.daily_log_items i ON i.daily_logs_id=d.id AND i.shipment_leg_item_id=j.id
LEFT JOIN po ON po.log_id=i.id LEFT JOIN sr ON sr.log_id=i.id LEFT JOIN dt ON dt.log_id=i.id
WHERE t.deleted_at IS NULL AND i.deleted_at IS NULL ORDER BY t.id,i.datetime,i.sequence_number,i.id
