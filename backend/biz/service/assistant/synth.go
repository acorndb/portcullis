package assistant

import (
	"encoding/json"
	"strings"
)

// synthOut is the model's JSON contract for one turn.
type synthOut struct {
	OutOfScope       bool     `json:"out_of_scope"`
	NeedsClarify     bool     `json:"needs_clarify"`
	AssistantReply   string   `json:"assistant_reply"`
	SQL              string   `json:"sql"`
	Assumptions      []string `json:"assumptions"`
	NextSteps        []string `json:"next_steps"`
	SemanticWarnings []string `json:"semantic_warnings"`
	SessionTitle     string   `json:"session_title"`
	CitedArticleIDs  []string `json:"cited_article_ids"`
}

// parseSynthesize tolerates code fences and prose around the JSON object.
func parseSynthesize(content string) *synthOut {
	trimmed := stripFence(strings.TrimSpace(content))
	if start := strings.Index(trimmed, "{"); start >= 0 {
		if end := strings.LastIndex(trimmed, "}"); end > start {
			var out synthOut
			if err := json.Unmarshal([]byte(trimmed[start:end+1]), &out); err == nil {
				return &out
			}
		}
	}
	return &synthOut{AssistantReply: strings.TrimSpace(content)}
}

func stripFence(text string) string {
	if !strings.HasPrefix(text, "```") {
		return text
	}
	firstNewline := strings.IndexByte(text, '\n')
	if firstNewline < 0 {
		return text
	}
	body := text[firstNewline+1:]
	if end := strings.LastIndex(body, "```"); end >= 0 {
		body = body[:end]
	}
	return strings.TrimSpace(body)
}
