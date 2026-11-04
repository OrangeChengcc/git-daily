package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
)

const Dimensions = 1024
const Pipeline = "qwen3-search-v1"

type Embedder interface {
	Embed(context.Context, []string) ([][]float32, error)
	Model() string
}

type Client struct {
	endpoint, key, model string
	http                 *http.Client
}

func NewClient(endpoint, key, model string) *Client {
	return &Client{strings.TrimRight(endpoint, "/") + "/embeddings", key, model, &http.Client{Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (c *Client) Model() string { return c.model }
func validVector(v []float32) bool {
	if len(v) != Dimensions {
		return false
	}
	var norm float64
	for _, x := range v {
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return false
		}
		norm += float64(x) * float64(x)
	}
	return norm > 0
}
func (c *Client) Embed(ctx context.Context, inputs []string) ([][]float32, error) {
	if c.key == "" {
		return nil, fmt.Errorf("embedding credentials are not configured")
	}
	payload, _ := json.Marshal(map[string]any{"model": c.model, "input": inputs, "dimensions": Dimensions, "encoding_format": "float"})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("invalid embedding endpoint")
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("embedding request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("embedding provider returned HTTP %d", resp.StatusCode)
	}
	var result struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&result); err != nil {
		return nil, fmt.Errorf("invalid embedding response")
	}
	if len(result.Data) != len(inputs) {
		return nil, fmt.Errorf("embedding response count mismatch")
	}
	out := make([][]float32, len(inputs))
	for _, item := range result.Data {
		if item.Index < 0 || item.Index >= len(out) || out[item.Index] != nil || !validVector(item.Embedding) {
			return nil, fmt.Errorf("invalid embedding vector")
		}
		out[item.Index] = item.Embedding
	}
	return out, nil
}
func vectorText(v []float32) string { b, _ := json.Marshal(v); return string(b) }
