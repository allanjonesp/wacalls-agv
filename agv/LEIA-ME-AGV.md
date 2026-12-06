# CRM AGV no Windows

Versão do WaCalls (MIT, de raphaelbat/wacalls-chat) adaptada para consultor do Universo AGV.

## O que muda em relação ao original
- **Kanban:** no primeiro acesso cria o "Funil Proteção Veicular": Novo lead → Cotação enviada → Vistoria agendada → Vistoria feita → Adesão / pagamento → Ativo / Perdido. O modelo também aparece ao criar um novo quadro.
- **Mensagem ao conectar o número:** texto curto do CRM AGV, sem propaganda.
- **`agv/seed-agv.ps1`:** cria etiquetas (Carro, Moto, Indicação, Lead quente...) e respostas rápidas (`/oi`, `/cotacao`, `/vistoria`, `/docs`, `/carencia`, `/assist`, `/bemvindo`, `/follow`, `/indica`).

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
6. Edite em **Respostas rápidas** os campos entre colchetes, como `[VALOR]` e `[TELEFONE DA ASSISTENCIA]`.

## Dia a dia
- O PC precisa ficar ligado e o `crm-agv.exe` aberto para receber mensagens.
- No celular, na mesma rede Wi-Fi: `http://IP-DO-PC:8080`.
- Faça backup do arquivo `C:\crm-agv\crm.db` de vez em quando.
- Evite disparos em massa: a conexão não é oficial e o WhatsApp pode bloquear o número.
