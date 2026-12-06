package main

// Provedor Gemini (Google AI Studio) do atendente IA. Usa a API REST
// generateContent com uma função (transferir_para_consultor), equivalente à
// ferramenta usada com o Claude.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
)

type geminiPart struct {
	Text         string              `json:"text,omitempty"`
	Thought      bool                `json:"thought,omitempty"`
	FunctionCall *geminiFunctionCall `json:"functionCall,omitempty"`
}

type geminiFunctionCall struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiResponse struct {
	Candidates []struct {
		Content      geminiContent `json:"content"`
		FinishReason string        `json:"finishReason"`
	} `json:"candidates"`
	PromptFeedback struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
}

func geminiEndpoint(model string) string {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("GEMINI_BASE_URL")), "/")
	if base == "" {
		base = "https://generativelanguage.googleapis.com/v1beta"
	}
	return base + "/models/" + url.PathEscape(model) + ":generateContent"
}

// buildGeminiRequest monta o corpo da chamada (separado para testes).
func buildGeminiRequest(system string, turns []aiTurn) map[string]any {
	contents := make([]geminiContent, 0, len(turns))
	for _, t := range turns {
		role := "user"
		if t.Role == "assistant" {
			role = "model"
		}
		contents = append(contents, geminiContent{Role: role, Parts: []geminiPart{{Text: t.Text}}})
	}
	return map[string]any{
		"systemInstruction": geminiContent{Parts: []geminiPart{{Text: system}}},
		"contents":          contents,
		"tools": []map[string]any{{
			"functionDeclarations": []map[string]any{{
				"name":        aiHandoffToolName,
				"description": aiHandoffToolDesc,
				"parameters": map[string]any{
					"type":       "object",
					"properties": aiHandoffProperties(),
					"required":   aiHandoffRequired,
				},
			}},
		}},
		"generationConfig": map[string]any{"maxOutputTokens": 4000},
	}
}

// parseGeminiResponse extrai textos, passagem e bloqueio da resposta.
func parseGeminiResponse(r geminiResponse) (texts []string, handoff *aiHandoffInput, refused bool) {
	if r.PromptFeedback.BlockReason != "" || len(r.Candidates) == 0 {
		return nil, nil, true
	}
	c := r.Candidates[0]
	switch c.FinishReason {
	case "SAFETY", "PROHIBITED_CONTENT", "BLOCKLIST", "SPII", "RECITATION":
		return nil, nil, true
	}
	for _, p := range c.Content.Parts {
		if p.Thought {
			continue
		}
		if p.FunctionCall != nil && p.FunctionCall.Name == aiHandoffToolName {
			var in aiHandoffInput
			raw, _ := json.Marshal(p.FunctionCall.Args)
			_ = json.Unmarshal(raw, &in)
			handoff = &in
			continue
		}
		if t := strings.TrimSpace(p.Text); t != "" {
			texts = append(texts, t)
		}
	}
	return texts, handoff, false
}

func callGemini(ctx context.Context, a *aiAgent, system string, turns []aiTurn) ([]string, *aiHandoffInput, bool, error) {
	if len(turns) == 0 {
		return nil, nil, false, nil
	}
	body, err := json.Marshal(buildGeminiRequest(system, turns))
	if err != nil {
		return nil, nil, false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, geminiEndpoint(a.model), bytes.NewReader(body))
	if err != nil {
		return nil, nil, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", a.geminiKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, false, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode/100 != 2 {
		msg := string(raw)
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return nil, nil, false, fmt.Errorf("gemini HTTP %d: %s", resp.StatusCode, msg)
	}
	var gr geminiResponse
	if err := json.Unmarshal(raw, &gr); err != nil {
		return nil, nil, false, err
	}
	texts, handoff, refused := parseGeminiResponse(gr)
	return texts, handoff, refused, nil
}
