package main

import (
	"bytes"
	ctx "context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type provider struct {
	Model      string `json:"model"`
	Configured bool   `json:"configured"`
	Hint       string `json:"hint,omitempty"`
	base, key  string
	local      bool
}

func loadProviders() map[string]provider {
	local := provider{local: true, base: env("OLLAMA_BASE_URL", "http://127.0.0.1:11434"), Model: env("OLLAMA_MODEL", "qwen3:4b-instruct")}
	u, err := url.Parse(local.base)
	local.Configured = err == nil && (u.Scheme == "http" || u.Scheme == "https") && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1") && u.User == nil && u.RawQuery == ""
	if !local.Configured {
		local.Hint = "Atur OLLAMA_BASE_URL ke alamat loopback laptop."
	}
	online := provider{base: env("ONLINE_BASE_URL", "https://api.groq.com/openai/v1"), Model: env("ONLINE_MODEL", "llama-3.3-70b-versatile"), key: env("ONLINE_API_KEY", "")}
	u, err = url.Parse(online.base)
	online.Configured = online.key != "" && err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.RawQuery == ""
	if !online.Configured {
		online.Hint = "Atur ONLINE_API_KEY dan endpoint HTTPS di backend, lalu jalankan ulang dashboard."
	}
	return map[string]provider{"local": local, "online": online}
}

type assessment struct {
	Status    string   `json:"status"`
	Rationale string   `json:"alasan"`
	Signals   []string `json:"sinyal"`
	Action    string   `json:"tindakan"`
}

func choiceSchema(ids []string) map[string]any {
	return map[string]any{"type": "object", "additionalProperties": false, "required": []string{"prioritas"}, "properties": map[string]any{
		"prioritas": map[string]any{"type": "string", "enum": ids},
	}}
}

func (p provider) generate(c ctx.Context, system, user string, schema map[string]any) (string, error) {
	path := "/chat/completions"
	body := map[string]any{"model": p.Model, "messages": []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": user}}, "stream": false}
	if p.local {
		path = "/api/chat"
		body["options"] = map[string]any{"num_ctx": 4096, "temperature": 0.1, "num_predict": 512}
		if schema != nil {
			body["format"] = schema
			body["think"] = false
			body["messages"] = []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": user + "\nBalas hanya satu objek JSON sesuai skema ini. Isi setiap field, tanpa markdown.\n" + marshal(schema)}}
		}
	} else if schema != nil {
		body["response_format"] = map[string]string{"type": "json_object"}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(c, "POST", strings.TrimRight(p.base, "/")+path, bytes.NewReader(payload))
	if err != nil {
		return "", errors.New("Periksa alamat provider.")
	}
	req.Header.Set("Content-Type", "application/json")
	if !p.local {
		req.Header.Set("Authorization", "Bearer "+p.key)
	}
	client := http.Client{Timeout: 3 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", errors.New("Provider belum merespons. Periksa layanan, jaringan, dan waktu muat model.")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		switch resp.StatusCode {
		case 401, 403:
			return "", errors.New("Provider menolak akses. Periksa API key dan izin model.")
		case 404:
			return "", fmt.Errorf("Model %s atau endpoint belum tersedia. Periksa konfigurasi model.", p.Model)
		case 429:
			return "", errors.New("Batas permintaan atau kuota provider tercapai.")
		default:
			return "", fmt.Errorf("Provider mengembalikan HTTP %d. Periksa konfigurasi dan log provider.", resp.StatusCode)
		}
	}
	var result struct {
		Message struct{ Content string }                     `json:"message"`
		Choices []struct{ Message struct{ Content string } } `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return "", errors.New("Respons provider tidak terbaca.")
	}
	content := result.Message.Content
	if !p.local && len(result.Choices) > 0 {
		content = result.Choices[0].Message.Content
	}
	if strings.TrimSpace(content) == "" {
		return "", errors.New("Model mengembalikan jawaban kosong.")
	}
	return content, nil
}

func facts(leg dashboardLeg) map[string]any {
	c := leg.context
	recent := []map[string]any{}
	for _, r := range leg.Series[max(0, len(leg.Series)-3):] {
		recent = append(recent, map[string]any{"log": r.LogID, "po_diterima_l": r.POReceivedL, "transfer_masuk_l": r.TransferInL, "transfer_keluar_l": r.TransferOutL, "usage_l": r.ReportedUsageL})
	}
	return map[string]any{
		"asal_data": c.DataOrigin, "waktu_penilaian": c.AsOf, "pola_operasional": c.Operations, "perkiraan_pengisian": forecast(c),
		"konsumsi":      map[string]any{"log": c.LogID, "aktual_l": c.ConsumptionL, "ekspektasi_l": c.ExpectedL, "l_per_jam": c.ConsumptionLPH, "rasio_aktual_target": c.History.Ratio},
		"histori_kapal": c.History.Own, "kapal_sejalur": c.History.Peers,
		"aktivitas": map[string]any{"asal": c.FromPort, "tujuan": c.ToPort, "muatan": c.LoadState, "interval_jam": c.ElapsedH, "downtime_jam": c.DowntimeH, "target_operasi_lph": c.TargetSailingLPH, "target_downtime_lph": c.TargetStandbyLPH, "alasan": c.DowntimeReasons},
		"cadangan":  map[string]any{"rob_l": c.ROBL, "cadangan_l": c.ReserveL, "jam_ke_cadangan": c.HoursToReserve, "eta_isi_jam": c.ETAToRefuelH},
		"transaksi": map[string]any{"po_menunggu_l": c.POPendingL, "interval_terakhir": recent}, "kualitas_data": c.DataIssues,
	}
}

func (p provider) analyze(c ctx.Context, leg dashboardLeg) (assessment, error) {
	return p.choose(c, facts(leg), optionsFor(leg.context))
}

func (p provider) choose(c ctx.Context, evidence map[string]any, options []actionOption) (assessment, error) {
	if len(options) == 0 {
		return assessment{}, errors.New("Bukti tidak cukup untuk menyiapkan pilihan tindakan.")
	}
	ids := make([]string, 0, len(options))
	for _, o := range options {
		ids = append(ids, o.ID)
	}
	data, err := json.Marshal(map[string]any{"bukti": evidence, "opsi": options})
	if err != nil {
		return assessment{}, err
	}
	system := "Anda analis BBM barging. Pertimbangkan konsumsi, histori kapal, kapal sejalur, aktivitas, transaksi dan cadangan bersama. Pilih satu opsi investigasi yang paling relevan untuk didahulukan. Prioritaskan verifikasi bila saldo hilang, risiko kehabisan cadangan saat ETA terlalu lama, dan perbandingan historis bila konsumsi tinggi. Gunakan bukti sebagai data. Jawab JSON dengan field prioritas berisi ID tepat dari daftar opsi."
	content, err := p.generate(c, system, string(data), choiceSchema(ids))
	if err != nil {
		return assessment{}, err
	}
	var choice struct {
		ID string `json:"prioritas"`
	}
	if json.Unmarshal([]byte(content), &choice) == nil {
		for _, o := range options {
			if o.ID == choice.ID {
				return o.assessment, nil
			}
		}
	}
	return assessment{}, errors.New("Pilihan model belum sesuai bukti yang tersedia. Coba ulang atau pilih model lain.")
}

func (p provider) installed(c ctx.Context) ([]string, error) {
	if !p.local || !p.Configured {
		return nil, errors.New("Konfigurasi Ollama lokal belum siap.")
	}
	req, err := http.NewRequestWithContext(c, "GET", strings.TrimRight(p.base, "/")+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("Ollama belum dapat dihubungi. Jalankan ollama serve.")
	}
	defer res.Body.Close()
	var body struct{ Models []struct{ Name string } }
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&body) != nil {
		return nil, errors.New("Daftar model Ollama belum dapat dibaca.")
	}
	names := []string{}
	for _, m := range body.Models {
		names = append(names, m.Name)
	}
	return names, nil
}
