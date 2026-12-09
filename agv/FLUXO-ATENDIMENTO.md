# Fluxo de atendimento Universo AGV

Versão 1 (dezembro de 2026). A ideia é ir ajustando: os textos ficam em
**Respostas rápidas** (atalhos `/auto-...`) e os prazos de cada etapa no **SLA**
de cada coluna do Kanban.

## Regras que valem para todas as etapas
- Todo lead vira um cartão em **Novo lead** assim que manda a primeira mensagem.
- Nenhum cartão fica parado além do SLA da etapa: o cartão fica vermelho.
- Mensagens automáticas saem em horário comercial (9h30 ou 10h), nunca no domingo.
- Se o PC estiver desligado na hora e a mensagem atrasar mais de 12 horas, ela
  é cancelada em vez de sair fora de hora.
- Follow-ups (cotação e documentos) **param sozinhos quando o cliente responde**.
- Mudar o cartão de etapa cancela o que a etapa anterior tinha agendado.
- Emergência (batida, roubo, pane agora): Assistência 24h **0800 222 8000** ou
  app Universo AGV. A IA já orienta isso e passa para o Consultor.

## Etapas

| Etapa | SLA | O que o Consultor faz | O que o CRM faz sozinho |
|---|---|---|---|
| Novo lead | 2 h | Confere a ficha e monta a cotação no sistema da AGV | Cria o cartão, marca a origem (site, Google, Meta, Instagram). A IA faz a triagem e preenche veículo, ano, uso, cidade e placa na ficha |
| Cotação enviada | 48 h | Envia a cotação (`/cotacao`) e move o cartão | `/auto-cotacao1` no dia seguinte, `/auto-cotacao3` em 3 dias, `/auto-cotacao7` em 7 dias (9h30). Param se o cliente responder |
| Vistoria agendada | 72 h | Põe data e hora da vistoria na ficha | `/auto-vistoria` na véspera, às 18h |
| Vistoria feita | 24 h | Lança no sistema da AGV e pede documentos (`/docs`) | Só o alerta de SLA |
| Adesão / pagamento | 48 h | Envia o Pix da adesão e confere documentos | `/auto-adesao` em 2 dias, se o cliente não responder antes |
| Ativo | — | Move quando a proteção estiver ativa | `/auto-ativo` em 30 min, `/auto-indicacao` em 30 dias, `/auto-aniversario` em 1 ano |
| Perdido | — | Escolhe o motivo (obrigatório). Se o cliente responder que ainda está sem proteção, move o cartão de volta para Cotação | Se o motivo for Preço, Sem retorno, Só pesquisando ou Outro: `/auto-perdido-checagem` em 15 dias (pergunta se já protegeu o veículo) e `/auto-reativar` em 90 dias (10h). Se o cliente responder à checagem que já fechou ("já fechei", "fiz com a X", "já tenho seguro"), o motivo vira "Fechou com seguradora" ou "Fechou com outra associação" e a reativação de 90 dias é cancelada |

## Ficha do lead (clique no cartão)
Veículo, ano, placa, valor FIPE, uso, cidade/bairro, plano, adesão,
mensalidade, data da vistoria e quem indicou. O topo de cada coluna mostra a
soma das mensalidades da etapa. A ficha também lista as mensagens automáticas
agendadas para aquele cliente, com um X para cancelar uma delas.

## Variáveis nos textos automáticos
`{{primeiro_nome}}`, `{{nome}}`, `{{veiculo}}`, `{{ano}}`, `{{placa}}`,
`{{plano}}`, `{{mensalidade}}`, `{{data_vistoria}}`, `{{hora_vistoria}}`.

## Como ajustar
- **Mudar um texto:** Respostas rápidas, atalho `/auto-...`.
- **Desligar um passo:** apague o atalho correspondente.
- **Desligar tudo:** `AGV_AUTOMACOES=off` no `agv.env` e reinicie o CRM.
- **Mudar prazo de alerta:** botão SLA no topo da coluna.
