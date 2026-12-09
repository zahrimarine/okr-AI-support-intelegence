"""Replay the agreed cases against the running isolated Barito dashboard."""
import argparse
import json
import urllib.request
from time import monotonic

parser = argparse.ArgumentParser()
parser.add_argument("--url", default="http://127.0.0.1:8791")
parser.add_argument("--model", help="Also run two-stage local inference for every case.")
parser.add_argument("--first-model-case", type=int, default=1, choices=range(1,16), metavar="1..15",
                    help="Re-run inference from this case; all data assertions still run.")
args = parser.parse_args()


def api(path, data=None):
    request = urllib.request.Request(args.url + "/api/" + path)
    if data is not None:
        request.data = json.dumps(data).encode()
        request.add_header("Content-Type", "application/json")
    with urllib.request.urlopen(request, timeout=390) as response:
        return json.load(response)


def check(ok, message):
    if not ok:
        raise AssertionError(message)


trips = api("trips")["trips"]
def case(n, **kwargs):
    trip = next(t for t in trips if t["VesselID"] == 317 and t["Name"] == f"TRIP {n} 2026")
    return dict(Trip=trip["ID"], **kwargs)


def read(req):
    return api("review", req)["review"]


def findings(r, kind):
    return [f for f in r["Findings"] if f["Kind"] == kind]


def passed(num, req, description, valid_actions=None):
    if args.model and num >= args.first_model_case:
        started = monotonic()
        ai = api("investigate", dict(req, Model=args.model))
        check(ai["Checks"] and ai["Evidence"] and ai["Explanation"].strip(), f"TC-{num}: AI tanpa bukti")
        if valid_actions:
            check(ai["Action"] in valid_actions, f"TC-{num}: tindakan {ai['Action']}")
        description += f" · {ai['Model']} / {ai['Action']} · {monotonic()-started:.1f} detik"
    print(f"TC-{num:02d}  trip #{req['Trip']}  {description}", flush=True)


normal = read(case(11))
check(not normal["Findings"] and normal["History"]["Low"] < normal["Totals"]["Liters"] < normal["History"]["High"], "normal")
passed(1, case(11), "Normal, histori tersedia", ["monitor"])
high = read(case(12))
source = findings(high, "konsumsi_tinggi")[0]["Logs"]
check({r["Seq"] for r in high["Logs"] if r["ID"] in source} == {20, 21, 22}, "log kontributor")
check(high["Contributions"][0]["Delta"] > 0 and all(r["Leg"] == high["Contributions"][0]["Leg"] for r in high["Logs"] if r["ID"] in source), "kontribusi leg dan log")
passed(2, case(12), f"Konsumsi tinggi pada log {source}", ["activity","route"])
low = read(case(13))
running = read(case(35))
check(findings(low, "konsumsi_rendah") and not running["Finished"] and not findings(running,"konsumsi_rendah"), "tahap trip")
check(running["History"]["Median"] < normal["History"]["Median"], "acuan progres")
passed(3, case(13), "Konsumsi rendah dan kontrol trip parsial")
offset = read(case(14))
leg = offset["Trip"]["Legs"][0]
scoped = case(14, Leg=leg["ID"])
check(not offset["Findings"] and findings(read(scoped), "konsumsi_tinggi"), "leg berlawanan")
passed(4, scoped, f"Leg #{leg['ID']} menyimpang, total trip wajar")
logs = normal["Logs"]
standby = next(l for l in logs if l["Activity"] == "Standby")
other = next(l for l in logs if l["Downtime"] and l["Activity"] != "Standby")
check(standby["Hours"] == 6 and abs(standby["Burn"]/6 - normal["Trip"]["AE"]) < 1 and other["Burn"]/other["Hours"] > normal["Trip"]["AE"]*2, "aktivitas")
passed(5, case(11), f"Standby log #{standby['ID']}, downtime saat sailing #{other['ID']}")
one = findings(read(case(22)), "konsumsi_tinggi")[0]["Detail"]
shared = findings(read(case(27)), "konsumsi_tinggi")[0]["Detail"]
check("operasi kapal ini" in one and "rute bersama" in shared, "atribusi")
passed(6, case(27), "Kenaikan kapal sendiri versus kenaikan bersama")
tf = read(case(15))
check(tf["Totals"]["Transfers"] == 4 and any("Transfer In" in f["Title"] for f in tf["Findings"]) and not findings(tf,"konsumsi_tinggi"), "transfer")
passed(7, case(15), "Empat transfer di tengah perjalanan", ["records"])
combo, repeated, split = (read(case(i)) for i in [16,17,19])
check(combo["Totals"]["Transfers"] == 4 and combo["Totals"]["PO"] == 2 and repeated["Totals"]["PO"] == 4, "frekuensi")
check(split["Totals"]["PO"] == 2 and split["Totals"]["Receipts"] == 4 and not findings(split,"volume_po"), "parsial")
passed(8, case(16), "PO, penerimaan bertahap dan frekuensi gabungan terpisah")
cap = findings(read(case(18)), "volume_po")[0]
check("2000 L" in cap["Detail"], "kapasitas")
passed(9, case(18), cap["Detail"], ["records"])
stock = running["Logs"][-1]["ROB"]
f = running["Forecast"]
check(f["State"] == "siapkan_po" and f["Samples"] >= 3 and f["Margin"] > 0, "pengisian di port")
passed(10, case(35), f"Margin {f['Margin']:.2f} L", ["po"])
distance = case(35, Sail=32, Wait=2)
far = read(distance)["Forecast"]
check(far["State"] == "evaluasi_transfer" and far["ReserveIn"] < 32, "transfer")
passed(11, distance, f"Skenario berlayar 32 jam, margin {far['Margin']:.2f} L", ["transfer"])
travel = (stock-f["Reserve"]-2*f["Idle"])/f["Rate"]
boundary = case(35, Sail=travel, Wait=2)
check(read(boundary)["Forecast"]["State"] == "tanpa_margin" and read(case(35,Sail=travel,Wait=4))["Forecast"]["State"] == "evaluasi_transfer", "batas cadangan")
passed(12, boundary, "Tambahan waktu standby mengubah keputusan", ["margin"])
req = case(35)
note = dict(req, Kind="po_prepared",Action="po", Note="Uji TC-13: operator telah menyiapkan PO.")
fid = api("feedback", note)
try:
    after = api("review", req)
    check("po" not in after["actions"] and "supply" in after["actions"] and after["review"]["Logs"][-1]["ROB"]==stock, "feedback")
    check(not any(n["ID"]==fid for n in api("review", case(11))["feedback"]), "cakupan")
    check(not any(n["ID"]==fid for n in api("review", case(35,Log=running["Logs"][-2]["ID"]))["feedback"]), "feedback masa depan")
    passed(13, req, "Feedback bertahan saat dibaca ulang; BBM ROB tetap", ["supply"])
finally:
    api("revoke",dict(req, FeedbackID=fid))
sparse = read(case(20))
check(findings(sparse,"histori_terbatas") and not sparse["History"]["Peers"], "histori minim")
passed(14,case(20),"Rute jarang, AI mengakui keterbatasan", ["history"])
periods = tf["Logs"]
before,after = (read(case(15, Log=periods[i-1]["ID"])) for i in [15,20])
check(before["Totals"]["Transfers"]==2 and after["Totals"]["Transfers"]==3, "replay transfer")
check(max(r["Seq"] for r in before["Logs"])==15 and all(x["End"] <= before["AsOf"] for x in (before["History"]["Own"] or [])), "bukti masa depan")
passed(15, case(15,Log=periods[19]["ID"]), "Replay log 15 dan 20 hanya melihat transaksi sampai saat itu")
