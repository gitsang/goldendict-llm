package main

import (
	"fmt"
	"strings"
)

// ProviderConfig is one upstream endpoint plus the models it offers.
type ProviderConfig struct {
	URL    string
	Token  string
	Models []string

	// ReasoningEffort is forwarded as-is. Reasoning models otherwise spend
	// tens of seconds thinking before the first content token, which looks
	// like a stall in a dictionary lookup. Only some upstreams accept it.
	ReasoningEffort string `mapstructure:"reasoning_effort"`
}

// ParseModelRef splits "provider/model" on the first slash only, because model
// names themselves contain slashes, e.g. "siliconflow/Qwen/Qwen2.5-7B-Instruct".
func ParseModelRef(ref string) (string, string, error) {
	provider, model, found := strings.Cut(strings.TrimSpace(ref), "/")
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	if !found || provider == "" || model == "" {
		return "", "", fmt.Errorf("invalid model reference %q, want provider/model", ref)
	}
	return provider, model, nil
}

// CurrentTarget resolves the configured model reference into a runtime target.
func (c Config) CurrentTarget() (ProviderTarget, error) {
	providerName, model, err := ParseModelRef(c.Model)
	if err != nil {
		return ProviderTarget{}, err
	}
	provider, ok := c.Providers[providerName]
	if !ok {
		return ProviderTarget{}, fmt.Errorf("provider %s not found", providerName)
	}
	if provider.URL == "" {
		return ProviderTarget{}, fmt.Errorf("provider %s has no url", providerName)
	}
	return ProviderTarget{
		Name:            providerName,
		URL:             provider.URL,
		Token:           provider.Token,
		Model:           model,
		ReasoningEffort: provider.ReasoningEffort,
	}, nil
}
