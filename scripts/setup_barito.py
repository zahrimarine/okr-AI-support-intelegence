"""Provision the isolated local demo. Re-running preserves records and feedback."""
import json
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
HOST = "127.0.0.1"
DEMO = "barging_barito_demo"


def run(args, **kwargs):
    return subprocess.run(args, check=True, text=True, **kwargs)


def query(db, sql):
    return run(["psql", "-XwAt", "-h", HOST, "-d", db, "-v", "ON_ERROR_STOP=1", "-c", sql],
               capture_output=True).stdout.strip()


def main():
    migration = (ROOT / "db/barito_verification.sql").read_text()
    if not query("postgres", "select 1 from pg_database where datname='barging_barito_demo'"):
        run(["createdb", "-h", HOST, DEMO])
    if query(DEMO, "select to_regclass('public.barito_dataset') is not null") == "t":
        query(DEMO, migration)
        print("Dataset sudah tersedia. Data dan feedback dipertahankan.")
        return
    if query(DEMO, "select count(*) from pg_tables where schemaname='public'") != "0":
        raise SystemExit("Database tujuan sudah berisi data lain.")
    # Schema only. No production transactions or contact/document fields are copied.
    schema = run(["pg_dump", "-w", "-h", HOST, "-d", "barging", "--schema-only", "-n",
                  "public", "--exclude-table=public.ai_okr_*", "--no-owner", "--no-acl"],
                 capture_output=True).stdout
    ports = query("barging", """select json_agg(p order by id) from
        (select id,name,code,type,latitude,longitude,location from port_profiles
        where id in (98,68,275,141)) p""")
    # Older Barging environments may have no rows or marker tables from the legacy PoC.
    exclude_legacy = ""
    if query("barging", "select to_regclass('public.ai_okr_public_trips') is not null") == "t":
        exclude_legacy = "and not exists (select 1 from public.ai_okr_public_trips o where o.shipment_leg_id=d.shipment_leg_id)"
    ships = query("barging", f"""select json_agg(v order by id) from
        (select v.id,v.name,v.type,percentile_disc(.5) within group(order by d.standard_me_liter_per_hour) me,
        percentile_disc(.5) within group(order by d.standard_ae_liter_per_hour) ae
        from vessel_profiles v join daily_logs d on d.vessel_id=v.id
        where v.id in (317,320,390) and d.deleted_at is null {exclude_legacy}
        group by v.id,v.name,v.type) v""")
    if len(json.loads(ports)) != 4 or len(json.loads(ships)) != 3:
        raise SystemExit("Master Barito belum lengkap.")
    seed = (ROOT / "db/barito_seed.sql").read_text()
    run(["psql", "-Xwq", "-h", HOST, "-d", DEMO, "-1", "-v", "ON_ERROR_STOP=1",
         "-v", "ports="+ports, "-v", "ships="+ships], input=schema.replace("CREATE SCHEMA public;", "CREATE SCHEMA IF NOT EXISTS public;")+"\n"+seed+"\n"+migration)


if __name__ == "__main__":
    main()
