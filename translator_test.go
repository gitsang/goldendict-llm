package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestOmitsReasoningEffortWhenEmpty(t *testing.T) {
	raw, err := json.Marshal(Request{Model: "m"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(raw), "reasoning_effort") {
		t.Fatalf("empty effort must be omitted, got %s", raw)
	}

	raw, err = json.Marshal(Request{Model: "m", ReasoningEffort: "none"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"reasoning_effort":"none"`) {
		t.Fatalf("effort must be serialised, got %s", raw)
	}
}

// captureServer records the last request body and replies with either a
// blocking completion or an SSE stream, matching the requested mode.
func captureServer(t *testing.T, seen *map[string]any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
			return
		}
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("decode request body: %v", err)
			return
		}
		*seen = body

		if streaming, _ := body["stream"].(bool); streaming {
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, ok := w.(http.Flusher)
			if !ok {
				t.Error("response writer is not a flusher")
				return
			}
			fragment := `{"Type":"head","Word":"abandon"}`
			payload, _ := json.Marshal(StreamResponse{
				Choices: []StreamChoice{{Delta: StreamDelta{Content: fragment}}},
			})
			_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
			_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
			flusher.Flush()
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{
					"role":    "assistant",
					"content": `{"Word":"abandon"}`,
				},
			}},
		})
	}))
}

func TestReasoningEffortForwardedOnEveryPath(t *testing.T) {
	cases := []struct {
		name   string
		effort string
		invoke func(*Translator) error
	}{
		{
			name:   "blocking word",
			effort: "none",
			invoke: func(tr *Translator) error {
				_, err := tr.TranslateWord("abandon")
				return err
			},
		},
		{
			name:   "streaming word",
			effort: "none",
			invoke: func(tr *Translator) error {
				return tr.TranslateWordStream("abandon", func(StreamEvent) error { return nil })
			},
		},
		{
			name:   "streaming sentence",
			effort: "low",
			invoke: func(tr *Translator) error {
				return tr.TranslateSentenceStream("hello", func(StreamEvent) error { return nil })
			},
		},
		{
			name:   "unset",
			effort: "",
			invoke: func(tr *Translator) error {
				return tr.TranslateWordStream("abandon", func(StreamEvent) error { return nil })
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var seen map[string]any
			server := captureServer(t, &seen)
			defer server.Close()

			translator := NewTranslator(
				ProviderTarget{Name: "test", Model: "m", URL: server.URL, ReasoningEffort: tc.effort},
				WithHTTPClient(server.Client()),
			)
			if err := tc.invoke(translator); err != nil {
				t.Fatalf("invoke: %v", err)
			}

			got, present := seen["reasoning_effort"]
			if tc.effort == "" {
				if present {
					t.Fatalf("reasoning_effort must be absent, got %v", got)
				}
				return
			}
			if got != tc.effort {
				t.Fatalf("reasoning_effort = %v, want %q", got, tc.effort)
			}
		})
	}
}
