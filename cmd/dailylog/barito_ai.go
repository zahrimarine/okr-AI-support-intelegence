package main

import (
	ctx "context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

//go:embed barito_rules.md
var rules string

const ruleVersion = "Barito 1.1"

type feedback struct {
	ID, Trip, Leg, Log int
	Kind, Action, Note string
	At                 time.Time
}
type evidence struct{ ID, Source, Text string }
type recommendation struct {
	Model, Version, Context, Action, Advice, Explanation, Question string
	Checks                                                         []string
	Evidence                                                       []evidence
}

var actionText = map[string]string{
	"monitor": "Pantau pencatatan berikutnya.", "records": "Cocokkan dokumen dan data BBM pada log sumber.", "route": "Bandingkan kondisi rute dan operasi kapal sejalur.", "activity": "Verifikasi aktivitas, muatan dan kondisi mesin pada leg terkait.", "history": "Lengkapi perjalanan pembanding yang searah.", "po": "Siapkan PO untuk titik pengisian berikutnya.", "supply": "Konfirmasi jadwal penerimaan dengan supplier.", "transfer": "Cek kapal pemberi atau titik isi yang dapat dijangkau sebelum cadangan.", "margin": "Konfirmasi waktu pasokan karena margin cadangan habis saat pengisian.",
}

func actions(r review, notes []feedback) []string {
	var ids []string
	for _, f := range r.Findings {
		switch f.Kind {
		case "volume_po", "kapasitas_kurang", "frekuensi", "data_kurang":
			ids = append(ids, "records")
		case "konsumsi_tinggi", "konsumsi_rendah":
			ids = append(ids, "activity", "route")
		case "histori_terbatas":
			ids = append(ids, "history")
		}
	}
	forecast := map[string]string{"evaluasi_transfer": "transfer", "tanpa_margin": "margin", "siapkan_po": "po", "data_kurang": "records"}[r.Forecast.State]
	if forecast != "" {
		ids = append(ids, forecast)
	}
	for _, n := range notes {
		switch n.Kind {
		case "po_prepared":
			ids = slices.DeleteFunc(ids, func(s string) bool { return s == "po" })
			if forecast == "po" {
				ids = append(ids, "supply")
			}
		case "irrelevant":
			ids = slices.DeleteFunc(ids, func(s string) bool { return s == n.Action })
		}
	}
	if len(ids) == 0 {
		ids = append(ids, "monitor")
	}
	var unique []string
	for _, id := range ids {
		if !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	return unique
}
func marshal(v any) string { b, _ := json.Marshal(v); return string(b) }

func caseContext(r review) string {
	last := r.Logs[len(r.Logs)-1]
	parts := []string{r.Trip.Vessel, r.Trip.Name}
	if r.Scope == 0 {
		parts = append(parts, "Seluruh trip")
	}
	parts = append(parts, "Dinilai hingga daily log "+logTime(last.At), scopeLabel(r.Trip, last.Leg))
	if last.ShipmentCodes != "" {
		parts = append(parts, "shipment "+last.ShipmentCodes)
	}
	return strings.Join(parts, " · ")
}

func findingEvidence(r review) []evidence {
	out := make([]evidence, 0, len(r.Findings))
	for i, f := range r.Findings {
		source := r.Trip.Name + " · " + scopeLabel(r.Trip, r.Scope)
		if len(f.Logs) > 0 {
			index := slices.IndexFunc(r.Logs, func(l reading) bool { return l.ID == f.Logs[0] })
			if index >= 0 {
				source = r.Trip.Name + " · " + logSource(r.Trip, r.Logs[index])
			}
		}
		out = append(out, evidence{fmt.Sprintf("temuan-%d", i+1), source, f.Title + ". " + f.Detail})
	}
	return out
}

func evidenceFor(r review, check string) []evidence {
	t := r.Totals
	last := r.Logs[len(r.Logs)-1]
	id := fmt.Sprintf("trip-%d", r.Trip.ID)
	switch check {
	case "histori":
		result := []evidence{{id, r.Trip.Name + " · " + scopeLabel(r.Trip, r.Scope), fmt.Sprintf("%.1f L dari %d log. %d trip sendiri dan %d trip kapal sekelas ditampilkan.", t.Liters, len(r.Logs), len(r.History.Own), len(r.History.Peers))}}
		if r.History.Median != nil {
			result[0].Text += fmt.Sprintf(" Median %.1f L, ambang %.1f–%.1f L.", *r.History.Median, *r.History.Low, *r.History.High)
		}
		for _, set := range [][]sample{r.History.Own, r.History.Peers} {
			for _, s := range set[:min(3, len(set))] {
				result = append(result, evidence{fmt.Sprintf("histori-%d", s.Trip), s.VesselName + " · " + s.TripName, fmt.Sprintf("Konsumsi pembanding %.1f L · %d PO dan %d transfer. Batas pembacaan pada %s, daily log %s.", s.Liters, s.PO, s.Transfers, s.LogLeg, logTime(s.LogAt))})
			}
		}
		return result
	case "aktivitas":
		var result []evidence
		for _, l := range r.Contributions[:min(2, len(r.Contributions))] {
			result = append(result, evidence{fmt.Sprintf("leg-%d", l.Leg), r.Trip.Name + " · " + scopeLabel(r.Trip, l.Leg), fmt.Sprintf("Konsumsi leg %.0f L, median %.0f L dari %d trip, selisih %+.0f L.", l.Actual, l.Median, l.Trips, l.Delta)})
		}
		var ids []int
		for _, f := range r.Findings {
			if strings.HasPrefix(f.Kind, "konsumsi") {
				ids = append(ids, f.Logs...)
			}
		}
		if len(ids) == 0 {
			for _, l := range r.Logs {
				if l.Downtime > 0 {
					ids = append(ids, l.ID)
				}
			}
			ids = append(ids, last.ID)
		}
		for _, i := range ids[:min(len(ids), 4)] {
			for _, l := range r.Logs {
				if l.ID == i {
					result = append(result, evidence{fmt.Sprintf("log-%d", i), r.Trip.Name + " · " + logSource(r.Trip, l), fmt.Sprintf("%s %.2f jam · %s · downtime %.2f jam. %s", l.Activity, l.Hours, liters(l.Burn), l.Downtime, l.Reason)})
					break
				}
			}
		}
		return result
	case "transaksi":
		result := []evidence{{"jumlah", r.Trip.Name + " · " + scopeLabel(r.Trip, r.Scope), fmt.Sprintf("%d PO, %d penerimaan PO, %d Transfer In.", t.PO, t.Receipts, t.Transfers)}}
		for _, l := range r.Logs {
			for _, m := range l.Movements {
				if (m.Kind == "PO" || m.Kind == "Transfer In") && !m.At.After(l.At) {
					result = append(result, evidence{fmt.Sprintf("transaksi-%s-%d-log-%d", m.Kind, m.ID, l.ID), r.Trip.Name + " · " + logSource(r.Trip, l), fmt.Sprintf("%s %.0f L. BBM ROB sebelum pengiriman %s, kapasitas simulasi %s.", strings.TrimSpace(m.Kind+" "+m.Ordered), m.Quantity, liters(m.Before), liters(r.Trip.Capacity))})
				}
			}
		}
		return result
	case "cadangan":
		f := r.Forecast
		return []evidence{{fmt.Sprintf("proyeksi-%d", last.ID), r.Trip.Name + " · " + logSource(r.Trip, last), fmt.Sprintf("BBM ROB %s · cadangan %.0f L · berlayar %.2f jam × %.2f L/jam dan tunggu %.2f jam × %.2f L/jam · margin %s · %s (%d trip). Status %s.", liters(last.ROB), f.Reserve, f.Sail, f.Rate, f.Wait, f.Idle, liters(f.Margin), f.Basis, f.Samples, f.State)}}
	}
	return nil
}
func liters(p *float64) string {
	if p == nil {
		return "belum tersedia"
	}
	return fmt.Sprintf("%.1f L", *p)
}
func enum(ids []string) map[string]any { return map[string]any{"type": "string", "enum": ids} }
func strArray(item any, maxItems int) map[string]any {
	return map[string]any{"type": "array", "minItems": 1, "maxItems": maxItems, "items": item}
}
func object(properties map[string]any, required ...string) map[string]any {
	return map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
}
func investigate(c ctx.Context, p provider, r review, notes []feedback) (recommendation, error) {
	choices := actions(r, notes)
	checks := []string{"histori", "aktivitas", "transaksi", "cadangan"}
	findings := findingEvidence(r)
	var summaries, operatorNotes, routes []string
	for _, f := range findings {
		summaries = append(summaries, f.Source+" · "+f.Text)
	}
	for _, n := range notes {
		operatorNotes = append(operatorNotes, n.Kind+" · "+scopeLabel(r.Trip, n.Leg)+" · daily log "+logTime(n.At)+" · "+n.Note)
	}
	for _, l := range r.Trip.Legs {
		if r.Scope == 0 || r.Scope == l.ID {
			routes = append(routes, l.Label+" · "+l.FromName+" → "+l.ToName)
		}
	}
	overview := map[string]any{"cakupan": caseContext(r), "rute_direncanakan": routes, "total": r.Totals, "temuan": summaries, "proyeksi": r.Forecast.State, "feedback": operatorNotes, "opsi": choices}
	var answer recommendation
	answer.Model = p.Model
	answer.Version = ruleVersion
	answer.Context = caseContext(r)
	raw, e := p.generate(c, rules+" Pilih satu atau dua pemeriksaan yang menjawab temuan prioritas.", marshal(overview), object(map[string]any{"checks": strArray(enum(checks), 2)}, "checks"))
	if e != nil {
		return answer, e
	}
	var plan struct{ Checks []string }
	if json.Unmarshal([]byte(raw), &plan) != nil || len(plan.Checks) < 1 || len(plan.Checks) > 2 {
		return answer, errors.New("Rencana pemeriksaan model belum valid.")
	}
	for _, check := range plan.Checks {
		if !slices.Contains(checks, check) {
			return answer, errors.New("Pemeriksaan di luar daftar.")
		}
		if !slices.Contains(answer.Checks, check) {
			answer.Checks = append(answer.Checks, check)
		}
	}
	evidenceList := findings
	for _, check := range answer.Checks {
		evidenceList = append(evidenceList, evidenceFor(r, check)...)
	}
	if r.Forecast.State != "trip_selesai" && !slices.Contains(answer.Checks, "cadangan") {
		evidenceList = append(evidenceList, evidenceFor(r, "cadangan")...)
	}
	for _, n := range notes {
		evidenceList = append(evidenceList, evidence{fmt.Sprintf("masukan-%d", n.ID), r.Trip.Name + " · " + scopeLabel(r.Trip, n.Leg) + " · daily log " + logTime(n.At), n.Kind + " · " + n.Note})
	}
	var refs []string
	promptEvidence := make(map[string]string, len(evidenceList))
	for i, ev := range evidenceList {
		ref := fmt.Sprintf("E%d", i+1)
		refs = append(refs, ref)
		promptEvidence[ref] = ev.Source + " · " + ev.Text
	}
	opts := map[string]string{}
	for _, a := range choices {
		opts[a] = actionText[a]
	}
	properties := map[string]any{"action": enum(choices), "evidence": strArray(enum(refs), 4), "explanation": map[string]string{"type": "string"}, "question": map[string]string{"type": "string"}}
	raw, e = p.generate(c, rules+" Pilih satu tindakan dari opsi. Tulis satu kalimat interpretasi untuk operator. Sebut nama trip persis dari sumber. Saat menunjuk log tertentu gunakan rute leg dan waktu WIB pada bukti tersebut. Salin nama, rute dan waktu apa adanya. Kode E hanya untuk field evidence. Isi question hanya bila perlu konfirmasi. Kejadian selesai ditinjau secara retrospektif.", marshal(map[string]any{"ringkasan": overview, "opsi": opts, "bukti": promptEvidence}), object(properties, "action", "evidence", "explanation", "question"))
	if e != nil {
		return answer, e
	}
	var pick struct {
		Action, Explanation, Question string
		Evidence                      []string
	}
	if json.Unmarshal([]byte(raw), &pick) != nil || !slices.Contains(choices, pick.Action) || len(pick.Evidence) == 0 || strings.TrimSpace(pick.Explanation) == "" {
		return answer, errors.New("Jawaban model belum dapat ditautkan ke bukti.")
	}
	for _, ref := range pick.Evidence {
		idx := slices.Index(refs, ref)
		if idx < 0 {
			return answer, errors.New("Referensi bukti model tidak tersedia.")
		}
		if !slices.Contains(answer.Evidence, evidenceList[idx]) {
			answer.Evidence = append(answer.Evidence, evidenceList[idx])
		}
	}
	answer.Action = pick.Action
	answer.Advice = opts[pick.Action]
	answer.Explanation = pick.Explanation
	answer.Question = pick.Question
	// Consumption amounts belong to a specific scope. Render the measured
	// comparison from its source, even when the model cites a contributing log.
	for _, f := range r.Findings {
		if f.Kind != "konsumsi_tinggi" && f.Kind != "konsumsi_rendah" {
			continue
		}
		answer.Explanation = fmt.Sprintf("%s · %s mencatat %.0f L, dengan median pembanding %.0f L.", r.Trip.Name, scopeLabel(r.Trip, r.Scope), r.Totals.Liters, *r.History.Median)
		if len(r.Contributions) > 0 {
			leg := r.Contributions[0]
			answer.Explanation += fmt.Sprintf(" Kontribusi terbesar berasal dari %s dengan konsumsi %.0f L dan median leg %.0f L.", scopeLabel(r.Trip, leg.Leg), leg.Actual, leg.Median)
		}
		if len(f.Logs) > 0 {
			for _, log := range r.Logs {
				if log.ID == f.Logs[0] {
					answer.Explanation += " Periksa " + logSource(r.Trip, log) + "."
					break
				}
			}
		}
		answer.Question = "Apakah catatan kegiatan dan muatan mendukung konsumsi yang tercatat?"
		break
	}
	return answer, nil
}
