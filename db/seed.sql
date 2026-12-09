BEGIN;
SET LOCAL search_path = ai_okr_barging, pg_catalog;
SET LOCAL TIME ZONE 'Asia/Jakarta';
INSERT INTO vessel_owner_profiles(id,ksuid,name,code,status)
VALUES(-1,'owner-demo','Operator Demo','DEMO','Active') ON CONFLICT DO NOTHING;
INSERT INTO vessel_profiles(id,ksuid,operator_id,owner_name,name,status,type,classification,doc_ship_particular,flag,boat_rated_power,boat_rated_power_mu) OVERRIDING SYSTEM VALUE
SELECT -i,'v-0'||i,-1,'Operator Demo','Kapal Demo 0'||i,'Active','Tugboat','DEMO','demo','Indonesia',1200,'HP'
FROM generate_series(1,3) i ON CONFLICT DO NOTHING;
INSERT INTO vessel_daily_logs(id,ksuid,vessel_id,first_assigned_year)
SELECT -i,'vdl-'||i,-i,2026 FROM generate_series(1,3)i ON CONFLICT DO NOTHING;
INSERT INTO port_profiles(id,ksuid,status,name,type,latitude,longitude,location,code)
SELECT -i,'port-'||i,'Active','Port '||chr(64+i),'River',-1-i*0.01,115+i*0.01,'Demo',chr(64+i)
FROM generate_series(1,7)i ON CONFLICT DO NOTHING;

CREATE TEMP TABLE journeys (
    id integer PRIMARY KEY, code text UNIQUE, vessel integer, trip integer, origin integer, dest integer,
    load text, nm integer, rate integer, eta numeric, day date, actual_rate integer
) ON COMMIT DROP;
INSERT INTO journeys VALUES
 (1,'L01',1,1,1,2,'Laden',56,40,4,'2026-11-01',40),
 (2,'L02',1,1,2,3,'Ballast',30,30,4,'2026-11-04',30),
 (3,'L03',1,3,3,4,'Laden',48,40,3,'2026-11-07',40),
 (4,'L04',1,3,4,5,'Laden',86,40,8,'2026-11-10',40),
 (5,'L05',1,5,6,7,'Laden',48,40,NULL,'2026-11-13',40),
 (6,'L06',1,6,1,2,'Laden',56,40,4,'2026-11-16',64),
 (7,'L07',1,7,1,2,'Laden',56,40,4,'2026-12-01',64),
 (8,'L08',1,8,1,2,'Laden',56,40,4,'2026-12-02',40),
 (9,'L09',1,9,1,2,'Laden',56,40,4,'2026-12-03',40),
 (10,'L10',1,10,1,2,'Laden',56,40,4,'2026-12-04',40),
 (11,'L11',2,11,1,2,'Laden',56,40,4,'2026-12-04',40),
 (12,'L12',3,12,1,2,'Laden',56,40,8,'2026-12-04',40),
 (13,'L13',1,13,1,2,'Laden',56,40,4,'2026-12-05',64),
 (14,'L14',2,14,1,2,'Laden',56,40,4,'2026-11-20',40),
 (15,'L15',2,15,1,2,'Laden',56,40,4,'2026-11-21',40),
 (16,'L16',1,16,1,2,'Laden',56,40,4,'2026-11-18',47),
 (17,'L17',2,17,2,3,'Ballast',30,30,4,'2026-11-22',30),
 (18,'L18',3,18,1,2,'Laden',56,40,4,'2026-12-05',10);
INSERT INTO journeys
SELECT 100+n,'H-own-'||n,1,100+n,1,2,'Laden',56,40,4,date '2026-10-01'+4*n,
       (ARRAY[39,40,41,38,42,40])[n] FROM generate_series(1,6)n
UNION ALL
SELECT 200+v*10+n,'H-v-0'||v||'-'||n,v,200+v*10+n,1,2,'Laden',56,40,4,
       (ARRAY[date '2026-11-12',date '2026-11-14',date '2026-11-27',date '2026-11-29'])[n],
       (ARRAY[39,40,62,64])[n]+2*(v-2)
FROM generate_series(2,3)v CROSS JOIN generate_series(1,4)n;

INSERT INTO shipment_legs(id,ksuid,name,trip_year,type,vessel_id,target_gallon_expense_mu,target_bbm_cons_bg_mu,trip_number,total_distance_value,total_distance_value_mu)
SELECT -trip,'trip-'||trip,'Trip Demo '||trip,2026,'Utilized',-vessel,'Liter','Liter',trip,sum(nm),'NM'
FROM journeys GROUP BY trip,vessel ON CONFLICT (id) DO UPDATE SET target_gallon_expense_mu=excluded.target_gallon_expense_mu, target_bbm_cons_bg_mu=excluded.target_bbm_cons_bg_mu
WHERE shipment_legs.ksuid=excluded.ksuid AND (shipment_legs.target_gallon_expense_mu, shipment_legs.target_bbm_cons_bg_mu) IS DISTINCT FROM (excluded.target_gallon_expense_mu, excluded.target_bbm_cons_bg_mu);
INSERT INTO shipment_legs_items(id,ksuid,shipment_leg_id,from_port_id,to_port_id,distance_value,distance_value_mu,target_duration,target_duration_mu,target_avg_speed,target_avg_speed_mu,target_bbm_cons,target_bbm_cons_mu)
SELECT -id,'item-'||code,-trip,-origin,-dest,nm,'NM',interval '4 hours','hours',nm/4.0,'Knots',4*rate,'Liter'
FROM journeys ON CONFLICT (id) DO UPDATE SET target_duration_mu=excluded.target_duration_mu, target_avg_speed_mu=excluded.target_avg_speed_mu, target_bbm_cons_mu=excluded.target_bbm_cons_mu
WHERE shipment_legs_items.ksuid=excluded.ksuid AND (shipment_legs_items.target_duration_mu, shipment_legs_items.target_avg_speed_mu, shipment_legs_items.target_bbm_cons_mu) IS DISTINCT FROM (excluded.target_duration_mu, excluded.target_avg_speed_mu, excluded.target_bbm_cons_mu);
INSERT INTO daily_logs(id,ksuid,vessel_id,trip_year,trip_name,type,shipment_leg_id,standard_ae_liter_per_hour)
SELECT DISTINCT -trip,'daily-'||trip,-vessel,2026,'Trip Demo '||trip,'On Hire',-trip,10
FROM journeys ON CONFLICT DO NOTHING;
INSERT INTO leg_assumptions SELECT -id,code,load,300,eta,2,1 FROM journeys ON CONFLICT DO NOTHING;

CREATE TEMP TABLE readings(code text,n integer,at timestamptz,rob numeric) ON COMMIT DROP;
INSERT INTO readings SELECT split_part(label,'-',1),right(label,1)::int,at::timestamptz,rob
FROM (VALUES
('L01-1', '2026-11-01 06:00+07', 1080),
    ('L01-2', '2026-11-01 08:00+07', 1000),
    ('L01-3', '2026-11-01 14:00+07',  760),
    ('L02-1', '2026-11-04 06:00+07', 1060),
    ('L02-2', '2026-11-04 08:00+07', 1000),
    ('L02-3', '2026-11-04 11:00+07',  760),
    ('L03-1', '2026-11-07 06:00+07',  460),
    ('L03-2', '2026-11-07 08:00+07',  580),
    ('L03-3', '2026-11-07 10:00+07',  500),
    ('L04-1', '2026-11-10 06:00+07',  510),
    ('L04-2', '2026-11-10 08:00+07',  580),
    ('L04-3', '2026-11-10 10:00+07',  500),
    ('L05-1', '2026-11-13 06:00+07',  900),
    ('L05-2', '2026-11-13 08:00+07',  820),
    ('L05-3', '2026-11-13 10:00+07', NULL)) r(label,at,rob);
INSERT INTO readings
SELECT code,n,(day + time '06:00' + (n-1)*interval '2 hours') AT TIME ZONE 'Asia/Jakarta',
       CASE code WHEN 'L08' THEN 1200-(n-1)*60 WHEN 'L09' THEN 1200-(n-1)*60
                 WHEN 'L14' THEN (ARRAY[1200,1120,1010])[n] WHEN 'L17' THEN (ARRAY[1200,1140,1100])[n]
                 WHEN 'L10' THEN (ARRAY[1200,1120,1180])[n] WHEN 'L12' THEN 580-(n-1)*80
                 ELSE 1200-(n-1)*2*actual_rate END
FROM journeys CROSS JOIN generate_series(1,3)n WHERE id>5;
INSERT INTO daily_log_items(id,ksuid,daily_logs_id,datetime,shipment_leg_item_id,position,event,status,vessel_bbm_rob,vessel_bbm_rob_mu,vessel_fw_rob,vessel_fw_rob_mu,is_utilized,sequence_number)
SELECT -(j.id*10+r.n),r.code||'-'||r.n,-j.trip,r.at,-j.id,'River demo','Sailing','Sailing',r.rob,'Liter',100,'Liter',true,
       row_number() OVER(PARTITION BY j.trip ORDER BY r.at)
FROM readings r JOIN journeys j USING(code) ON CONFLICT (id) DO UPDATE SET vessel_bbm_rob_mu=excluded.vessel_bbm_rob_mu, vessel_fw_rob_mu=excluded.vessel_fw_rob_mu
WHERE daily_log_items.ksuid=excluded.ksuid AND (daily_log_items.vessel_bbm_rob_mu, daily_log_items.vessel_fw_rob_mu) IS DISTINCT FROM (excluded.vessel_bbm_rob_mu, excluded.vessel_fw_rob_mu);
INSERT INTO downtimes(id,ksuid,daily_log_item_id,activity,from_datetime,to_datetime,sequence_number)
VALUES(-1,'DT-01',-23,'Menunggu lalu lintas sungai','2026-11-04 09:00+07','2026-11-04 10:00+07',1),
      (-2,'DT-02',-153,'Menunggu','2026-11-21 08:15+07','2026-11-21 09:15+07',1),
      (-3,'DT-03',-153,'Siaga','2026-11-21 09:00+07','2026-11-21 09:30+07',2),
      (-4,'DT-04',-173,'Menunggu','2026-11-22 09:00+07','2026-11-22 10:00+07',1) ON CONFLICT DO NOTHING;

CREATE TEMP TABLE orders(id integer,log_id bigint,status text,qty int,received numeric) ON COMMIT DROP;
INSERT INTO orders VALUES(1,-32,'Completed',200,200),(2,-43,'Sent',250,0),(3,-82,'Completed',20,20),(4,-83,'Completed',20,20);
INSERT INTO purchase_orders(id,ksuid,purchase_order_number,purchase_order_date,purchase_order_type,vendor_name,vendor_address,status)
SELECT -o.id,'PO-'||o.id,'DEMO-'||o.id,l.datetime,'Bunker','Vendor Demo','Demo',o.status
FROM orders o JOIN daily_log_items l ON l.id=o.log_id ON CONFLICT DO NOTHING;
INSERT INTO purchase_order_items(id,ksuid,purchase_order_id,vessel_id,daily_log_items_id,quantity,amount,actual_quantity,actual_supply_date)
SELECT -o.id,'POI-'||o.id,-o.id,d.vessel_id,l.id,o.qty,0,o.received,CASE WHEN o.received>0 THEN l.datetime END
FROM orders o JOIN daily_log_items l ON l.id=o.log_id JOIN daily_logs d ON d.id=l.daily_logs_id ON CONFLICT DO NOTHING;
INSERT INTO sounding_reports(id,ksuid,vessel_id,sounding_type,sounding_date,usage_type,daily_log_item_id,quantity_transferred,quantity_transferred_mu,quantity_usage,quantity_usage_mu,status)
SELECT -r.id,'SR-'||r.id,d.vessel_id,r.kind,l.datetime,CASE WHEN r.kind='Usage' THEN 'End Trip' ELSE '' END,l.id,r.transfer,'Liter',r.used,'Liter','Completed'
FROM (VALUES(1,-42,'Transfer In',150,NULL::numeric),(2,-13,'Usage',NULL,240),(3,-92,'Transfer In',20,NULL),
            (4,-93,'Transfer In',20,NULL),(5,-113,'Usage',NULL,130),(6,-143,'Transfer Out',30,NULL)) r(id,log_id,kind,transfer,used)
JOIN daily_log_items l ON l.id=r.log_id JOIN daily_logs d ON d.id=l.daily_logs_id ON CONFLICT (id) DO UPDATE SET quantity_transferred_mu=excluded.quantity_transferred_mu, quantity_usage_mu=excluded.quantity_usage_mu, usage_type=excluded.usage_type
WHERE sounding_reports.ksuid=excluded.ksuid AND (sounding_reports.quantity_transferred_mu, sounding_reports.quantity_usage_mu, sounding_reports.usage_type) IS DISTINCT FROM (excluded.quantity_transferred_mu, excluded.quantity_usage_mu, excluded.usage_type);
COMMIT;
