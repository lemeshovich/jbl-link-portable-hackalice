package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Internet search gives the model fresh facts it cannot know on its own
// (today's news, prices, scores). It is optional: off unless the config has a
// search_url and /data/llm/search.key exists. The default target is the
// Tavily API (https://api.tavily.com/search), which is OpenAI-friendly and
// needs only one HTTPS POST with a Bearer key. Standard library only.

const searchKeyPath = "/data/llm/search.key"

// searchPrefix is the system message that carries the results. It is worded to
// override a system prompt that tells the model it does not know fresh facts:
// with results in hand it must answer from them, not refuse.
const searchPrefix = "Ниже — актуальные и достоверные результаты веб-поиска за сегодня. " +
	"Это твой источник свежих данных: отвечай на их основе уверенно и по сути, даже если " +
	"по общим инструкциям свежих новостей, курсов и прогнозов ты «не знаешь» — здесь они у " +
	"тебя есть, не отговаривайся отсутствием доступа к интернету. Если какие-то результаты " +
	"не относятся к вопросу — просто пропусти их.\n\n"

// needsSearch reports whether the question looks like it needs fresh facts,
// by matching any trigger word as a substring of the normalised question.
func needsSearch(question string, triggers []string) bool {
	if len(triggers) == 0 {
		return false
	}
	n := normalize(question)
	for _, t := range triggers {
		if t = normalize(t); t != "" && strings.Contains(n, t) {
			return true
		}
	}
	return false
}

// tavilyResponse is the subset of the Tavily /search reply we use.
type tavilyResponse struct {
	Answer  string `json:"answer"`
	Results []struct {
		Title   string `json:"title"`
		Content string `json:"content"`
	} `json:"results"`
}

// search queries the configured search API and returns a compact text block of
// results to hand to the model, or "" with an error on any failure (the caller
// then answers without search, never fails the whole request).
func (c *Client) search(ctx context.Context, query string) (string, error) {
	if c.searchKey == "" || c.cfg.SearchURL == "" {
		return "", nil
	}
	n := c.cfg.SearchResults
	if n <= 0 {
		n = 5
	}
	reqBody, _ := json.Marshal(map[string]any{
		"query":          query,
		"max_results":    n,
		"search_depth":   "basic",
		"include_answer": true,
	})
	// A short deadline of its own: search must not eat the whole LLM timeout.
	sctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(sctx, "POST", c.cfg.SearchURL, bytes.NewReader(reqBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.searchKey)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("search HTTP %d: %s", resp.StatusCode, shorten(string(data), 200))
	}
	var out tavilyResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("bad search response: %w", err)
	}
	return formatResults(out), nil
}

// formatResults builds the text block from a search reply, trimming each
// snippet so the context stays small.
func formatResults(out tavilyResponse) string {
	var b strings.Builder
	if a := strings.TrimSpace(out.Answer); a != "" {
		b.WriteString("Сводка: ")
		b.WriteString(a)
		b.WriteString("\n")
	}
	for _, r := range out.Results {
		title := strings.TrimSpace(r.Title)
		content := shorten(strings.TrimSpace(r.Content), 300)
		if content == "" {
			continue
		}
		if title != "" {
			fmt.Fprintf(&b, "- %s: %s\n", title, content)
		} else {
			fmt.Fprintf(&b, "- %s\n", content)
		}
	}
	return strings.TrimSpace(b.String())
}
