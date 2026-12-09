\set ON_ERROR_STOP on
BEGIN;
SET LOCAL search_path=public,pg_catalog;
SET LOCAL timezone='Asia/Jakarta';
DO $$ BEGIN
 IF current_database()<>'barging' OR (inet_server_addr() IS NOT NULL AND NOT (inet_server_addr() <<= inet '127.0.0.0/8' OR inet_server_addr()=inet '::1')) THEN
   RAISE EXCEPTION 'Seeder ini khusus database barging lokal';
 END IF;
END $$;
SELECT pg_advisory_xact_lock(81504226);
CREATE TABLE IF NOT EXISTS public.ai_okr_public_trips (
 shipment_leg_id bigint PRIMARY KEY REFERENCES shipment_legs(id),
 vessel_id bigint NOT NULL REFERENCES vessel_profiles(id),
 run_name text NOT NULL, trip_index integer NOT NULL, UNIQUE(run_name,vessel_id,trip_index)
);
CREATE TABLE IF NOT EXISTS public.ai_okr_public_legs (
 leg_item_id bigint PRIMARY KEY REFERENCES shipment_legs_items(id),
 source_leg_item_id bigint NOT NULL REFERENCES shipment_legs_items(id),
 load_state text NOT NULL, reserve_l numeric NOT NULL
);
-- Build profiles exclusively from active, pre-existing logs.
CREATE TEMP TABLE originals ON COMMIT DROP AS
SELECT d.vessel_id,d.standard_ae_liter_per_hour ae,d.standard_me_liter_per_hour me,i.*
FROM daily_logs d JOIN daily_log_items i ON i.daily_logs_id=d.id
WHERE d.vessel_id IN(317,320,390) AND d.deleted_at IS NULL AND i.deleted_at IS NULL
AND NOT EXISTS(SELECT FROM ai_okr_public_trips s WHERE s.shipment_leg_id=d.shipment_leg_id);
CREATE TEMP TABLE donors ON COMMIT DROP AS
SELECT DISTINCT o.vessel_id,j.* FROM originals o JOIN shipment_legs_items j ON j.id=o.shipment_leg_item_id
JOIN shipment_legs t ON t.id=j.shipment_leg_id AND t.deleted_at IS NULL
JOIN port_profiles p ON p.id=j.from_port_id JOIN port_profiles q ON q.id=j.to_port_id
WHERE j.distance_value_mu='NM' AND j.distance_value>0 AND j.target_duration>interval '0' AND j.target_bbm_cons>0;
DO $seed$
DECLARE
 v record; j record; template record; stats record;
 route_start bigint; trip_id bigint; leg_id bigint; header_id bigint; line_id bigint; shipment_id bigint; po_id bigint;
 trip_i int; leg_i int; k int; leg_count int; n int; total_items int; seq int; origin text; dest text;
 t timestamptz; start_at timestamptz; trip_label text; activity text; evt text; load_label text;
 rob numeric; burn numeric; base_rate numeric; hours numeric; idle numeric; receipt numeric; reported_rate numeric;
 is_po boolean; dt interval; po_size numeric; 
BEGIN
 FOR v IN SELECT id,name FROM vessel_profiles WHERE (id,name) IN ((317,'TB. Beruang 2002 Migration'),(320,'TB. As Jaya 2 Migration'),(390,'TB. Maju 2004')) ORDER BY id LOOP
  IF (SELECT count(*) FROM ai_okr_public_trips WHERE run_name='route-history-v1' AND vessel_id=v.id)=30 THEN CONTINUE; END IF;
  PERFORM setseed((v.id-300)/100.0);
  SELECT min(datetime)-interval '900 days' first_at,
    percentile_cont(.5) within group(order by vessel_bbm_rob) filter(where vessel_bbm_rob>0 AND vessel_bbm_rob_mu='Liter') typical,
    percentile_cont(.5) within group(order by vessel_fw_rob) filter(where vessel_fw_rob_mu='Liter') fw,
    percentile_cont(.5) within group(order by me) me,percentile_cont(.5) within group(order by ae) ae,
    percentile_cont(.5) within group(order by bbm_cons/nullif(extract(epoch from duration)/3600,0))
     filter(where status='Sailing' and duration>interval '0' and bbm_cons_mu='Liter' and bbm_cons/nullif(extract(epoch from duration)/3600,0) between me*.1 and me*2) sailing,
    percentile_cont(.5) within group(order by bbm_cons/nullif(extract(epoch from duration)/3600,0))
     filter(where status='Standby' and duration>interval '0' and bbm_cons_mu='Liter' and bbm_cons/nullif(extract(epoch from duration)/3600,0) between .1 and ae*2) standby
    INTO stats FROM originals WHERE vessel_id=v.id;
  SELECT percentile_cont(.5) within group(order by pi.actual_quantity) INTO po_size FROM originals o JOIN purchase_order_items pi ON pi.daily_log_items_id=o.id JOIN purchase_orders p ON p.id=pi.purchase_order_id WHERE o.vessel_id=v.id AND pi.actual_quantity>0 AND p.purchase_order_type='Bunker';
  SELECT cargo_owner_profile_id,vessel_type,load_type INTO STRICT template FROM shipments WHERE vessel_profile_id=v.id AND NOT (coalesce(tags,'{}') @> ARRAY['AI-OKR-SIM']::varchar[]) ORDER BY id LIMIT 1;
  IF stats.typical IS NULL OR stats.me IS NULL OR stats.ae IS NULL OR po_size IS NULL THEN RAISE EXCEPTION 'Profil BBM tidak lengkap untuk kapal %',v.id; END IF;
  t:=stats.first_at; rob:=round(stats.typical::numeric); route_start:=CASE v.id WHEN 317 THEN 160 WHEN 320 THEN 96 ELSE 278 END;
  FOR trip_i IN 1..30 LOOP
   start_at:=t; trip_label:=format('OKR-SIM-%s-%s',v.id,lpad(trip_i::text,3,'0'));
   leg_count:=2+floor(random()*4)::int; total_items:=greatest(leg_count*4,20+floor(random()*31)::int); seq:=0;
   INSERT INTO shipment_legs(ksuid,name,trip_year,type,vessel_id,target_gallon_expense_mu,target_bbm_cons_bg_mu,trip_number,created_at,updated_at)
    VALUES(ksuid(),trip_label,extract(year from t),'Utilized',v.id,'Liter','Liter',trip_i,t,t) RETURNING id INTO trip_id;
   INSERT INTO ai_okr_public_trips VALUES(trip_id,v.id,'route-history-v1',trip_i);
   INSERT INTO daily_logs(ksuid,vessel_id,trip_year,trip_name,type,shipment_leg_id,standard_me_liter_per_hour,standard_ae_liter_per_hour,created_at,updated_at)
    VALUES(ksuid(),v.id,extract(year from t),trip_label,'Event',trip_id,stats.me,stats.ae,t,t) RETURNING id INTO header_id;
   FOR leg_i IN 1..leg_count LOOP
    SELECT * INTO STRICT j FROM donors WHERE vessel_id=v.id AND from_port_id=route_start ORDER BY random(),id LIMIT 1;
    SELECT code INTO STRICT origin FROM port_profiles WHERE id=j.from_port_id;
    SELECT code INTO STRICT dest FROM port_profiles WHERE id=j.to_port_id;
    INSERT INTO shipment_legs_items(ksuid,shipment_leg_id,from_port_id,to_port_id,distance_value,distance_value_mu,target_duration,target_duration_mu,target_avg_speed,target_avg_speed_mu,target_bbm_cons,target_bbm_cons_mu,created_at,updated_at)
     VALUES(ksuid(),trip_id,j.from_port_id,j.to_port_id,j.distance_value,'NM',j.target_duration,'hours',j.target_avg_speed,'Knots',j.target_bbm_cons,'Liter',t,t) RETURNING id INTO leg_id;
    load_label:=CASE WHEN (v.id=390 AND j.from_port_id IN(278,281)) OR (v.id=317 AND j.from_port_id=160) OR (v.id=320 AND j.from_port_id=96) THEN 'Laden' ELSE 'Ballast' END;
    INSERT INTO ai_okr_public_legs VALUES(leg_id,j.id,load_label,round((stats.typical*.18)::numeric,-2));
    shipment_id:=NULL;
    IF load_label='Laden' THEN
     INSERT INTO shipments(ksuid,code,status,cargo_owner_profile_id,port_of_loading_id,port_of_discharge_id,laycan_start_date,laycan_end_date,vessel_type,vessel_profile_id,load_type,tags,created_at,updated_at)
      VALUES(ksuid(),trip_label||'-'||leg_i,'Completed',template.cargo_owner_profile_id,j.from_port_id,j.to_port_id,t,t+interval '1 day',template.vessel_type,v.id,template.load_type,ARRAY['AI-OKR-SIM'],t,t) RETURNING id INTO shipment_id;
    END IF;
    n:=total_items/leg_count+CASE WHEN leg_i<=total_items%leg_count THEN 1 ELSE 0 END;
    FOR k IN 1..n LOOP
     seq:=seq+1; idle:=0; receipt:=0; is_po:=false;
     activity:=CASE WHEN k=1 THEN 'Standby' WHEN k=n THEN 'Shifting' ELSE 'Sailing' END;
     evt:=CASE WHEN k=1 THEN 'Persiapan berangkat' WHEN k=n THEN 'Tiba dan sandar' ELSE 'Pelayaran' END;
     hours:=CASE WHEN k=1 THEN 0.083333 ELSE round(((extract(epoch from j.target_duration)/3600)/(n-1)*(.8+random()*.4))::numeric,2) END;
     dt:=hours*interval '1 hour'; t:=t+dt;
     IF k>1 AND k<n AND (random()<.10 OR (leg_i=1 AND k=2 AND trip_i%3<>0)) THEN idle:=least(hours*.5,round((.3+random()*2.5)::numeric,2)); END IF;
     base_rate:=CASE WHEN k=1 THEN coalesce(stats.standby,stats.ae) ELSE coalesce(stats.sailing,stats.me)*(CASE WHEN load_label='Laden' THEN 1.05 ELSE .9 END)*(CASE WHEN k=n THEN .8 ELSE 1 END) END;
     burn:=round(((hours-idle)*base_rate*(.91+random()*.18)+idle*coalesce(stats.standby,stats.ae))::numeric,2);
     IF k>1 AND (rob-burn<stats.typical*.22 OR (k=n AND rob<stats.typical*.6)) THEN
      is_po:=k=n; receipt:=round((CASE WHEN is_po THEN po_size ELSE po_size*.35 END*(.85+random()*.3))::numeric,-2);
      receipt:=greatest(receipt,ceil((burn-rob+stats.typical*.4)/100)*100);
     END IF;
     rob:=rob+receipt-burn; reported_rate:=round(burn/hours,2);
     INSERT INTO daily_log_items(ksuid,daily_logs_id,datetime,shipment_ids,shipment_leg_item_id,position,event,status,duration,vessel_bbm_rob,vessel_bbm_rob_mu,vessel_bbm_supply_trf,vessel_bbm_supply_trf_mu,vessel_bbm_avg_cons,vessel_bbm_avg_cons_mu,vessel_fw_rob,vessel_fw_rob_mu,bbm_cons,bbm_cons_mu,is_utilized,sequence_number,from_port,to_port,tags,created_at,updated_at,version_date)
      VALUES(ksuid(),header_id,t,CASE WHEN shipment_id IS NULL THEN '{}'::bigint[] ELSE ARRAY[shipment_id] END,leg_id,CASE WHEN k=n THEN dest ELSE origin END,evt,activity,dt,rob,'Liter',receipt,'Liter',reported_rate,'Liter/Hour',coalesce(stats.fw,0),'Liter',burn,'Liter',true,seq,origin,dest,ARRAY['AI-OKR-SIM'],t,t,t) RETURNING id INTO line_id;
     IF idle>0 THEN
      INSERT INTO downtimes(ksuid,daily_log_item_id,activity,from_datetime,to_datetime,sequence_number,created_at,updated_at)
       VALUES(ksuid(),line_id,(ARRAY['Menunggu alur','Pemeriksaan mesin','Menunggu pasang'])[1+floor(random()*3)::int],t-idle*interval '1 hour',t,1,t,t);
     END IF;
     IF is_po THEN
      INSERT INTO purchase_orders(ksuid,purchase_order_number,purchase_order_date,purchase_order_type,vendor_name,vendor_address,status,quantity,total_quantity_vessel,remaining_quantity,supply_location,tags,completed_date)
       VALUES(ksuid(),trip_label||'-PO-'||seq,t-dt,'Bunker','Pemasok simulasi OKR','','Completed',receipt,receipt,0,dest,ARRAY['AI-OKR-SIM'],t) RETURNING id INTO po_id;
      INSERT INTO purchase_order_items(ksuid,purchase_order_id,vessel_name,vessel_id,quantity,amount,actual_quantity,actual_supply_date,daily_log_items_id,bbm_rob_before,bbm_rob_after,created_at,updated_at)
       VALUES(ksuid(),po_id,v.name,v.id,receipt,0,receipt,t,line_id,rob-receipt,rob,t,t);
     ELSIF receipt>0 THEN
      INSERT INTO sounding_reports(ksuid,vessel_id,sounding_type,sounding_date,usage_type,daily_log_item_id,bbm_rob_quantity,bbm_rob_quantity_mu,quantity_transferred,quantity_transferred_mu,status,tags,created_at,updated_at)
       VALUES(ksuid(),v.id,'Transfer In',t,'',line_id,rob,'Liter',receipt,'Liter','Completed',ARRAY['AI-OKR-SIM'],t,t);
     ELSIF k=n OR (k>1 AND random()<.055) THEN
      INSERT INTO sounding_reports(ksuid,vessel_id,sounding_type,sounding_date,usage_type,daily_log_item_id,bbm_rob_quantity,bbm_rob_quantity_mu,quantity_usage,quantity_usage_mu,status,tags,created_at,updated_at)
       VALUES(ksuid(),v.id,'Usage',t,'Other',line_id,rob,'Liter',burn,'Liter','Completed',ARRAY['AI-OKR-SIM'],t,t);
     END IF;
    END LOOP;
    route_start:=j.to_port_id;
   END LOOP;
   UPDATE shipment_legs SET total_distance_value=a.nm,total_distance_value_mu='NM',total_target_duration=a.duration,total_target_duration_mu='hours',total_target_bbm_cons=a.fuel,total_target_bbm_cons_mu='Liter',total_target_avg_speed=round(a.nm/nullif(extract(epoch from a.duration)/3600,0),2),total_target_avg_speed_mu='Knots',updated_at=t
    FROM (SELECT sum(distance_value) nm,sum(target_duration) duration,sum(target_bbm_cons) fuel FROM shipment_legs_items WHERE shipment_leg_id=trip_id) a WHERE id=trip_id;
  END LOOP;
  IF t>=stats.first_at+interval '900 days' THEN RAISE EXCEPTION 'Overlap dengan log asal kapal %',v.id; END IF;
 END LOOP;
 IF (SELECT count(*) FROM ai_okr_public_trips WHERE run_name='route-history-v1')<>90 THEN RAISE EXCEPTION 'Dataset membutuhkan tepat 3 kapal sumber dan 90 trip'; END IF;
END $seed$;
\ir public_downtime.sql
\ir public_fuel_profile.sql
\ir public_verify.sql
COMMIT;
