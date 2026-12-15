# LazySwap no terminal

A [primeira página](https://www.figma.com/design/DLxTjKqZIH2pA06ywI6FL0?node-id=0-1) organiza a primeira execução e os fluxos guiados.
A [segunda](https://www.figma.com/design/DLxTjKqZIH2pA06ywI6FL0?node-id=7-14) acrescenta o painel de negociação, as ferramentas de IA e os estados de cada operação.

## Como comparar as versões sem mexer na sua instalação

Execute na raiz da worktree `redesign`. Os comandos geram três binários de teste e isolam os bancos de dados.
Use apenas senhas e carteiras descartáveis. Evite compartilhar a tela ao criar ou importar uma carteira.

```bash
demo=$(mktemp -d)
for rev in 0e461b7 b3ea6ab HEAD
do
  mkdir "$demo/$rev"
  git archive "$rev" | tar -xf - -C "$demo/$rev"
  (cd "$demo/$rev" && go build -buildvcs=false -o "$demo/app-$rev" .)
done

LAZYSWAP_DATA_DIR="$demo/before" "$demo/app-0e461b7"
LAZYSWAP_DATA_DIR="$demo/first" "$demo/app-b3ea6ab"
LAZYSWAP_DATA_DIR="$demo/second" NO_COLOR=1 "$demo/app-HEAD"
```

Saia de cada versão com Ctrl+C para abrir a próxima. Se houver dados em edição, volte com Esc ou confirme o descarte com y.
O diretório temporário pode conter dados de teste depois de sair.

## O que conferir

1. Em 80×24, escolha a senha local e confirme. Na primeira página, selecione Connect Claude Code or Codex. Na segunda, pressione 5. Desça até Codex e pressione t. O teste usa um processo separado em modo de leitura. A configuração do cliente continua manual.
2. Na segunda página, pressione p para ver os prompts, Esc para voltar, v para consultar permissões e b para consultar sessões. O comando copiado usa Observer. O teste local não comprova registro no cliente.
3. Pressione Esc para voltar e Ctrl+P para procurar `swa`. Selecione Get swap quote. A prévia aberta por essa opção não autoriza envio. Com saldo disponível, experimente u, x e Alt+1 a Alt+4. MAX só está disponível para tokens que não pagam o gás. A cotação vence em um minuto. Use r para renovar e Esc para voltar.
4. Pressione c e leia o aviso de privacidade. Cancele com Esc. Se criar uma carteira de teste, confirme as duas palavras solicitadas e use b para exportar um arquivo protegido. Tente reutilizar o caminho e confira a recusa. Na primeira página, a criação pelo assistente abre as palavras diretamente. Na segunda há uma confirmação adicional antes de mostrá-las.
5. Abra 2 para alertas, 3 para preferências e 4 para estimativas de BTC. Registrar alertas e vincular o Telegram usam serviços externos. A seleção de carteira só vira padrão com f em Settings. Amplie para 120×40 e confira o contexto lateral e a atividade da sessão. Use h e as setas para filtrar.
6. Simule indisponibilidade de rede. Se houver saldo anterior, confira o horário e o aviso de dado desatualizado. Sem saldo anterior, confira o aviso de indisponibilidade. Pressione r na carteira para tentar novamente.

### Automação

```bash
export LAZYSWAP_DATA_DIR="$demo/second"
"$demo/app-HEAD" --no-input config show --json
"$demo/app-HEAD" --no-input mcp --status --json
"$demo/app-HEAD" --no-input help terminal
"$demo/app-HEAD" --no-input --plain
echo "$?"  # 1
for rev in 0e461b7 b3ea6ab HEAD
do
  "$demo/app-$rev" --help > "$demo/help-$rev.txt"
done
cmp "$demo/help-0e461b7.txt" "$demo/help-b3ea6ab.txt"
cmp "$demo/help-b3ea6ab.txt" "$demo/help-HEAD.txt"
```

O teste comparativo de 30 chamadas usou uma instalação vazia em Linux. Ele cobre os 29 casos descritos no [relatório](USABILIDADE.md) e a invocação sem argumentos, sem terminal controlador.
A opção `--no-input` nunca equivale a `--yes`. A ajuda de referência enviada por pipe foi preservada.
O modo linear continua disponível com `--plain` em um terminal interativo.

### Origem dos dados

- O portfólio soma os valores em dólares disponíveis para a carteira selecionada. Uma estimativa parcial tem aviso. O saldo nativo não indica uma reserva garantida de gás.
- Enter em Tokens consulta o histórico público de 24 horas para a rede e o contrato. Para o ativo nativo, a consulta usa o contrato do token encapsulado. O gráfico mostra a variação entre as amostras existentes.
- O histórico local guarda até 40 eventos em memória. O recibo distingue o mínimo contratado do crédito efetivo. A taxa mostrada é a do swap quando informada pelo recibo. Uma aprovação pode gerar uma taxa separada.
- O MCP atualiza um arquivo privado `.mcp-session-*` na pasta de dados a cada três segundos, com perfil, limites, valor reservado e horário. O arquivo é removido ao encerrar normalmente. Registros com mais de dez segundos são ignorados. Os dados não identificam o cliente nem concedem permissões.

## Capturas reais

As capturas foram feitas em pseudoterminal Linux com `NO_COLOR=1`, bancos temporários e sem fundos. Linhas vazias externas foram omitidas.

### Original após a senha em 80×24

```text
   ╭────────────────────────╮ [1:Tokens]  2:Alerts   3:Settings   4:Swap BTC
│   Wallets              │╭────────────────────────────────────────────────────╮
│                        ││                                                    │
│No items.               ││  Select a wallet to view balances.                 │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
╰────────────────────────╯╰────────────────────────────────────────────────────╯

 Tab: focus  |  c/d/i  b:backup  y:copy  |  j/k  |  ^C  |  API:off
```

### Primeira página após a senha em 80×24

```text
     ╭────────────────────────────────────────────────────────────────────╮
     │                                                                    │
     │  Your password is ready   /   Set up your wallet                   │
     │                                                                    │
     │  Use test wallets only. Keep recovery words offline.               │
     │                                                                    │
     │  > Create a new wallet and back up 12 words                        │
     │    Import with recovery words                                      │
     │    Connect Claude Code or Codex                                    │
     │    Explore first                                                   │
     │                                                                    │
     │  Up/Down Choose    Enter Continue    Esc Back                      │
     │                                                                    │
     ╰────────────────────────────────────────────────────────────────────╯
```

### Primeira página com a carteira vazia em 80×24

```text
    ╭────────────────────────╮ [1:Tokens]  2:Alerts   3:Prefs   4:BTC   5:AI
│ Wallets                │╭────────────────────────────────────────────────────╮
│                        ││                                                    │
│ No wallets yet.        ││  No wallets yet. Press c to create or i to import. │
│                        ││                                                    │
│ c Create               ││                                                    │
│ i Import               ││                                                    │
│ 5 Connect AI           ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
╰────────────────────────╯╰────────────────────────────────────────────────────╯
 s Swap   r Refresh   a Alert   y Copy address
> Tokens  Up/Down Move  Tab Focus  1-5 Tabs  ? Help  Ctrl+C Quit
```

### Segunda página após a senha em 80×24

```text
  ╭─ › 03 / 03   Password saved   /   Choose how to start ───────────────────╮
  │                                                                          │
  │ Use test wallets only. Keep recovery words offline.                      │
  │                                                                          │
  │ > [c] Create a new wallet and back up 12 words                           │
  │   [i] Import with recovery words                                         │
  │   [5] Connect Claude Code or Codex                                       │
  │   [e] Explore first                                                      │
  │                                                                          │
  │ Up/Down Choose    Enter Continue    Esc Back                             │
  │                                                                          │
  ╰──────────────────────────────────────────────────────────────────────────╯
```

### Segunda página com a carteira vazia em 80×24

```text
 ◆ LAZYSWAP   Trading Terminal                                    BSC  [ BETA ]
 TRADING DESK  >[1] Tokens  [2] Alerts  [3] Settings  [4] Bitcoin  [5] AI Agents
╭─ Portfolio value ╮╭─ Gas balance ────╮╭─ Price alerts ───╮╭─ AI access ──────╮
│ —                ││ —                ││ Not set up       ││ No session       │
│ No wallet        ││ Native token     ││ [R] in Alerts    ││ [5] Connect AI   │
╰──────────────────╯╰──────────────────╯╰──────────────────╯╰──────────────────╯
╭─ Wallets (0) ──────────╮╭─ › Tokens (0) ─────────────────────────────────────╮
│                        ││                                                    │
│ No wallets yet.        ││                                                    │
│                        ││ Your portfolio starts here.                        │
│ [c] Create wallet      ││                                                    │
│ [i] Import wallet      ││ Create or import a test wallet to see              │
│ [5] Connect AI         ││ balances and request a swap quote.                 │
│                        ││                                                    │
│                        ││ [Ctrl+P] Find an action   [?] All shortcuts        │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
│                        ││                                                    │
╰────────────────────────╯╰────────────────────────────────────────────────────╯
 [c] Create wallet    [i] Import    [5] Connect AI    [h] History
 [Tab] Focus  [↑↓] Move  [Esc] Back  [Ctrl+P] Commands  [?] Help  [^C] Quit
```

### Busca de ações em 80×24

```text
  ╭─ › Command palette ──────────────────────────────────────────────────────╮
  │                                                                          │
  │ > swa_                                                                   │
  │                                                                          │
  │ > Swap tokens                          [s]                               │
  │   Get swap quote                                                         │
  │   Compare Bitcoin swap estimates       [4]                               │
  │   Configure swap tolerance and network [3]                               │
  │                                                                          │
  │ [↑↓] Move    [Enter] Open    [Esc] Cancel                                │
  │                                                                          │
  ╰──────────────────────────────────────────────────────────────────────────╯
```

### Codex na primeira página em 80×24

```text
   ╭────────────────────────╮  1:Tokens   2:Alerts   3:Prefs   4:BTC  [5:AI]
│ Wallets                │╭────────────────────────────────────────────────────╮
│                        ││   Claude Code                                      │
│ No wallets yet.        ││ > Codex                                            │
│                        ││   Other MCP client                                 │
│ c Create               ││                                                    │
│ i Import               ││ Network   bsc                                      │
│ 5 Connect AI           ││ Selected  none                                     │
│                        ││ Default   not set                                  │
│                        ││                                                    │
│                        ││ Can read addresses, balances, quotes and settings. │
│                        ││ Cannot trade or change settings.                   │
│                        ││                                                    │
│                        ││ Run in a separate terminal:                        │
│                        ││ codex mcp add lazyswap -- lazyswap mcp --read-only │
│                        ││                                                    │
│                        ││ Check registration in your AI client.              │
│                        ││ Ask it to run get_settings and get_wallets.        │
│                        ││ Never share passwords or recovery words.           │
│                        ││                                                    │
│                        ││                                                    │
╰────────────────────────╯╰────────────────────────────────────────────────────╯
 c Copy command   t Test server
> Connect AI  Up/Down Move  Tab Focus  1-5 Tabs  ? Help  Ctrl+C Quit
```

### Codex na segunda página em 80×24

```text
 ◆ LAZYSWAP   Trading Terminal                                    BSC  [ BETA ]
 TRADING DESK   [1] Tokens  [2] Alerts  [3] Settings  [4] Bitcoin >[5] AI Agents
╭─ › AI Agents ────────────────────────────────────────────────────────────────╮
│ ◆ LazySwap MCP                                          ✓ Local server ready │
│                                                                              │
│   Claude Code                                                                │
│ > Codex                                                                      │
│   Other MCP client                                                           │
│                                                                              │
│ Run in a separate terminal                                                   │
│ codex mcp add lazyswap -- lazyswap mcp --read-only                           │
│                                                                              │
│ Observer setup   /   Read balances, addresses, quotes and settings.          │
│ No trading or settings changes.                                              │
│                                                                              │
│ Check registration in your client. Ask it to call get_settings               │
│ and get_wallets. Never share passwords or recovery words.                    │
│                                                                              │
│ Selected   None                                                              │
│ Default    Not set                                                           │
│ Network    BSC                                                               │
╰──────────────────────────────────────────────────────────────────────────────╯
Local server OK. Check registration in your AI client.
 [Tab] Focus  [↑↓] Move  [Esc] Back  [Ctrl+P] Commands  [?] Help  [^C] Quit
```

### Biblioteca de prompts em 80×24

```text
  ╭─ › Prompt library ───────────────────────────────────────────────────────╮
  │                                                                          │
  │ > Portfolio overview                                                     │
  │   Compare a quote                                                        │
  │   Check trading context                                                  │
  │                                                                          │
  │ Prompt preview                                                           │
  │ Show my portfolio across wallets. Include each chain and address. Mark   │
  │ unavailable balances as unknown.                                         │
  │                                                                          │
  │ [↑↓] Move    [Enter] Copy prompt    [Esc] Back                           │
  │                                                                          │
  ╰──────────────────────────────────────────────────────────────────────────╯
```

### Painel com atividade em 120×40

```text
 ◆ LAZYSWAP   Trading Terminal                                                                            BSC  [ BETA ]
 TRADING DESK                                          >[1] Tokens  [2] Alerts  [3] Settings  [4] Bitcoin  [5] AI Agents
╭─ Portfolio value ──────────╮╭─ Gas balance ──────────────╮╭─ Price alerts ─────────────╮╭─ AI access ────────────────╮
│                            ││                            ││                            ││                            │
│ —                          ││ —                          ││ Not set up                 ││ No session                 │
│ No wallet                  ││ Native token               ││ [R] in Alerts              ││ [5] Connect AI             │
╰────────────────────────────╯╰────────────────────────────╯╰────────────────────────────╯╰────────────────────────────╯
╭─ Wallets (0) ────────────────────────╮╭─ › Tokens (0) ───────────────────────────────────────────────────────────────╮
│                                      ││                                                                              │
│ No wallets yet.                      ││                                                                              │
│                                      ││ Your portfolio starts here.                                                  │
│ [c] Create wallet                    ││                                                                              │
│ [i] Import wallet                    ││ Create or import a test wallet to see                                        │
│ [5] Connect AI                       ││ balances and request a swap quote.                                           │
│                                      ││                                                                              │
│                                      ││ [Ctrl+P] Find an action   [?] All shortcuts                                  │
│                                      ││                                                                              │
│                                      ││                                                                              │
│                                      ││                                                                              │
│                                      ││                                                                              │
│                                      ││                                                                              │
│                                      ││                                                                              │
│                                      ││                                                                              │
│                                      ││                                                                              │
│                                      ││                                                                              │
│                                      ││                                                                              │
│                                      ││                                                                              │
│                                      ││                                                                              │
╰──────────────────────────────────────╯╰──────────────────────────────────────────────────────────────────────────────╯
╭─ Activity   /   this session   [h] History ──────────────────────────────────────────────────────────────────────────╮
│ No activity yet. Events stay in memory until you quit.                                                               │
│                                                                                                                      │
│                                                                                                                      │
│                                                                                                                      │
│                                                                                                                      │
│                                                                                                                      │
│                                                                                                                      │
╰──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────╯
 [c] Create wallet    [i] Import    [5] Connect AI    [h] History
 [Tab] Focus  [↑↓] Move  [Esc] Back  [Ctrl+P] Commands  [?] Help  [^C] Quit
```

### IA com contexto lateral em 120×40

```text
 ◆ LAZYSWAP   Trading Terminal                                                                            BSC  [ BETA ]
 TRADING DESK                                           [1] Tokens  [2] Alerts  [3] Settings  [4] Bitcoin >[5] AI Agents
╭─ › AI Agents ─────────────────────────────────────────────────────────────────╮╭─ Trading context ───────────────────╮
│ ◆ LazySwap MCP                                          [t] Test local server ││                                     │
│                                                                               ││ Selected   None                     │
│ > Claude Code                                                                 ││ Default    Not set                  │
│   Codex                                                                       ││ Network    BSC                      │
│   Other MCP client                                                            ││ Tolerance  0.5%                     │
│                                                                               ││                                     │
│ Run in a separate terminal                                                    ││ [t] checks the local server only.   │
│ claude mcp add --transport stdio lazyswap -- lazyswap mcp --read-only         ││ Verify registration in your client. │
│                                                                               ││                                     │
│ Observer setup   /   Read balances, addresses, quotes and settings.           ││ Never share recovery words,         │
│ No trading or settings changes.                                               ││ private keys or passwords.          │
│                                                                               ││                                     │
│ Check registration in your client. Ask it to call get_settings                ││                                     │
│ and get_wallets. Never share passwords or recovery words.                     ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
│                                                                               ││                                     │
╰───────────────────────────────────────────────────────────────────────────────╯╰─────────────────────────────────────╯
 [c] Copy   [t] Test   [p] Prompts   [v] Permissions   [b] Sessions
 [Tab] Focus  [↑↓] Move  [Esc] Back  [Ctrl+P] Commands  [?] Help  [^C] Quit
```
