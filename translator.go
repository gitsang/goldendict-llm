package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

type TranslateTemplate string

const (
	TranslateTemplateWord     TranslateTemplate = "word"
	TranslateTemplateSencense TranslateTemplate = "sentense"
)

// ProviderTarget is a resolved upstream: one provider plus one model.
type ProviderTarget struct {
	Name  string
	URL   string
	Token string
	Model string

	ReasoningEffort string
}

// Translator issues translation requests against one resolved provider target.
type Translator struct {
	target ProviderTarget
	client *http.Client
}

// TranslatorOption defines a function that configures a Translator
type TranslatorOption func(*Translator)

// WithHTTPClient sets a custom HTTP client for the translator
func WithHTTPClient(client *http.Client) TranslatorOption {
	return func(t *Translator) {
		t.client = client
	}
}

// NewTranslator creates a new Translator with the given options
func NewTranslator(target ProviderTarget, opts ...TranslatorOption) *Translator {
	translator := &Translator{
		target: target,
		client: http.DefaultClient,
	}

	for _, opt := range opts {
		opt(translator)
	}

	return translator
}

// TranslateWord translates a word and returns the formatted HTML
func (t *Translator) TranslateWord(word string) (string, error) {
	var (
		startTime = time.Now()
		err       error
	)

	// request
	renderedUserInput, err := RenderUserInputTemplateToString(word)
	if err != nil {
		return "", fmt.Errorf("RenderUserInputTemplateToString failed: %v", err)
	}
	reqBody := Request{
		Model: t.target.Model,
		Messages: []Message{
			{Role: "system", Content: WordPrompt},
			{Role: "user", Content: renderedUserInput},
		},
	}
	result, err := t.request(reqBody)
	if err != nil {
		return "", err
	}

	// render
	entry, err := ParseContentToWordEntry(RemoveMarkdownCodeBlockTags(result))
	if err != nil {
		return "", nil
	}
	entry.AdapterName = t.target.Name
	entry.Model = t.target.Model
	entry.Duration = fmt.Sprintf("%.2fs", time.Since(startTime).Seconds())
	renderedContent, err := RenderWordTemplateToString(entry)
	if err != nil {
		return "", err
	}
	return renderedContent, nil
}

func (t *Translator) TranslateSentense(sentence string) (string, error) {
	var (
		startTime = time.Now()
		err       error
	)

	// request
	renderedUserInput, err := RenderUserInputTemplateToString(sentence)
	if err != nil {
		return "", fmt.Errorf("RenderUserInputTemplateToString failed: %v", err)
	}
	reqBody := Request{
		Model: t.target.Model,
		Messages: []Message{
			{Role: "system", Content: SentencePrompt},
			{Role: "user", Content: renderedUserInput},
		},
	}
	result, err := t.request(reqBody)
	if err != nil {
		return "", err
	}

	// render
	renderedContent, err := RenderSentenceTemplateToString(&SentenceEntry{
		AdapterName: t.target.Name,
		Model:       t.target.Model,
		Duration:    fmt.Sprintf("%.2fs", time.Since(startTime).Seconds()),
		Sentence:    sentence,
		Translation: RemoveMarkdownCodeBlockTags(result),
	})
	if err != nil {
		return "", err
	}
	return renderedContent, nil
}

// applyAdapterDefaults fills transport-level options shared by the blocking
// and streaming paths.
func (t *Translator) applyAdapterDefaults(reqBody *Request) {
	if t.target.ReasoningEffort != "" {
		reqBody.ReasoningEffort = t.target.ReasoningEffort
	}
}

func (t *Translator) request(reqBody Request) (string, error) {
	t.applyAdapterDefaults(&reqBody)
	reqBodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("json marshal failed: %v", err)
	}

	req, err := http.NewRequest("POST", t.target.URL, bytes.NewBuffer(reqBodyBytes))
	if err != nil {
		return "", fmt.Errorf("NewRequest failed: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+t.target.Token)

	resp, err := t.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("API request failed: %v", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("readAll failed: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("API request failed with status: %d", resp.StatusCode)
	}

	var responseBody Response
	if err := json.Unmarshal(body, &responseBody); err != nil {
		return "", fmt.Errorf("json unmarshal failed: %v", err)
	}

	if len(responseBody.Choices) <= 0 {
		return "", errors.New("no choices responsed")
	}

	return responseBody.Choices[0].Message.Content, nil
}
