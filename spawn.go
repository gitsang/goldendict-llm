package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	spawnPortWait    = 5 * time.Second
	spawnPortPoll    = 15 * time.Millisecond
	streamRootPrefix = "gdllm-"
)

type spawnResult struct {
	rootID  string
	baseURL string
	token   string
}

// spawnStreamServer starts a detached one-shot child that serves this lookup.
// The child must not inherit our stdout: GoldenDict reads the pipe until every
// writer closes it, so an inherited handle would deadlock the article.
func spawnStreamServer(content string, configPaths []string) (*spawnResult, error) {
	exePath, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("resolve executable failed: %v", err)
	}

	token, err := randomToken()
	if err != nil {
		return nil, err
	}
	portFile := filepath.Join(os.TempDir(), fmt.Sprintf("gdllm-%d-%s.port", os.Getpid(), token))
	defer func() {
		_ = os.Remove(portFile)
	}()

	args := []string{"--serve-token", token, "--serve-port-file", portFile, "--content", content}
	for _, path := range configPaths {
		args = append(args, "--config", path)
	}

	cmd := exec.Command(exePath, args...)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	applyDetachedAttrs(cmd)

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start stream server failed: %v", err)
	}
	_ = cmd.Process.Release()

	port, err := waitForPort(portFile, spawnPortWait)
	if err != nil {
		return nil, err
	}
	return &spawnResult{
		rootID:  streamRootPrefix + token,
		baseURL: fmt.Sprintf("http://127.0.0.1:%d", port),
		token:   token,
	}, nil
}

func waitForPort(portFile string, timeout time.Duration) (int, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(portFile)
		if err == nil {
			port, convErr := strconv.Atoi(strings.TrimSpace(string(raw)))
			if convErr == nil && port > 0 {
				return port, nil
			}
		}
		time.Sleep(spawnPortPoll)
	}
	return 0, fmt.Errorf("stream server did not publish a port within %s", timeout)
}

func randomToken() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate token failed: %v", err)
	}
	return hex.EncodeToString(buf), nil
}
