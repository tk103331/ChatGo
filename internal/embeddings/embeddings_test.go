package embeddings

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEmbedAndVectorHelpers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Input []string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{
			{"index": 0, "embedding": []float32{1, 0}},
			{"index": 1, "embedding": []float32{0, 1}},
		}})
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Model: "m", HTTP: srv.Client()}
	vecs, err := c.Embed(context.Background(), []string{"a", "b"})
	if err != nil || len(vecs) != 2 || vecs[0][0] != 1 {
		t.Fatalf("embed: %v %+v", err, vecs)
	}
	enc := Encode(vecs[0])
	dec := Decode(enc)
	if len(dec) != 2 || dec[0] != 1 || dec[1] != 0 {
		t.Fatalf("roundtrip: %+v", dec)
	}
	if Cosine(vecs[0], vecs[1]) != 0 {
		t.Fatal("orthogonal vectors should have cosine 0")
	}
}
