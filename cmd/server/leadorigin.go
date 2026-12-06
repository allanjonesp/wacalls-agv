package main

import (
	"context"
	"regexp"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
)

// Origem do lead (Universo AGV).
//
// Todo lead chega pelo WhatsApp. A origem é descoberta na mensagem do
// cliente de duas formas:
//   1. Anúncio "Clique para WhatsApp" do Meta (Instagram/Facebook): o
//      WhatsApp anexa à 1ª mensagem um contextInfo com externalAdReply e/ou
//      conversionSource/entryPointConversionSource.
//   2. Marca no texto pré-preenchido, usada pelo site e pelos links do
//      Google: "(origem: site)", "(origem: google | campanha: xyz)".
//
// Quando há origem, o CRM aplica a etiqueta "Origem: <Nome>" (criada na
// hora se não existir) e anota a origem na descrição do card do Kanban.
// Só a primeira origem de cada conversa é registrada.

type leadOrigin struct {
	Name   string // Site, Instagram, Facebook, Meta Ads, Google...
	Detail string // título do anúncio, campanha etc.
}

var (
	reOrigem   = regexp.MustCompile(`(?i)origem\s*[:=]\s*([\p{L}0-9_.\- ]+?)\s*(?:[|)\],;]|$)`)
	reCampanha = regexp.MustCompile(`(?i)campanha\s*[:=]\s*([\p{L}0-9_.\- ]+?)\s*(?:[|)\],;]|$)`)
)

const leadOriginTagPrefix = "Origem: "

var leadOriginColors = map[string]string{
	"Site":      "#22c55e",
	"Instagram": "#e1306c",
	"Facebook":  "#1877f2",
	"Meta Ads":  "#0866ff",
	"Google":    "#fbbc05",
}

// normalizeOriginName mapeia o que vem no texto/anúncio para nomes fixos.
func normalizeOriginName(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case v == "":
		return ""
	case strings.Contains(v, "insta") || v == "ig":
		return "Instagram"
	case strings.Contains(v, "face") || v == "fb":
		return "Facebook"
	case strings.Contains(v, "meta"):
		return "Meta Ads"
	case strings.Contains(v, "google") || strings.Contains(v, "gads") || strings.Contains(v, "adwords"):
		return "Google"
	case strings.Contains(v, "site") || strings.Contains(v, "web"):
		return "Site"
	}
	r := []rune(strings.TrimSpace(raw))
	if len(r) > 30 {
		r = r[:30]
	}
	s := string(r)
	return strings.ToUpper(s[:1]) + s[1:]
}

// messageContextInfo devolve o contextInfo da mensagem, qualquer que seja o tipo.
func messageContextInfo(m *waE2E.Message) *waE2E.ContextInfo {
	if m == nil {
		return nil
	}
	if e := m.GetEphemeralMessage(); e != nil && e.GetMessage() != nil {
		return messageContextInfo(e.GetMessage())
	}
	if d := m.GetDeviceSentMessage(); d != nil && d.GetMessage() != nil {
		return messageContextInfo(d.GetMessage())
	}
	switch {
	case m.GetExtendedTextMessage() != nil:
		return m.GetExtendedTextMessage().GetContextInfo()
	case m.GetImageMessage() != nil:
		return m.GetImageMessage().GetContextInfo()
	case m.GetVideoMessage() != nil:
		return m.GetVideoMessage().GetContextInfo()
	case m.GetAudioMessage() != nil:
		return m.GetAudioMessage().GetContextInfo()
	case m.GetDocumentMessage() != nil:
		return m.GetDocumentMessage().GetContextInfo()
	case m.GetStickerMessage() != nil:
		return m.GetStickerMessage().GetContextInfo()
	}
	return nil
}

// detectLeadOrigin descobre a origem a partir do anúncio ou do texto.
func detectLeadOrigin(m *waE2E.Message, body string) (leadOrigin, bool) {
	if ci := messageContextInfo(m); ci != nil {
		ad := ci.GetExternalAdReply()
		src := strings.ToLower(ci.GetConversionSource() + " " + ci.GetEntryPointConversionSource())
		isAd := strings.Contains(src, "ad") || strings.Contains(src, "ctwa")
		if ad != nil && (isAd || ad.GetSourceType() == "ad" || ad.GetShowAdAttribution() || ad.GetCtwaClid() != "") {
			isAd = true
		}
		if isAd {
			name := "Meta Ads"
			app := strings.ToLower(ci.GetEntryPointConversionApp() + " " + ad.GetSourceApp() + " " + ad.GetSourceURL())
			switch {
			case strings.Contains(app, "instagram"):
				name = "Instagram"
			case strings.Contains(app, "facebook") || strings.Contains(app, "fb.me"):
				name = "Facebook"
			}
			parts := []string{"anúncio"}
			if t := strings.TrimSpace(ad.GetTitle()); t != "" {
				parts = append(parts, "\""+t+"\"")
			}
			if id := ad.GetSourceID(); id != "" {
				parts = append(parts, "id "+id)
			}
			if u := ad.GetSourceURL(); u != "" {
				parts = append(parts, u)
			}
			return leadOrigin{Name: name, Detail: strings.Join(parts, " · ")}, true
		}
	}
	if mm := reOrigem.FindStringSubmatch(body); mm != nil {
		o := leadOrigin{Name: normalizeOriginName(mm[1])}
		if o.Name == "" {
			return leadOrigin{}, false
		}
		if cm := reCampanha.FindStringSubmatch(body); cm != nil {
			o.Detail = "campanha " + strings.TrimSpace(cm[1])
		}
		return o, true
	}
	return leadOrigin{}, false
}

// applyLeadOrigin etiqueta a conversa e anota a origem no card do Kanban.
// Nunca bloqueia a entrada da mensagem: erros só vão para o log.
func (s *Session) applyLeadOrigin(row MessageRow, m *waE2E.Message) {
	if s.mgr == nil || s.mgr.tags == nil {
		return
	}
	origin, ok := detectLeadOrigin(m, row.Body)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(s.mgr.appCtx, 10*time.Second)
	defer cancel()
	tags := s.mgr.tags
	existing, _ := tags.ListForChat(ctx, s.id, row.ChatJID)
	for _, t := range existing {
		if strings.HasPrefix(t.Name, leadOriginTagPrefix) {
			return // já tem origem registrada
		}
	}
	tag, err := tags.FindOrCreateByName(ctx, leadOriginTagPrefix+origin.Name, leadOriginColors[origin.Name])
	if err != nil {
		s.log.Warn("lead origin tag failed", "err", err)
		return
	}
	if err := tags.AttachToChat(ctx, s.id, row.ChatJID, tag.ID, ""); err != nil {
		s.log.Warn("lead origin attach failed", "err", err)
		return
	}
	note := "Origem: " + origin.Name
	if origin.Detail != "" {
		note += " (" + origin.Detail + ")"
	}
	s.log.Info("lead origin", "chat", row.ChatJID, "origin", origin.Name, "detail", origin.Detail)
	if s.mgr.kanban != nil {
		cards, _ := s.mgr.kanban.CardsByChat(ctx, s.id, row.ChatJID)
		for _, c := range cards {
			desc := strings.TrimSpace(c.Description)
			if strings.Contains(desc, note) {
				continue
			}
			if desc != "" {
				desc = note + "\n" + desc
			} else {
				desc = note
			}
			_ = s.mgr.kanban.UpdateCard(ctx, c.ID, cardUpdate{Description: &desc})
		}
	}
}
