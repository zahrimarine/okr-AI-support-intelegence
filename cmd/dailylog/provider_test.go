package main

import (
	ctx "context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProviderContracts(t *testing.T) {
	for _, local := range []bool{true, false} {
		name := "online"
		if local {
			name = "local"
		}
		t.Run(name, func(t *testing.T) {
			result := `{"prioritas":"verifikasi_log"}`
			service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					return
				}
				if body["model"] != "test-model" {
					t.Error("missing selected model")
				}
				message := map[string]string{"content": result}
				if local {
					if r.URL.Path != "/api/chat" || body["format"] == nil || r.Header.Get("Authorization") != "" {
						t.Error("wrong Ollama request")
					}
					json.NewEncoder(w).Encode(map[string]any{"message": message})
				} else {
					if r.URL.Path != "/chat/completions" || body["response_format"] == nil || r.Header.Get("Authorization") != "Bearer test-key" {
						t.Error("wrong online request")
					}
					json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": message}}})
				}
			}))
			defer service.Close()
			p := provider{local: local, base: service.URL, Model: "test-model", key: "test-key"}
			leg := dashboardLeg{}
			leg.History = &historyComparison{}
			got, err := p.analyze(ctx.Background(), leg)
			if err != nil || len(got.Signals) < 2 {
				t.Fatalf("analysis=%+v error=%v", got, err)
			}
			result = `{"prioritas":"tanpa_bukti"}`
			if _, err := p.analyze(ctx.Background(), leg); err == nil {
				t.Fatal("accepted unsupported model action")
			}
		})
	}
}
