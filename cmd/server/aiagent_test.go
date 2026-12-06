package main

import "testing"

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
