// Package anthropic implements ports.ProfileProvider over the Anthropic Messages API.
package anthropic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultBaseURL = "https://api.anthropic.com"

const system = `You write a Unit profile for one software Unit, from the Unit context given as JSON.
Reply with a single JSON object and nothing else, with these fields:
"purpose" (string), "capabilities" (non-empty array of strings), "concepts" (array of strings), "owningTeam" (string, empty when unknown; never guess),
"stack" (array of strings), "components" (object with one string section per Component key listed in the context, and no others).
Write names only, never secret values such as passwords, tokens or keys.`

type Provider struct {
	model, apiKey, baseURL string
	client                 *http.Client
}

// Of builds a Provider; baseURL may be empty for the public API.
func Of(model, apiKey, baseURL string) (Provider, error) {
	if strings.TrimSpace(model) == "" {
		return Provider{}, errors.New("model is required")
	}
	if apiKey == "" {
		return Provider{}, errors.New("API key is empty")
	}
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return Provider{model: model, apiKey: apiKey, baseURL: strings.TrimRight(baseURL, "/"), client: &http.Client{Timeout: 2 * time.Minute}}, nil
}

func (p Provider) Profile(ctx context.Context, unitContext []byte) ([]byte, error) {
	body, _ := json.Marshal(map[string]any{
		// Adaptive thinking, on by default for current models, counts against max_tokens.
		"model": p.model, "max_tokens": 16000, "system": system,
		"messages": []map[string]string{{"role": "user", "content": string(unitContext)}},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-api-key", p.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("provider request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("provider returned %s", resp.Status)
	}
	var out struct {
		Content []struct{ Type, Text string } `json:"content"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("provider response is not JSON: %w", err)
	}
	for _, c := range out.Content {
		if c.Type == "text" {
			return []byte(unfence(c.Text)), nil
		}
	}
	return nil, errors.New("provider response has no text")
}

// unfence strips a Markdown code fence that models sometimes wrap around JSON.
func unfence(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```json")
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	return strings.TrimSpace(s)
}
