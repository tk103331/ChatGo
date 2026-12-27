// Package embeddings calls an OpenAI-compatible /embeddings endpoint and
// provides small vector helpers. Memory vectors are stored in SQLite as
// little-endian float32 blobs, keeping ChatGo CGO-free.
package embeddings

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"chatgo/internal/config"
	"chatgo/internal/netx"
)

// Client calls an embeddings endpoint.
type Client struct {
	BaseURL string
	APIKey  string
	Model   string
	HTTP    *http.Client
}

// FromConfig resolves the embedding provider/model from config.
func FromConfig(cfg *config.Config) *Client {
	if cfg == nil {
		return nil
	}
	mc := cfg.Memory
	if strings.TrimSpace(mc.EmbeddingProvider) == "" {
		return nil
	}
	var p config.Provider
	found := false
	for _, item := range cfg.Providers {
		if item.Name == mc.EmbeddingProvider {
			p = item
			found = true
			break
		}
	}
	if !found {
		return nil
	}
	model := strings.TrimSpace(mc.EmbeddingModel)
	if model == "" {
		model = p.Model
	}
	base := strings.TrimRight(p.BaseURL, "/")
	if base == "" {
		switch p.Type {
		case config.ProviderTypeOpenAI:
			base = "https://api.openai.com/v1"
		case config.ProviderTypeOllama:
			return nil // Ollama has a different embeddings API; use an OpenAI-compatible endpoint.
		}
	}
	if base == "" || model == "" {
		return nil
	}
	return &Client{BaseURL: base, APIKey: p.APIKey, Model: model, HTTP: netx.Client(60 * time.Second)}
}

// Embed returns one vector per input text.
func (c *Client) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if c == nil {
		return nil, errors.New("未配置 embedding 模型")
	}
	if len(texts) == 0 {
		return nil, nil
	}
	payload, _ := json.Marshal(map[string]any{"model": c.Model, "input": texts})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/embeddings", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("embedding 请求失败 (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
			Index     int       `json:"index"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("解析 embedding 响应失败: %w", err)
	}
	if len(out.Data) != len(texts) {
		return nil, fmt.Errorf("embedding 数量不匹配：期望 %d，得到 %d", len(texts), len(out.Data))
	}
	vecs := make([][]float32, len(texts))
	for _, d := range out.Data {
		if d.Index < 0 || d.Index >= len(vecs) {
			continue
		}
		vecs[d.Index] = d.Embedding
	}
	return vecs, nil
}

// Encode serializes a vector into a compact binary blob.
func Encode(v []float32) []byte {
	buf := make([]byte, len(v)*4)
	for i, f := range v {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(f))
	}
	return buf
}

// Decode reads a vector encoded by Encode.
func Decode(b []byte) []float32 {
	if len(b)%4 != 0 {
		return nil
	}
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return v
}

// Cosine returns cosine similarity, or 0 for mismatched/zero vectors.
func Cosine(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		x, y := float64(a[i]), float64(b[i])
		dot += x * y
		na += x * x
		nb += y * y
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}
