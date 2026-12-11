package main

import (
	ctx "context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
)

type caseInput struct {
	Trip, Log, Leg, FeedbackID int
	Sail, Wait                 *float64
	Kind, Action, Note, Model  string
}

func notesFor(c ctx.Context, d *sql.DB, r review) ([]feedback, error) {
	last := r.Logs[len(r.Logs)-1]
	rows, e := d.QueryContext(c, `select f.id,f.trip_id,f.leg_id,f.log_id,f.kind,f.action,f.note,i.datetime
 from public.barito_feedback f join public.daily_log_items i on i.id=f.log_id
 where not revoked and f.action not like 'verify:%' and trip_id=$1 and leg_id=$2 and (f.log_id=$3 or (kind='po_prepared' and (i.datetime,i.id)<=($4,$3)))
 order by f.id`, r.Trip.ID, last.Leg, last.ID, last.At)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	result := []feedback{}
	for rows.Next() {
		var n feedback
		if e = rows.Scan(&n.ID, &n.Trip, &n.Leg, &n.Log, &n.Kind, &n.Action, &n.Note, &n.At); e != nil {
			return nil, e
		}
		result = append(result, n)
	}
	return result, rows.Err()
}
func baritoRoutes(mux *http.ServeMux, d *sql.DB, p provider) {
	// A snapshot stays immutable throughout a review. Reloading the catalog reads
	// new source data; feedback is always fetched from PostgreSQL per request.
	var lock sync.Mutex
	var catalog []voyage
	snapshot := func(c ctx.Context, reload bool) ([]voyage, error) {
		lock.Lock()
		defer lock.Unlock()
		if catalog == nil || reload {
			next, e := fleet(c, d)
			if e != nil {
				return nil, e
			}
			catalog = next
		}
		return catalog, nil
	}

	verificationRoutes(mux, d, p, snapshot)

	mux.HandleFunc("GET /api/rules", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, map[string]string{"text": rules, "version": ruleVersion})
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		b, _ := assets.ReadFile("web/barito.html")
		w.Write(b)
	})
	mux.HandleFunc("GET /api/trips", func(w http.ResponseWriter, r *http.Request) {
		all, e := snapshot(r.Context(), r.URL.Query().Get("refresh") == "1")
		if e != nil {
			fail(w, 503, "Database demo Barito belum dapat dibaca.")
			return
		}
		reply(w, 200, map[string]any{"trips": all, "model": p.Model, "version": ruleVersion})
	})
	for _, path := range []string{"review", "investigate", "feedback", "revoke"} {
		mux.HandleFunc("POST /api/"+path, func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				fail(w, 415, "Gunakan JSON.")
				return
			}
			var in caseInput
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
			dec.DisallowUnknownFields()
			if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF || in.Trip < 1 {
				fail(w, 400, "Pilihan trip tidak valid.")
				return
			}
			for _, h := range []*float64{in.Sail, in.Wait} {
				if h != nil && (*h < 0 || *h > 720) {
					fail(w, 400, "Waktu simulasi harus 0–720 jam.")
					return
				}
			}
			all, e := snapshot(r.Context(), false)
			if e != nil {
				fail(w, 503, "Gagal membaca bukti dari database demo.")
				return
			}
			review, e := analyzeVoyage(all, in.Trip, in.Log, in.Leg, in.Sail, in.Wait)
			if e != nil {
				fail(w, 404, e.Error())
				return
			}
			notes, e := notesFor(r.Context(), d, review)
			if e != nil {
				fail(w, 503, "Masukan operator belum dapat dibaca.")
				return
			}
			switch path {
			case "review":
				reply(w, 200, map[string]any{"review": review, "feedback": notes, "actions": actions(review, notes)})
			case "investigate":
				selected := p
				if !selected.Configured {
					fail(w, 503, p.Hint)
					return
				}
				if in.Model != "" && in.Model != p.Model {
					names, e := p.installed(r.Context())
					if e != nil || !slices.Contains(names, in.Model) {
						fail(w, 400, "Model lokal belum tersedia.")
						return
					}
					selected.Model = in.Model
				}
				result, e := investigate(r.Context(), selected, review, notes)
				if e != nil {
					fail(w, 502, e.Error())
					return
				}
				reply(w, 200, result)
			case "feedback":
				in.Note = strings.TrimSpace(in.Note)
				if len(in.Note) == 0 || len(in.Note) > 600 || !slices.Contains([]string{"po_prepared", "context", "irrelevant"}, in.Kind) {
					fail(w, 400, "Pilih jenis dan isi masukan (maksimum 600 byte).")
					return
				}
				if _, ok := actionText[in.Action]; !ok {
					fail(w, 400, "Tindakan tidak dikenal.")
					return
				}
				if in.Kind == "po_prepared" && in.Action != "po" {
					fail(w, 400, "Masukan ini terkait persiapan PO.")
					return
				}
				if !slices.Contains(actions(review, notes), in.Action) {
					for _, n := range notes {
						if n.Kind == in.Kind && n.Action == in.Action && n.Note == in.Note {
							reply(w, 200, n.ID)
							return
						}
					}
					fail(w, 409, "Konteks tindakan sudah berubah.")
					return
				}
				last := review.Logs[len(review.Logs)-1]
				var id int
				e = d.QueryRowContext(r.Context(), `insert into public.barito_feedback(trip_id,leg_id,log_id,kind,action,note)
    values($1,$2,$3,$4,$5,$6) on conflict(trip_id,leg_id,log_id,kind,action,note) do update set revoked=false returning id`, in.Trip, last.Leg, last.ID, in.Kind, in.Action, in.Note).Scan(&id)
				if e != nil {
					fail(w, 503, "Masukan gagal disimpan.")
					return
				}
				reply(w, 200, id)
			case "revoke":
				if !slices.ContainsFunc(notes, func(n feedback) bool { return n.ID == in.FeedbackID }) {
					fail(w, 404, "Masukan di luar cakupan.")
					return
				}
				_, e = d.ExecContext(r.Context(), "update public.barito_feedback set revoked=true where id=$1 and trip_id=$2", in.FeedbackID, in.Trip)
				if e != nil {
					fail(w, 503, "Pembatalan gagal.")
					return
				}
				reply(w, 200, true)
			}
		})
	}
	mux.HandleFunc("GET /api/local-models", func(w http.ResponseWriter, r *http.Request) {
		names, e := p.installed(r.Context())
		if e != nil {
			fail(w, 502, e.Error())
			return
		}
		reply(w, 200, names)
	})
}
func verifyDemo(d *sql.DB) error {
	var name, version string
	if e := d.QueryRow("select current_database(),version from public.barito_dataset").Scan(&name, &version); e != nil {
		return fmt.Errorf("database demo: %w", e)
	}
	if name != "barging_barito_demo" || version != "barito-2026-v1" {
		return errors.New("Gunakan database barging_barito_demo.")
	}
	return nil
}
