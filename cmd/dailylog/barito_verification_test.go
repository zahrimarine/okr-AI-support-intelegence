package main

import (
	"testing"
	"time"
)

func TestVerificationJulyWeatherOnlyMatchesCoveredConsumption(t *testing.T) {
	july := time.Date(2026, 7, 31, 16, 55, 0, 0, time.UTC)
	r := review{Trip: voyage{ID: 9, VesselID: 3, Legs: []segment{{ID: 4, From: "A", To: "B"}, {ID: 5, From: "B", To: "A"}}}, Logs: []reading{{ID: 10, Leg: 4, At: july}, {ID: 11, Leg: 5, At: july.Add(10 * time.Minute)}}, Findings: []finding{
		{Kind: "konsumsi_tinggi", Logs: []int{10}}, {Kind: "volume_po", Logs: []int{10}},
		{Kind: "frekuensi", Title: "Transfer In lebih sering", Logs: []int{10, 11}},
	}}
	items := queueItems(r)
	if len(items) != 3 {
		t.Fatal(items)
	}
	v := verification{Type: "konsumsi_tinggi", From: "2026-07-01", Until: "2026-07-31", Route: "A → B", Vessel: 3}
	if !v.matches(items[0]) || v.matches(items[1]) {
		t.Fatal("Konsumsi dan volume PO satu trip harus dinilai terpisah")
	}
	other := items[0]
	other.Trip++
	other.Key = "different"
	if !v.matches(other) {
		t.Fatal("cakupan lintas trip")
	}
	other.Vessel++
	if v.matches(other) {
		t.Fatal("cakupan kapal bocor")
	}
	v.Vessel = 0
	if !v.matches(other) {
		t.Fatal("cakupan semua kapal")
	}
	other.Until = "2026-08-01"
	if v.matches(other) {
		t.Fatal("cakupan periode bocor")
	}
	if !items[2].Mixed || items[2].Until != "2026-08-01" {
		t.Fatal("rute campuran atau batas WIB salah")
	}
	exact := verification{Trip: items[0].Trip, Key: items[0].Key}
	if !exact.matches(items[0]) || exact.matches(items[1]) || exact.matches(other) {
		t.Fatal("cakupan satu temuan bocor")
	}
}
