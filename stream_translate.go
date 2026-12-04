package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"strings"
	"time"
)

//go:embed static/word-stream-prompt.md
var WordStreamPrompt string

// StreamEvent is one SSE payload pushed to the article. HTML is appended to the
// root container unless Target names a nested placeholder.
type StreamEvent struct {
	HTML   string `json:"html,omitempty"`
	Target string `json:"target,omitempty"`
	Meta   string `json:"meta,omitempty"`
	Done   bool   `json:"done,omitempty"`
	Error  string `json:"error,omitempty"`
}

type StreamEmitter func(StreamEvent) error

type sentenceHeadView struct {
	AdapterName string
	Model       string
	Sentence    string
}

func (t *Translator) TranslateWordStream(word string, emit StreamEmitter) error {
	startTime := time.Now()

	renderedUserInput, err := RenderUserInputTemplateToString(word)
	if err != nil {
		return fmt.Errorf("RenderUserInputTemplateToString failed: %v", err)
	}
	reqBody := Request{
		Model: t.adapter.Model,
		Messages: []Message{
			{Role: "system", Content: WordStreamPrompt},
			{Role: "user", Content: renderedUserInput},
		},
	}

	renderer := newWordChunkRenderer(t.adapter)
	var raw strings.Builder
	rendered := 0

	decodeErr := t.streamDecoded(reqBody, &raw, func(dec *json.Decoder) error {
		for {
			var chunk WordChunk
			if err := dec.Decode(&chunk); err != nil {
				if err == io.EOF {
					return nil
				}
				return err
			}
			html, err := renderer.Render(&chunk)
			if err != nil {
				return err
			}
			if html == "" {
				continue
			}
			rendered++
			if err := emit(StreamEvent{HTML: html}); err != nil {
				return err
			}
		}
	})

	// A model that ignores the chunk protocol still produces a usable single
	// JSON document; fall back to the non-streaming renderer in that case.
	if rendered == 0 {
		entry, parseErr := ParseContentToWordEntry(RemoveMarkdownCodeBlockTags(raw.String()))
		if parseErr != nil {
			if decodeErr != nil {
				return decodeErr
			}
			return fmt.Errorf("no usable word chunks: %v", parseErr)
		}
		entry.AdapterName = t.adapter.Name
		entry.Model = t.adapter.Model
		entry.Duration = fmt.Sprintf("%.2fs", time.Since(startTime).Seconds())
		html, err := RenderWordTemplateToString(entry)
		if err != nil {
			return err
		}
		return emit(StreamEvent{HTML: html})
	}

	if decodeErr != nil {
		return decodeErr
	}
	return emit(StreamEvent{Meta: fmt.Sprintf("%.2fs", time.Since(startTime).Seconds())})
}

func (t *Translator) TranslateSentenceStream(sentence string, emit StreamEmitter) error {
	startTime := time.Now()

	var head bytes.Buffer
	if err := wordChunksTemplate.ExecuteTemplate(&head, "sentenceHead", sentenceHeadView{
		AdapterName: t.adapter.Name,
		Model:       t.adapter.Model,
		Sentence:    sentence,
	}); err != nil {
		return err
	}
	if err := emit(StreamEvent{HTML: head.String()}); err != nil {
		return err
	}

	// The sentence system prompt already orders "translate the whole user
	// message", so wrapping it with the "# Translate it" instruction header
	// makes the model translate that header too. Send the bare text.
	reqBody := Request{
		Model: t.adapter.Model,
		Messages: []Message{
			{Role: "system", Content: SentencePrompt},
			{Role: "user", Content: sentence},
		},
	}

	filter := &fenceFilter{}
	err := t.streamRequest(reqBody, func(fragment string) error {
		clean := filter.Write(fragment)
		if clean == "" {
			return nil
		}
		return emit(StreamEvent{
			HTML:   template.HTMLEscapeString(clean),
			Target: "translation",
		})
	})
	if err != nil {
		return err
	}
	if tail := filter.Flush(); tail != "" {
		if err := emit(StreamEvent{HTML: template.HTMLEscapeString(tail), Target: "translation"}); err != nil {
			return err
		}
	}
	return emit(StreamEvent{Meta: fmt.Sprintf("%.2fs", time.Since(startTime).Seconds())})
}

// streamDecoded pipes upstream fragments into a JSON decoder so that every
// complete object is rendered the moment it arrives, without waiting for the
// rest of the answer.
func (t *Translator) streamDecoded(reqBody Request, raw *strings.Builder, decode func(*json.Decoder) error) error {
	pr, pw := io.Pipe()
	filter := &fenceFilter{}
	errCh := make(chan error, 1)

	go func() {
		err := t.streamRequest(reqBody, func(fragment string) error {
			clean := filter.Write(fragment)
			if clean == "" {
				return nil
			}
			raw.WriteString(clean)
			_, writeErr := io.WriteString(pw, clean)
			return writeErr
		})
		if err == nil {
			if tail := filter.Flush(); tail != "" {
				raw.WriteString(tail)
				_, _ = io.WriteString(pw, tail)
			}
		}
		_ = pw.Close()
		errCh <- err
	}()

	decodeErr := decode(json.NewDecoder(pr))
	_ = pr.Close()
	requestErr := <-errCh

	if decodeErr != nil {
		return decodeErr
	}
	return requestErr
}
