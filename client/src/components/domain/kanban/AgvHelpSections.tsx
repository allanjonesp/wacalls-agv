import { useEffect, useState } from "react";
import { toast } from "sonner";
import { DatabaseBackup, Loader2, Route } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { apiGet, apiPost } from "@/lib/api";

// Fluxo de atendimento AGV: o que acontece em cada etapa do funil.
// Espelha cmd/server/agvflow.go e agv/FLUXO-ATENDIMENTO.md.
const FLUXO = [
  {
    etapa: "Novo lead",
    voce: "Responder em até 2 horas. Conferir a ficha que a IA preencheu e montar a cotação.",
    auto: "A conversa vira cartão sozinha, com etiqueta de origem. A IA faz a triagem e preenche veículo, ano, uso e cidade.",
  },
  {
    etapa: "Cotação enviada",
    voce: "Enviar a cotação (/cotacao) e mover o cartão para cá.",
    auto: "Follow-up em 1, 3 e 7 dias, às 9h30. Para sozinho se o cliente responder.",
  },
  {
    etapa: "Vistoria agendada",
    voce: "Preencher data e hora da vistoria na ficha.",
    auto: "Lembrete ao cliente na véspera, às 18h, com a lista do que levar.",
  },
  {
    etapa: "Vistoria feita",
    voce: "Lançar a vistoria no sistema da AGV e pedir os documentos (/docs).",
    auto: "Nada automático; o SLA avisa se passar de 24 horas.",
  },
  {
    etapa: "Adesão / pagamento",
    voce: "Enviar o Pix da adesão e conferir os documentos.",
    auto: "Lembrete dos documentos em 2 dias, se o cliente não responder antes.",
  },
  {
    etapa: "Ativo",
    voce: "Mover quando a proteção estiver ativa.",
    auto: "Boas-vindas em 30 minutos, pedido de indicação em 30 dias e parabéns no aniversário de adesão.",
  },
  {
    etapa: "Perdido",
    voce: "Escolher o motivo (obrigatório).",
    auto: "Se o motivo for preço, sem retorno, só pesquisando ou outro: mensagem de reativação em 90 dias.",
  },
];

type BackupStatus = {
  enabled: boolean;
  dir: string;
  keepDays: number;
  running: boolean;
  lastAt?: number;
  lastSize?: number;
  mediaCopied?: number;
  lastError?: string;
  copies: number;
};

const fmtSize = (n?: number) => (!n ? "" : n > 1e6 ? `${(n / 1e6).toFixed(1)} MB` : `${Math.round(n / 1e3)} KB`);

export function AgvFluxoCard() {
  return (
    <Card>
      <CardHeader className="flex flex-col items-center gap-2 space-y-0 text-center">
        <div className="grid h-14 w-14 place-items-center rounded-full bg-nav-icon/10 text-nav-icon">
          <Route className="h-6 w-6" />
        </div>
        <div>
          <CardTitle className="text-lg">Fluxo de atendimento</CardTitle>
          <CardDescription>
            O que você faz e o que o CRM faz sozinho em cada etapa. Os textos automáticos ficam em Respostas rápidas
            com atalho /auto-...: edite para mudar a mensagem, apague para desligar aquele passo.
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent className="text-left">
        <ol className="grid gap-2">
          {FLUXO.map((f, i) => (
            <li key={f.etapa} className="grid gap-1 rounded-lg border p-3 sm:grid-cols-[10rem_minmax(0,1fr)]">
              <p className="font-medium">
                {i + 1}. {f.etapa}
              </p>
              <div className="grid gap-1 text-sm">
                <p>
                  <span className="font-medium">Você: </span>
                  {f.voce}
                </p>
                <p className="text-muted-foreground">
                  <span className="font-medium text-foreground">CRM: </span>
                  {f.auto}
                </p>
              </div>
            </li>
          ))}
        </ol>
      </CardContent>
    </Card>
  );
}

export function AgvBackupCard() {
  const [st, setSt] = useState<BackupStatus | null>(null);
  const [busy, setBusy] = useState(false);
  const [denied, setDenied] = useState(false);

  useEffect(() => {
    apiGet<BackupStatus>("/api/agv/backup")
      .then(setSt)
      .catch(() => setDenied(true));
  }, []);

  if (denied) return null;

  const runNow = async () => {
    setBusy(true);
    try {
      setSt(await apiPost<BackupStatus>("/api/agv/backup", {}));
      toast.success("Backup feito");
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const last = st?.lastAt ? new Date(st.lastAt * 1000).toLocaleString("pt-BR") : "";
  return (
    <Card>
      <CardHeader className="flex flex-col items-center gap-2 space-y-0 text-center">
        <div className="grid h-14 w-14 place-items-center rounded-full bg-nav-icon/10 text-nav-icon">
          <DatabaseBackup className="h-6 w-6" />
        </div>
        <div>
          <CardTitle className="text-lg">Backup das conversas</CardTitle>
          <CardDescription>
            Uma cópia por dia do banco do CRM (conversas, contatos, funil) e das fotos e documentos.
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent className="grid gap-2 text-sm">
        {!st ? (
          <Loader2 className="mx-auto h-5 w-5 animate-spin text-muted-foreground" />
        ) : !st.enabled ? (
          <p className="text-muted-foreground">Desligado no agv.env (AGV_BACKUP=off).</p>
        ) : (
          <>
            <p>
              Último backup: <span className="font-medium">{last || "ainda não feito"}</span>
              {st.lastSize ? ` · ${fmtSize(st.lastSize)}` : ""}
            </p>
            <p className="text-muted-foreground">
              {st.copies} cópia(s) guardada(s), apagadas depois de {st.keepDays} dias.
            </p>
            <p className="break-all text-xs text-muted-foreground">Pasta: {st.dir}</p>
            {st.lastError && <p className="text-destructive">Erro no último backup: {st.lastError}</p>}
            <div>
              <Button variant="outline" onClick={() => void runNow()} disabled={busy || st.running}>
                {(busy || st.running) && <Loader2 className="h-4 w-4 animate-spin" />} Fazer backup agora
              </Button>
            </div>
          </>
        )}
      </CardContent>
    </Card>
  );
}
