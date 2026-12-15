// provider_client.go is the minimal OpenAI-compatible chat-completions client
// used by the v1 assistant. It is transport-only: provider selection and key
// decryption stay in the application service.
package assistant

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

// ProviderEndpoint is one enabled provider row with its decrypted API key.
type ProviderEndpoint struct {
	ID        int64
	Name      string
	BaseURL   string
	ModelName string
	APIKey    string
}

// ChatResult is one non-streaming completion.
type ChatResult struct {
	Content      string
	InputTokens  int64
	OutputTokens int64
}

// ProviderClient calls an OpenAI-compatible /chat/completions endpoint.
type ProviderClient struct {
	HTTP *http.Client
}

// NewProviderClient constructs the client with a bounded timeout.
func NewProviderClient() *ProviderClient {
	return &ProviderClient{HTTP: &http.Client{Timeout: 60 * time.Second}}
}

type chatCompletionRequest struct {
	Model          string            `json:"model"`
	Messages       []chatMessage     `json:"messages"`
	Temperature    float64           `json:"temperature"`
	ResponseFormat map[string]string `json:"response_format,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatCompletionResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int64 `json:"prompt_tokens"`
		CompletionTokens int64 `json:"completion_tokens"`
		InputTokens      int64 `json:"input_tokens"`
		OutputTokens     int64 `json:"output_tokens"`
	} `json:"usage"`
}

// Complete sends one chat completion and returns the text content.
func (c *ProviderClient) Complete(ctx context.Context, ep ProviderEndpoint, system, user string) (*ChatResult, error) {
	if c == nil || c.HTTP == nil {
		return nil, errors.New("assistant: provider client is not configured")
	}
	if strings.TrimSpace(ep.BaseURL) == "" || strings.TrimSpace(ep.ModelName) == "" {
		return nil, errors.New("assistant: provider endpoint is incomplete")
	}
	body, err := json.Marshal(chatCompletionRequest{
		Model:       ep.ModelName,
		Temperature: 0.2,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
	})
	if err != nil {
		return nil, err
	}
	url := strings.TrimRight(ep.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if ep.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+ep.APIKey)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("provider returned %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed chatCompletionResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&parsed); err != nil {
		return nil, err
	}
	if len(parsed.Choices) == 0 {
		return nil, errors.New("assistant: provider returned no choices")
	}
	out := &ChatResult{Content: parsed.Choices[0].Message.Content}
	out.InputTokens = parsed.Usage.PromptTokens
	if out.InputTokens == 0 {
		out.InputTokens = parsed.Usage.InputTokens
	}
	out.OutputTokens = parsed.Usage.CompletionTokens
	if out.OutputTokens == 0 {
		out.OutputTokens = parsed.Usage.OutputTokens
	}
	return out, nil
}
