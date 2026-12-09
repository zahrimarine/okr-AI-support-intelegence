package db

import _ "embed"

//go:embed public_intervals.sql
var Intervals string

//go:embed barito_rows.sql
var BaritoRows string
