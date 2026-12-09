package main

import (
	ctx "context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"dailylog-poc/db"
	_ "github.com/lib/pq"
)

//go:embed web/*
var assets embed.FS

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

// Each listing row carries just the evidence needed for a trip overview.
type assessedLog struct {
	interval
	ExpectedL    *float64 `json:"expected_l"`
	ConsumptionL *float64 `json:"consumption_l"`
	Quality      []string `json:"quality_issues"`
	Ratio        *float64 `json:"target_ratio"`
	Margin       *float64 `json:"reserve_margin_h"`
}

func assessLog(r interval) assessedLog {
	c := prepare(r)
	l := assessedLog{interval: r, Quality: []string{}}
	if r.IntervalStart == nil {
		// A first reading establishes the balance. It has no consumption interval.
		switch {
		case r.ROBL == nil:
			l.Quality = append(l.Quality, "missing_rob")
		case *r.ROBL < 0:
			l.Quality = append(l.Quality, "negative_rob")
		}
		if r.DowntimeInvalid {
			l.Quality = append(l.Quality, "invalid_interval_or_downtime")
		}
		return l
	}
	l.ExpectedL = c.ExpectedL
	l.ConsumptionL = c.ConsumptionL
	for _, issue := range c.DataIssues {
		switch issue {
		case "missing_rob", "negative_rob", "invalid_interval_or_downtime", "usage_mismatch", "inconsistent_fuel_balance":
			l.Quality = append(l.Quality, issue)
		}
	}
	if len(l.Quality) == 0 && c.ExpectedL != nil && *c.ExpectedL > 0 && c.ConsumptionL != nil {
		ratio := *c.ConsumptionL / *c.ExpectedL
		l.Ratio = &ratio
	}
	if c.HoursToReserve != nil && c.ETAToRefuelH != nil {
		margin := *c.HoursToReserve - *c.ETAToRefuelH
		l.Margin = &margin
	}
	return l
}

type dashboardLeg struct {
	context
	Series []assessedLog `json:"series"`
}

func readLegs(c ctx.Context, database *sql.DB, selectedLeg string, selectedLog int64) ([]dashboardLeg, error) {
	c, cancel := ctx.WithTimeout(c, 10*time.Second)
	defer cancel()
	var raw []byte
	if err := database.QueryRowContext(c, db.Intervals).Scan(&raw); err != nil {
		return nil, err
	}
	var rows []interval
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	if selectedLog > 0 {
		// Keep earlier comparator intervals; expose one decision as of the selected log.
		var chosen interval
		for i := range rows {
			if rows[i].DailyLogItemID == selectedLog && rows[i].LegID == selectedLeg {
				chosen = rows[i]
				break
			}
		}
		if chosen.DailyLogItemID == 0 {
			return nil, nil
		}
		rows = slices.DeleteFunc(rows, func(r interval) bool {
			return r.AsOf.After(chosen.AsOf) || (r.LegID == selectedLeg && r.AsOf.Equal(chosen.AsOf) && r.DailyLogItemID > selectedLog)
		})
		for i := range rows {
			selected := rows[i].DailyLogItemID == selectedLog
			rows[i].IsLatest = &selected
		}
	}
	series := map[string][]assessedLog{}
	for _, r := range rows {
		series[r.LegID] = append(series[r.LegID], assessLog(r))
	}
	legs := make([]dashboardLeg, 0, len(series))
	for _, c := range latest(rows) {
		legs = append(legs, dashboardLeg{c, series[c.LegID]})
	}
	sort.SliceStable(legs, func(i, j int) bool { return legs[i].AsOf.After(legs[j].AsOf) })
	return legs, nil
}

type request struct {
	LogItemID int64    `json:"log_item_id,omitempty"`
	ETA       *float64 `json:"eta_hours,omitempty"`
	Model     string   `json:"model,omitempty"`
	Provider  string   `json:"provider"`
	Leg       string   `json:"leg"`
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, message string) {
	reply(w, status, map[string]string{"error": message})
}

func serve(legacy bool) error {
	name := "barging_barito_demo"
	if legacy {
		name = "barging"
	}
	database, err := sql.Open("postgres", env("DATABASE_URL", "host=127.0.0.1 dbname="+name+" sslmode=disable"))
	if err != nil {
		return errors.New("Konfigurasi DATABASE_URL tidak valid.")
	}
	defer database.Close()
	database.SetMaxOpenConns(4)
	providers := loadProviders()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/dashboard", func(w http.ResponseWriter, r *http.Request) {
		legs, err := readLegs(r.Context(), database, "", 0)
		if err != nil {
			fail(w, 503, "Database belum dapat dibaca. Periksa DATABASE_URL serta seed public di database barging.")
			return
		}
		reply(w, 200, map[string]any{"legs": legs, "providers": providers})
	})
	mux.HandleFunc("GET /api/interval", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		id, err := strconv.ParseInt(q.Get("log_item_id"), 10, 64)
		if err != nil || id < 1 || q.Get("leg") == "" {
			fail(w, 400, "Pilih leg dan log yang valid.")
			return
		}
		legs, err := readLegs(r.Context(), database, q.Get("leg"), id)
		if err != nil {
			fail(w, 503, "Log belum dapat dibaca.")
			return
		}
		if len(legs) == 0 {
			fail(w, 404, "Log tidak ditemukan pada leg ini.")
			return
		}
		reply(w, 200, legs[0])
	})
	mux.HandleFunc("GET /api/local-models", func(w http.ResponseWriter, r *http.Request) {
		names, err := providers["local"].installed(r.Context())
		if err != nil {
			fail(w, 502, err.Error())
			return
		}
		reply(w, 200, names)
	})
	for _, path := range []string{"/api/connection", "/api/analysis", "/api/simulation"} {
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				fail(w, 415, "Gunakan application/json.")
				return
			}
			var input request
			d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
			d.DisallowUnknownFields()
			if d.Decode(&input) != nil || d.Decode(new(any)) != io.EOF {
				fail(w, 400, "Permintaan tidak valid.")
				return
			}
			if path == "/api/simulation" && (input.ETA == nil || *input.ETA < 0) {
				fail(w, 400, "Masukkan ETA simulasi dalam jam dengan nilai nol atau lebih.")
				return
			}
			if path != "/api/simulation" && input.ETA != nil {
				fail(w, 400, "ETA hipotetis hanya berlaku untuk simulasi.")
				return
			}
			p, ok := providers[input.Provider]
			if !ok {
				fail(w, 400, "Pilih provider lokal atau online.")
				return
			}
			if !p.Configured {
				fail(w, 503, p.Hint)
				return
			}
			if p.local && input.Model != "" && input.Model != p.Model {
				names, err := p.installed(r.Context())
				if err != nil {
					fail(w, 502, err.Error())
					return
				}
				if !slices.Contains(names, input.Model) {
					fail(w, 400, "Model belum terpasang di Ollama.")
					return
				}
				p.Model = input.Model
			}
			if path == "/api/connection" {
				_, err := p.generate(r.Context(), "Jawab hanya dengan satu kata.", "Balas dengan OK.", nil)
				if err != nil {
					fail(w, 502, err.Error())
					return
				}
				reply(w, 200, map[string]string{"message": "Model merespons.", "model": p.Model})
				return
			}
			legs, err := readLegs(r.Context(), database, input.Leg, input.LogItemID)
			if err != nil {
				fail(w, 503, "Data perjalanan belum dapat dibaca.")
				return
			}
			for _, leg := range legs {
				if leg.LegID != input.Leg {
					continue
				}
				if path == "/api/simulation" {
					if leg.HoursToReserve == nil {
						fail(w, 422, "Periksa ROB dan laju konsumsi sebelum menjalankan simulasi.")
						return
					}
					actualETA := leg.ETAToRefuelH
					leg.ETAToRefuelH = input.ETA
					evidence := facts(leg)
					margin := *leg.HoursToReserve - *input.ETA
					evidence["simulasi_eta"] = map[string]any{"eta_tercatat_jam": actualETA, "eta_skenario_jam": input.ETA, "margin_skenario_jam": margin}
					result, err := p.choose(r.Context(), evidence, refuelOptions(leg.context))
					if err != nil {
						fail(w, 502, err.Error())
						return
					}
					reply(w, 200, map[string]any{"analysis": result, "leg": leg.LegID, "model": p.Model, "eta_hours": input.ETA, "margin_hours": margin})
					return
				}
				result, err := p.analyze(r.Context(), leg)
				if err != nil {
					fail(w, 502, err.Error())
					return
				}
				reply(w, 200, map[string]any{"model": p.Model, "provider": input.Provider, "leg": leg.LegID, "analysis": result})
				return
			}
			fail(w, 404, "Leg tidak ditemukan.")
		})
	}
	if !legacy {
		if err := verifyDemo(database); err != nil {
			return err
		}
		mux = http.NewServeMux()
		baritoRoutes(mux, database, providers["local"])
	}
	files, err := fs.Sub(assets, "web")
	if err != nil {
		return err
	}
	mux.Handle("GET /", http.FileServerFS(files))
	defaultPort := "8791"
	if legacy {
		defaultPort = "8787"
	}
	port := env("DASHBOARD_PORT", defaultPort)
	listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		return err
	}
	log.Printf("Dashboard http://%s", listener.Addr())
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.Host)
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "Local host required", 403)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
			http.Error(w, "Origin tidak sesuai", 403)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		mux.ServeHTTP(w, r)
	})
	srv := http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute}
	if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("dashboard: %w", err)
	}
	return nil
}
