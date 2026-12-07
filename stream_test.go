package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFenceFilter(t *testing.T) {
	cases := []struct {
		name      string
		fragments []string
		want      string
	}{
		{
			name:      "plain passthrough",
			fragments: []string{`{"a":1}`, "\n"},
			want:      "{\"a\":1}\n",
		},
		{
			name:      "fence split across fragments",
			fragments: []string{"``", "`js", "on\n{\"a\"", ":1}\n``", "`\n"},
			want:      "{\"a\":1}\n",
		},
		{
			name:      "trailing fence without newline",
			fragments: []string{"{\"a\":1}\n```"},
			want:      "{\"a\":1}\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			filter := &fenceFilter{}
			var got strings.Builder
			for _, fragment := range tc.fragments {
				got.WriteString(filter.Write(fragment))
			}
			got.WriteString(filter.Flush())
			if got.String() != tc.want {
				t.Fatalf("got %q, want %q", got.String(), tc.want)
			}
		})
	}
}

func TestConsumeStreamLine(t *testing.T) {
	var collected strings.Builder
	onDelta := func(s string) error {
		collected.WriteString(s)
		return nil
	}

	cases := []struct {
		line     string
		wantDone bool
		wantText string
	}{
		{line: ": keep-alive\n", wantDone: false, wantText: ""},
		{line: "event: message\n", wantDone: false, wantText: ""},
		{line: "data: [DONE]\n", wantDone: true, wantText: ""},
		{line: `data: {"choices":[{"delta":{"content":"hi"}}]}` + "\n", wantDone: false, wantText: "hi"},
	}

	for _, tc := range cases {
		collected.Reset()
		done, err := consumeStreamLine(tc.line, onDelta)
		if err != nil {
			t.Fatalf("line %q: unexpected error %v", tc.line, err)
		}
		if done != tc.wantDone {
			t.Fatalf("line %q: done = %v, want %v", tc.line, done, tc.wantDone)
		}
		if collected.String() != tc.wantText {
			t.Fatalf("line %q: text = %q, want %q", tc.line, collected.String(), tc.wantText)
		}
	}
}

func TestWordChunkRendererNumbering(t *testing.T) {
	renderer := newWordChunkRenderer(ProviderTarget{Name: "test", Model: "m"})
	chunks := []WordChunk{
		{Type: "head", Word: "abandon", PartOfSpeech: "verb"},
		{Type: "definition", English: "to leave", Chinese: "抛弃"},
		{Type: "definition", English: "to give up", Chinese: "放弃"},
		{Type: "idiom", Phrase: "abandon ship", English: "leave a ship", Chinese: "弃船"},
		{Type: "altHead", Word: "abandon²", PartOfSpeech: "noun"},
		{Type: "altDefinition", English: "with abandon", Chinese: "尽情"},
		{Type: "related", Word: "abandonment", PartOfSpeech: "noun"},
		{Type: "unknown"},
	}

	var rendered []string
	for _, chunk := range chunks {
		html, err := renderer.Render(&chunk)
		if err != nil {
			t.Fatalf("render %s: %v", chunk.Type, err)
		}
		rendered = append(rendered, html)
	}

	if rendered[7] != "" {
		t.Fatalf("unknown chunk should render nothing, got %q", rendered[7])
	}
	if !strings.Contains(rendered[3], "<b>3. </b>") {
		t.Fatalf("idiom should continue numbering after definitions, got %q", rendered[3])
	}
	if !strings.Contains(rendered[5], "<b>1. </b>") {
		t.Fatalf("alternative definitions restart numbering, got %q", rendered[5])
	}
	if !strings.Contains(rendered[0], "abandon") || !strings.Contains(rendered[0], "test") {
		t.Fatalf("head should carry word and adapter, got %q", rendered[0])
	}
}

func sseServer(t *testing.T, body string, pieceSize int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Error("response writer is not a flusher")
			return
		}
		// Upstream deltas are complete strings, so split on rune boundaries.
		runes := []rune(body)
		for start := 0; start < len(runes); start += pieceSize {
			end := start + pieceSize
			if end > len(runes) {
				end = len(runes)
			}
			payload, err := json.Marshal(StreamResponse{
				Choices: []StreamChoice{{Delta: StreamDelta{Content: string(runes[start:end])}}},
			})
			if err != nil {
				t.Errorf("marshal fragment: %v", err)
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
				return
			}
			flusher.Flush()
		}
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		flusher.Flush()
	}))
}

func TestTranslateWordStreamChunks(t *testing.T) {
	body := "```json\n" +
		`{"Type":"head","Word":"abandon","PartOfSpeech":"verb"}` + "\n" +
		`{"Type":"definition","English":"to leave","Chinese":"抛弃"}` + "\n" +
		`{"Type":"definition","English":"to give up","Chinese":"放弃"}` + "\n" +
		`{"Type":"idiom","Phrase":"abandon ship","English":"leave a ship","Chinese":"弃船"}` + "\n" +
		"```\n"

	server := sseServer(t, body, 7)
	defer server.Close()

	translator := NewTranslator(
		ProviderTarget{Name: "test", Model: "m", URL: server.URL},
		WithHTTPClient(server.Client()),
	)

	var events []StreamEvent
	err := translator.TranslateWordStream("abandon", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	})
	if err != nil {
		t.Fatalf("TranslateWordStream: %v", err)
	}

	var html strings.Builder
	for _, event := range events {
		html.WriteString(event.HTML)
	}
	if len(events) != 5 {
		t.Fatalf("expected 4 chunk events plus meta, got %d", len(events))
	}
	got := html.String()
	for _, want := range []string{"abandon", "抛弃", "放弃", "abandon ship", "<b>3. </b>"} {
		if !strings.Contains(got, want) {
			t.Fatalf("rendered output missing %q", want)
		}
	}
	if events[len(events)-1].Meta == "" {
		t.Fatal("final event should carry the duration meta")
	}
}

func TestTranslateWordStreamFallsBackToSingleJSON(t *testing.T) {
	body := `{"Word":"abandon","PartOfSpeech":"verb","Definitions":[{"English":"to leave","Chinese":"抛弃"}]}`
	server := sseServer(t, body, 11)
	defer server.Close()

	translator := NewTranslator(
		ProviderTarget{Name: "test", Model: "m", URL: server.URL},
		WithHTTPClient(server.Client()),
	)

	var html strings.Builder
	err := translator.TranslateWordStream("abandon", func(event StreamEvent) error {
		html.WriteString(event.HTML)
		return nil
	})
	if err != nil {
		t.Fatalf("TranslateWordStream: %v", err)
	}
	if !strings.Contains(html.String(), "抛弃") {
		t.Fatalf("fallback should render the legacy single-object answer, got %q", html.String())
	}
}

func TestTranslateSentenceStream(t *testing.T) {
	server := sseServer(t, "```\n你好，世界\n```", 3)
	defer server.Close()

	translator := NewTranslator(
		ProviderTarget{Name: "test", Model: "m", URL: server.URL},
		WithHTTPClient(server.Client()),
	)

	var head string
	var translation strings.Builder
	err := translator.TranslateSentenceStream("hello world", func(event StreamEvent) error {
		if event.Target == "translation" {
			translation.WriteString(event.HTML)
			return nil
		}
		head += event.HTML
		return nil
	})
	if err != nil {
		t.Fatalf("TranslateSentenceStream: %v", err)
	}
	if !strings.Contains(head, "hello world") {
		t.Fatalf("head should echo the source sentence, got %q", head)
	}
	if !strings.Contains(translation.String(), "你好，世界") {
		t.Fatalf("translation missing, got %q", translation.String())
	}
	if strings.Contains(translation.String(), "```") {
		t.Fatalf("code fences should be stripped, got %q", translation.String())
	}
}
