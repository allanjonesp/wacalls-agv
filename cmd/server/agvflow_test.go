package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAGVStageRole(t *testing.T) {
	cases := map[string]string{
		"Novo lead": agvStageNovo, "Cotação enviada": agvStageCotacao, "Vistoria agendada": agvStageVistoria,
		"Vistoria feita": agvStageVistFeita, "Adesão / pagamento": agvStageAdesao, "Qualquer": "",
	}
	for name, want := range cases {
		if got := agvStageRole(kanbanColumn{Name: name, StageType: "open"}); got != want {
			t.Errorf("%q: got %q want %q", name, got, want)
		}
	}
	if agvStageRole(kanbanColumn{Name: "Ganhou", StageType: "won"}) != agvStageAtivo {
		t.Error("won deveria ser ativo")
	}
	if agvStageRole(kanbanColumn{Name: "Já era", StageType: "lost"}) != agvStagePerdido {
		t.Error("lost deveria ser perdido")
	}
}

func TestAGVAtSkipsSunday(t *testing.T) {
	loc := fortalezaTZ()
	sat := time.Date(2026, 12, 12, 15, 0, 0, 0, loc) // sábado
	got := agvAt(sat, 1, 9, 30)
	if got.Weekday() != time.Monday || got.Hour() != 9 || got.Minute() != 30 {
		t.Fatalf("esperava segunda 9h30, veio %v", got)
	}
}

func TestAGVRender(t *testing.T) {
	out := agvRender("Oi, {{primeiro_nome}}! Vistoria {{data_vistoria}} às {{hora_vistoria}} do {{veiculo}}.",
		"MARIA souza", map[string]string{"vistoria": "2026-12-10T14:00", "veiculo": "Onix"})
	if out != "Oi, Maria! Vistoria 10/12 às 14h00 do Onix." {
		t.Fatalf("render: %q", out)
	}
	if got := agvRender("Oi, {{primeiro_nome}}! Tudo bem?", "", nil); got != "Oi! Tudo bem?" {
		t.Fatalf("sem nome: %q", got)
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("tempo esgotado esperando: %s", what)
}

func TestAGVFlowEndToEnd(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	srv, err := newServer(ctx, filepath.Join(dir, "crm.db"), "", 0, slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := srv.auth.SeedAdmin(ctx, "admin@agv.test", "senha-forte-123"); err != nil {
		t.Fatal(err)
	}
	srv.kanban.OnStageChange = srv.agvOnStageChange

	// Quadro com as colunas do funil AGV.
	b, err := srv.kanban.CreateBoard(ctx, "Funil Proteção Veicular", "#0ea5e9", "", "")
	if err != nil {
		t.Fatal(err)
	}
	old, _ := srv.kanban.ListColumns(ctx, b.ID)
	for _, c := range old {
		_ = srv.kanban.DeleteColumn(ctx, c.ID)
	}
	col := map[string]string{}
	for _, c := range []struct{ name, typ string }{
		{"Novo lead", "open"}, {"Cotação enviada", "open"}, {"Vistoria agendada", "open"},
		{"Vistoria feita", "open"}, {"Adesão / pagamento", "open"}, {"Ativo", "won"}, {"Perdido", "lost"},
	} {
		k, err := srv.kanban.CreateColumn(ctx, b.ID, c.name, "#000", c.typ, 0)
		if err != nil {
			t.Fatal(err)
		}
		col[c.name] = k.ID
	}

	srv.agvSetup(ctx)
	if _, ok := srv.agvTemplate(ctx, "auto-cotacao1"); !ok {
		t.Fatal("agvSetup não criou as respostas /auto-...")
	}
	cols, _ := srv.kanban.ListColumns(ctx, b.ID)
	for _, c := range cols {
		if c.Name == "Cotação enviada" && c.SLAHours != 48 {
			t.Fatalf("SLA da cotação: %d", c.SLAHours)
		}
	}
	autos, _ := srv.kanban.ListAutomations(ctx, b.ID)
	if len(autos) != 1 || autos[0].Kind != "new_contact" || autos[0].TargetStageID != col["Novo lead"] {
		t.Fatalf("automação novo contato: %+v", autos)
	}

	const sid, jid = "sess1", "5585999990000@s.whatsapp.net"
	card, err := srv.kanban.CreateCard(ctx, cardCreate{BoardID: b.ID, ColumnID: col["Novo lead"], Title: "João Silva", SessionID: sid, ChatJID: jid})
	if err != nil {
		t.Fatal(err)
	}
	pending := func(prefix string) []scheduledMessageRow {
		rows, _ := srv.schedules.List(ctx, sid, jid, false)
		var out []scheduledMessageRow
		for _, r := range rows {
			if strings.HasPrefix(r.Source, prefix) {
				out = append(out, r)
			}
		}
		return out
	}

	// Cotação enviada -> 3 follow-ups que param se o cliente responder.
	if err := srv.kanban.MoveCard(ctx, card.ID, col["Cotação enviada"], 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "3 follow-ups da cotação", func() bool { return len(pending("agv:cotacao")) == 3 })
	for _, r := range pending("agv:cotacao") {
		if r.Kind != "followup" || !strings.Contains(r.Text, "João") {
			t.Fatalf("follow-up errado: %+v", r)
		}
	}

	// Vistoria agendada com data -> cancela a cotação e agenda o lembrete.
	when := time.Now().In(fortalezaTZ()).AddDate(0, 0, 3).Format("2006-01-02") + "T14:00"
	if err := srv.kanban.UpdateCard(ctx, card.ID, cardUpdate{Fields: map[string]string{"vistoria": when, "veiculo": "Onix 2020"}}); err != nil {
		t.Fatal(err)
	}
	if err := srv.kanban.MoveCard(ctx, card.ID, col["Vistoria agendada"], 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "lembrete da vistoria", func() bool {
		return len(pending("agv:cotacao")) == 0 && len(pending("agv:vistoria")) == 1
	})
	if txt := pending("agv:vistoria")[0].Text; !strings.Contains(txt, "14h00") {
		t.Fatalf("lembrete sem horário: %q", txt)
	}

	// Perdido + motivo "Preço" -> reativação em D+90.
	if err := srv.kanban.MoveCard(ctx, card.ID, col["Perdido"], 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "nada pendente ao perder", func() bool { return len(pending("agv:")) == 0 })
	before, _ := srv.kanban.GetCard(ctx, card.ID)
	reason := "Preço"
	_ = srv.kanban.UpdateCard(ctx, card.ID, cardUpdate{LostReason: &reason})
	after, _ := srv.kanban.GetCard(ctx, card.ID)
	srv.agvOnCardEdited(after, before)
	if got := pending("agv:perdido"); len(got) != 2 {
		t.Fatalf("checagem + reativação: %d", len(got))
	}
	if after.LostReason != "Preço" || after.Fields["veiculo"] != "Onix 2020" {
		t.Fatalf("card não guardou motivo/campos: %+v", after)
	}
	chk := pending(agvSourceChecagem)
	if len(chk) != 1 || !strings.Contains(chk[0].Text, "João") || !strings.Contains(chk[0].Text, "continua sem proteção") {
		t.Fatalf("checagem: %+v", chk)
	}
	if d := time.UnixMilli(chk[0].RunAt).Sub(time.Now()); d < 14*24*time.Hour || d > 17*24*time.Hour {
		t.Fatalf("checagem deveria ser em ~15 dias, veio em %v", d)
	}

	// Resposta antes da checagem sair: nada muda.
	_ = srv.messages.Insert(ctx, MessageRow{ID: "m0", SessionID: sid, ChatJID: jid, Ts: time.Now().Add(-time.Second).UnixMilli(), Kind: "text", Body: "já fechei com a Porto Seguro"})
	srv.agvOnInbound(ctx, sid, jid)
	if c, _ := srv.kanban.GetCard(ctx, card.ID); c.LostReason != "Preço" {
		t.Fatalf("mudou o motivo sem checagem enviada: %q", c.LostReason)
	}

	// Checagem enviada e cliente diz que já fechou: motivo muda e a
	// reativação de 90 dias é cancelada.
	_ = srv.schedules.MarkSent(ctx, chk[0].ID)
	_ = srv.messages.Insert(ctx, MessageRow{ID: "m1", SessionID: sid, ChatJID: jid, Ts: time.Now().Add(time.Second).UnixMilli(), Kind: "text", Body: "Oi! Já fiz com outra associação, obrigado"})
	srv.agvOnInbound(ctx, sid, jid)
	if c, _ := srv.kanban.GetCard(ctx, card.ID); c.LostReason != "Fechou com outra associação" {
		t.Fatalf("motivo depois da checagem: %q", c.LostReason)
	}
	if got := pending("agv:perdido"); len(got) != 0 {
		t.Fatalf("reativação deveria ter sido cancelada: %d", len(got))
	}

	// Ativo -> boas-vindas, indicação e aniversário.
	if err := srv.kanban.MoveCard(ctx, card.ID, col["Ativo"], 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "pós-venda", func() bool { return len(pending("agv:ativo")) == 3 && len(pending("agv:perdido")) == 0 })

	// IA preenche só os campos vazios.
	_ = srv.kanban.UpdateCard(ctx, card.ID, cardUpdate{MergeFields: agvFieldsFromAI(aiHandoffInput{Veiculo: "Gol", Ano: "2015", Cidade: "Fortaleza"})})
	c2, _ := srv.kanban.GetCard(ctx, card.ID)
	if c2.Fields["veiculo"] != "Onix 2020" || c2.Fields["ano"] != "2015" || c2.Fields["cidade"] != "Fortaleza" {
		t.Fatalf("merge da IA: %+v", c2.Fields)
	}

	// Backup: cópia do banco do dia e espelho da mídia.
	t.Chdir(dir)
	_ = os.MkdirAll(filepath.Join("media", "in"), 0o755)
	_ = os.WriteFile(filepath.Join("media", "in", "foto.jpg"), []byte("jpg"), 0o644)
	bk := &agvBackup{dbPath: "crm.db", dir: filepath.Join(dir, "bk"), keep: 30, srv: srv}
	if err := bk.run(ctx); err != nil {
		t.Fatal(err)
	}
	if !bk.doneToday() {
		t.Fatal("backup do dia não existe")
	}
	if _, err := os.Stat(filepath.Join(dir, "bk", "media", "in", "foto.jpg")); err != nil {
		t.Fatal("mídia não foi copiada")
	}
	old2 := filepath.Join(dir, "bk", "crm-2020-01-01.db")
	_ = os.WriteFile(old2, []byte("x"), 0o644)
	bk.prune()
	if _, err := os.Stat(old2); err == nil {
		t.Fatal("cópia antiga não foi apagada")
	}
}

func TestAGVClassificaChecagem(t *testing.T) {
	cases := []struct {
		in   string
		want string
		seg  bool
	}{
		{"Já fechei, obrigado!", agvChecagemFechou, false},
		{"ja fiz com a porto seguro", agvChecagemFechou, true},
		{"Fiz o seguro no banco", agvChecagemFechou, true},
		{"já tô com outra proteção", agvChecagemFechou, false},
		{"Já tenho, valeu", agvChecagemFechou, false},
		{"ainda não, pode mandar a cotação", agvChecagemSemProtec, false},
		{"Não fechei com ninguém", agvChecagemSemProtec, false},
		{"continua sem proteção", agvChecagemSemProtec, false},
		{"nem fiz com ninguém ainda", agvChecagemIndefinida, false},
		{"bom dia", agvChecagemIndefinida, false},
	}
	for _, c := range cases {
		got, seg := agvClassificaChecagem(c.in)
		if got != c.want || (got == agvChecagemFechou && seg != c.seg) {
			t.Errorf("%q: got %q/%v want %q/%v", c.in, got, seg, c.want, c.seg)
		}
	}
}
