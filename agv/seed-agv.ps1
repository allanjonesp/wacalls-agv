# Cria as etiquetas e respostas rapidas do Universo AGV no CRM.
# Uso (PowerShell, com o CRM rodando):
#   powershell -ExecutionPolicy Bypass -File agv\seed-agv.ps1 -Email seu@email.com -Senha suaSenha
param(
  [string]$Url = "http://localhost:8080",
  [Parameter(Mandatory=$true)][string]$Email,
  [Parameter(Mandatory=$true)][string]$Senha
)
$ErrorActionPreference = "Stop"
$s = New-Object Microsoft.PowerShell.Commands.WebRequestSession
function Post($path, $obj) {
  $json = $obj | ConvertTo-Json -Compress
  $bytes = [System.Text.Encoding]::UTF8.GetBytes($json)
  Invoke-RestMethod -Uri "$Url$path" -Method Post -WebSession $s -ContentType "application/json; charset=utf-8" -Body $bytes | Out-Null
}
Post "/api/auth/login" @{ email = $Email; password = $Senha }

$tags = @(
  @{ name = "Carro"; color = "#4E93FF" },
  @{ name = "Moto"; color = "#a855f7" },
  @{ name = "Utilitário / Pick-up"; color = "#0ea5e9" },
  @{ name = "Indicação"; color = "#22c55e" },
  @{ name = "Lead quente"; color = "#ef4444" },
  @{ name = "Aguardando documentos"; color = "#f59e0b" },
  @{ name = "Associado ativo"; color = "#16a34a" }
)
foreach ($t in $tags) { try { Post "/api/tags" $t; Write-Host "Etiqueta: $($t.name)" } catch { Write-Host "Etiqueta já existe ou falhou: $($t.name)" } }

$qr = @(
  @{ shortcut = "oi"; title = "Primeiro contato";
     content = 'Olá, {{primeiro_nome}}! Aqui é o Allan, consultor do *Universo AGV Proteção Veicular*.\n\nPara eu montar sua cotação, me envie:\n- Placa do veículo\n- Modelo e ano\n- CEP onde o veículo dorme\n- Uso: particular ou aplicativo?' },
  @{ shortcut = "cotacao"; title = "Envio da cotação";
     content = '{{primeiro_nome}}, segue sua cotação do Universo AGV:\n\nVeículo: [MODELO/ANO]\nMensalidade: R$ [VALOR]\nAdesão: R$ [VALOR]\nCoberturas: roubo, furto, colisão, incêndio, assistência 24h [ajuste conforme o plano]\n\nPosso agendar sua vistoria?' },
  @{ shortcut = "vistoria"; title = "Agendar vistoria";
     content = 'Ótimo, {{primeiro_nome}}! Para a vistoria, preciso de um dia e horário em que o veículo esteja disponível, com luz do dia.\nTenha em mãos: CNH, documento do veículo (CRLV) e comprovante de residência.' },
  @{ shortcut = "docs"; title = "Documentos para adesão";
     content = '{{primeiro_nome}}, para concluir sua adesão preciso de:\n- Foto da CNH\n- CRLV do veículo\n- Comprovante de residência\n- Fotos do veículo (frente, traseira, laterais, painel ligado mostrando o km)' },
  @{ shortcut = "carencia"; title = "Carência da assistência 24h";
     content = 'Lembrando, {{primeiro_nome}}: a Assistência 24h fica disponível após 72 horas da adesão, com seus dados aprovados e a ativação confirmada. O uso é limitado a 1 acionamento por mês.' },
  @{ shortcut = "assist"; title = "Como acionar a assistência 24h";
     content = '{{primeiro_nome}}, para acionar a Assistência 24h (reboque, pane seca, chaveiro, troca de pneu, carga de bateria) ligue para *0800-222-8000* e informe placa, endereço exato e o que aconteceu.' },
  @{ shortcut = "bemvindo"; title = "Boas-vindas ao associado";
     content = 'Seja bem-vindo ao *Universo AGV*, {{primeiro_nome}}! Sua proteção está ativa. Salve este número: qualquer dúvida ou sinistro, é só me chamar aqui. Site: universoagv.com.br' },
  @{ shortcut = "follow"; title = "Follow-up de cotação";
     content = 'Oi, {{primeiro_nome}}! Conseguiu ver a cotação que te enviei? Se quiser, ajusto o plano ou tiro qualquer dúvida.' },
  @{ shortcut = "indica"; title = "Pedir indicação";
     content = '{{primeiro_nome}}, que bom ter você no Universo AGV! Conhece alguém que também precisa proteger o carro ou a moto? Me passa o contato que eu cuido do atendimento.' }
)
foreach ($q in $qr) { $q.content = $q.content.Replace('\n', [string][char]10); $q.global = $true; try { Post "/api/quick-replies" $q; Write-Host "Resposta rápida: /$($q.shortcut)" } catch { Write-Host "Falhou: /$($q.shortcut) ($_)" } }
Write-Host "Pronto."
