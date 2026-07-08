// Package ollama implements the Ollama local model provider.
package ollama

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	
	"github.com/Devn913/aicli/pkg/types"
)

// Provider implements providers.Provider for Ollama.
type Provider struct {
	baseURL string
	model   string
	client  *http.Client
}

// New creates a new Ollama provider.
func New(baseURL, model string) *Provider {
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	return &Provider{
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		client:  &http.Client{Timeout: 300 * time.Second},
	}
}

func (p *Provider) Name() string          { return "ollama" }
func (p *Provider) MaxContextLength() int { return 8192 }
func (p *Provider) TokenCount(text string) int { return len(text) / 4 }

func (p *Provider) Models(ctx context.Context) ([]types.ModelInfo, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", p.baseURL+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ollama: list models: %w", err)
	}
	defer resp.Body.Close()

	var result struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	out := make([]types.ModelInfo, len(result.Models))
	for i, m := range result.Models {
		out[i] = types.ModelInfo{ID: m.Name, Name: m.Name}
	}
	return out, nil
}

func (p *Provider) Ping(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, "GET", p.baseURL+"/api/tags", nil)
	if err != nil {
		return err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("ollama: not reachable at %s: %w", p.baseURL, err)
	}
	resp.Body.Close()
	return nil
}

// ollamaRequest uses Ollama's /api/chat endpoint (OpenAI-compatible messages format).
type ollamaRequest struct {
	Model    string      `json:"model"`
	Messages []oaiMsg    `json:"messages"`
	Stream   bool        `json:"stream"`
	Options  ollamaOpts  `json:"options,omitempty"`
}

type oaiMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaOpts struct {
	NumPredict int     `json:"num_predict,omitempty"`
	Temperature float64 `json:"temperature,omitempty"`
}

type ollamaResponse struct {
	Message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"message"`
	Done               bool   `json:"done"`
	PromptEvalCount    int    `json:"prompt_eval_count"`
	EvalCount          int    `json:"eval_count"`
}

func (p *Provider) Complete(ctx context.Context, req types.CompletionRequest) (*types.CompletionResponse, error) {
	body, err := p.buildRequest(req, false)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ollama: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("ollama: %d %s", resp.StatusCode, string(b))
	}

	var result ollamaResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("ollama: decode: %w", err)
	}
	return &types.CompletionResponse{
		Message: types.Message{
			Role:    types.RoleAssistant,
			Content: result.Message.Content,
		},
		StopReason: "stop",
		Usage: types.TokenUsage{
			InputTokens:  result.PromptEvalCount,
			OutputTokens: result.EvalCount,
			TotalTokens:  result.PromptEvalCount + result.EvalCount,
		},
	}, nil
}

func (p *Provider) Stream(ctx context.Context, req types.CompletionRequest) (<-chan types.StreamEvent, error) {
	body, err := p.buildRequest(req, true)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ollama: stream request failed: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("ollama: %d %s", resp.StatusCode, string(b))
	}

	ch := make(chan types.StreamEvent, 64)
	go func() {
		defer close(ch)
		defer resp.Body.Close()
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			select {
			case <-ctx.Done():
				ch <- types.StreamEvent{Err: ctx.Err()}
				return
			default:
			}
			var chunk ollamaResponse
			if err := json.Unmarshal(scanner.Bytes(), &chunk); err != nil {
				continue
			}
			if chunk.Message.Content != "" {
				ch <- types.StreamEvent{Delta: chunk.Message.Content}
			}
			if chunk.Done {
				ch <- types.StreamEvent{Done: true}
				return
			}
		}
	}()
	return ch, nil
}

func (p *Provider) buildRequest(req types.CompletionRequest, stream bool) ([]byte, error) {
	var msgs []oaiMsg
	if req.SystemPrompt != "" {
		msgs = append(msgs, oaiMsg{Role: "system", Content: req.SystemPrompt})
	}
	for _, m := range req.Messages {
		if m.Role == types.RoleSystem {
			msgs = append([]oaiMsg{{Role: "system", Content: m.Content}}, msgs...)
			continue
		}
		msgs = append(msgs, oaiMsg{Role: string(m.Role), Content: m.Content})
	}
	body := ollamaRequest{
		Model:    p.model,
		Messages: msgs,
		Stream:   stream,
		Options: ollamaOpts{
			NumPredict:  req.MaxTokens,
			Temperature: req.Temperature,
		},
	}
	return json.Marshal(body)
}
