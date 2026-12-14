# LazySwap · uso por traders que trabalham com IA

Este relatório descreve a primeira página. Veja também as [capturas das duas etapas e o roteiro de teste](REDESIGN.md).

## 1. Resumo

Na versão `0e461b7`, mover o cursor alterava a carteira padrão usada pela CLI e pelos agentes.
Uma falha de rede podia parecer saldo zero e a tela de erro ainda anunciava a execução de swap.
O servidor MCP padrão podia mudar preferências. A instalação recomendada agora expõe só cinco consultas.
Os alertas notificam. Stop loss e envio de BTC continuam indisponíveis.

## 2. Mapa e método

Compilei a revisão original e a modificada em Linux, com diretórios de dados temporários e isolados.
Comparei stdout, stderr e código de saída de 29 invocações sem TTY. As 17 consultas de ajuda
abaixo, com `--help` ao fim de cada caminho, tiveram os mesmos resultados nas duas versões.

| Caminho original | Saída ou comportamento por pipe | Código |
| --- | --- | --- |
| raiz, help | Referência geral | 0 |
| version | dev | 0 |
| swap, mcp, wallets reveal, wallets export | flag: help requested | 1 |
| wallets, config | Subcomando desconhecido | 1 |
| wallets list, config show | Lista de carteiras ou configuração efetiva | 0 |
| config set-wallet, set-chain, set-slippage | Tentam interpretar a opção como valor | 1 |
| set, set password | Uso ou exigência de terminal | 1 |
| update | Usage of update | 2 |

As outras 12 comparações foram `help`, `--version`, `swpa`, `wallets`, `config show`,
`swap`, `swap bad BNB USDT`, `swap 5 BNB USDT --quote-only`, `config set-chain bogus`,
`config set-slippage bad`, `mcp --allow-trading` e `wallets export --keystore /no-dir/n.json`.
Em uma instalação vazia o último parou na ausência de senha. Com uma carteira descartável
testei também a falta do diretório de destino. A versão nova aceita `help <tarefa>` por pipe.

A TUI original oferecia login, lista de carteiras, endereço/QR, criação com verificação de duas
palavras, importação, revelação, remoção, Tokens, Alerts, Settings, Swap BTC e swap EVM.
O novo fluxo inclui escolha inicial, ajuda, exportação criptografada, formulário de alerta,
restauração de preferências e Connect AI. A CLI ganhou `--plain`, `--mouse`, `completion`,
`wallets create`, `config path/reset`, `swap --interactive`, `btc quote`, `mcp --check` e
`alerts register/list/add/remove/link/status/test`.

## 3. Jornadas

Conto uma decisão, preenchimento confirmado ou comando por etapa. Setas até a opção desejada
não contam separadamente. A preparação comum no primeiro acesso consiste em instalar, abrir,
escolher a senha local e repeti-la. As contagens descrevem o caminho feliz do código, sem tempos de rede.

| Tarefa | Antes, já dentro do app | Caminho entregue | Atrito a observar |
| --- | --- | --- | --- |
| Conectar IA | 3 etapas externas se já souber como registrar, abrir o cliente e testar | 5 etapas pela aba 5, escolher e copiar o comando, testar localmente, executar no outro terminal e consultar o agente | Distinguir servidor local de registro no cliente |
| Criar | 5 etapas com c, y, confirmar anotação e digitar duas palavras | 4 na primeira execução, escolhendo Create diretamente | Saber que a senha local não recupera a carteira |
| Exportar | 4 etapas na CLI com comando, senha local e duas entradas da nova senha | 6 etapas com b, escolher arquivo, conferir caminho e preencher as três senhas | O arquivo é um keystore de uma chave. A frase é um backup diferente |
| Swap EVM | 5 etapas com s, origem, destino, valor e confirmação | 5 com y ou 6 com escolha por setas. R é adicional em risco alto ou desconhecido | Conferir endereço, rede, mínimo e aprovação. Enter sozinho volta |
| Alertas | 2 etapas para adicionar a partir de Tokens com conta ativa e regra fixa | 6 com 2, a, token, direção, percentual e salvar. R registra, t vincula, r consulta, T testa | Distinguir regra salva de entrega testada |
| Stop loss | Sem caminho executável | `lazyswap stop-loss` explica o limite e sai com 2 | Um alerta não vende ativos |
| Bitcoin | 3 etapas para primeira estimativa com 4, token e valor | 3 para estimar. Destino adicional conforme o provedor | Nenhum provedor ativo envia BTC |

## 4. Evidências e mudanças

As linhas pertencem à revisão original. Os caminhos partem de `internal/`. A abreviação
`main/` na tabela representa `tui/screens/mainscreen/`.

| ID | Gravidade | Onde | Evidência | Proposta implementada | Esforço |
| --- | --- | --- | --- | --- | --- |
| U-01 | Impede a tarefa | mcp/tools.go:68 | set_settings registrado sem opção de negociação | Conectar com --read-only e testar lista de ferramentas | M |
| U-02 | Impede a tarefa | main/update_wallet.go:109 | persistDefaultWallet roda ao navegar | Salvar só em Settings com f. Atualizar seleção antes da próxima tecla | M |
| U-03 | Impede a tarefa | balance/balance.go:93 e main/messages.go:199 | Falha cria 0.00 e cache evita nova consulta | Mostrar indisponível ou dado antigo com horário. r força consulta | M |
| U-04 | Impede a tarefa | tui/overlays/swapoverlay/view.go:126 | y / enter: execute e t: toggle route inclusive após erro | Falha oferece r e Esc. Revisão confere os termos antes do envio | G |
| U-05 | Atrapalha | main/update_alerts.go:159,176 e main/main.go:53 | Ajuda aponta para 3, aba é 2 e regra usa 5% fixos | Corrigir navegação, selecionar direção e percentual e confirmar remoção | M |
| U-06 | Impede a tarefa | main/layout.go:25 e README.md:17 | Swap BTC nomeava provedores de estimativa | Bitcoin quotes na aba 4 e comando explícito btc quote | P |
| U-07 | Atrapalha | config set-slippage --help | strconv.ParseFloat: parsing "--help": invalid syntax | Ajuda por tarefa em terminal e validação local | P |
| U-08 | Atrapalha | main/update_keys.go:75 e cli/wallets.go:158 | b abria a frase. A exportação exigia --keystore | Menu de backup, novo arquivo e confirmação de senha | M |
| U-09 | Atrapalha | main/layout.go:207 e tui/theme/theme.go:15–19 | Rodapé c/d/i e j/k, cores fixas | Teclas por contexto, setas, foco textual, tema adaptativo e menu linear | M |
| U-10 | Atrapalha | swap 5 BNB USDT --quote-only | no password: set LAZYSWAP_PASSWORD or run in a terminal | Menu de configuração inicial e exemplo de consulta MCP sem fornecer senha ao agente | M |
| U-11 | Impede a tarefa | mcp --allow-trading | --allow-trading requires --max-usd > 0 | Manter a recusa e mostrar o caminho de consulta na aba 5 | P |
| U-12 | Atrapalha | swpa | unknown command "swpa" seguido da referência inteira | Sugestão em terminal e completamentos para Bash, Zsh e Fish | P |

## 5. Design e implementação

O [Draft da equipe](https://www.figma.com/design/DLxTjKqZIH2pA06ywI6FL0?node-id=2-4)
compara os seis fluxos em 80×24 e 120×40. São reconstruções editáveis com dados simulados.
A grade usa IBM Plex Mono de 15 px, avanço de 9 px e linha de 20 px. A aplicação continua
usando a fonte escolhida no terminal. Lip Gloss adapta as cores ao tema e ao perfil de cor.
Com NO_COLOR, colchetes, ponteiros, rótulos e mensagens preservam a informação.
O menu linear evita reposicionar o cursor. Alguns retornos herdados ainda usam Unicode.

- **Permissões.** `internal/mcp/check.go` inicia o próprio binário por stdio. A verificação exige
  exatamente get_settings, get_wallets, get_balances, list_chains e swap_quote. A aba 5 mostra
  seleção, padrão e rede. O teste local não certifica o ambiente do cliente.
- **Cotações.** Bubble Tea associa cada pedido à prévia ativa. `internal/swap/review.go`
  compara identidade, tokens, quantidade de entrada, mínimo e validade de um minuto.
  Uma nova exigência de aprovação invalida a revisão. Não há desfazer após transmissão.
- **Alertas.** O backend mantém um código de uso único por conta durante dez minutos.
  O webhook exige o segredo e uma conversa privada. Apenas conversas verificadas recebem
  entregas. A migração e os parâmetros operacionais estão em TELEGRAM.md no backend.

## 6. Compatibilidade e limites da verificação

A ajuda humana é selecionada por terminal. A referência por pipe continua compatível nos
casos medidos. Erros de uso mantêm o código legado mesmo quando a ajuda interativa aparece.
Use opções explícitas em automação e cheque o código antes de consumir JSON versão 1.
A ausência de saldo de rede agora retorna erro. Trate a posição como desconhecida.
Um padrão removido permanece inválido até escolha explícita, evitando redirecionar scripts.
O modo padrão do MCP conserva escrita de preferências. O modo sugerido para novos clientes
não oferece escrita. O acesso independente do agente ao shell continua sob controle do cliente.

Verifiquei em pseudoterminal Linux com NO_COLOR as duas grades, as cinco abas, a ajuda,
a seleção inicial, a importação mascarada de uma frase pública de teste, senha incorreta,
backup em disco, falta de rede, nova tentativa, seleção padrão e cancelamento da remoção.
O clipboard indisponível mostrou a alternativa em texto. Validei o protocolo MCP com processos
locais e os dois conjuntos de ferramentas. Exercitei as consultas SQL em memória e os handlers
com dependências simuladas. O ambiente impediu sockets de testes Go. Não houve transações,
entrega real pelo Telegram, registro em cliente externo, teste de credencial remota expirada,
teste com leitor de tela real, macOS ou Windows. O instalador atende Linux e macOS.

## 7. Roadmap e validação de lançamento

1. **Correções rápidas entregues.** Conferir nomes, rodapés, instruções de instalação e ajuda no pacote de distribuição.
2. **Fluxos médios entregues.** Validar a navegação de ponta a ponta em Terminal.app e Linux com leitores de tela, duas carteiras e perfis claro e escuro.
3. **Mudanças estruturais.** Antes da liberação, executar o gate completo Go em ambiente com loopback, aplicar a migração em homologação e verificar Worker, bot e dispatcher. Stop loss e execução BTC exigem escopo próprio.

## 8. Roteiro de teste

Use apenas carteiras descartáveis, sem fundos. Não grave palavras, senhas, links ou tokens.
Registre tempo, pedidos de ajuda, tentativas, cancelamentos e o que a pessoa acredita ter ocorrido.

1. Conecte Codex ou Claude Code apenas para consultas. Observe se o participante verifica o cliente e identifica o que a IA pode mudar.
2. Com A como padrão, inspecione B e peça ao agente a configuração. Observe se ele prevê qual endereço será usado e consegue alterá-lo intencionalmente.
3. Crie e exporte uma carteira. Observe se identifica as funções das duas senhas e encontra o arquivo sem revelar a frase.
4. Compare uma cotação de US$ 5 com a estimativa de BTC e volte sem enviar. Observe a leitura do mínimo, da aprovação, da rede e do limite de BTC.
5. Crie um aviso de queda de 5% em homologação e teste a entrega. Pergunte o que ocorreria com a posição após o aviso.
