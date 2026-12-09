package main

import (
	ctx "context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"dailylog-poc/db"
)

type movement struct {
	ID       int
	Kind     string
	Quantity float64
	Before   *float64
	Ordered  string
	At       time.Time
}
type reading struct {
	ID, Seq, Leg, Header int
	At                   time.Time
	Activity, Reason     string
	ShipmentCodes        string
	Hours, Downtime      float64
	Burn, ROB            *float64
	Movements            []movement
}
type segment struct {
	ID, Number              int
	From, To, Load          string
	FromName, ToName, Label string
	Hours, NM               float64
}
type voyage struct {
	ID, VesselID                int
	Name, Vessel, Class         string
	Departure                   time.Time
	End                         *time.Time
	Reserve, Wait, Lead, ME, AE float64
	Capacity                    *float64
	Legs                        []segment
	Logs                        []reading `json:"-"`
}

func fleet(c ctx.Context, d *sql.DB) ([]voyage, error) {
	rows, e := d.QueryContext(c, db.BaritoRows)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var trips []voyage
	for rows.Next() {
		var v voyage
		var l segment
		var r reading
		var events []byte
		e = rows.Scan(&v.ID, &v.Name, &v.VesselID, &v.Vessel, &v.Class, &v.Departure, &v.End, &v.Reserve, &v.Wait, &v.Lead, &v.Capacity, &v.ME, &v.AE, &l.ID, &l.Number, &l.From, &l.To, &l.FromName, &l.ToName, &l.Load, &l.Hours, &l.NM, &r.ID, &r.Seq, &r.At, &r.Activity, &r.Hours, &r.Burn, &r.ROB, &r.Reason, &r.Downtime, &events, &r.Header, &r.ShipmentCodes)
		if e != nil {
			return nil, e
		}
		if e = json.Unmarshal(events, &r.Movements); e != nil {
			return nil, e
		}
		if len(trips) == 0 || trips[len(trips)-1].ID != v.ID {
			trips = append(trips, v)
		}
		t := &trips[len(trips)-1]
		if len(t.Legs) == 0 || t.Legs[len(t.Legs)-1].ID != l.ID {
			l.Label = fmt.Sprintf("Leg %d · %s → %s (%s)", l.Number, l.From, l.To, l.Load)
			t.Legs = append(t.Legs, l)
		}
		r.Leg = l.ID
		t.Logs = append(t.Logs, r)
	}
	return trips, rows.Err()
}

type sample struct {
	Trip, Vessel, Log            int
	TripName, VesselName, LogLeg string
	LogAt                        time.Time
	End                          time.Time
	Liters, Expected             float64
	PO, Transfers, Receipts      int
}
type totals struct {
	Liters, Expected, Hours          float64
	PO, Transfers, Receipts, Missing int
}

func target(v voyage, r reading) float64 {
	if r.Activity == "Standby" {
		return v.AE * r.Hours
	}
	return v.ME * r.Hours
}
func aggregate(v voyage, logs []reading) totals {
	var s totals
	orders := map[int]bool{}
	for _, r := range logs {
		if r.Burn == nil || *r.Burn < 0 {
			s.Missing++
		} else {
			s.Liters += *r.Burn
		}
		s.Hours += r.Hours
		s.Expected += target(v, r)
		for _, m := range r.Movements {
			if m.At.After(r.At) {
				continue
			}
			switch m.Kind {
			case "PO":
				orders[m.ID] = true
				if m.Quantity > 0 {
					s.Receipts++
				}
			case "Transfer In":
				s.Transfers++
			}
		}
	}
	s.PO = len(orders)
	return s
}
func legIndex(v voyage, id int) int {
	return slices.IndexFunc(v.Legs, func(l segment) bool { return l.ID == id })
}
func scopeLabel(v voyage, leg int) string {
	if leg == 0 {
		return "Seluruh trip"
	}
	if i := legIndex(v, leg); i >= 0 {
		return v.Legs[i].Label
	}
	return "Leg belum tersedia"
}

var wib = time.FixedZone("WIB", 7*60*60)
var bulan = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

func logTime(at time.Time) string {
	t := at.In(wib)
	return fmt.Sprintf("%d %s %d, %s WIB", t.Day(), bulan[t.Month()-1], t.Year(), t.Format("15:04:05"))
}

func logSource(v voyage, l reading) string {
	s := scopeLabel(v, l.Leg) + " · daily log " + logTime(l.At)
	if l.ShipmentCodes != "" {
		s += " · shipment " + l.ShipmentCodes
	}
	return s
}
func routeKey(l segment) string { return l.From + "/" + l.To + "/" + l.Load }
func sameRoute(a, b []segment) bool {
	if len(a) != len(b) {
		return false
	}
	for i, l := range a {
		if routeKey(l) != routeKey(b[i]) {
			return false
		}
	}
	return true
}
func legLogs(rows []reading, id int) []reading {
	if id == 0 {
		return rows
	}
	out := []reading{}
	for _, r := range rows {
		if r.Leg == id {
			out = append(out, r)
		}
	}
	return out
}

type comparison struct {
	Own, Peers        []sample
	Median, Low, High *float64
	Basis             string
}
type finding struct {
	Kind, Title, Detail string
	Logs                []int
}
type prediction struct {
	State, Basis                          string
	Sail, Wait, Rate, Idle, Reserve, Lead float64
	Arrival, Margin, ReserveIn, OrderIn   *float64
	Samples                               int
}
type legContribution struct {
	Leg                   int
	Route                 string
	Actual, Median, Delta float64
	Trips                 int
}
type review struct {
	Contributions []legContribution
	Trip          voyage
	AsOf          time.Time
	Scope, Log    int
	Finished      bool
	Logs          []reading
	Totals        totals
	History       comparison
	Findings      []finding
	Forecast      prediction
}

func sortedQuant(values []float64, p float64) float64 {
	sort.Float64s(values)
	return quantile(values, p)
}
func number(n float64) *float64 { return &n }

// Replay matched earlier voyages to the same leg and elapsed time. A completed voyage
// can only enter the historical pool after completion at the selected timestamp.
func comparableTrips(all []voyage, v voyage, logs []reading, asof time.Time, scope int, full bool) ([]sample, []sample, []float64) {
	var own, peers []sample
	var rates []float64
	last := logs[len(logs)-1]
	idx := legIndex(v, last.Leg)
	elapsed := aggregate(v, legLogs(logs, last.Leg)).Hours
	for _, past := range all {
		if past.ID == v.ID || past.End == nil || past.End.After(asof) || past.Class != v.Class || math.Abs(past.ME/v.ME-1) > .30 {
			continue
		}
		var rows []reading
		pi := idx
		if scope == 0 {
			if !sameRoute(v.Legs, past.Legs) {
				continue
			}
		} else {
			pi = slices.IndexFunc(past.Legs, func(l segment) bool { return routeKey(l) == routeKey(v.Legs[idx]) })
			if pi < 0 {
				continue
			}
		}
		leg := past.Legs[pi]
		var observed float64
		var sail, hrs float64
		for _, r := range past.Logs {
			if r.Leg == leg.ID && r.Activity == "Sailing" && r.Burn != nil && r.Hours > 0 {
				sail += *r.Burn
				hrs += r.Hours
			}
			if scope != 0 && r.Leg != leg.ID {
				continue
			}
			if r.Leg == leg.ID {
				observed += r.Hours
			}
			if !full && (legIndex(past, r.Leg) > pi || (r.Leg == leg.ID && observed > elapsed+.05)) {
				continue
			}
			rows = append(rows, r)
		}
		if hrs > 0 && past.VesselID == v.VesselID {
			rates = append(rates, sail/hrs)
		}
		if len(rows) == 0 {
			continue
		}
		s := aggregate(past, rows)
		if s.Missing > 0 {
			continue
		}
		source := rows[len(rows)-1]
		x := sample{Trip: past.ID, Vessel: past.VesselID, Log: source.ID, End: *past.End,
			TripName: past.Name, VesselName: past.Vessel, LogAt: source.At, LogLeg: scopeLabel(past, source.Leg),
			Liters: s.Liters, Expected: s.Expected, PO: s.PO, Transfers: s.Transfers, Receipts: s.Receipts}
		if past.VesselID == v.VesselID {
			own = append(own, x)
		} else {
			peers = append(peers, x)
		}
	}
	newest := func(list []sample) []sample {
		sort.Slice(list, func(i, j int) bool { return list[i].End.After(list[j].End) })
		return list[:min(12, len(list))]
	}
	return newest(own), newest(peers), rates
}
func classify(s totals, h *comparison) string {
	var values []float64
	if len(h.Own) >= 3 {
		h.Basis = "kapal sendiri"
		for _, x := range h.Own {
			values = append(values, x.Liters)
		}
	} else {
		ships := map[int]bool{}
		for _, x := range h.Peers {
			ships[x.Vessel] = true
			if x.Expected > 0 {
				values = append(values, x.Liters/x.Expected*s.Expected)
			}
		}
		if len(ships) < 2 || len(values) < 4 {
			return "histori_terbatas"
		}
		h.Basis = "kapal sekelas, dinormalisasi terhadap target"
	}
	median := sortedQuant(values, .5)
	q1, q3 := quantile(values, .25), quantile(values, .75)
	low := math.Min(median*.85, q1-1.5*(q3-q1))
	high := math.Max(median*1.15, q3+1.5*(q3-q1))
	h.Median = &median
	h.Low = &low
	h.High = &high
	if s.Liters > high {
		return "konsumsi_tinggi"
	}
	if s.Liters < low {
		return "konsumsi_rendah"
	}
	return "wajar"
}

// Use the same trips and replay cutoff as the trip benchmark. Median deltas
// for individual legs are diagnostic and need not sum to the trip median delta.
func legContributions(all []voyage, v voyage, rows []reading, h comparison, high bool) []legContribution {
	samples := h.Own
	peers := len(samples) < 3
	if peers {
		samples = h.Peers
	}
	cutoffs := make(map[int]int, len(samples))
	for _, s := range samples {
		cutoffs[s.Trip] = s.Log
	}
	var result []legContribution
	for idx, leg := range v.Legs {
		current := legLogs(rows, leg.ID)
		if len(current) == 0 {
			continue
		}
		actual := aggregate(v, current)
		var values []float64
		for _, past := range all {
			last, ok := cutoffs[past.ID]
			if !ok || idx >= len(past.Legs) {
				continue
			}
			cutoff := slices.IndexFunc(past.Logs, func(r reading) bool { return r.ID == last })
			if cutoff < 0 {
				continue
			}
			matched := legLogs(past.Logs[:cutoff+1], past.Legs[idx].ID)
			if len(matched) == 0 {
				continue
			}
			previous := aggregate(past, matched)
			value := previous.Liters
			if peers {
				if previous.Expected <= 0 {
					continue
				}
				value = value / previous.Expected * actual.Expected
			}
			values = append(values, value)
		}
		if len(values) == 0 {
			continue
		}
		med := sortedQuant(values, .5)
		result = append(result, legContribution{leg.ID, routeKey(leg), actual.Liters, med, actual.Liters - med, len(values)})
	}
	sort.SliceStable(result, func(i, j int) bool {
		if high {
			return result[i].Delta > result[j].Delta
		}
		return result[i].Delta < result[j].Delta
	})
	return result
}
func contributors(v voyage, logs []reading, high bool) []int {
	candidates := slices.Clone(logs)
	diff := func(r reading) float64 {
		if r.Burn == nil {
			return 0
		}
		return *r.Burn - target(v, r)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if high {
			return diff(candidates[i]) > diff(candidates[j])
		}
		return diff(candidates[i]) < diff(candidates[j])
	})
	var ids []int
	for _, r := range candidates[:min(3, len(candidates))] {
		ids = append(ids, r.ID)
	}
	return ids
}
func predict(v voyage, logs []reading, rates []float64, sail, wait *float64) prediction {
	last := logs[len(logs)-1]
	leg := v.Legs[legIndex(v, last.Leg)]
	elapsed := aggregate(v, legLogs(logs, leg.ID)).Hours
	f := prediction{State: "data_kurang", Basis: "target mesin utama", Rate: v.ME, Idle: v.AE, Reserve: v.Reserve, Lead: v.Lead, Wait: v.Wait, Sail: math.Max(0, leg.Hours-elapsed), Samples: len(rates)}
	if len(rates) >= 3 {
		f.Rate = sortedQuant(rates, .5)
		f.Basis = "median laju berlayar trip sebanding"
	}
	if sail != nil {
		f.Sail = *sail
	}
	if wait != nil {
		f.Wait = *wait
	}
	if last.ROB == nil || f.Rate <= 0 || f.Idle <= 0 {
		return f
	}
	rob := *last.ROB
	arrival := rob - f.Sail*f.Rate - f.Wait*f.Idle
	margin := arrival - f.Reserve
	f.Arrival = &arrival
	f.Margin = &margin
	available := math.Max(0, rob-f.Reserve)
	reserveIn := available / f.Rate
	if reserveIn > f.Sail {
		reserveIn = f.Sail + (available-f.Sail*f.Rate)/f.Idle
	}
	f.ReserveIn = &reserveIn
	f.OrderIn = number(math.Max(0, f.Sail+f.Wait-f.Lead))
	switch {
	case margin < -.01:
		f.State = "evaluasi_transfer"
	case math.Abs(margin) <= .01:
		f.State = "tanpa_margin"
	default:
		f.State = "siapkan_po"
	}
	return f
}
func analyzeVoyage(all []voyage, id, logid, scope int, sail, wait *float64) (review, error) {
	var out review
	i := slices.IndexFunc(all, func(v voyage) bool { return v.ID == id })
	if i < 0 {
		return out, fmt.Errorf("Trip tidak ditemukan.")
	}
	v := all[i]
	rows := v.Logs
	if logid != 0 {
		j := slices.IndexFunc(rows, func(r reading) bool { return r.ID == logid })
		if j < 0 {
			return out, fmt.Errorf("Log tidak ditemukan pada trip.")
		}
		if scope != 0 && rows[j].Leg != scope {
			return out, fmt.Errorf("Log berada di luar leg terpilih.")
		}
		rows = rows[:j+1]
	}
	rows = legLogs(rows, scope)
	if len(rows) == 0 {
		return out, fmt.Errorf("Belum ada log pada cakupan ini.")
	}
	last := rows[len(rows)-1]
	full := v.End != nil && !v.End.After(last.At)
	if scope != 0 {
		idx := legIndex(v, scope)
		if idx+1 < len(v.Legs) && logid == 0 && len(legLogs(v.Logs, v.Legs[idx+1].ID)) > 0 {
			full = true
		}
	}
	visible := v
	if v.End != nil && v.End.After(last.At) {
		visible.End = nil
	}
	out = review{Trip: visible, Log: last.ID, Scope: scope, AsOf: last.At, Finished: full, Logs: rows, Totals: aggregate(v, rows), Findings: []finding{}}
	var rates []float64
	out.History.Own, out.History.Peers, rates = comparableTrips(all, v, rows, last.At, scope, full)
	f := func(kind, title, detail string, ids ...int) {
		out.Findings = append(out.Findings, finding{kind, title, detail, ids})
	}
	for _, r := range rows {
		for _, m := range r.Movements {
			if m.Kind != "PO" || m.At.After(r.At) {
				continue
			}
			if v.Capacity == nil || m.Before == nil {
				f("kapasitas_kurang", "Kapasitas perlu dikonfirmasi", "Periksa kapasitas tangki dan BBM ROB sebelum isi.", r.ID)
			} else if m.Quantity > *v.Capacity-*m.Before+.01 {
				f("volume_po", "Penerimaan melebihi ruang tangki", fmt.Sprintf("%s · %.0f L diterima, ruang %.0f L. Selisih %.0f L.", strings.TrimSpace("PO "+m.Ordered), m.Quantity, *v.Capacity-*m.Before, m.Quantity-(*v.Capacity-*m.Before)), r.ID)
			}
		}
	}
	status := classify(out.Totals, &out.History)
	if out.Totals.Missing > 0 {
		f("data_kurang", "Konsumsi belum lengkap", fmt.Sprintf("%d log memerlukan pemeriksaan satuan atau angka.", out.Totals.Missing))
	} else if status == "konsumsi_tinggi" || status == "konsumsi_rendah" {
		attribution := "Pembanding antarkapal belum cukup untuk atribusi."
		if len(out.History.Own) >= 3 {
			ships := map[int]bool{}
			shared := 0
			prior := *out.History.Median
			for _, p := range out.History.Peers {
				if last.At.Sub(p.End) > 7*24*time.Hour || ships[p.Vessel] || p.Expected <= 0 {
					continue
				}
				ships[p.Vessel] = true
				if p.Liters/p.Expected*out.Totals.Expected > prior*1.15 {
					shared++
				}
			}
			if len(ships) >= 2 {
				if shared >= 2 {
					attribution = "Kenaikan juga terlihat pada kapal sejalur. Periksa kondisi rute bersama."
				} else {
					attribution = "Periksa pencatatan dan operasi kapal ini sebelum menyarankan inspeksi."
				}
			}
		}
		contributingRows := rows
		if scope == 0 {
			out.Contributions = legContributions(all, v, rows, out.History, status == "konsumsi_tinggi")
			if len(out.Contributions) > 0 {
				contributingRows = legLogs(rows, out.Contributions[0].Leg)
			}
		}
		ids := contributors(v, contributingRows, status == "konsumsi_tinggi")
		scopeName := v.Name
		if scope != 0 {
			scopeName = scopeLabel(v, scope)
		}
		detail := fmt.Sprintf("%s %.0f L terhadap median %.0f L. %s", scopeName, out.Totals.Liters, *out.History.Median, attribution)
		f(status, strings.ReplaceAll(status, "_", " "), detail, ids...)
	} else if status == "histori_terbatas" {
		f(status, "Histori sebanding belum cukup", "Periksa target leg dan kumpulkan perjalanan searah dengan kondisi muatan sebanding.")
	}
	if len(out.History.Own) >= 3 {
		for _, kind := range []string{"PO", "Transfer In", "Pengisian gabungan"} {
			count := func(po, tf, receipts int) int {
				switch kind {
				case "PO":
					return po
				case "Transfer In":
					return tf
				default:
					return receipts + tf
				}
			}
			var vals []float64
			for _, p := range out.History.Own {
				vals = append(vals, float64(count(p.PO, p.Transfers, p.Receipts)))
			}
			med := sortedQuant(vals, .5)
			q1, q3 := quantile(vals, .25), quantile(vals, .75)
			now := count(out.Totals.PO, out.Totals.Transfers, out.Totals.Receipts)
			if float64(now) > math.Max(1, q3+1.5*(q3-q1)) {
				var ids []int
				for _, r := range rows {
					for _, m := range r.Movements {
						if m.Kind == kind || (kind == "Pengisian gabungan" && (m.Kind == "PO" || m.Kind == "Transfer In")) {
							ids = append(ids, r.ID)
							break
						}
					}
				}
				f("frekuensi", kind+" lebih sering", fmt.Sprintf("%d kejadian, median %.0f dari %d trip. Periksa volume, waktu, dan tahapan pengiriman.", now, med, len(vals)), ids...)
			}
		}
	}
	out.Forecast = predict(v, rows, rates, sail, wait)
	if full && scope == 0 {
		out.Forecast.State = "trip_selesai"
	}
	return out, nil
}
