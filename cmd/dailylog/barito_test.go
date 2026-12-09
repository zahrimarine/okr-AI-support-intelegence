package main

import (
	ctx "context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestBaritoStandbyAndDowntime(t *testing.T) {
	v := voyage{ME: 100, AE: 5}
	r := reading{Activity: "Standby", Hours: 6, Downtime: 6, Reason: "Menunggu alur"}
	if got := target(v, r); got != 30 {
		t.Fatalf("target standby %v", got)
	}
	r.Activity = "Sailing"
	if got := target(v, r); got != 600 {
		t.Fatalf("alasan downtime mengubah status mesin: %v", got)
	}
}

func TestBaritoAIUsesNamedSourcesAtTheTimeOfTheLog(t *testing.T) {
	at := time.Date(2026, 4, 24, 8, 37, 4, 0, time.UTC)
	seg := segment{ID: 98112, Label: "Leg 2 · ORB → MRB (Laden)"}
	row := reading{ID: 98490, Leg: seg.ID, At: at, ShipmentCodes: "BRT/2026/12/A"}
	r := review{
		Trip:  voyage{ID: 98047, Vessel: "TB. Barito", Name: "TRIP 12 2026", Legs: []segment{seg}},
		Scope: seg.ID, Logs: []reading{row}, AsOf: at, Forecast: prediction{State: "trip_selesai"},
		History: comparison{Peers: []sample{{Trip: 98046, TripName: "TRIP 11 2026", VesselName: "TB. Hulu",
			LogLeg: seg.Label, LogAt: at.Add(-24 * time.Hour), End: at.Add(-23 * time.Hour)}}},
	}
	var calls int
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var body struct{ Messages []struct{ Content string } }
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		prompt := body.Messages[1].Content
		for _, id := range []string{"98112", "98490", "98047", "98046"} {
			if strings.Contains(prompt, id) {
				t.Errorf("internal ID in prompt: %s", id)
			}
		}
		for _, want := range []string{"TB. Barito", r.Trip.Name, seg.Label, "24 Apr 2026, 15:37:04 WIB", row.ShipmentCodes} {
			if !strings.Contains(prompt, want) {
				t.Errorf("missing context: %s", want)
			}
		}
		calls++
		result := `{"checks":["histori"]}`
		if calls == 2 {
			for _, want := range []string{"TB. Hulu", "TRIP 11 2026", "23 Apr 2026, 15:37:04 WIB"} {
				if !strings.Contains(prompt, want) {
					t.Errorf("missing comparison: %s", want)
				}
			}
			result = `{"action":"monitor","evidence":["E2"],"explanation":"Pantau TRIP 12 2026.","question":""}`
		}
		json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": result}})
	}))
	defer s.Close()
	answer, err := investigate(ctx.Background(), provider{local: true, base: s.URL, Model: "test"}, r, nil)
	if err != nil || len(answer.Evidence) != 1 {
		t.Fatalf("answer=%+v error=%v", answer, err)
	}
	selected := answer.Evidence[0]
	if selected.ID != "histori-98046" || selected.Source != "TB. Hulu · TRIP 11 2026" || !strings.Contains(selected.Text, "23 Apr 2026, 15:37:04 WIB") {
		t.Errorf("incorrect historical source: %+v", selected)
	}
}

func TestBaritoCapacityAndMissingInputs(t *testing.T) {
	now := time.Now()
	liters := 10.0
	v := voyage{ID: 1, ME: 90, AE: 5, Legs: []segment{{ID: 2, Hours: 12}}, Logs: []reading{
		{ID: 3, Leg: 2, At: now, Hours: 1, Burn: &liters, Movements: []movement{{ID: 4, At: now, Kind: "PO", Quantity: 500}}},
	}}
	r, err := analyzeVoyage([]voyage{v}, 1, 0, 0, nil, nil)
	if err != nil || !slices.ContainsFunc(r.Findings, func(f finding) bool { return f.Kind == "kapasitas_kurang" }) {
		t.Fatalf("kapasitas kosong: %+v, %v", r.Findings, err)
	}
	if r.Forecast.State != "data_kurang" || r.Forecast.Arrival != nil {
		t.Fatal("BBM ROB kosong diberi proyeksi")
	}
}

func TestBaritoNoFutureReceiptsAndDistinctOrders(t *testing.T) {
	now := time.Now()
	row := reading{At: now, Movements: []movement{
		{ID: 1, Kind: "PO", Quantity: 100, At: now}, {ID: 1, Kind: "PO", Quantity: 50, At: now},
		{ID: 3, Kind: "Transfer In", Quantity: 40, At: now.Add(time.Hour)},
		{ID: 4, Kind: "Usage", Quantity: 50, At: now}, {ID: 5, Kind: "Transfer Out", Quantity: 20, At: now},
	}}
	s := aggregate(voyage{}, []reading{row})
	if s.PO != 1 || s.Receipts != 2 || s.Transfers != 0 {
		t.Fatalf("%+v", s)
	}
}
