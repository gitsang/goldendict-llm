package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseModelRef(t *testing.T) {
	cases := []struct {
		ref          string
		wantProvider string
		wantModel    string
		wantErr      bool
	}{
		{ref: "openai/gpt-4o-mini", wantProvider: "openai", wantModel: "gpt-4o-mini"},
		{ref: "siliconflow/Qwen/Qwen2.5-7B-Instruct", wantProvider: "siliconflow", wantModel: "Qwen/Qwen2.5-7B-Instruct"},
		{ref: "  saigw/deepseek-flash  ", wantProvider: "saigw", wantModel: "deepseek-flash"},
		{ref: "a/b/c/d", wantProvider: "a", wantModel: "b/c/d"},
		{ref: "", wantErr: true},
		{ref: "noslash", wantErr: true},
		{ref: "/model", wantErr: true},
		{ref: "provider/", wantErr: true},
	}

	for _, tc := range cases {
		provider, model, err := ParseModelRef(tc.ref)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("ref %q: expected error, got %q/%q", tc.ref, provider, model)
			}
			continue
		}
		if err != nil {
			t.Fatalf("ref %q: %v", tc.ref, err)
		}
		if provider != tc.wantProvider || model != tc.wantModel {
			t.Fatalf("ref %q: got %q/%q, want %q/%q", tc.ref, provider, model, tc.wantProvider, tc.wantModel)
		}
	}
}

func TestCurrentTarget(t *testing.T) {
	c := Config{
		Model: "saigw/deepseek-flash",
		Providers: map[string]ProviderConfig{
			"saigw": {URL: "https://example.com/v1", Token: "tok", ReasoningEffort: "none"},
			"nourl": {Token: "tok"},
		},
	}

	target, err := c.CurrentTarget()
	if err != nil {
		t.Fatalf("CurrentTarget: %v", err)
	}
	if target.Name != "saigw" || target.Model != "deepseek-flash" {
		t.Fatalf("unexpected target %+v", target)
	}
	if target.URL != "https://example.com/v1" || target.Token != "tok" || target.ReasoningEffort != "none" {
		t.Fatalf("provider fields not carried over: %+v", target)
	}

	for _, ref := range []string{"missing/model", "nourl/model", "bad"} {
		bad := Config{Model: ref, Providers: c.Providers}
		if _, err := bad.CurrentTarget(); err == nil {
			t.Fatalf("ref %q: expected error", ref)
		}
	}
}

// The underscore key needs an explicit mapstructure tag: viper matches field
// names case-insensitively but does not strip underscores.
func TestLoadConfigFromYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := "model: siliconflow/Qwen/Qwen2.5-7B-Instruct\n" +
		"timeout: 5m\n" +
		"providers:\n" +
		"  siliconflow:\n" +
		"    url: \"https://api.siliconflow.cn/v1/chat/completions\"\n" +
		"    token: \"tok\"\n" +
		"    models:\n" +
		"      - \"Qwen/Qwen2.5-7B-Instruct\"\n" +
		"    reasoning_effort: \"none\"\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	var c Config
	if err := cfger.Load(&c, path); err != nil {
		t.Fatalf("load config: %v", err)
	}

	provider, ok := c.Providers["siliconflow"]
	if !ok {
		t.Fatalf("providers not parsed: %+v", c)
	}
	if provider.ReasoningEffort != "none" {
		t.Fatalf("reasoning_effort not mapped, got %q", provider.ReasoningEffort)
	}
	if len(provider.Models) != 1 || provider.Models[0] != "Qwen/Qwen2.5-7B-Instruct" {
		t.Fatalf("models not parsed: %v", provider.Models)
	}

	target, err := c.CurrentTarget()
	if err != nil {
		t.Fatalf("CurrentTarget: %v", err)
	}
	if target.Name != "siliconflow" || target.Model != "Qwen/Qwen2.5-7B-Instruct" {
		t.Fatalf("model reference split incorrectly: %+v", target)
	}
	if target.ReasoningEffort != "none" {
		t.Fatalf("reasoning_effort lost during resolution: %+v", target)
	}
}
