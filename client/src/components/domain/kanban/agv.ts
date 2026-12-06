// Funil AGV: campos do cartão, motivos de perda e helpers de exibição.
// Os motivos precisam bater com agvLostReasons em cmd/server/agvflow.go
// (alguns deles disparam a mensagem de reativação em 90 dias).

export const AGV_LOST_REASONS = [
  "Preço",
  "Fechou com seguradora",
  "Fechou com outra associação",
  "Sem retorno",
  "Veículo fora do perfil",
  "Só pesquisando",
  "Outro",
] as const;

export type AgvField = {
  key: string;
  label: string;
  placeholder?: string;
  type?: "text" | "datetime-local";
  money?: boolean;
};

export const AGV_FIELDS: AgvField[] = [
  { key: "veiculo", label: "Veículo (marca e modelo)", placeholder: "Onix LT 1.0" },
  { key: "ano", label: "Ano", placeholder: "2020" },
  { key: "placa", label: "Placa", placeholder: "ABC1D23" },
  { key: "fipe", label: "Valor FIPE", placeholder: "65.000", money: true },
  { key: "uso", label: "Uso", placeholder: "Particular, aplicativo, entrega" },
  { key: "cidade", label: "Cidade / bairro", placeholder: "Fortaleza - Aldeota" },
  { key: "plano", label: "Plano", placeholder: "Flex" },
  { key: "adesao", label: "Adesão (R$)", placeholder: "89,90", money: true },
  { key: "mensalidade", label: "Mensalidade (R$)", placeholder: "189,90", money: true },
  { key: "vistoria", label: "Data e hora da vistoria", type: "datetime-local" },
  { key: "indicadoPor", label: "Indicado por", placeholder: "Nome de quem indicou" },
];

/** "1.234,56" / "189.90" / "R$ 189" -> número. */
export const parseMoney = (v?: string): number => {
  if (!v) return 0;
  let s = v.replace(/[^\d.,]/g, "");
  if (s.includes(",")) s = s.replace(/\./g, "").replace(",", ".");
  else if (/\.\d{3}$/.test(s)) s = s.replace(/\./g, "");
  const n = Number(s);
  return Number.isFinite(n) ? n : 0;
};

export const fmtMoney = (n: number) =>
  n.toLocaleString("pt-BR", { style: "currency", currency: "BRL", maximumFractionDigits: n >= 1000 ? 0 : 2 });

export const fmtVistoria = (v?: string) => {
  if (!v) return "";
  const m = /^(\d{4})-(\d{2})-(\d{2})[T ](\d{2}):(\d{2})/.exec(v);
  return m ? `${m[3]}/${m[2]} ${m[4]}h${m[5]}` : v;
};

export const AGV_SOURCE_LABEL: Record<string, string> = {
  "agv:cotacao": "Follow-up da cotação",
  "agv:vistoria": "Lembrete da vistoria",
  "agv:adesao": "Lembrete dos documentos",
  "agv:ativo": "Pós-venda",
  "agv:perdido": "Reativação",
};
