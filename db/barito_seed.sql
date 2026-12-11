SET LOCAL search_path=public,pg_catalog;
SET LOCAL timezone='Asia/Jakarta';
DO $$ BEGIN
 IF current_database() <> 'barging_barito_demo' THEN RAISE EXCEPTION 'Database tujuan salah'; END IF;
END $$;
-- The local snapshot predates Barging migration 000462.
ALTER TABLE shipment_legs_items ADD COLUMN IF NOT EXISTS operator_time_type text DEFAULT 'Other' NOT NULL;
ALTER TABLE shipment_legs_items ADD COLUMN IF NOT EXISTS operator_time_notes text;
CREATE TABLE barito_dataset(version text PRIMARY KEY);
INSERT INTO barito_dataset VALUES ('barito-2026-v1');
CREATE TABLE barito_plan(trip_id bigint PRIMARY KEY REFERENCES shipment_legs, departure timestamptz NOT NULL,
 completed_at timestamptz, reserve_l numeric NOT NULL, wait_h numeric NOT NULL, po_lead_h numeric NOT NULL DEFAULT 6);
CREATE TABLE barito_feedback(id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, trip_id bigint NOT NULL REFERENCES shipment_legs,
 leg_id bigint NOT NULL REFERENCES shipment_legs_items, log_id bigint NOT NULL REFERENCES daily_log_items,
 kind text NOT NULL CHECK(kind IN ('po_prepared','context','irrelevant')), action text NOT NULL,
 note text NOT NULL, created_at timestamptz DEFAULT now(), revoked boolean DEFAULT false,
 UNIQUE(trip_id,leg_id,log_id,kind,action,note));
CREATE TEMP TABLE source_ships AS SELECT * FROM jsonb_to_recordset(:'ships'::jsonb) s(id bigint,name text,type text,me numeric,ae numeric);
INSERT INTO port_profiles(id,ksuid,status,name,type,latitude,longitude,location,code)
 SELECT id,ksuid(),'Active',name,type,latitude,longitude,location,code FROM jsonb_to_recordset(:'ports'::jsonb)
 p(id bigint,name text,type text,latitude numeric,longitude numeric,location text,code text);
INSERT INTO vessel_owner_profiles(id,ksuid,name,code,status) VALUES(1,ksuid(),'Operator Simulasi Barito','BRD','Active');
INSERT INTO cargo_owner_profiles(ksuid,name,code,status) VALUES(ksuid(),'Pengirim Simulasi Barito','CBR','Active');
INSERT INTO vessel_profiles(id,ksuid,owner_name,operator_id,name,status,type,classification,doc_ship_particular,flag,
 capacities_fuel,capacities_fuel_mu) OVERRIDING SYSTEM VALUE
 SELECT id,ksuid(),'Operator Simulasi Barito',1,name,'Active',type,'Simulasi', '', 'Indonesia',20,'kL'
 FROM source_ships;
DO $seed$
DECLARE v record; yr int; n int; a int; k int; seq int; path int[]; numlegs int; steps int; up boolean;
 tripid bigint; legid bigint; headerid bigint; logid bigint; shipid bigint; poid bigint; splitid bigint;
 dep timestamptz; t timestamptz; route_nm numeric; hours numeric; span numeric; rate numeric; burn numeric;
 rob numeric; newrob numeric; volume numeric; booked numeric; opening numeric; used numeric; 
 eventkind text; activity text; eventname text; title text; orig text; dest text; tripend boolean; ongoing boolean;
BEGIN
 FOR v IN SELECT * FROM source_ships ORDER BY id LOOP
  rob:=14500; used:=0;
  FOR yr IN 2025..2026 LOOP
   FOR n IN 1..35 LOOP
    IF yr=2026 AND n=35 AND v.id NOT IN (317,320) THEN CONTINUE; END IF;
    IF yr=2026 AND n=35 AND v.id=320 THEN
     IF EXISTS (SELECT 1 FROM shipment_legs WHERE vessel_id=v.id AND trip_year=yr AND trip_number=n) THEN CONTINUE; END IF;
     -- Observed opening ROB for this simulated departure.
     rob:=6600; used:=0;
    END IF;
    dep:=make_timestamptz(yr,1,1,0,0,0,'Asia/Jakarta')+(n-1)*interval '10 days'+
       (CASE v.id WHEN 320 THEN 0 WHEN 390 THEN 1 ELSE 4 END)*interval '12 hours';
    IF yr=2026 AND n=35 THEN dep:='2026-12-06 00:00+07'; END IF;
    t:=dep; title:=format('TRIP %s %s',n,yr); seq:=0; splitid:=NULL;
    path:=ARRAY[98,68,98];
    IF n%5=0 AND NOT (yr=2026 AND n IN(15,20,35)) THEN path:=ARRAY[98,68,275,68,98]; END IF;
    IF yr=2026 AND n=20 AND v.id=317 THEN path:=ARRAY[98,141,98]; END IF;
    numlegs:=array_length(path,1)-1; steps:=CASE WHEN numlegs=4 THEN 10 ELSE 15 END;
    ongoing:=yr=2026 AND n=35;
    INSERT INTO shipment_legs(ksuid,name,trip_year,type,vessel_id,target_gallon_expense_mu,target_bbm_cons_bg_mu,trip_number,created_at,updated_at)
     VALUES(ksuid(),title,yr,'Utilized',v.id,'Liter','Liter',n,t,t) RETURNING id INTO tripid;
    INSERT INTO daily_logs(ksuid,vessel_id,trip_year,trip_name,type,shipment_leg_id,standard_me_liter_per_hour,standard_ae_liter_per_hour,created_at,updated_at)
     VALUES(ksuid(),v.id,yr,title,'Event',tripid,v.me,v.ae,t,t) RETURNING id INTO headerid;
    INSERT INTO barito_plan(trip_id,departure,reserve_l,wait_h) VALUES(tripid,t,3000,2);
    FOR a IN 1..numlegs LOOP
     up:=path[a+1]<>98 AND (path[a]=98 OR path[a+1]=275);
     route_nm:=CASE WHEN path[a]=141 OR path[a+1]=141 THEN 291 WHEN path[a]=275 OR path[a+1]=275 THEN 126 ELSE 94 END;
     span:=round(route_nm/(CASE WHEN up THEN 4.5 ELSE 4 END),1)+6;
     SELECT code INTO STRICT orig FROM port_profiles WHERE id=path[a];
     SELECT code INTO STRICT dest FROM port_profiles WHERE id=path[a+1];
     INSERT INTO shipment_legs_items(ksuid,shipment_leg_id,from_port_id,to_port_id,operator_time_type,distance_value,distance_value_mu,target_duration,target_duration_mu,target_avg_speed,target_avg_speed_mu,target_bbm_cons,target_bbm_cons_mu,created_at,updated_at)
      VALUES(ksuid(),tripid,path[a],path[a+1],CASE WHEN up THEN 'Ballast' ELSE 'Laden' END,route_nm,'NM',span*interval '1 hour','hours',round(route_nm/span,2),'Knots',round((span-6)*v.me+6*v.ae),'Liter',dep,dep) RETURNING id INTO legid;
     shipid:=NULL;
     IF NOT up THEN
      INSERT INTO shipments(ksuid,code,status,cargo_owner_profile_id,port_of_loading_id,port_of_discharge_id,laycan_start_date,laycan_end_date,vessel_type,vessel_profile_id,load_type,tags,created_at,updated_at)
       VALUES(ksuid(),format('BRT/%s/%s/%s/%s',yr,v.id,n,a),CASE WHEN ongoing THEN 'On Progress' ELSE 'Completed' END,1,path[a],path[a+1],dep,dep+interval '4 days','Tugboat',v.id,'Coal',ARRAY['BARITO-DEMO'],dep,dep) RETURNING id INTO shipid;
     END IF;
     FOR k IN 1..steps LOOP
      seq:=seq+1; IF ongoing AND seq>20 THEN EXIT; END IF;
      activity:=CASE WHEN k=2 THEN 'Standby' WHEN k=steps THEN 'Shifting' ELSE 'Sailing' END;
      hours:=CASE WHEN k=2 THEN 6 ELSE round((span-6)/(steps-1),3) END;
      rate:=CASE WHEN k=2 THEN v.ae WHEN up THEN v.me*.90 ELSE v.me*1.08 END;
      burn:=round(hours*rate*(1+.035*sin(n*3+seq+v.id)::numeric),2);
      IF yr=2026 AND v.id=317 THEN
       IF n IN(12,21,22) AND seq BETWEEN 20 AND 22 THEN burn:=burn*4; END IF;
       IF n=13 AND k<>2 THEN burn:=round(burn*.70,2); END IF;
       IF n=14 THEN burn:=round(burn*(CASE WHEN a=1 THEN 1.35 ELSE .75 END),2); END IF;
      END IF;
      IF yr=2026 AND n=27 AND k<>2 THEN burn:=round(burn*1.28,2); END IF;
      t:=t+hours*interval '1 hour'; used:=used+burn; eventkind:=''; volume:=0;
      tripend:=seq=numlegs*steps; opening:=rob-burn;
      IF yr=2026 AND v.id=317 THEN
       IF n IN(15,16) AND seq IN(5,10,18,23) THEN eventkind:='Transfer In'; volume:=350; END IF;
       IF (n=16 AND seq=15) OR (n IN(17,19) AND seq IN(5,10,15)) THEN eventkind:='PO'; volume:=400; END IF;
       IF n=18 AND seq=15 THEN eventkind:='PO'; volume:=500; END IF;
      END IF;
      IF tripend THEN
       eventkind:='PO'; volume:=greatest(0,14500-opening);
       IF yr=2026 AND n=34 AND v.id=317 THEN volume:=greatest(0,8100-opening); END IF;
      ELSIF opening<3500 AND eventkind='' AND NOT ongoing THEN eventkind:='Transfer In'; volume:=4000; END IF;
      newrob:=opening+volume; booked:=volume;
      IF yr=2026 AND v.id=317 AND n=18 AND seq=15 THEN booked:=20000-opening+2000; END IF;
      eventname:=CASE activity WHEN 'Standby' THEN 'Menunggu giliran alur' WHEN 'Shifting' THEN 'Manuver sandar' ELSE 'Pelayaran sungai' END;
      INSERT INTO daily_log_items(ksuid,daily_logs_id,datetime,shipment_ids,shipment_leg_item_id,position,event,status,duration,vessel_bbm_rob,vessel_bbm_rob_mu,vessel_bbm_supply_trf,vessel_bbm_supply_trf_mu,vessel_bbm_avg_cons,vessel_bbm_avg_cons_mu,vessel_fw_rob,vessel_fw_rob_mu,bbm_cons,bbm_cons_mu,is_utilized,sequence_number,from_port,to_port,tags,created_at,updated_at)
      VALUES(ksuid(),headerid,t,CASE WHEN shipid IS NULL THEN '{}'::bigint[] ELSE ARRAY[shipid] END,legid,CASE WHEN k=steps THEN dest ELSE orig||' – '||dest END,eventname,activity,hours*interval '1 hour',newrob,'Liter',booked,'Liter',round(burn/hours,2),'Liter/Hour',3200,'Liter',burn,'Liter',true,seq,orig,dest,ARRAY['BARITO-DEMO'],t,t) RETURNING id INTO logid;
      IF k=2 OR (yr=2026 AND n=11 AND seq=7) THEN
       INSERT INTO downtimes(ksuid,daily_log_item_id,activity,from_datetime,to_datetime,sequence_number,created_at,updated_at)
        VALUES(ksuid(),logid,CASE WHEN k=2 THEN 'Menunggu giliran alur' ELSE 'Hambatan lalu lintas alur' END,t-least(hours,6)*interval '1 hour',t,1,t,t);
      END IF;
      IF eventkind='PO' AND booked>0 THEN
       IF yr=2026 AND v.id=317 AND n=19 AND seq IN(10,15) THEN poid:=splitid;
       ELSE
        INSERT INTO purchase_orders(ksuid,purchase_order_number,purchase_order_date,purchase_order_type,vendor_name,vendor_address,status,quantity,total_quantity_vessel,remaining_quantity,supply_location,created_at,updated_at)
         VALUES(ksuid(),format('PO/BBM/%s/%s/%s/%s',yr,v.id,n,seq),t-interval '8 hours','Bunker','Pemasok Barito (simulasi)','Kalimantan','Completed',CASE WHEN yr=2026 AND v.id=317 AND n=19 AND seq=5 THEN 1200 ELSE booked END,booked,0,dest,t-interval '8 hours',t) RETURNING id INTO poid;
        splitid:=poid;
       END IF;
       INSERT INTO purchase_order_items(ksuid,purchase_order_id,vessel_name,vessel_id,quantity,amount,actual_quantity,actual_supply_date,daily_log_items_id,bbm_rob_before,bbm_rob_after,created_at,updated_at)
        VALUES(ksuid(),poid,v.name,v.id,booked,0,booked,t,logid,opening,newrob,t,t);
      ELSIF eventkind='Transfer In' THEN
       INSERT INTO sounding_reports(ksuid,vessel_id,sounding_type,sounding_date,usage_type,daily_log_item_id,quantity_transferred,quantity_transferred_mu,bbm_rob_quantity,bbm_rob_quantity_mu,status,created_at,updated_at)
        VALUES(ksuid(),v.id,'Transfer In',t,'',logid,volume,'Liter',newrob,'Liter','Completed',t,t);
      ELSIF seq%10=0 THEN
       INSERT INTO sounding_reports(ksuid,vessel_id,sounding_type,sounding_date,usage_type,daily_log_item_id,quantity_usage,quantity_usage_mu,bbm_rob_quantity,bbm_rob_quantity_mu,status,created_at,updated_at)
        VALUES(ksuid(),v.id,'Usage',t,'Other',logid,used,'Liter',newrob,'Liter','Completed',t,t); used:=0;
      END IF;
      rob:=newrob;
     END LOOP;
    END LOOP;
    UPDATE shipment_legs SET total_distance_value=s.nm,total_distance_value_mu='NM',total_target_duration=s.duration,total_target_duration_mu='hours',total_target_bbm_cons=s.liters,total_target_bbm_cons_mu='Liter',updated_at=t
     FROM (SELECT sum(distance_value) nm,sum(target_duration) duration,sum(target_bbm_cons) liters FROM shipment_legs_items WHERE shipment_leg_id=tripid)s WHERE id=tripid;
    UPDATE barito_plan SET completed_at=CASE WHEN NOT ongoing THEN t END WHERE trip_id=tripid;
   END LOOP;
  END LOOP;
 END LOOP;
END $seed$;
