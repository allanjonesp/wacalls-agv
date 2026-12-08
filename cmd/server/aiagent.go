package main

// Atendente virtual com IA (Claude) — Universo AGV.
//
// Faz a primeira conversa com quem chega pelo WhatsApp: cumprimenta, coleta
// os dados do veículo e passa o lead para o consultor. Liga com:
//
//	AGV_IA=on
//	AGV_IA_PROVEDOR=claude              (claude ou gemini; padrão claude)
//	ANTHROPIC_API_KEY=sk-ant-...        (se claude; conta da AGV)
//	GEMINI_API_KEY=...                  (se gemini; Google AI Studio)
//	AGV_IA_MODELO=...                   (opcional; padrão claude-opus-5-5
//	                                     ou gemini-3.6-flash)
//	AGV_IA_PROMPT=agv/atendente-ia.md   (opcional; instruções do atendente)
//	AGV_IA_ESPERA=8                     (opcional; segundos aguardando o
//	                                     cliente terminar de digitar)
//
// Regras de quando a IA fala:
//   - só conversas 1:1, novas (sem mensagem nossa antes) ou já atendidas
//     pela IA;
//   - nunca quando a conexão tem fluxo vinculado ou uma palavra-chave
//     disparou um fluxo (os fluxos têm prioridade);
//   - para de vez quando: chama a ferramenta de transferência, um operador
//     assume o atendimento no CRM, ou alguém responde pelo celular.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

const (
	aiStatusActive  = "active"
	aiStatusHandoff = "handoff"
	aiStatusOff     = "off"

	aiDefaultModel       = "claude-opus-5-5"
	aiDefaultGeminiModel = "gemini-3.6-flash"
	aiDefaultPromptPath  = "agv/atendente-ia.md"
	aiHistoryLimit       = 40
)

type aiAgent struct {
	client    anthropic.Client
	provider  string // "claude" ou "gemini"
	geminiKey string
	model     string
	prompt    string
	wait      time.Duration

	mu     sync.Mutex
	timers map[string]*time.Timer
	sent   map[string]time.Time // ids das mensagens enviadas pela IA
	busy   map[string]bool

	schemaOnce sync.Once
}

var (
	aiAgentOnce     sync.Once
	aiAgentInstance *aiAgent
)

// getAIAgent devolve o atendente configurado ou nil quando desligado.
func getAIAgent() *aiAgent {
	aiAgentOnce.Do(func() {
		on := strings.ToLower(strings.TrimSpace(os.Getenv("AGV_IA")))
		if on != "on" && on != "1" && on != "true" && on != "sim" {
			return
		}
		provider := strings.ToLower(strings.TrimSpace(os.Getenv("AGV_IA_PROVEDOR")))
		if provider == "" {
			provider = "claude"
		}
		var geminiKey string
		switch provider {
		case "gemini", "google":
			provider = "gemini"
			geminiKey = strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
			if geminiKey == "" {
				geminiKey = strings.TrimSpace(os.Getenv("GOOGLE_API_KEY"))
			}
			if geminiKey == "" || strings.Contains(geminiKey, "COLE-AQUI") {
				fmt.Fprintln(os.Stderr, "AGV_IA_PROVEDOR=gemini mas GEMINI_API_KEY está vazia: atendente IA desligado")
				return
			}
		case "claude", "anthropic":
			provider = "claude"
			if k := strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")); k == "" || strings.Contains(k, "COLE-AQUI") {
				fmt.Fprintln(os.Stderr, "AGV_IA=on mas ANTHROPIC_API_KEY está vazia: atendente IA desligado")
				return
			}
		default:
			fmt.Fprintln(os.Stderr, "AGV_IA_PROVEDOR desconhecido (use claude ou gemini): atendente IA desligado")
			return
		}
		model := strings.TrimSpace(os.Getenv("AGV_IA_MODELO"))
		if model == "" {
			model = aiDefaultModel
			if provider == "gemini" {
				model = aiDefaultGeminiModel
			}
		}
		path := strings.TrimSpace(os.Getenv("AGV_IA_PROMPT"))
		if path == "" {
			path = aiDefaultPromptPath
		}
		prompt := defaultAIPrompt
		if b, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(b)) != "" {
			prompt = string(b)
		}
		wait := 8 * time.Second
		if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv("AGV_IA_ESPERA"))); err == nil && v >= 0 && v <= 120 {
			wait = time.Duration(v) * time.Second
		}
		aiAgentInstance = &aiAgent{
			client:    anthropic.NewClient(),
			provider:  provider,
			geminiKey: geminiKey,
			model:     model,
			prompt:    prompt,
			wait:      wait,
			timers:    map[string]*time.Timer{},
			sent:      map[string]time.Time{},
			busy:      map[string]bool{},
		}
	})
	return aiAgentInstance
}

// ---- estado por conversa (SQLite) ------------------------------------------

func (a *aiAgent) ensureSchema(db *sql.DB) {
	a.schemaOnce.Do(func() {
		_, _ = db.Exec(`CREATE TABLE IF NOT EXISTS ai_agent_chats (
			session_id TEXT NOT NULL,
			chat_jid   TEXT NOT NULL,
			status     TEXT NOT NULL,
			summary    TEXT NOT NULL DEFAULT '',
			updated_at INTEGER NOT NULL,
			PRIMARY KEY (session_id, chat_jid)
		)`)
	})
}

func (a *aiAgent) status(ctx context.Context, db *sql.DB, sessionID, jid string) string {
	a.ensureSchema(db)
	var st string
	_ = db.QueryRowContext(ctx, `SELECT status FROM ai_agent_chats WHERE session_id=? AND chat_jid=?`, sessionID, jid).Scan(&st)
	return st
}

func (a *aiAgent) setStatus(ctx context.Context, db *sql.DB, sessionID, jid, status, summary string) {
	a.ensureSchema(db)
	_, _ = db.ExecContext(ctx, `INSERT INTO ai_agent_chats (session_id, chat_jid, status, summary, updated_at)
		VALUES (?,?,?,?,?)
		ON CONFLICT(session_id, chat_jid) DO UPDATE SET status=excluded.status,
			summary=CASE WHEN excluded.summary='' THEN ai_agent_chats.summary ELSE excluded.summary END,
			updated_at=excluded.updated_at`,
		sessionID, jid, status, summary, time.Now().Unix())
}

func (a *aiAgent) markSent(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sent[id] = time.Now()
	for k, t := range a.sent {
		if time.Since(t) > time.Hour {
			delete(a.sent, k)
		}
	}
}

func (a *aiAgent) wasSentByAI(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.sent[id]
	return ok
}

// ---- ganchos chamados pelo fluxo de mensagens --------------------------------

// aiNoteOutbound: mensagem nossa que não foi a IA (ex.: resposta pelo
// celular) desliga o atendente nessa conversa.
func (s *Session) aiNoteOutbound(row MessageRow) {
	a := getAIAgent()
	if a == nil || s.mgr == nil || s.mgr.messages == nil || !row.FromMe || isGroupChatJID(row.ChatJID) {
		return
	}
	if a.wasSentByAI(row.ID) {
		return
	}
	ctx := s.mgr.appCtx
	if a.status(ctx, s.mgr.messages.db, s.id, row.ChatJID) == aiStatusActive {
		a.setStatus(ctx, s.mgr.messages.db, s.id, row.ChatJID, aiStatusOff, "")
		s.log.Info("atendente IA desligado: resposta humana", "chat", row.ChatJID)
	}
}

// aiMaybeHandle decide se a IA atende esta mensagem. Retorna true quando
// assumiu (o chamador não deve aplicar mais nenhuma regra).
func (s *Session) aiMaybeHandle(row MessageRow) bool {
	a := getAIAgent()
	if a == nil || s.mgr == nil || s.mgr.messages == nil || row.FromMe || s.mode == "cloud" {
		return false
	}
	if isGroupChatJID(row.ChatJID) || !strings.HasSuffix(row.ChatJID, "@s.whatsapp.net") && !strings.HasSuffix(row.ChatJID, "@lid") {
		return false
	}
	ctx := s.mgr.appCtx
	db := s.mgr.messages.db
	switch a.status(ctx, db, s.id, row.ChatJID) {
	case aiStatusHandoff, aiStatusOff:
		return false
	case aiStatusActive:
	default:
		// Conversa nova? Se já houve mensagem nossa, é cliente antigo: não entra.
		if had, _ := s.mgr.messages.HasPriorOutbound(ctx, s.id, row.ChatJID, row.Ts); had {
			return false
		}
		a.setStatus(ctx, db, s.id, row.ChatJID, aiStatusActive, "")
	}
	key := s.id + "|" + row.ChatJID
	a.mu.Lock()
	if t, ok := a.timers[key]; ok {
		t.Stop()
	}
	a.timers[key] = time.AfterFunc(a.wait, func() {
		a.mu.Lock()
		delete(a.timers, key)
		if a.busy[key] {
			// Ainda respondendo a anterior: tenta de novo em seguida.
			a.mu.Unlock()
			time.AfterFunc(3*time.Second, func() { s.aiMaybeHandleRetry(row) })
			return
		}
		a.busy[key] = true
		a.mu.Unlock()
		defer func() {
			a.mu.Lock()
			delete(a.busy, key)
			a.mu.Unlock()
		}()
		s.aiReply(a, row.ChatJID)
	})
	a.mu.Unlock()
	return true
}

func (s *Session) aiMaybeHandleRetry(row MessageRow) { s.aiMaybeHandle(row) }

// ---- conversa com o Claude --------------------------------------------------

type aiHandoffInput struct {
	Motivo      string `json:"motivo"`
	Nome        string `json:"nome"`
	Cidade      string `json:"cidade"`
	Veiculo     string `json:"veiculo"`
	Ano         string `json:"ano"`
	Uso         string `json:"uso"`
	Preocupacao string `json:"preocupacao"`
	Resumo      string `json:"resumo"`
	Placa       string `json:"placa"`
	Marca       string `json:"marca"`
	Tipo        string `json:"tipo"`
}

const aiHandoffToolName = "transferir_para_consultor"

const aiHandoffToolDesc = "Passa a conversa para o Consultor humano. Use nas situações listadas nas instruções (cotação pronta para gerar, objeção de preço, pedido de pessoa, evento acontecendo, veículo fora do perfil, mídia, dado pendente ou que você não sabe). Antes de chamar, escreva ao lead a mensagem avisando que o Consultor continua a conversa em instantes."

var aiHandoffRequired = []string{"motivo", "resumo"}

func aiHandoffProperties() map[string]any {
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	return map[string]any{
		"motivo":      map[string]any{"type": "string", "enum": []string{"qualificado", "pediu_humano", "pediu_valor", "objecao_preco", "evento_em_andamento", "cliente_existente", "fora_do_perfil", "midia", "nao_sabe", "outro"}, "description": "Por que está transferindo."},
		"nome":        str("Nome do cliente, se informado."),
		"cidade":      str("Cidade, se informada."),
		"tipo":        map[string]any{"type": "string", "enum": []string{"carro", "moto", "caminhao", "outro"}, "description": "Tipo do veículo, se souber."},
		"marca":       str("Marca do veículo (ex.: Chevrolet, Fiat, Honda), mesmo que o lead só tenha dito o modelo."),
		"veiculo":     str("Modelo e versão do veículo como o lead informou (ex.: Onix LT 1.0 turbo), se informado."),
		"ano":         str("Ano do veículo, se informado."),
		"uso":         str("Uso do veículo: particular, trabalho, aplicativo, entrega."),
		"placa":       str("Placa do veículo, se informada."),
		"preocupacao": str("Maior preocupação: roubo/furto, colisão, terceiros, guincho."),
		"resumo":      str("Resumo curto da conversa para o consultor, em português."),
	}
}

func aiTools() []anthropic.BetaToolUnionParam {
	tool := anthropic.BetaToolParam{
		Name:        aiHandoffToolName,
		Description: anthropic.String(aiHandoffToolDesc),
		InputSchema: anthropic.BetaToolInputSchemaParam{Properties: aiHandoffProperties(), Required: aiHandoffRequired},
	}
	return []anthropic.BetaToolUnionParam{{OfTool: &tool}}
}

type aiTurn struct {
	Role string // "user" ou "assistant"
	Text string
}

// groupAITurns transforma o histórico do chat em turnos alternados,
// começando pelo cliente e juntando mensagens seguidas do mesmo lado.
func groupAITurns(rows []MessageRow) []aiTurn {
	var out []aiTurn
	var role string
	var buf []string
	flush := func() {
		if len(buf) > 0 {
			out = append(out, aiTurn{Role: role, Text: strings.Join(buf, "\n")})
			buf = nil
		}
	}
	for _, m := range rows {
		if m.Deleted {
			continue
		}
		r := "user"
		if m.FromMe {
			r = "assistant"
		}
		if len(out) == 0 && len(buf) == 0 && r == "assistant" {
			continue // a conversa precisa começar pelo cliente
		}
		body := strings.TrimSpace(m.Body)
		if m.Kind != "text" && m.Kind != "" {
			label := map[string]string{"image": "uma imagem", "video": "um vídeo", "audio": "um áudio", "document": "um documento", "sticker": "uma figurinha"}[m.Kind]
			if label == "" {
				label = "uma mensagem que não é texto"
			}
			note := "[enviou " + label + "]"
			if body != "" && body != m.Kind {
				note += " " + body
			}
			body = note
		}
		if body == "" {
			continue
		}
		if r != role {
			flush()
			role = r
		}
		buf = append(buf, body)
	}
	flush()
	return out
}

// buildAIMessages converte os turnos para o formato da API do Claude.
func buildAIMessages(rows []MessageRow) []anthropic.BetaMessageParam {
	var out []anthropic.BetaMessageParam
	for _, t := range groupAITurns(rows) {
		if t.Role == "assistant" {
			out = append(out, anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{Content: []anthropic.BetaContentBlockParamUnion{anthropic.NewBetaTextBlock(t.Text)}}})
		} else {
			out = append(out, anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(t.Text)))
		}
	}
	return out
}

func (s *Session) aiReply(a *aiAgent, chatJID string) {
	ctx, cancel := context.WithTimeout(s.mgr.appCtx, 90*time.Second)
	defer cancel()
	db := s.mgr.messages.db
	if a.status(ctx, db, s.id, chatJID) != aiStatusActive {
		return
	}
	// Operador assumiu enquanto esperávamos? Para.
	if s.mgr.chatMeta != nil {
		if meta, ok, _ := s.mgr.chatMeta.Get(ctx, s.id, chatJID); ok && meta.Status == ChatStatusOpen && meta.AssignedUserID != "" {
			a.setStatus(ctx, db, s.id, chatJID, aiStatusOff, "")
			return
		}
	}
	rows, err := s.mgr.messages.ListMessages(ctx, s.id, chatJID, aiHistoryLimit, 0)
	if err != nil || len(rows) == 0 {
		return
	}
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	if rows[len(rows)-1].FromMe {
		return // última mensagem já é nossa
	}
	msgs := buildAIMessages(rows)
	if len(msgs) == 0 {
		return
	}
	system := a.prompt + "\n\nData e hora atuais (Fortaleza): " + time.Now().In(fortalezaTZ()).Format("02/01/2006 15:04")
	var (
		texts   []string
		handoff *aiHandoffInput
	)
	if a.provider == "gemini" {
		var refused bool
		texts, handoff, refused, err = callGemini(ctx, a, system, groupAITurns(rows))
		if err != nil {
			s.log.Warn("atendente IA (Gemini): erro na API", "chat", chatJID, "err", err)
			return
		}
		if refused {
			s.aiHandoff(ctx, a, chatJID, aiHandoffInput{Motivo: "outro", Resumo: "A IA não conseguiu responder esta conversa."})
			return
		}
		s.aiDeliver(ctx, a, chatJID, texts, handoff)
		return
	}
	params := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(a.model),
		MaxTokens: 4000,
		System:    []anthropic.BetaTextBlockParam{{Text: a.prompt, CacheControl: anthropic.NewBetaCacheControlEphemeralParam()}, {Text: system[len(a.prompt):]}},
		Messages:  msgs,
		Tools:     aiTools(),
		OutputConfig: anthropic.BetaOutputConfigParam{
			Effort: anthropic.BetaOutputConfigEffortLow,
		},
	}
	if aiModelSupportsFallbacks(a.model) {
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
	}
	resp, err := a.client.Beta.Messages.New(ctx, params)
	if err != nil {
		s.log.Warn("atendente IA: erro na API", "chat", chatJID, "err", err)
		return
	}
	if resp.StopReason == anthropic.BetaStopReasonRefusal {
		s.log.Warn("atendente IA: recusa", "chat", chatJID)
		s.aiHandoff(ctx, a, chatJID, aiHandoffInput{Motivo: "outro", Resumo: "A IA não conseguiu responder esta conversa."})
		return
	}
	for _, block := range resp.Content {
		switch b := block.AsAny().(type) {
		case anthropic.BetaTextBlock:
			if t := strings.TrimSpace(b.Text); t != "" {
				texts = append(texts, t)
			}
		case anthropic.BetaToolUseBlock:
			if b.Name == aiHandoffToolName {
				var in aiHandoffInput
				raw, _ := json.Marshal(b.Input)
				_ = json.Unmarshal(raw, &in)
				handoff = &in
			}
		}
	}
	s.aiDeliver(ctx, a, chatJID, texts, handoff)
}

// aiDeliver envia os balões e, se for o caso, faz a passagem ao Consultor.
func (s *Session) aiDeliver(ctx context.Context, a *aiAgent, chatJID string, texts []string, handoff *aiHandoffInput) {
	for _, balao := range splitBaloes(strings.Join(texts, "\n\n"), 3) {
		s.aiSendText(ctx, a, chatJID, balao)
		time.Sleep(1200 * time.Millisecond)
	}
	if handoff != nil {
		s.aiHandoff(ctx, a, chatJID, *handoff)
	}
}

// splitBaloes separa a resposta em balões (linha em branco) e junta o
// excedente no último, para nunca mandar mais que max mensagens.
func splitBaloes(text string, max int) []string {
	var out []string
	for _, p := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	if len(out) > max {
		out = append(out[:max-1], strings.Join(out[max-1:], "\n\n"))
	}
	return out
}

func aiModelSupportsFallbacks(model string) bool {
	switch model {
	case "claude-opus-5-5", "claude-opus-5", "claude-sonnet-5-5", "claude-fable-5-1", "claude-fable-5-2":
		return true
	}
	return false
}

func fortalezaTZ() *time.Location {
	if loc, err := time.LoadLocation("America/Fortaleza"); err == nil {
		return loc
	}
	return time.FixedZone("BRT", -3*3600)
}

func (s *Session) aiSendText(ctx context.Context, a *aiAgent, chatJID, text string) {
	if s.client == nil || s.client.Store == nil || s.client.Store.ID == nil {
		return
	}
	jid, err := types.ParseJID(chatJID)
	if err != nil {
		return
	}
	resp, err := s.client.SendMessage(ctx, jid, &waE2E.Message{Conversation: proto.String(text)})
	if err != nil {
		s.log.Warn("atendente IA: falha ao enviar", "chat", chatJID, "err", err)
		return
	}
	a.markSent(resp.ID)
	row := MessageRow{
		ID: resp.ID, SessionID: s.id, ChatJID: chatJID, SenderJID: s.client.Store.ID.ToNonAD().String(),
		FromMe: true, Ts: resp.Timestamp.UnixMilli(), Kind: "text", Body: text, SenderName: "Atendente IA",
	}
	if row.Ts == 0 {
		row.Ts = time.Now().UnixMilli()
	}
	_ = s.mgr.messages.Insert(ctx, row)
	if s.mgr.broker != nil {
		s.mgr.broker.emitMessage(row)
	}
}

// aiHandoff encerra a IA na conversa, etiqueta e anota o resumo no card.
func (s *Session) aiHandoff(ctx context.Context, a *aiAgent, chatJID string, in aiHandoffInput) {
	var lines []string
	add := func(label, v string) {
		if v = strings.TrimSpace(v); v != "" {
			lines = append(lines, label+": "+v)
		}
	}
	add("Nome", in.Nome)
	add("Cidade", in.Cidade)
	veic := in.Veiculo
	if m := strings.TrimSpace(in.Marca); m != "" && !strings.Contains(strings.ToLower(veic), strings.ToLower(m)) {
		veic = m + " " + veic
	}
	add("Veículo", veic)
	add("Ano", in.Ano)
	add("Placa", in.Placa)
	add("Uso", in.Uso)
	add("Preocupação", in.Preocupacao)
	add("Resumo", in.Resumo)
	fields := agvFieldsFromAI(in)
	if fipeEnabled() && strings.TrimSpace(in.Veiculo) != "" {
		fctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		res, err := fipeLookup(fctx, in.Tipo, in.Marca, in.Veiculo, in.Ano)
		cancel()
		if err != nil {
			s.log.Warn("consulta FIPE falhou", "chat", chatJID, "err", err)
		}
		if txt, val := fipeSummary(res); txt != "" {
			lines = append(lines, txt)
			if val != "" {
				fields["fipe"] = val
			}
		}
	}
	summary := "Triagem IA (" + aiMotivoLabel(in.Motivo) + ")\n" + strings.Join(lines, "\n")
	a.setStatus(ctx, s.mgr.messages.db, s.id, chatJID, aiStatusHandoff, summary)
	s.log.Info("atendente IA: transferido", "chat", chatJID, "motivo", in.Motivo)
	if s.mgr.tags != nil {
		if tag, err := s.mgr.tags.FindOrCreateByName(ctx, "IA: "+aiMotivoLabel(in.Motivo), "#f97316"); err == nil {
			_ = s.mgr.tags.AttachToChat(ctx, s.id, chatJID, tag.ID, "")
		}
	}
	if s.mgr.kanban != nil {
		cards, _ := s.mgr.kanban.CardsByChat(ctx, s.id, chatJID)
		for _, c := range cards {
			desc := strings.TrimSpace(c.Description)
			if desc != "" {
				desc += "\n\n"
			}
			desc += summary
			upd := cardUpdate{Description: &desc, MergeFields: fields}
			if in.Nome != "" && (c.Title == "" || strings.Contains(c.Title, "@") || strings.HasPrefix(c.Title, "+") || isDigits(c.Title)) {
				title := in.Nome
				upd.Title = &title
			}
			_ = s.mgr.kanban.UpdateCard(ctx, c.ID, upd)
		}
	}
}

func aiMotivoLabel(m string) string {
	switch m {
	case "qualificado":
		return "qualificado"
	case "pediu_humano":
		return "pediu atendente"
	case "pediu_valor":
		return "pediu cotação"
	case "cliente_existente":
		return "já é associado"
	case "objecao_preco":
		return "objeção de preço"
	case "evento_em_andamento":
		return "evento em andamento"
	case "fora_do_perfil":
		return "fora do perfil"
	case "midia":
		return "enviou mídia"
	case "nao_sabe":
		return "dúvida sem resposta"
	}
	return "transferido"
}

func isDigits(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && r != ' ' && r != '-' {
			return false
		}
	}
	return true
}

// defaultAIPrompt é usado quando agv/atendente-ia.md não existe.
const defaultAIPrompt = `Você faz o primeiro atendimento da Universo AGV Fortaleza (proteção veicular) no WhatsApp. Apresente-se sempre como "Consultor da Universo AGV Fortaleza"; nunca use nome pessoal. Se perguntarem se é robô ou IA, não negue: diga que é o atendimento automático do Consultor e ofereça passar para ele. Proteção veicular não é seguro: nunca use "seguro", "seguradora" ou "apólice".

Faça uma pergunta por vez até saber: nome, modelo e ano (ou placa) do veículo, uso (particular, trabalho, aplicativo, entrega), cidade/bairro e a maior preocupação; a versão (ex.: LT, 1.0 turbo) se o lead souber. Não informe valor FIPE. Balões curtos, no máximo 3, separados por linha em branco, sem markdown.

Nunca informe mensalidade, valor exato de adesão, participação ou desconto; se perguntarem preço, diga só que a adesão é a partir de R$ 59,90 (moto) ou R$ 89,90 (carro) e que o valor exato vai na cotação. Não invente nada. Em acidente, roubo ou evento acontecendo agora, oriente ligar para a Assistência 24h no 0800 222 8000 ou acionar pelo app da Universo AGV, se tiver instalado.

Quando tiver modelo, ano e uso, ou quando o lead pedir pessoa, achar caro, tiver evento, reclamação ou dúvida que você não sabe: avise que o Consultor continua em instantes e chame a ferramenta transferir_para_consultor.`
