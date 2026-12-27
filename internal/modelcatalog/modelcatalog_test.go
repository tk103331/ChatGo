package modelcatalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseModelsDevAndFetch(t *testing.T) {
	data := []byte(`{
	  "openai": {"models": {"gpt-4o": {
	    "limit": {"context": 128000},
	    "cost": {"input": 2.5, "output": 10, "cache_read": 1.25},
	    "modalities": {"input": ["text", "image"]},
	    "reasoning": false
	  }}}
	}`)
	entries, err := Parse(data)
	if err != nil || len(entries) != 1 {
		t.Fatalf("parse: %v %+v", err, entries)
	}
	e := entries[0]
	if e.Provider != "openai" || e.Model != "gpt-4o" || e.ContextWindow != 128000 || e.InputPrice != 2.5 || e.Vision == nil || !*e.Vision {
		t.Fatalf("entry = %+v", e)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	cache, err := Fetch(context.Background(), srv.URL, srv.Client())
	if err != nil || len(cache.Models) != 1 || !strings.HasPrefix(cache.Source, "http") {
		t.Fatalf("fetch: %v %+v", err, cache)
	}
}
