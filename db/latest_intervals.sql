WITH logs AS (
    SELECT x.*, lag(datetime) OVER seq AS previous_at, lag(vessel_bbm_rob) OVER seq AS previous_rob,
           lag(vessel_bbm_rob_mu) OVER seq AS previous_unit,
           min(datetime) OVER (PARTITION BY shipment_leg_item_id) AS first_at,
           row_number() OVER(PARTITION BY shipment_leg_item_id ORDER BY datetime DESC,sequence_number DESC,id DESC)=1 AS is_latest
    FROM ai_okr_barging.daily_log_items x WHERE deleted_at IS NULL
    WINDOW seq AS (PARTITION BY shipment_leg_item_id ORDER BY datetime,sequence_number,id)
), signals AS (
    SELECT a.scenario_code AS leg_id,l.ksuid AS log_id,v.ksuid AS vessel_id,v.type||'/'||v.boat_rated_power||v.boat_rated_power_mu AS comparison_class,
           trip.id AS shipment_leg_id, item.id AS shipment_leg_item_id, d.id AS daily_log_id,l.id AS daily_log_item_id,
           l.is_latest,l.previous_at AS interval_start,v.name AS vessel,l.datetime AS as_of,
           origin.name AS from_port,dest.name AS to_port,item.distance_value AS distance_nm,a.load_state,
           CASE WHEN l.previous_unit IN ('L','Liter') THEN l.previous_rob END AS previous_rob_l,
           CASE WHEN l.vessel_bbm_rob_mu IN ('L','Liter') THEN l.vessel_bbm_rob END AS rob_l,
           extract(epoch FROM l.datetime-l.previous_at)/3600 AS elapsed_h,
           extract(epoch FROM l.datetime-l.first_at)/3600 AS observed_h,
           downtime.invalid AS downtime_invalid,downtime.hours AS downtime_h,downtime.reasons AS downtime_reasons,
           item.target_bbm_cons/nullif(extract(epoch FROM item.target_duration)/3600,0) AS target_sailing_lph,
           d.standard_ae_liter_per_hour AS target_standby_lph,a.reserve_l,a.eta_to_refuel_h,a.po_lead_h,a.transfer_lead_h,
           po.received AS po_received_l, po.pending AS po_pending_l,po.orders AS po_count,
           sr.in_count AS transfer_in_count,sr.in_l AS transfer_in_l,sr.out_l AS transfer_out_l,sr.used AS reported_usage_l
    FROM logs l
    JOIN ai_okr_barging.daily_logs d ON d.id=l.daily_logs_id AND d.deleted_at IS NULL
    JOIN ai_okr_barging.shipment_legs_items item ON item.id=l.shipment_leg_item_id
    JOIN ai_okr_barging.shipment_legs trip ON trip.id=item.shipment_leg_id AND trip.id=d.shipment_leg_id AND trip.deleted_at IS NULL
    JOIN ai_okr_barging.leg_assumptions a ON a.shipment_leg_item_id=item.id
    JOIN ai_okr_barging.vessel_profiles v ON v.id=d.vessel_id AND v.id=trip.vessel_id
    JOIN ai_okr_barging.port_profiles origin ON origin.id=item.from_port_id
    JOIN ai_okr_barging.port_profiles dest ON dest.id=item.to_port_id
    CROSS JOIN LATERAL (
        SELECT coalesce(sum(extract(epoch FROM to_datetime-from_datetime)/3600),0) AS hours,
               coalesce(array_agg(activity ORDER BY from_datetime),ARRAY[]::text[]) AS reasons
             ,coalesce(bool_or(to_datetime<=from_datetime OR from_datetime<l.previous_at OR to_datetime>l.datetime OR from_datetime<prior_end),false) AS invalid
        FROM (SELECT dt.*,max(to_datetime) OVER(ORDER BY from_datetime,id ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING) AS prior_end
              FROM ai_okr_barging.downtimes dt WHERE daily_log_item_id=l.id AND deleted_at IS NULL) periods
    ) downtime
    CROSS JOIN LATERAL (
        SELECT count(DISTINCT p.id) AS orders,
               coalesce(sum(i.actual_quantity) FILTER (WHERE i.actual_supply_date>l.previous_at AND i.actual_supply_date<=l.datetime),0) AS received,
               coalesce(sum(i.quantity-CASE WHEN i.actual_supply_date<=l.datetime THEN coalesce(i.actual_quantity,0) ELSE 0 END) FILTER(WHERE p.status IN ('Sent','Partially Delivered')),0) AS pending
        FROM ai_okr_barging.purchase_order_items i JOIN ai_okr_barging.purchase_orders p ON p.id=i.purchase_order_id
        JOIN logs linked ON linked.id=i.daily_log_items_id AND linked.shipment_leg_item_id=item.id AND linked.datetime<=l.datetime
        WHERE i.vessel_id=v.id AND p.purchase_order_type='Bunker' AND p.purchase_order_date<=l.datetime AND p.status IN ('Sent','Partially Delivered','Delivered','Completed')
    ) po
    CROSS JOIN LATERAL (
        SELECT count(*) FILTER(WHERE s.sounding_type='Transfer In') AS in_count,
               coalesce(sum(s.quantity_transferred) FILTER(WHERE s.sounding_type='Transfer In' AND s.sounding_date>l.previous_at AND s.quantity_transferred_mu IN ('L','Liter')),0) AS in_l,
               coalesce(sum(s.quantity_transferred) FILTER(WHERE s.sounding_type='Transfer Out' AND s.sounding_date>l.previous_at AND s.quantity_transferred_mu IN ('L','Liter')),0) AS out_l,
               sum(s.quantity_usage) FILTER(WHERE s.sounding_type='Usage' AND s.sounding_date>l.previous_at AND s.quantity_usage_mu IN ('L','Liter')) AS used
        FROM ai_okr_barging.sounding_reports s JOIN logs linked ON linked.id=s.daily_log_item_id
        WHERE linked.shipment_leg_item_id=item.id AND linked.datetime<=l.datetime AND s.sounding_date<=l.datetime
          AND s.vessel_id=v.id AND s.deleted_at IS NULL
    ) sr
    WHERE l.previous_at IS NOT NULL OR l.is_latest
)
SELECT coalesce(json_agg(signals ORDER BY leg_id, as_of,daily_log_item_id),'[]'::json) FROM signals;
