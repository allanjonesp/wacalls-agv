import { AppShell } from "@/components/layout/AppShell";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Globe, Instagram, KanbanSquare, MessageSquareText, PhoneCall, Tag, Wifi } from "lucide-react";
import { AgvBackupCard, AgvFluxoCard } from "@/components/domain/kanban/AgvHelpSections";

// Dados da Universo AGV exibidos na aba Ajuda.
const ASSISTENCIA_24H = "0800-222-8000";
const ASSISTENCIA_TEL = "tel:08002228000";
const SITE_AGV = "https://universoagv.com.br";
const SITE_FORTALEZA = "https://www.universoagvfortaleza.com.br";
const INSTAGRAM_URL = "https://www.instagram.com/universoagv/";

const GUIA = [
  {
    Icon: Wifi,
    title: "Conectar o WhatsApp",
    text: "Em Conexões, crie uma conexão e leia o QR Code na hora pelo celular: WhatsApp > Aparelhos conectados > Conectar aparelho.",
  },
  {
    Icon: KanbanSquare,
    title: "Funil de vendas",
    text: "No Kanban, arraste cada lead pelas etapas. Clique no cartão para abrir a ficha: veículo, placa, FIPE, plano, mensalidade e data da vistoria.",
  },
  {
    Icon: MessageSquareText,
    title: "Respostas rápidas",
    text: "No chat, digite / para usar: /oi, /cotacao, /vistoria, /docs, /carencia, /assist, /bemvindo, /follow e /indica.",
  },
  {
    Icon: Tag,
    title: "Etiquetas",
    text: "Marque os contatos com Carro, Moto, Lead quente, Indicação, Aguardando documentos ou Associado ativo para filtrar depois.",
  },
];

export default function HelpPage() {
  return (
    <AppShell>
      <div className="mx-auto max-w-3xl space-y-8 p-2 text-center">
        <div className="space-y-3">
          <img src="/agv-logo.png" alt="Universo AGV Proteção Veicular" className="mx-auto h-14 w-auto agv-logo-glow" />
          <h2 className="text-3xl font-bold tracking-tight">Ajuda</h2>
          <p className="text-muted-foreground">CRM do consultor Universo AGV Proteção Veicular.</p>
        </div>

        <Card>
          <CardHeader className="flex flex-col items-center gap-2 space-y-0 text-center">
            <div className="grid h-14 w-14 place-items-center rounded-full bg-nav-icon/10 text-nav-icon">
              <PhoneCall className="h-6 w-6" />
            </div>
            <div>
              <CardTitle className="text-lg">Assistência 24h</CardTitle>
              <CardDescription>Reboque, pane seca, chaveiro, troca de pneu e carga de bateria.</CardDescription>
            </div>
          </CardHeader>
          <CardContent className="flex flex-col items-center gap-2">
            <p className="agv-neon-text text-2xl font-bold tracking-wide">{ASSISTENCIA_24H}</p>
            <Button variant="outline" asChild>
              <a href={ASSISTENCIA_TEL}>Ligar para a assistência</a>
            </Button>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex flex-col items-center gap-2 space-y-0 text-center">
            <div className="grid h-14 w-14 place-items-center rounded-full bg-nav-icon/10 text-nav-icon">
              <Globe className="h-6 w-6" />
            </div>
            <div>
              <CardTitle className="text-lg">Universo AGV na internet</CardTitle>
              <CardDescription>Sites e redes da associação.</CardDescription>
            </div>
          </CardHeader>
          <CardContent className="flex flex-wrap justify-center gap-2">
            <Button variant="outline" asChild>
              <a href={SITE_FORTALEZA} target="_blank" rel="noopener noreferrer">universoagvfortaleza.com.br</a>
            </Button>
            <Button variant="outline" asChild>
              <a href={SITE_AGV} target="_blank" rel="noopener noreferrer">universoagv.com.br</a>
            </Button>
            <Button variant="outline" asChild>
              <a href={INSTAGRAM_URL} target="_blank" rel="noopener noreferrer">
                <Instagram className="mr-2 h-4 w-4" />
                @universoagv
              </a>
            </Button>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="text-center">
            <CardTitle className="text-lg">Como usar o CRM</CardTitle>
          </CardHeader>
          <CardContent className="grid gap-4 text-left sm:grid-cols-2">
            {GUIA.map(({ Icon, title, text }) => (
              <div key={title} className="flex gap-3 rounded-lg border p-3">
                <Icon className="mt-0.5 h-5 w-5 shrink-0 text-nav-icon" />
                <div>
                  <p className="font-medium">{title}</p>
                  <p className="text-sm text-muted-foreground">{text}</p>
                </div>
              </div>
            ))}
          </CardContent>
        </Card>

        <AgvFluxoCard />

        <AgvBackupCard />

        <p className="text-xs text-muted-foreground/70">
          Baseado no WaCalls, software livre sob licença MIT. Copyright (c) 2026 jotadev66 e colaboradores.
        </p>
      </div>
    </AppShell>
  );
}
