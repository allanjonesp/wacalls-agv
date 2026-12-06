import { useEffect, useState } from "react";
import { toast } from "sonner";
import { Loader2, X, Clock } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Label } from "@/components/ui/label";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { updateCard } from "@/services/kanban";
import {
  cancelScheduledMessage,
  listScheduledMessages,
  type ScheduledMessage,
} from "@/services/scheduledMessages";
import type { KanbanCard, KanbanColumn } from "@/types/kanban";
import { cn } from "@/lib/utils";
import { AGV_FIELDS, AGV_LOST_REASONS, AGV_SOURCE_LABEL } from "./agv";

type Props = {
  card: KanbanCard | null;
  column?: KanbanColumn;
  onClose: () => void;
  onSaved: () => void;
};

const fmtWhen = (ms: number) =>
  new Date(ms).toLocaleString("pt-BR", { day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit" });

/** Ficha do lead: dados do veículo e valores, motivo de perda e as mensagens
 *  automáticas que o fluxo AGV deixou agendadas para esta conversa. */
export function AgvCardDialog({ card, column, onClose, onSaved }: Props) {
  const [title, setTitle] = useState("");
  const [desc, setDesc] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [lostReason, setLostReason] = useState("");
  const [saving, setSaving] = useState(false);
  const [pending, setPending] = useState<ScheduledMessage[]>([]);

  const isLost = column?.stageType === "lost";

  const loadPending = async (c: KanbanCard) => {
    if (!c.sessionId || !c.chatJid) {
      setPending([]);
      return;
    }
    try {
      const rows = await listScheduledMessages(c.sessionId, c.chatJid);
      setPending(rows.filter((r) => r.status === "pending"));
    } catch {
      setPending([]);
    }
  };

  useEffect(() => {
    if (!card) return;
    setTitle(card.title);
    setDesc(card.description ?? "");
    setFields({ ...(card.fields ?? {}) });
    setLostReason(card.lostReason ?? "");
    void loadPending(card);
  }, [card]);

  const save = async () => {
    if (!card) return;
    if (isLost && !lostReason) {
      toast.error("Escolha o motivo da perda");
      return;
    }
    setSaving(true);
    try {
      await updateCard(card.id, {
        title: title.trim() || card.title,
        description: desc,
        fields,
        ...(isLost ? { lostReason } : {}),
      });
      toast.success("Ficha salva");
      onSaved();
      onClose();
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const cancelOne = async (m: ScheduledMessage) => {
    try {
      await cancelScheduledMessage(m.sessionId, m.id);
      setPending((p) => p.filter((x) => x.id !== m.id));
    } catch (e) {
      toast.error((e as Error).message);
    }
  };

  return (
    <Dialog open={!!card} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Ficha do lead{column ? ` · ${column.name}` : ""}</DialogTitle>
        </DialogHeader>

        <div className="grid gap-3">
          <div className="grid gap-1.5">
            <Label htmlFor="agv-title">Nome</Label>
            <Input id="agv-title" value={title} onChange={(e) => setTitle(e.target.value)} />
          </div>

          {isLost && (
            <div className="grid gap-1.5 rounded-md border border-destructive/40 bg-destructive/5 p-3">
              <Label>Motivo da perda</Label>
              <div className="flex flex-wrap gap-1.5">
                {AGV_LOST_REASONS.map((r) => (
                  <button
                    key={r}
                    type="button"
                    onClick={() => setLostReason(r)}
                    className={cn(
                      "rounded-full border px-3 py-1 text-xs",
                      lostReason === r ? "border-destructive bg-destructive text-destructive-foreground" : "hover:bg-muted",
                    )}
                  >
                    {r}
                  </button>
                ))}
              </div>
            </div>
          )}

          <div className="grid gap-3 sm:grid-cols-2">
            {AGV_FIELDS.map((f) => (
              <div key={f.key} className="grid gap-1.5">
                <Label htmlFor={`agv-${f.key}`}>{f.label}</Label>
                <Input
                  id={`agv-${f.key}`}
                  type={f.type ?? "text"}
                  inputMode={f.money ? "decimal" : undefined}
                  placeholder={f.placeholder}
                  value={fields[f.key] ?? ""}
                  onChange={(e) => setFields((p) => ({ ...p, [f.key]: e.target.value }))}
                />
              </div>
            ))}
          </div>

          <div className="grid gap-1.5">
            <Label htmlFor="agv-desc">Anotações</Label>
            <Textarea id="agv-desc" rows={4} value={desc} onChange={(e) => setDesc(e.target.value)} />
          </div>

          {card?.chatJid && (
            <div className="grid gap-1.5">
              <Label>Mensagens automáticas agendadas</Label>
              {pending.length === 0 ? (
                <p className="text-xs text-muted-foreground">Nenhuma mensagem agendada para esta conversa.</p>
              ) : (
                <ul className="grid gap-1.5">
                  {pending.map((m) => (
                    <li key={m.id} className="flex items-start gap-2 rounded-md border bg-muted/40 p-2 text-xs">
                      <Clock className="mt-0.5 h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                      <div className="min-w-0 flex-1">
                        <p className="font-medium">
                          {fmtWhen(m.runAt)} · {AGV_SOURCE_LABEL[m.source ?? ""] ?? "Agendada"}
                          {m.kind === "followup" && <span className="text-muted-foreground"> · para se o cliente responder</span>}
                        </p>
                        <p className="line-clamp-2 text-muted-foreground">{m.text}</p>
                      </div>
                      <button
                        type="button"
                        onClick={() => void cancelOne(m)}
                        className="text-muted-foreground hover:text-destructive"
                        aria-label="Cancelar esta mensagem"
                        title="Cancelar esta mensagem"
                      >
                        <X className="h-4 w-4" />
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          )}
        </div>

        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            Fechar
          </Button>
          <Button onClick={() => void save()} disabled={saving}>
            {saving && <Loader2 className="h-4 w-4 animate-spin" />} Salvar
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
