package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	serveIdleTimeout = 20 * time.Second
	serveLinger      = 500 * time.Millisecond
	serveTotalSlack  = 10 * time.Second
)

type serveOptions struct {
	content     string
	configPaths []string
	token       string
	portFile    string
}

// runServe hosts a single lookup. It listens on an ephemeral loopback port,
// publishes that port for the parent process, and exits as soon as the answer
// has been delivered, the client goes away, or a deadline is reached.
func runServe(opts serveOptions) error {
	var c Config
	if err := cfger.Load(&c, opts.configPaths...); err != nil {
		return fmt.Errorf("load config failed: %v", err)
	}

	adapterConfig, ok := c.Adapters[c.Adapter]
	if !ok {
		return fmt.Errorf("adapter %s not found", c.Adapter)
	}
	adapterConfig.Name = c.Adapter

	timeout, err := time.ParseDuration(c.Timeout)
	if err != nil {
		return fmt.Errorf("invalid timeout: %v", err)
	}
	translator := NewTranslator(adapterConfig, WithHTTPClient(&http.Client{Timeout: timeout}))

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listen failed: %v", err)
	}
	defer func() {
		_ = listener.Close()
	}()

	port := listener.Addr().(*net.TCPAddr).Port
	if opts.portFile != "" {
		if err := os.WriteFile(opts.portFile, []byte(strconv.Itoa(port)), 0600); err != nil {
			return fmt.Errorf("write port file failed: %v", err)
		}
	}

	done := make(chan struct{})
	var once sync.Once
	finish := func() {
		once.Do(func() { close(done) })
	}

	connected := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		if opts.token == "" || r.URL.Query().Get("t") != opts.token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		select {
		case connected <- struct{}{}:
		default:
		}
		streamEvents(w, r, translator, opts.content)
		time.AfterFunc(serveLinger, finish)
	})

	server := &http.Server{Handler: mux}
	go func() {
		_ = server.Serve(listener)
	}()
	defer func() {
		_ = server.Close()
	}()

	idle := time.NewTimer(serveIdleTimeout)
	defer idle.Stop()
	total := time.NewTimer(timeout + serveTotalSlack)
	defer total.Stop()
	go func() {
		<-connected
		idle.Stop()
	}()

	select {
	case <-done:
	case <-idle.C:
	case <-total.C:
	}
	return nil
}

func streamEvents(w http.ResponseWriter, r *http.Request, translator *Translator, content string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ctx := r.Context()
	emit := func(event StreamEvent) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		payload, err := json.Marshal(event)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
			return err
		}
		flusher.Flush()
		return nil
	}

	var err error
	if input, found := strings.CutPrefix(content, "S:"); found {
		err = translator.TranslateSentenceStream(input, emit)
	} else {
		err = translator.TranslateWordStream(content, emit)
	}
	if err != nil {
		_ = emit(StreamEvent{Error: err.Error(), Done: true})
		return
	}
	_ = emit(StreamEvent{Done: true})
}
