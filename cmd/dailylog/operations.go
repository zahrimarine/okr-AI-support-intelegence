package main

import (
	"math"
	"sort"
	"time"
)

type eventCounts struct {
	Median float64 `json:"median"`
	Upper  float64 `json:"upper"`
	High   bool    `json:"high"`
}
type pastLeg struct {
	Leg   string  `json:"leg"`
	Log   string  `json:"log"`
	Ratio float64 `json:"ratio"`
}
type operationalHistory struct {
	Comparable []string     `json:"comparable_legs"`
	PO         *eventCounts `json:"po"`
	Transfer   *eventCounts `json:"transfer"`
	Recent     []pastLeg    `json:"recent"`
	Repeated   bool         `json:"repeated"`
}

func countThreshold(values []float64, current int) *eventCounts {
	if len(values) < minOwnLegs {
		return nil
	}
	sort.Float64s(values)
	q1, q3 := quantile(values, .25), quantile(values, .75)
	upper := math.Max(1, q3+1.5*(q3-q1))
	return &eventCounts{quantile(values, .5), upper, float64(current) > upper}
}

// Compare cumulative counts at equivalent exposure, using at most one snapshot per past leg.
func operations(c context, candidates []context) operationalHistory {
	h := operationalHistory{Comparable: []string{}, Recent: []pastLeg{}}
	if c.IntervalStart == nil || c.ObservedH <= 0 || c.ElapsedH == nil || *c.ElapsedH <= 0 {
		return h
	}
	matched := map[string]context{}
	for _, r := range candidates {
		if r.VesselID != c.VesselID || r.LegID == c.LegID || r.AsOf.After(*c.IntervalStart) || r.AsOf.Before(c.IntervalStart.AddDate(0, 0, -ownDays)) {
			continue
		}
		if math.Abs(r.ObservedH-c.ObservedH) > c.ObservedH*.25 || math.Abs(r.DowntimeH / *r.ElapsedH - c.DowntimeH / *c.ElapsedH) > .100000001 {
			continue
		}
		prev, found := matched[r.LegID]
		if !found || math.Abs(r.ObservedH-c.ObservedH) < math.Abs(prev.ObservedH-c.ObservedH) || (math.Abs(r.ObservedH-c.ObservedH) == math.Abs(prev.ObservedH-c.ObservedH) && r.AsOf.After(prev.AsOf)) {
			matched[r.LegID] = r
		}
	}
	rows := make([]context, 0, len(matched))
	for _, r := range matched {
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].AsOf.Equal(rows[j].AsOf) {
			return rows[i].LegID < rows[j].LegID
		}
		return rows[i].AsOf.After(rows[j].AsOf)
	})
	var orders, transfers []float64
	high := 0
	for i, r := range rows {
		h.Comparable = append(h.Comparable, r.LegID)
		orders = append(orders, float64(r.POCount))
		transfers = append(transfers, float64(r.TransferInCount))
		if i < 5 {
			ratio := *r.ConsumptionL / *r.ExpectedL
			h.Recent = append(h.Recent, pastLeg{r.LegID, r.LogID, ratio})
			if ratio > 1+minExcess {
				high++
			}
		}
	}
	h.Repeated = len(h.Recent) >= 3 && high >= 1 && c.History.Ratio != nil && *c.History.Ratio > 1+minExcess
	h.PO = countThreshold(orders, c.POCount)
	h.Transfer = countThreshold(transfers, c.TransferInCount)
	return h
}

type refuelForecast struct {
	ReserveAt  *time.Time `json:"reserve_at"`
	POBy       *time.Time `json:"po_by"`
	TransferBy *time.Time `json:"transfer_by"`
	State      string     `json:"state"`
}

func forecast(c context) refuelForecast {
	f := refuelForecast{State: "data_kurang"}
	if c.HoursToReserve == nil {
		return f
	}
	at := func(h float64) *time.Time { t := c.AsOf.Add(time.Duration(h * float64(time.Hour))); return &t }
	f.ReserveAt = at(*c.HoursToReserve)
	if c.ETAToRefuelH == nil {
		return f
	}
	switch {
	case *c.ETAToRefuelH > *c.HoursToReserve:
		f.State = "cek_transfer"
		if c.TransferLeadH != nil {
			f.TransferBy = at(*c.HoursToReserve - *c.TransferLeadH)
		}
	case *c.ETAToRefuelH == *c.HoursToReserve:
		f.State = "tanpa_margin"
	default:
		f.State = "siapkan_po"
	}
	if f.State != "cek_transfer" && c.POLeadH != nil {
		f.POBy = at(*c.ETAToRefuelH - *c.POLeadH)
	}
	return f
}
