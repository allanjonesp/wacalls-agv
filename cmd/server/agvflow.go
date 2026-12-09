package main

// Fluxo de atendimento AGV — o que o CRM faz sozinho em cada etapa do
// "Funil Proteção Veicular". O desenho completo está em
// agv/FLUXO-ATENDIMENTO.md; aqui fica a parte automática:
//
//	Novo lead          IA faz a triagem e preenche veículo/ano/uso/cidade.
//	Cotação enviada    follow-up em D+1, D+3 e D+7 (para se o cliente responder).
//	Vistoria agendada  lembrete ao cliente na véspera, às 18h.
//	Adesão / pagamento lembrete dos documentos em D+2 (para se responder).
//	Ativo              boas-vindas em 30 min, indicação em D+30, aniversário em D+365.
//	Perdido            motivo obrigatório; se o motivo permitir, checagem em D+15
//	                   ("já protegeu o veículo?") e reativação em D+90. Se o
//	                   cliente responder que já fechou, o motivo vira "Fechou
//	                   com ..." e a reativação é cancelada.
//
// Os textos são respostas rápidas com atalho /auto-... (Respostas rápidas):
// editar o texto muda a mensagem; apagar o atalho desliga aquele passo.
// AGV_AUTOMACOES=off no agv.env desliga tudo.

import (
	"context"
	"os"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// agvLateLimit: mensagem automática que passou disso sem sair (PC desligado)
// é cancelada em vez de ser enviada fora de hora.
const agvLateLimit = 12 * time.Hour

// Papéis das etapas do funil, deduzidos pelo nome da coluna.
const (
	agvStageNovo      = "novo"
	agvStageCotacao   = "cotacao"
	agvStageVistoria  = "vistoria"
	agvStageVistFeita = "vistoria_feita"
	agvStageAdesao    = "adesao"
	agvStageAtivo     = "ativo"
	agvStagePerdido   = "perdido"
)

// Motivos de perda oferecidos na tela (a chave é gravada no card).
var agvLostReasons = []string{
	"Preço", "Fechou com seguradora", "Fechou com outra associação", "Sem retorno",
	"Veículo fora do perfil", "Só pesquisando", "Outro",
}

// Motivos que permitem a checagem em D+15 e a reativação em D+90.
var agvReactivateReasons = map[string]bool{"Preço": true, "Sem retorno": true, "Só pesquisando": true, "Outro": true}

type agvStep struct {
	Shortcut string
	Title    string
	Text     string
}

// Textos padrão. Criados uma vez como respostas rápidas globais.
var agvSteps = []agvStep{
	{"auto-cotacao1", "Automático: cotação D+1", "Oi, {{primeiro_nome}}! Conseguiu ver a cotação que te enviei? Se quiser, ajusto o plano ou tiro qualquer dúvida por aqui."},
	{"auto-cotacao3", "Automático: cotação D+3", "{{primeiro_nome}}, lembrando que a proteção do Universo AGV inclui Assistência 24h com reboque, chaveiro e pane seca, além de 100% da FIPE em roubo, furto ou perda total. Quer que eu agende sua vistoria?"},
	{"auto-cotacao7", "Automático: cotação D+7", "Oi, {{primeiro_nome}}! Vou encerrar sua cotação por aqui para não te incomodar. Se ainda quiser proteger seu veículo, é só me chamar que eu atualizo os valores."},
	{"auto-vistoria", "Automático: lembrete da vistoria (véspera)", "{{primeiro_nome}}, passando para lembrar da sua vistoria amanhã, {{data_vistoria}} às {{hora_vistoria}}. Leve CNH, documento do veículo e, se puder, o carro limpo. Qualquer imprevisto, me avise por aqui."},
	{"auto-adesao", "Automático: documentos da adesão D+2", "{{primeiro_nome}}, conseguiu separar os documentos para a adesão? CNH, comprovante de endereço e documento do veículo. Pode mandar foto por aqui mesmo."},
	{"auto-ativo", "Automático: boas-vindas ao associado", "Seja bem-vindo ao Universo AGV, {{primeiro_nome}}! Sua proteção está ativa. Salve este número. A Assistência 24h libera 72 horas após a adesão; em emergência ligue 0800 222 8000 ou acione pelo app Universo AGV."},
	{"auto-indicacao", "Automático: pedido de indicação D+30", "Oi, {{primeiro_nome}}! Já faz um mês que você está com a gente. Está tudo certo? Se conhece alguém que também precisa proteger o carro ou a moto, me passa o contato que eu cuido do atendimento."},
	{"auto-aniversario", "Automático: aniversário de adesão", "{{primeiro_nome}}, hoje faz um ano que você protege seu veículo com o Universo AGV. Obrigado pela confiança! Precisando de algo, estou por aqui."},
	{"auto-perdido-checagem", "Automático: checagem do perdido D+15", "Oi, {{primeiro_nome}}, tudo bem? Passando rapidinho: você conseguiu proteger seu veículo ou ele continua sem proteção? Se ainda estiver sem, te mando uma cotação atualizada, sem compromisso."},
	{"auto-reativar", "Automático: reativação D+90", "Oi, {{primeiro_nome}}, tudo bem? Há uns meses conversamos sobre a proteção do seu veículo. Se ainda tiver interesse, posso te mandar uma cotação atualizada."},
}

func agvAutomationsOn() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("AGV_AUTOMACOES")))
	return v != "off" && v != "0" && v != "false" && v != "nao" && v != "não"
}

// foldText: minúsculas e sem acento ("Cotação enviada" -> "cotacao enviada").
func foldText(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s
	}
	return strings.ToLower(strings.TrimSpace(out))
}

func agvStageRole(c kanbanColumn) string {
	n := foldText(c.Name)
	switch {
	case c.StageType == "lost" || strings.Contains(n, "perdid"):
		return agvStagePerdido
	case c.StageType == "won" || strings.HasPrefix(n, "ativo"):
		return agvStageAtivo
	case strings.Contains(n, "cotacao"):
		return agvStageCotacao
	case strings.Contains(n, "vistoria") && strings.Contains(n, "agend"):
		return agvStageVistoria
	case strings.Contains(n, "vistoria"):
		return agvStageVistFeita
	case strings.Contains(n, "adesao"):
		return agvStageAdesao
	case strings.Contains(n, "novo") || strings.Contains(n, "lead"):
		return agvStageNovo
	}
	return ""
}

// agvBoardRoles devolve os papéis das colunas de um quadro, ou nil se o quadro
// não for um funil AGV (precisa ter "Cotação" e uma etapa de vistoria).
func (s *server) agvBoardRoles(ctx context.Context, boardID string) map[string]string {
	cols, err := s.kanban.ListColumns(ctx, boardID)
	if err != nil {
		return nil
	}
	roles := map[string]string{}
	hasCot, hasVist := false, false
	for _, c := range cols {
		r := agvStageRole(c)
		roles[c.ID] = r
		hasCot = hasCot || r == agvStageCotacao
		hasVist = hasVist || r == agvStageVistoria || r == agvStageVistFeita
	}
	if !hasCot || !hasVist {
		return nil
	}
	return roles
}

// agvAt devolve o dia now+days às hh:mm no fuso de Fortaleza, pulando domingo.
func agvAt(now time.Time, days, hh, mm int) time.Time {
	loc := fortalezaTZ()
	d := now.In(loc).AddDate(0, 0, days)
	t := time.Date(d.Year(), d.Month(), d.Day(), hh, mm, 0, 0, loc)
	if t.Weekday() == time.Sunday {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

// parseVistoria lê o campo vistoria do card ("2026-12-10T14:00", formato do
// input datetime-local) no fuso de Fortaleza.
func parseVistoria(v string) (time.Time, bool) {
	v = strings.TrimSpace(v)
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(layout, v, fortalezaTZ()); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func firstName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	f := strings.Fields(name)[0]
	r := []rune(strings.ToLower(f))
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// agvRender troca as variáveis do texto pelos dados do card.
func agvRender(text, name string, f map[string]string) string {
	fn := firstName(name)
	vData, vHora := "", ""
	if t, ok := parseVistoria(f["vistoria"]); ok {
		vData, vHora = t.Format("02/01"), t.Format("15h04")
	}
	pairs := []string{
		"{{primeiro_nome}}", fn, "{{nome}}", strings.TrimSpace(name),
		"{{veiculo}}", f["veiculo"], "{{placa}}", f["placa"], "{{ano}}", f["ano"],
		"{{plano}}", f["plano"], "{{mensalidade}}", f["mensalidade"],
		"{{data_vistoria}}", vData, "{{hora_vistoria}}", vHora,
	}
	out := strings.NewReplacer(pairs...).Replace(text)
	if fn == "" {
		// Sem nome: tira a vírgula/espaço que sobraria ("Oi, !").
		out = strings.NewReplacer("Oi, !", "Oi!", ", !", "!", " , ", " ").Replace(out)
		out = strings.TrimPrefix(strings.TrimSpace(out), ", ")
	}
	return strings.TrimSpace(out)
}

func (s *server) agvTemplate(ctx context.Context, shortcut string) (string, bool) {
	var content string
	err := s.db.QueryRowContext(ctx, `SELECT content FROM quick_replies WHERE shortcut = ?
		ORDER BY is_global DESC, created_at ASC LIMIT 1`, shortcut).Scan(&content)
	if err != nil || strings.TrimSpace(content) == "" {
		return "", false
	}
	return content, true
}

// agvCardName é o nome usado em {{primeiro_nome}}: título do card quando não é
// só um número, senão o nome do contato no WhatsApp.
func (s *server) agvCardName(ctx context.Context, c kanbanCard) string {
	t := strings.TrimSpace(c.Title)
	if t != "" && !strings.Contains(t, "@") && !strings.HasPrefix(t, "+") && !isDigits(t) {
		return t
	}
	if s.chatMeta != nil {
		if m, ok, _ := s.chatMeta.Get(ctx, c.SessionID, c.ChatJID); ok && !isDigits(m.Name) && !strings.HasPrefix(m.Name, "+") {
			return m.Name
		}
	}
	return ""
}

func (s *server) agvSchedule(ctx context.Context, c kanbanCard, shortcut, kind, source string, at time.Time) {
	tpl, ok := s.agvTemplate(ctx, shortcut)
	if !ok {
		return // atalho apagado: passo desligado
	}
	if at.Before(time.Now()) {
		return
	}
	text := agvRender(tpl, s.agvCardName(ctx, c), c.Fields)
	owner := s.sessions.ownerOf(c.SessionID)
	tenant := owner
	if s.sessions.UserTenantFn != nil {
		if t := s.sessions.UserTenantFn(owner); t != "" {
			tenant = t
		}
	}
	if _, err := s.schedules.Create(ctx, scheduledMessageRow{
		SessionID: c.SessionID, ChatJID: c.ChatJID, Text: text, RunAt: at.UnixMilli(),
		Kind: kind, OwnerID: owner, TenantID: tenant, Source: source,
	}); err != nil {
		s.log.Warn("fluxo AGV: agendamento falhou", "card", c.ID, "passo", shortcut, "err", err)
		return
	}
	s.log.Info("fluxo AGV: mensagem agendada", "card", c.ID, "passo", shortcut, "quando", at.Format("02/01 15:04"))
}

// agvOnStageChange roda a cada mudança de etapa de um card.
func (s *server) agvOnStageChange(c kanbanCard, from string) {
	if !agvAutomationsOn() || c.ChatJID == "" || c.SessionID == "" || from == "" || isGroupChatJID(c.ChatJID) {
		return
	}
	ctx := context.Background()
	roles := s.agvBoardRoles(ctx, c.BoardID)
	if roles == nil {
		return
	}
	// Etapa nova: o que estava agendado pela etapa anterior perde o sentido.
	_ = s.schedules.CancelSource(ctx, c.SessionID, c.ChatJID, "agv:")
	now := time.Now()
	switch roles[c.ColumnID] {
	case agvStageCotacao:
		s.agvSchedule(ctx, c, "auto-cotacao1", "followup", "agv:cotacao", agvAt(now, 1, 9, 30))
		s.agvSchedule(ctx, c, "auto-cotacao3", "followup", "agv:cotacao", agvAt(now, 3, 9, 30))
		s.agvSchedule(ctx, c, "auto-cotacao7", "followup", "agv:cotacao", agvAt(now, 7, 9, 30))
	case agvStageVistoria:
		s.agvScheduleVistoria(ctx, c)
	case agvStageAdesao:
		s.agvSchedule(ctx, c, "auto-adesao", "followup", "agv:adesao", agvAt(now, 2, 9, 30))
	case agvStageAtivo:
		s.agvSchedule(ctx, c, "auto-ativo", "scheduled", "agv:ativo", now.Add(30*time.Minute))
		s.agvSchedule(ctx, c, "auto-indicacao", "scheduled", "agv:ativo", agvAt(now, 30, 10, 0))
		s.agvSchedule(ctx, c, "auto-aniversario", "scheduled", "agv:ativo", agvAt(now, 365, 10, 0))
	case agvStagePerdido:
		s.agvScheduleReativar(ctx, c)
	}
}

func (s *server) agvScheduleVistoria(ctx context.Context, c kanbanCard) {
	t, ok := parseVistoria(c.Fields["vistoria"])
	if !ok {
		return
	}
	d := t.AddDate(0, 0, -1)
	at := time.Date(d.Year(), d.Month(), d.Day(), 18, 0, 0, 0, t.Location())
	s.agvSchedule(ctx, c, "auto-vistoria", "scheduled", "agv:vistoria", at)
}

// agvPerdidoChecagemDias: dias depois de perder o lead para perguntar se o
// cliente já protegeu o veículo.
const agvPerdidoChecagemDias = 15

// Origem da checagem. Começa com "agv:perdido", então trocar o motivo ou a
// etapa cancela a checagem junto com a reativação.
const agvSourceChecagem = "agv:perdido-checagem"

func (s *server) agvScheduleReativar(ctx context.Context, c kanbanCard) {
	if !agvReactivateReasons[c.LostReason] {
		return
	}
	now := time.Now()
	s.agvSchedule(ctx, c, "auto-perdido-checagem", "scheduled", agvSourceChecagem, agvAt(now, agvPerdidoChecagemDias, 10, 0))
	s.agvSchedule(ctx, c, "auto-reativar", "scheduled", "agv:perdido", agvAt(now, 90, 10, 0))
}

// Respostas à checagem do perdido.
const (
	agvChecagemFechou     = "fechou"
	agvChecagemSemProtec  = "sem"
	agvChecagemIndefinida = ""
)

// agvClassificaChecagem lê a resposta do cliente à checagem. É conservadora:
// só diz "fechou" com frase clara ("já fechei", "fiz com a X", "já tenho
// seguro"...) e sem "não" logo antes. Diz também se parece seguradora.
func agvClassificaChecagem(text string) (resultado string, seguradora bool) {
	t := " " + strings.Join(strings.FieldsFunc(foldText(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ") + " "
	t = strings.ReplaceAll(t, " jah ", " ja ")
	negado := func(i int) bool {
		start := i - 12
		if start < 0 {
			start = 0
		}
		pre := t[start : i+1]
		return strings.Contains(pre, " nao ") || strings.Contains(pre, " n ") || strings.Contains(pre, " nem ")
	}
	for _, f := range []string{" ainda nao ", " nao fechei ", " nao fiz ", " nao contratei ", " continua sem ", " ta sem ",
		" esta sem ", " sem protecao ", " sem seguro ", " ainda sem ", " quero cotacao ", " quero a cotacao ", " pode mandar "} {
		if strings.Contains(t, f) {
			return agvChecagemSemProtec, false
		}
	}
	for _, f := range []string{" ja fechei ", " ja fiz ", " ja protegi ", " ja contratei ", " ja tenho ", " ja estou com ",
		" ja to com ", " ja coloquei ", " ja botei ", " ja resolvi ", " ja assegurei ", " ja esta protegido ", " ja ta protegido ",
		" fechei com ", " fiz com ", " contratei com ", " fechei na ", " fiz na ", " fechei no ", " fiz no ", " fiz o seguro ", " fiz seguro "} {
		if i := strings.Index(t, f); i >= 0 && !negado(i) {
			seg := false
			for _, k := range []string{" segur", " porto ", " azul ", " allianz ", " bradesco ", " hdi ", " tokio ", " mapfre ",
				" liberty ", " suhai ", " youse ", " itau ", " sulamerica ", " zurich "} {
				seg = seg || strings.Contains(t, k)
			}
			return agvChecagemFechou, seg
		}
	}
	return agvChecagemIndefinida, false
}

// agvOnInbound roda a cada mensagem recebida. Se o cartão está em Perdido e a
// checagem já foi enviada, uma resposta "já fechei" registra o motivo
// ("Fechou com seguradora" ou "Fechou com outra associação") e cancela a
// reativação de 90 dias. Qualquer outra resposta fica para o Consultor.
func (s *server) agvOnInbound(ctx context.Context, sessionID, chatJID string) {
	if !agvAutomationsOn() || s.kanban == nil || s.messages == nil || s.db == nil || isGroupChatJID(chatJID) {
		return
	}
	var sentAt int64
	err := s.db.QueryRowContext(ctx, `SELECT sent_at FROM scheduled_messages
		WHERE session_id = ? AND chat_jid = ? AND source = ? AND status = 'sent'
		ORDER BY sent_at DESC LIMIT 1`, sessionID, chatJID, agvSourceChecagem).Scan(&sentAt)
	if err != nil || sentAt == 0 || time.Since(time.UnixMilli(sentAt)) > 30*24*time.Hour {
		return
	}
	cards, err := s.kanban.CardsByChat(ctx, sessionID, chatJID)
	if err != nil || len(cards) == 0 {
		return
	}
	msgs, _ := s.messages.ListMessages(ctx, sessionID, chatJID, 5, 0)
	var texto []string
	for _, m := range msgs {
		if !m.FromMe && m.Ts > sentAt && strings.TrimSpace(m.Body) != "" {
			texto = append(texto, m.Body)
		}
	}
	res, seg := agvClassificaChecagem(strings.Join(texto, " . "))
	if res != agvChecagemFechou {
		return
	}
	motivo := "Fechou com outra associação"
	if seg {
		motivo = "Fechou com seguradora"
	}
	for _, c := range cards {
		roles := s.agvBoardRoles(ctx, c.BoardID)
		if roles == nil || roles[c.ColumnID] != agvStagePerdido || !agvReactivateReasons[c.LostReason] {
			continue
		}
		if err := s.kanban.UpdateCard(ctx, c.ID, cardUpdate{LostReason: &motivo}); err != nil {
			s.log.Warn("fluxo AGV: não registrei o motivo da checagem", "card", c.ID, "err", err)
			continue
		}
		_ = s.schedules.CancelSource(ctx, sessionID, chatJID, "agv:perdido")
		s.log.Info("fluxo AGV: cliente já protegeu o veículo; reativação cancelada", "card", c.ID, "motivo", motivo)
	}
}

// agvOnCardEdited reagenda quando muda a data da vistoria ou o motivo de perda.
func (s *server) agvOnCardEdited(after, before kanbanCard) {
	if !agvAutomationsOn() || after.ChatJID == "" || after.SessionID == "" {
		return
	}
	ctx := context.Background()
	roles := s.agvBoardRoles(ctx, after.BoardID)
	if roles == nil {
		return
	}
	switch roles[after.ColumnID] {
	case agvStageVistoria:
		if after.Fields["vistoria"] != before.Fields["vistoria"] {
			_ = s.schedules.CancelSource(ctx, after.SessionID, after.ChatJID, "agv:vistoria")
			s.agvScheduleVistoria(ctx, after)
		}
	case agvStagePerdido:
		if after.LostReason != before.LostReason {
			_ = s.schedules.CancelSource(ctx, after.SessionID, after.ChatJID, "agv:perdido")
			s.agvScheduleReativar(ctx, after)
		}
	}
}

// agvSLADefaults: SLA sugerido (horas) por etapa, aplicado uma vez.
var agvSLADefaults = map[string]int{
	agvStageNovo: 2, agvStageCotacao: 48, agvStageVistoria: 72, agvStageVistFeita: 24, agvStageAdesao: 48,
}

// agvSetup aplica o fluxo AGV uma única vez por instalação: textos
// automáticos, SLA das etapas e a automação "novo contato -> Novo lead".
// Depois disso, o que o Allan mudar na tela fica valendo.
func (s *server) agvSetup(ctx context.Context) {
	if s.settings == nil || s.kanban == nil {
		return
	}
	const flagTextos, flagQuadro = "agv_fluxo_textos_v1", "agv_fluxo_quadro_v1"
	// Textos novos de versões seguintes: criados uma vez em quem já tinha a v1.
	const flagTextosV2 = "agv_fluxo_textos_v2"
	owner, tenant := s.agvFirstAdmin(ctx)
	if owner == "" {
		return // sem admin ainda; tenta no próximo início
	}
	if v, _ := s.settings.getKV(ctx, flagTextos); v == "" {
		s.agvSeedTextos(ctx, owner, tenant, nil)
		_ = s.settings.setKV(ctx, flagTextos, time.Now().Format(time.RFC3339))
	}
	if v, _ := s.settings.getKV(ctx, flagTextosV2); v == "" {
		s.agvSeedTextos(ctx, owner, tenant, map[string]bool{"auto-perdido-checagem": true})
		_ = s.settings.setKV(ctx, flagTextosV2, time.Now().Format(time.RFC3339))
	}
	if v, _ := s.settings.getKV(ctx, flagQuadro); v == "" && s.agvSetupBoards(ctx, owner) {
		_ = s.settings.setKV(ctx, flagQuadro, time.Now().Format(time.RFC3339))
		s.log.Info("fluxo AGV aplicado no funil: SLA das etapas e entrada automática em Novo lead")
	}
}

// agvSeedTextos cria as respostas /auto-... que faltam. only != nil limita aos
// atalhos listados (textos novos de uma versão seguinte).
func (s *server) agvSeedTextos(ctx context.Context, owner, tenant string, only map[string]bool) {
	for _, st := range agvSteps {
		if only != nil && !only[st.Shortcut] {
			continue
		}
		var n int
		_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM quick_replies WHERE shortcut = ?`, st.Shortcut).Scan(&n)
		if n > 0 {
			continue
		}
		if _, err := s.quickReplies.Create(ctx, quickReplyRow{
			Shortcut: st.Shortcut, Title: st.Title, Content: st.Text, Global: true, OwnerID: owner, TenantID: tenant,
		}); err != nil {
			s.log.Warn("fluxo AGV: não criei a resposta rápida", "atalho", st.Shortcut, "err", err)
		}
	}
	s.log.Info("fluxo AGV: respostas rápidas /auto-... criadas")
}

// agvSetupBoards aplica SLA e a automação "novo contato" nos funis AGV.
// Devolve false se ainda não existe funil AGV (tenta de novo no próximo início).
func (s *server) agvSetupBoards(ctx context.Context, owner string) bool {
	found := false
	boards, _ := s.kanban.ListBoards(ctx, owner, true)
	for _, b := range boards {
		roles := s.agvBoardRoles(ctx, b.ID)
		if roles == nil {
			continue
		}
		found = true
		cols, _ := s.kanban.ListColumns(ctx, b.ID)
		novo := ""
		for _, c := range cols {
			r := roles[c.ID]
			if r == agvStageNovo && novo == "" {
				novo = c.ID
			}
			if h, ok := agvSLADefaults[r]; ok && c.SLAHours == 0 {
				_ = s.kanban.UpdateColumn(ctx, c.ID, c.Name, c.Color, c.StageType, h)
			}
		}
		if novo != "" {
			autos, _ := s.kanban.ListAutomations(ctx, b.ID)
			has := false
			for _, a := range autos {
				has = has || a.Kind == "new_contact"
			}
			if !has {
				_, _ = s.kanban.UpsertAutomation(ctx, kanbanAutomation{BoardID: b.ID, Kind: "new_contact", TargetStageID: novo, Enabled: true})
			}
		}
	}
	return found
}

func (s *server) agvFirstAdmin(ctx context.Context) (owner, tenant string) {
	users, err := s.auth.ListUsers(ctx)
	if err != nil {
		return "", ""
	}
	for _, u := range users {
		for _, r := range u.Roles {
			if r == RoleAdmin && u.Active {
				t := u.ParentID
				if t == "" {
					t = u.ID
				}
				return u.ID, t
			}
		}
	}
	return "", ""
}

// agvFieldsFromAI converte o que a IA coletou para os campos do card.
func agvFieldsFromAI(in aiHandoffInput) map[string]string {
	return cleanCardFields(map[string]string{
		"veiculo": in.Veiculo, "ano": in.Ano, "uso": in.Uso, "cidade": in.Cidade, "placa": in.Placa,
	})
}
