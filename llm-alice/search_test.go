package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNeedsSearch(t *testing.T) {
	triggers := defaultConfig().SearchTriggers
	cases := []struct {
		q    string
		want bool
	}{
		{"какой сейчас курс доллара", true},
		{"какие последние новости", true},
		{"сколько стоит биткоин", true},
		{"расскажи сказку про колобка", false},
		{"объясни теорему пифагора", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := needsSearch(tc.q, triggers); got != tc.want {
			t.Errorf("needsSearch(%q) = %v, want %v", tc.q, got, tc.want)
		}
	}
	if needsSearch("курс доллара сейчас", nil) {
		t.Error("needsSearch with no triggers must be false")
	}
}

func TestFormatResults(t *testing.T) {
	var r tavilyResponse
	r.Answer = "Доллар около 83 рублей."
	r.Results = append(r.Results,
		struct {
			Title   string `json:"title"`
			Content string `json:"content"`
		}{"ЦБ РФ", "Официальный курс 83,1 рубля за доллар."},
		struct {
			Title   string `json:"title"`
			Content string `json:"content"`
		}{"", ""}, // dropped: empty content
	)
	got := formatResults(r)
	if !strings.Contains(got, "Сводка: Доллар около 83 рублей.") {
		t.Errorf("missing answer summary: %q", got)
	}
	if !strings.Contains(got, "- ЦБ РФ: Официальный курс") {
		t.Errorf("missing result line: %q", got)
	}
	if strings.Count(got, "- ") != 1 {
		t.Errorf("empty-content result should be dropped: %q", got)
	}
}

func TestSearchHappyPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if got := req.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("auth header = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"answer":"Свежий ответ.","results":[{"title":"Источник","content":"Факт дня."}]}`))
	}))
	defer srv.Close()

	c := &Client{
		cfg:       Config{SearchURL: srv.URL, SearchResults: 5},
		searchKey: "test-key",
		http:      &http.Client{Timeout: 5 * time.Second},
	}
	block, err := c.search(context.Background(), "что сегодня нового")
	if err != nil {
		t.Fatalf("search error: %v", err)
	}
	if !strings.Contains(block, "Свежий ответ.") || !strings.Contains(block, "Источник: Факт дня.") {
		t.Errorf("unexpected block: %q", block)
	}
}

func TestSearchDisabledWithoutKey(t *testing.T) {
	c := &Client{cfg: Config{SearchURL: "https://example.com"}, http: &http.Client{}}
	block, err := c.search(context.Background(), "курс сейчас")
	if err != nil || block != "" {
		t.Errorf("search without key must be a no-op, got %q err=%v", block, err)
	}
}
