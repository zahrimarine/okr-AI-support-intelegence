"""Check seeded demo via the running Go server. --model also runs local inference."""
import argparse
import json
from urllib.request import Request, urlopen

parser = argparse.ArgumentParser()
parser.add_argument("--url", default="http://127.0.0.1:8787")
parser.add_argument("--model", help="Installed Ollama model for all 18 cases and simulations")
args = parser.parse_args()


def api(path, data=None):
    req = Request(args.url + "/api/" + path)
    if data is not None:
        req.data = json.dumps(data).encode()
        req.add_header("Content-Type", "application/json")
    with urlopen(req, timeout=190) as response:
        return json.load(response)


rows = {r["leg_id"]: r for r in api("dashboard")["legs"]}
checks = {
    "L01": lambda r: r["consumption_l"] == r["expected_l"] == r["reported_usage_l"] == 240,
    "L02": lambda r: r["expected_l"] == 70 and r["consumption_l"] == 240 and r["downtime_h"] == 1,
    "L03": lambda r: r["forecast"]["po_by"].startswith("2026-11-07T11:00") and r["hours_to_reserve"] == 5,
    "L04": lambda r: r["forecast"]["state"] == "cek_transfer" and r["po_pending_l"] == 250,
    "L05": lambda r: "missing_rob" in r["data_issues"] and r["forecast"]["reserve_at"] is None,
    "L06": lambda r: r["history_comparison"]["investigation_signal"] == "check_vessel_records_and_operation",
    "L07": lambda r: r["history_comparison"]["investigation_signal"] == "check_shared_route_conditions",
    "L08": lambda r: r["po_count"] == 2 and r["operational_history"]["po"]["high"] and r["consumption_l"] == 80,
    "L09": lambda r: r["transfer_in_count"] == 2 and r["operational_history"]["transfer"]["high"] and r["consumption_l"] == 80,
    "L10": lambda r: "inconsistent_fuel_balance" in r["data_issues"] and r["hours_to_reserve"] is None,
    "L11": lambda r: "usage_mismatch" in r["data_issues"] and r["consumption_l"] == 80 and r["reported_usage_l"] == 130 and r["forecast"]["reserve_at"] is None,
    "L12": lambda r: r["po_pending_l"] == 0 and r["forecast"]["transfer_by"].startswith("2026-12-04T12:00"),
    "L13": lambda r: r["operational_history"]["repeated"] and len(r["operational_history"]["recent"]) == 5,
    "L14": lambda r: r["transfer_out_l"] == 30 and r["consumption_l"] == 80,
    "L15": lambda r: r["downtime_invalid"] and r["expected_l"] is None and r["hours_to_reserve"] is None,
    "L16": lambda r: r["history_comparison"]["current_actual_to_expected"] == 1.175,
    "L17": lambda r: r["load_state"] == "Ballast" and r["consumption_l"] == r["expected_l"] == 40,
    "L18": lambda r: r["history_comparison"]["current_actual_to_expected"] == 0.25,
}
for code, check in checks.items():
    if not check(rows[code]):
        raise ValueError(f"Unexpected evidence for {code}")
    if args.model:
        result = api("analysis", {"provider": "local", "model": args.model, "leg": code})
        a = result["analysis"]
        if result["leg"] != code or len(set(a["sinyal"])) < 2 or not a["tindakan"]:
            raise ValueError(f"Missing decision or evidence for {code}")
        print(code, a["status"], a["tindakan"], flush=True)
    else:
        print(code, "OK")
if args.model:
    for eta in (3, 5, 8):
        result = api("simulation", {"provider": "local", "model": args.model, "leg": "L04", "eta_hours": eta})
        if result["margin_hours"] != 5 - eta:
            raise ValueError(f"Wrong margin at ETA {eta}")
        print("L04", eta, result["analysis"]["tindakan"], flush=True)
    latest = next(r for r in api("dashboard")["legs"] if r["leg_id"] == "L04")
    if latest != rows["L04"]:
        raise ValueError("Actual L04 changed during simulation")
