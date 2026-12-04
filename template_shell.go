package main

import (
	"bytes"
	_ "embed"
	"html/template"
	"net/url"
)

//go:embed static/stream-shell.html.tmpl
var streamShellTemplateString string

var streamShellTemplate = template.Must(template.New("stream-shell.html.tmpl").Parse(streamShellTemplateString))

type streamShellView struct {
	RootID    string
	EventsURL string
}

func RenderStreamShellToString(rootID, baseURL, token string) (string, error) {
	eventsURL := baseURL + "/events?t=" + url.QueryEscape(token)
	var buf bytes.Buffer
	if err := streamShellTemplate.Execute(&buf, streamShellView{
		RootID:    rootID,
		EventsURL: eventsURL,
	}); err != nil {
		return "", err
	}
	return buf.String(), nil
}
