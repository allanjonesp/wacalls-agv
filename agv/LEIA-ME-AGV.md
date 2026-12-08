# CRM AGV no Windows

Versão do WaCalls (MIT, de raphaelbat/wacalls-chat) adaptada para consultor do Universo AGV.

## O que muda em relação ao original
- **Kanban:** no primeiro acesso cria o "Funil Proteção Veicular": Novo lead → Cotação enviada → Vistoria agendada → Vistoria feita → Adesão / pagamento → Ativo / Perdido. O modelo também aparece ao criar um novo quadro.
- **Mensagem ao conectar o número:** texto curto do CRM AGV, sem propaganda.
- **`agv/seed-agv.ps1`:** cria etiquetas (Carro, Moto, Indicação, Lead quente...) e respostas rápidas (`/oi`, `/cotacao`, `/vistoria`, `/docs`, `/carencia`, `/assist`, `/bemvindo`, `/follow`, `/indica`).

- **Origem do lead:** na primeira mensagem o CRM descobre de onde o cliente veio e põe a etiqueta `Origem: Site`, `Origem: Instagram`, `Origem: Facebook`, `Origem: Meta Ads` ou `Origem: Google`, além de anotar no card do Kanban.
  - Anúncio "Clique para WhatsApp" do Meta: detectado sozinho (o WhatsApp avisa que veio de anúncio).
  - Site e Google: a mensagem pré-preenchida precisa ter a marca `(origem: site)` ou `(origem: google | campanha: nome-da-campanha)`.
- **Atendente virtual (IA Gemini ou Claude):** responde conversas novas, coleta nome, veículo e ano, uso, cidade/bairro e a maior preocupação, tira dúvidas básicas com a base de conhecimento da AGV e passa para você com um resumo no card do Kanban e a etiqueta `IA: ...`. Só fala da adesão "a partir de"; mensalidade e valores exatos vão na sua cotação. Apresenta-se como "Consultor da Universo AGV Fortaleza", sem nome pessoal (se perguntarem, não nega que é atendimento automático). Emergência: 0800 222 8000 ou app da Universo AGV. Ver "Ligar o atendente IA" abaixo.

- **Ficha do lead no Kanban:** clique no cartão para preencher veículo, ano, placa, FIPE, uso, cidade, plano, adesão, mensalidade, data da vistoria e indicação. A IA preenche o que coletou. Cada coluna mostra a soma das mensalidades. Ao soltar em **Perdido**, o motivo é obrigatório.
- **Valor FIPE automático (grátis):** quando a IA passa o lead, o CRM consulta a Tabela FIPE pelo modelo e ano e anota no card as versões encontradas com o valor (mês de referência). Se só uma versão bater, já preenche "Valor FIPE" na ficha. Confira a versão exata pela placa antes da cotação. Usa a API pública fipe.parallelum.com.br (500 consultas/dia, sem cadastro); desliga com AGV_FIPE=off no agv.env.
- **Fluxo de atendimento automático:** follow-up da cotação (1, 3 e 7 dias), lembrete da vistoria, lembrete dos documentos, pós-venda (boas-vindas, indicação, aniversário) e reativação de perdidos. Detalhes em `agv/FLUXO-ATENDIMENTO.md` e na aba Ajuda.
- **Backup automático:** uma cópia por dia do banco (`crm.db`) e da pasta `media` em `backups\` ou na pasta do Google Drive configurada. Ver "Backup" abaixo.

## Instalar (uma vez)
1. Instale **Git**, **Node.js 20 LTS** e **Go** (go.dev/dl). Feche e abra o PowerShell.
2. Baixe o projeto e instale:
   ```powershell
   git clone https://github.com/allanjonesp/wacalls-agv.git C:\crm-agv
   cd C:\crm-agv
   cd client; npm install; npm run build; cd ..
   go build -o crm-agv.exe ./cmd/server
   ```
3. Crie seu login e suba o CRM:
   ```powershell
   .\crm-agv.exe -addr :8080 -db C:\crm-agv\crm.db -seed-admin-email SEU@EMAIL -seed-admin-password UMA_SENHA_FORTE
   ```
4. Abra http://localhost:8080, entre, vá em **Conexões** e leia o QR Code com o WhatsApp do número que vai atender.
5. Em outro PowerShell, carregue as respostas rápidas e etiquetas:
   ```powershell
   powershell -ExecutionPolicy Bypass -File C:\crm-agv\agv\seed-agv.ps1 -Email SEU@EMAIL -Senha UMA_SENHA_FORTE
   ```
6. Edite em **Respostas rápidas** os campos entre colchetes, como `[VALOR]`.

## Ligar o atendente IA
1. Escolha a IA em `AGV_IA_PROVEDOR`: `gemini` ou `claude`.
   - Gemini: gere a chave em https://aistudio.google.com (Get API key), logado com universoagv.fortaleza@gmail.com, e cole em `GEMINI_API_KEY`.
   - Claude: crie a conta em https://console.anthropic.com com o mesmo e-mail, coloque crédito, gere a chave e cole em `ANTHROPIC_API_KEY`.
2. O arquivo é `agv.env`, na pasta do CRM (modelo em `agv\agv.env.exemplo`).
3. Feche e abra o `crm-agv.exe`. A IA passa a responder só conversas **novas** (quem nunca recebeu mensagem sua).
4. Para mudar o jeito de falar, edite `agv\atendente-ia.md` e reinicie o CRM.

Quando a IA para numa conversa:
- ela mesma transfere (dados coletados, pedido de valor, pedido de falar com pessoa, associado com problema);
- você clica em **Atender** no CRM ou responde pelo CRM;
- você responde pelo celular.

Se a conexão tiver um **fluxo vinculado** ou uma **palavra-chave** disparar um fluxo, o fluxo tem prioridade e a IA não entra.

## Backup
Tudo o que o CRM guarda (conversas, contatos, funil, etiquetas e a conexão do WhatsApp) fica no arquivo `crm.db`; fotos, áudios e documentos ficam na pasta `media`. O CRM faz uma cópia por dia sozinho, assim que é aberto e depois de hora em hora confere se a do dia já saiu.

Para a cópia ficar também fora do PC (recomendado):
1. Instale o **Google Drive para computador** (google.com/drive/download) e entre com **universoagv.fortaleza@gmail.com**.
2. No `agv.env`, coloque `AGV_BACKUP_PASTA=G:\Meu Drive\CRM-AGV-backup` (confira a letra do Drive no Explorador de Arquivos).
3. Reinicie o CRM. Na aba **Ajuda > Backup das conversas** aparece a pasta, a data do último backup e o botão "Fazer backup agora".

O backup guarda as chaves da conexão do WhatsApp: não compartilhe a pasta com ninguém.

Para restaurar: feche o CRM, copie o `crm-AAAA-MM-DD.db` desejado para a pasta do CRM com o nome `crm.db` (guarde o atual antes), copie a pasta `media` de volta e abra o CRM.

## Dia a dia
- O PC precisa ficar ligado e o `crm-agv.exe` aberto para receber mensagens.
- No celular, na mesma rede Wi-Fi: `http://IP-DO-PC:8080`.
- O backup é automático (ver acima); confira de vez em quando na aba Ajuda.
- Evite disparos em massa: a conexão não é oficial e o WhatsApp pode bloquear o número.
