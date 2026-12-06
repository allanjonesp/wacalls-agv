package main

import (
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestDetectLeadOriginText(t *testing.T) {
	cases := map[string]string{
		"Olá! Quero cotar minha proteção (origem: site)":                 "Site",
		"Oi, vim pelo anúncio (origem: google | campanha: carro-fortal)": "Google",
		"origem=instagram":                                               "Instagram",
	}
	for body, want := range cases {
		o, ok := detectLeadOrigin(&waE2E.Message{Conversation: proto.String(body)}, body)
		if !ok || o.Name != want {
			t.Fatalf("%q: got %+v ok=%v, want %s", body, o, ok, want)
		}
	}
	o, _ := detectLeadOrigin(nil, "(origem: google | campanha: carro-fortal)")
	if o.Detail != "campanha carro-fortal" {
		t.Fatalf("detail = %q", o.Detail)
	}
	if _, ok := detectLeadOrigin(nil, "bom dia, quero uma cotação"); ok {
		t.Fatal("texto sem marca não deveria ter origem")
	}
}

func TestDetectLeadOriginAd(t *testing.T) {
	m := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text: proto.String("Olá! Quero saber mais"),
		ContextInfo: &waE2E.ContextInfo{
			ConversionSource: proto.String("FB_Ads"),
			ExternalAdReply: &waE2E.ContextInfo_ExternalAdReplyInfo{
				Title:     proto.String("Proteção veicular a partir de R$ 99"),
				SourceID:  proto.String("1234"),
				SourceURL: proto.String("https://www.instagram.com/p/abc"),
			},
		},
	}}
	o, ok := detectLeadOrigin(m, "Olá! Quero saber mais")
	if !ok || o.Name != "Instagram" {
		t.Fatalf("got %+v ok=%v", o, ok)
	}
}
