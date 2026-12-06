package main

import (
	"encoding/json"
	"testing"
)

func TestBuildAIMessages(t *testing.T) {
	rows := []MessageRow{
		{FromMe: true, Kind: "text", Body: "mensagem antiga nossa"},
		{Kind: "text", Body: "Oi"},
		{Kind: "text", Body: "quero cotar (origem: site)"},
		{FromMe: true, Kind: "text", Body: "Olá! Sou o assistente virtual do Allan."},
		{Kind: "image", Body: ""},
		{Kind: "text", Body: "é um Onix 2020", Deleted: true},
		{Kind: "text", Body: "Onix 2021"},
	}
	msgs := buildAIMessages(rows)
	if len(msgs) != 3 {
		t.Fatalf("esperava 3 mensagens (user, assistant, user), veio %d", len(msgs))
	}
	if msgs[0].OfUser == nil || msgs[1].OfAssistant == nil || msgs[2].OfUser == nil {
		t.Fatal("ordem de papéis errada")
	}
	if got := len(msgs[2].OfUser.Content); got != 1 {
		t.Fatalf("mensagens seguidas do cliente devem virar um bloco, veio %d", got)
	}
	txt := msgs[2].OfUser.Content[0].OfText.Text
	if txt != "[enviou uma imagem]\nOnix 2021" {
		t.Fatalf("texto = %q", txt)
	}
}

func TestGeminiRequestAndParse(t *testing.T) {
	turns := []aiTurn{{Role: "user", Text: "Oi"}, {Role: "assistant", Text: "Olá!"}, {Role: "user", Text: "Onix 2021, uso particular"}}
	req := buildGeminiRequest("sistema", turns)
	contents := req["contents"].([]geminiContent)
	if len(contents) != 3 || contents[1].Role != "model" {
		t.Fatalf("contents = %+v", contents)
	}
	var r geminiResponse
	raw := `{"candidates":[{"finishReason":"STOP","content":{"role":"model","parts":[
		{"text":"pensando","thought":true},
		{"text":"Perfeito! O Consultor já vai montar sua cotação."},
		{"functionCall":{"name":"transferir_para_consultor","args":{"motivo":"qualificado","veiculo":"Onix","ano":"2021","resumo":"Lead de Onix 2021"}}}]}}]}`
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatal(err)
	}
	texts, h, refused := parseGeminiResponse(r)
	if refused || len(texts) != 1 || h == nil || h.Ano != "2021" || h.Motivo != "qualificado" {
		t.Fatalf("texts=%v h=%+v refused=%v", texts, h, refused)
	}
	_, _, refused = parseGeminiResponse(geminiResponse{})
	if !refused {
		t.Fatal("resposta vazia deveria contar como recusa")
	}
}
