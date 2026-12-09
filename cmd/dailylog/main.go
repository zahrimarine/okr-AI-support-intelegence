package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"time"
)

type interval struct {
	TripName          string     `json:"trip_name,omitempty"`
	DataOrigin        string     `json:"data_origin,omitempty"`
	FromPortID        int64      `json:"from_port_id,omitempty"`
	ToPortID          int64      `json:"to_port_id,omitempty"`
	VesselDBID        int64      `json:"vessel_db_id,omitempty"`
	ShipmentIDs       []int64    `json:"shipment_ids,omitempty"`
	DowntimeInvalid   bool       `json:"downtime_invalid"`
	ShipmentLegID     int64      `json:"shipment_leg_id"`
	ShipmentLegItemID int64      `json:"shipment_leg_item_id"`
	DailyLogID        int64      `json:"daily_log_id"`
	DailyLogItemID    int64      `json:"daily_log_item_id"`
	ObservedH         float64    `json:"observed_h"`
	POCount           int        `json:"po_count"`
	TransferInCount   int        `json:"transfer_in_count"`
	POLeadH           *float64   `json:"po_lead_h"`
	TransferLeadH     *float64   `json:"transfer_lead_h"`
	LogID             string     `json:"log_id,omitempty"`
	VesselID          string     `json:"vessel_id,omitempty"`
	ComparisonClass   string     `json:"comparison_class,omitempty"`
	IntervalStart     *time.Time `json:"interval_start,omitempty"`
	IsLatest          *bool      `json:"is_latest,omitempty"`
	LegID             string     `json:"leg_id"`
	Vessel            string     `json:"vessel"`
	AsOf              time.Time  `json:"as_of"`
	FromPort          string     `json:"from_port"`
	ToPort            string     `json:"to_port"`
	DistanceNM        float64    `json:"distance_nm"`
	LoadState         string     `json:"load_state"`
	PreviousROBL      *float64   `json:"previous_rob_l"`
	ROBL              *float64   `json:"rob_l"`
	ElapsedH          *float64   `json:"elapsed_h"`
	DowntimeH         float64    `json:"downtime_h"`
	DowntimeReasons   []string   `json:"downtime_reasons"`
	TargetSailingLPH  float64    `json:"target_sailing_lph"`
	TargetStandbyLPH  float64    `json:"target_standby_lph"`
	ReserveL          *float64   `json:"reserve_l"`
	ETAToRefuelH      *float64   `json:"eta_to_refuel_h"`
	POReceivedL       float64    `json:"po_received_l"`
	POPendingL        float64    `json:"po_pending_l"`
	TransferInL       float64    `json:"transfer_in_l"`
	TransferOutL      float64    `json:"transfer_out_l"`
	ReportedUsageL    *float64   `json:"reported_usage_l"`
}

type context struct {
	Operations operationalHistory `json:"operational_history"`
	Forecast   refuelForecast     `json:"forecast"`
	interval
	ConsumptionL   *float64           `json:"consumption_l"`
	ConsumptionLPH *float64           `json:"consumption_lph"`
	ExpectedL      *float64           `json:"expected_l"`
	DeviationL     *float64           `json:"deviation_l"`
	HoursToReserve *float64           `json:"hours_to_reserve"`
	History        *historyComparison `json:"history_comparison,omitempty"`
	DataIssues     []string           `json:"data_issues"`
}

func prepare(row interval) context {
	result := context{interval: row, DataIssues: []string{}}
	if row.ETAToRefuelH == nil {
		result.DataIssues = append(result.DataIssues, "missing_refuel_eta")
	}
	if row.DowntimeInvalid || row.ElapsedH == nil || *row.ElapsedH <= 0 || row.DowntimeH < 0 || row.DowntimeH > *row.ElapsedH {
		result.DataIssues = append(result.DataIssues, "invalid_interval_or_downtime")
		return result
	}

	expected := (*row.ElapsedH-row.DowntimeH)*row.TargetSailingLPH + row.DowntimeH*row.TargetStandbyLPH
	if row.TargetSailingLPH > 0 {
		result.ExpectedL = &expected
	} else {
		result.DataIssues = append(result.DataIssues, "missing_consumption_target")
	}
	if row.PreviousROBL == nil || row.ROBL == nil {
		result.DataIssues = append(result.DataIssues, "missing_rob")
		return result
	}

	// Usage is a reported reference. Including it in the balance would count
	// the same consumption again. Only physical receipts and transfers enter here.
	consumed := *row.PreviousROBL + row.POReceivedL + row.TransferInL - row.TransferOutL - *row.ROBL
	result.ConsumptionL = &consumed
	if consumed < 0 {
		result.DataIssues = append(result.DataIssues, "inconsistent_fuel_balance")
		return result
	}

	if *row.ROBL < 0 || *row.PreviousROBL < 0 {
		result.DataIssues = append(result.DataIssues, "negative_rob")
		return result
	}
	usageMismatch := row.ReportedUsageL != nil && math.Abs(*row.ReportedUsageL-consumed) > math.Max(1, consumed*.10)
	if usageMismatch {
		result.DataIssues = append(result.DataIssues, "usage_mismatch")
	}
	rate := consumed / *row.ElapsedH
	deviation := consumed - expected
	result.ConsumptionLPH = &rate
	if result.ExpectedL != nil {
		result.DeviationL = &deviation
	}
	if usageMismatch {
		return result
	}
	switch {
	case row.ReserveL == nil:
		result.DataIssues = append(result.DataIssues, "missing_reserve")
	case *row.ROBL <= *row.ReserveL:
		zero := 0.0
		result.HoursToReserve = &zero
	case rate > 0:
		hours := (*row.ROBL - *row.ReserveL) / rate
		if !math.IsInf(hours, 0) {
			result.HoursToReserve = &hours
		}
	default:
		result.DataIssues = append(result.DataIssues, "no_positive_burn_rate")
	}
	return result
}

func run(in io.Reader, out io.Writer) error {
	var rows []interval
	decoder := json.NewDecoder(in)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&rows); err != nil {
		return fmt.Errorf("read interval JSON: %w", err)
	}
	if rows == nil {
		return fmt.Errorf("expected a JSON array of intervals")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("expected a single JSON array")
	}
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(latest(rows))
}

func latest(rows []interval) []context {
	results := make([]context, 0, len(rows))
	prepared := make([]context, len(rows))
	history := make(map[route][]context)
	for i, row := range rows {
		c := prepare(row)
		prepared[i] = c
		if c.usableForHistory() {
			key := route{row.FromPort, row.ToPort, row.LoadState, row.DataOrigin}
			history[key] = append(history[key], c)
		}
	}
	for _, c := range prepared {
		if c.IsLatest != nil && !*c.IsLatest {
			continue
		}
		candidates := history[route{c.FromPort, c.ToPort, c.LoadState, c.DataOrigin}]
		c.History = compare(c, candidates)
		c.Operations = operations(c, candidates)
		c.Forecast = forecast(c)
		results = append(results, c)
	}
	return results
}

func main() {
	var err error
	switch {
	case len(os.Args) == 1:
		err = run(os.Stdin, os.Stdout)
	case len(os.Args) == 2 && os.Args[1] == "serve":
		err = serve(false)
	case len(os.Args) == 2 && os.Args[1] == "serve-legacy":
		err = serve(true)
	default:
		err = fmt.Errorf("usage: dailylog [serve]")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
