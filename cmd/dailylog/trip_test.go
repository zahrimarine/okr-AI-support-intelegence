package main

import (
	"testing"
	"time"
)

func TestTripFindingsSeparateBaselineAndBrokenBalances(t *testing.T) {
	start := time.Now()
	rob, previous, hours, reserve, eta := 100., 110., 1., 70., 5.
	row := interval{ROBL: &rob, PreviousROBL: &previous, ElapsedH: &hours, TargetSailingLPH: 8, ReserveL: &reserve, ETAToRefuelH: &eta}
	baseline := assessLog(row)
	if len(baseline.Quality) != 0 || baseline.Ratio != nil || baseline.Margin != nil {
		t.Fatal("first reading should only establish the balance")
	}
	row.IntervalStart = &start
	checked := assessLog(row)
	if len(checked.Quality) != 0 || *checked.Ratio != 1.25 || *checked.Margin != -2 {
		t.Fatal("expected high consumption and a reserve shortfall")
	}
	previous = 90
	checked = assessLog(row)
	if len(checked.Quality) != 1 || checked.Quality[0] != "inconsistent_fuel_balance" || checked.Ratio != nil || checked.Margin != nil {
		t.Fatal("an invalid balance must not count as a consumption or reserve finding")
	}
}
