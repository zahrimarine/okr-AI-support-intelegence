package main

import (
	"math"
	"slices"
	"sort"
	"time"
)

const (
	ownDays        = 90
	peerDays       = 7
	minOwnLegs     = 3
	minPeerVessels = 2
	minLegsPerPeer = 2
	minExcess      = 0.15 // Demo threshold for a material increase over the median.
)

type route struct{ from, to, load, origin string }

type example struct {
	VesselID string    `json:"vessel_id"`
	LegID    string    `json:"leg_id"`
	LogID    string    `json:"log_id"`
	End      time.Time `json:"as_of"`
	Rate     float64   `json:"consumption_lph"`
	Ratio    float64   `json:"actual_to_expected"`
}

type benchmark struct {
	Days               int       `json:"lookback_days"`
	Intervals          int       `json:"interval_count"`
	Legs               int       `json:"leg_count"`
	Vessels            int       `json:"vessel_count"`
	AboveTargetVessels int       `json:"vessels_at_least_15pct_above_target"`
	Q1                 *float64  `json:"p25_ratio"`
	Median             *float64  `json:"median_ratio"`
	Q3                 *float64  `json:"p75_ratio"`
	Upper              *float64  `json:"high_threshold_ratio"`
	DifferencePct      *float64  `json:"difference_from_median_pct"`
	Status             string    `json:"status"`
	Examples           []example `json:"examples"`
}

type historyComparison struct {
	Ratio         *float64  `json:"current_actual_to_expected"`
	Own           benchmark `json:"own_vessel"`
	Peers         benchmark `json:"same_route_peers"`
	Investigation string    `json:"investigation_signal"`
}

func (c context) usableForHistory() bool {
	return !slices.Contains(c.DataIssues, "usage_mismatch") && c.IntervalStart != nil && c.IntervalStart.Before(c.AsOf) &&
		c.LogID != "" && c.VesselID != "" && c.LegID != "" &&
		c.FromPort != "" && c.ToPort != "" && c.LoadState != "" && c.LoadState != "Unknown" &&
		c.ConsumptionLPH != nil && c.ExpectedL != nil && *c.ExpectedL > 0
}

// quantile interpolates between adjacent values in an already sorted sample.
func quantile(values []float64, p float64) float64 {
	index := float64(len(values)-1) * p
	low, high := int(math.Floor(index)), int(math.Ceil(index))
	return values[low] + (index-float64(low))*(values[high]-values[low])
}

func summarize(rows []context, current float64, peers bool) benchmark {
	b := benchmark{Days: ownDays, Status: "insufficient_history", Examples: []example{}}
	if peers {
		b.Days = peerDays
	}
	byVessel := map[string]map[string][]context{}
	for _, r := range rows {
		if byVessel[r.VesselID] == nil {
			byVessel[r.VesselID] = map[string][]context{}
		}
		trips := byVessel[r.VesselID]
		trips[r.LegID] = append(trips[r.LegID], r)
	}
	var samples []float64
	var examples []example
	for _, trips := range byVessel {
		if peers && len(trips) < minLegsPerPeer {
			continue
		}
		b.Vessels++
		var tripRatios []float64
		var vesselExample example
		for _, intervals := range trips {
			b.Legs++
			b.Intervals += len(intervals)
			var ratios []float64
			var recent example
			for _, r := range intervals {
				ratio := *r.ConsumptionL / *r.ExpectedL
				ratios = append(ratios, ratio)
				if r.AsOf.After(recent.End) {
					recent = example{r.VesselID, r.LegID, r.LogID, r.AsOf, *r.ConsumptionLPH, ratio}
				}
			}
			sort.Float64s(ratios)
			tripRatios = append(tripRatios, quantile(ratios, 0.5))
			if !peers {
				examples = append(examples, recent)
			}
			if recent.End.After(vesselExample.End) || (recent.End.Equal(vesselExample.End) && recent.LogID < vesselExample.LogID) {
				vesselExample = recent
			}
		}
		sort.Float64s(tripRatios)
		vesselMedian := quantile(tripRatios, 0.5)
		if vesselMedian >= 1+minExcess {
			b.AboveTargetVessels++
		}
		if peers {
			samples = append(samples, vesselMedian)
			examples = append(examples, vesselExample)
		} else {
			samples = append(samples, tripRatios...)
		}
	}
	sort.Slice(examples, func(i, j int) bool {
		if examples[i].End.Equal(examples[j].End) {
			return examples[i].LogID < examples[j].LogID
		}
		return examples[i].End.After(examples[j].End)
	})
	b.Examples = append(b.Examples, examples[:min(3, len(examples))]...)
	if (peers && b.Vessels < minPeerVessels) || (!peers && b.Legs < minOwnLegs) {
		return b
	}
	sort.Float64s(samples)
	q1, median, q3 := quantile(samples, .25), quantile(samples, .5), quantile(samples, .75)
	upper := math.Max(q3+1.5*(q3-q1), median*(1+minExcess))
	b.Q1, b.Median, b.Q3, b.Upper = &q1, &median, &q3, &upper
	if median > 0 {
		diff := (current/median - 1) * 100
		b.DifferencePct = &diff
	}
	b.Status = "within_upper_threshold"
	if current > upper {
		b.Status = "above_upper_threshold"
	}
	return b
}

func compare(c context, candidates []context) *historyComparison {
	h := &historyComparison{Own: summarize(nil, 0, false), Peers: summarize(nil, 0, true), Investigation: "check_current_data"}
	if !c.usableForHistory() {
		return h
	}
	current := *c.ConsumptionL / *c.ExpectedL
	h.Ratio = &current
	cutoff := *c.IntervalStart
	var own, peers []context
	for _, r := range candidates {
		if r.LegID == c.LegID || r.AsOf.After(cutoff) || r.AsOf.Before(cutoff.AddDate(0, 0, -ownDays)) {
			continue
		}
		if math.Abs(r.DowntimeH / *r.ElapsedH - c.DowntimeH / *c.ElapsedH) > 0.100000001 {
			continue
		}
		if r.VesselID == c.VesselID {
			own = append(own, r)
		} else if c.ComparisonClass != "" && r.ComparisonClass == c.ComparisonClass && !r.AsOf.Before(cutoff.AddDate(0, 0, -peerDays)) {
			peers = append(peers, r)
		}
	}

	h.Own, h.Peers = summarize(own, current, false), summarize(peers, current, true)
	switch {
	case h.Own.Status == "insufficient_history" || h.Peers.Status == "insufficient_history":
		h.Investigation = "insufficient_comparison"
	case h.Own.Status == "above_upper_threshold" && h.Peers.Status == "above_upper_threshold":
		h.Investigation = "check_vessel_records_and_operation"
	case h.Own.Status == "above_upper_threshold" && current >= 1+minExcess && h.Peers.AboveTargetVessels >= minPeerVessels && h.Peers.AboveTargetVessels*2 > h.Peers.Vessels:
		h.Investigation = "check_shared_route_conditions"
	case h.Own.Status == "above_upper_threshold" || h.Peers.Status == "above_upper_threshold":
		h.Investigation = "review_mixed_evidence"
	default:
		h.Investigation = "no_elevated_historical_signal"
	}
	return h
}
