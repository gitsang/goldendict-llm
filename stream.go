package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type StreamDelta struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type StreamChoice struct {
	Index        int         `json:"index"`
	Delta        StreamDelta `json:"delta"`
	FinishReason string      `json:"finish_reason"`
}

type StreamResponse struct {
	Choices []StreamChoice `json:"choices"`
}

// streamRequest issues a streaming chat completion and calls onDelta for every
// content fragment. It returns once the upstream stream is finished.
func (t *Translator) streamRequest(reqBody Request, onDelta func(string) error) error {
	t.applyAdapterDefaults(&reqBody)
	reqBody.Stream = true
	reqBodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("json marshal failed: %v", err)
	}

	req, err := http.NewRequest("POST", t.adapter.URL, bytes.NewBuffer(reqBodyBytes))
	if err != nil {
		return fmt.Errorf("NewRequest failed: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+t.adapter.Token)

	resp, err := t.client.Do(req)
	if err != nil {
		return fmt.Errorf("API request failed: %v", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("API request failed with status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	reader := bufio.NewReader(resp.Body)
	for {
		line, readErr := reader.ReadString('\n')
		if line != "" {
			done, err := consumeStreamLine(line, onDelta)
			if err != nil {
				return err
			}
			if done {
				return nil
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				return nil
			}
			return fmt.Errorf("stream read failed: %v", readErr)
		}
	}
}

func consumeStreamLine(line string, onDelta func(string) error) (bool, error) {
	line = strings.TrimRight(line, "\r\n")
	if !strings.HasPrefix(line, "data:") {
		return false, nil
	}
	payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
	if payload == "" {
		return false, nil
	}
	if payload == "[DONE]" {
		return true, nil
	}

	var chunk StreamResponse
	if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
		return false, fmt.Errorf("stream chunk unmarshal failed: %v", err)
	}
	for _, choice := range chunk.Choices {
		if choice.Delta.Content == "" {
			continue
		}
		if err := onDelta(choice.Delta.Content); err != nil {
			return false, err
		}
	}
	return false, nil
}

// fenceFilter drops markdown code fence lines from a fragment stream while
// preserving every other byte. JSON decoding itself is whitespace tolerant.
type fenceFilter struct {
	pending strings.Builder
}

func (f *fenceFilter) Write(fragment string) string {
	f.pending.WriteString(fragment)
	var out strings.Builder
	for {
		buffered := f.pending.String()
		idx := strings.IndexByte(buffered, '\n')
		if idx < 0 {
			break
		}
		line := buffered[:idx]
		f.pending.Reset()
		f.pending.WriteString(buffered[idx+1:])
		if isCodeFence(line) {
			continue
		}
		out.WriteString(line)
		out.WriteByte('\n')
	}
	return out.String()
}

func (f *fenceFilter) Flush() string {
	line := f.pending.String()
	f.pending.Reset()
	if line == "" || isCodeFence(line) {
		return ""
	}
	return line
}

func isCodeFence(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "```")
}
