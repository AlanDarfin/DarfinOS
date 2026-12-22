## Não lançado

- Endurecida a TUI Python curses: validação de perfis malformados, telas e modais para terminal pequeno com aviso, escritas não bloqueantes na PTY, journal limitado de eventos do protocolo, tempo limite total e classificação de erros no `--fetch`, `--fetch` em todas as flags CLI, prévia Termux a partir de snapshots em cache, busca fuzzy cacheada e timeout no `bash -n`.\n
- Corrigido deadlock de prompts no instalador Go: respostas de `PROMPT_CONFIRM`/`PROMPT_CHOOSE` e senha do sudo agora são encaminhadas à PTY, com validação de opções e aviso visível.
- Endurecidos `Wait` da PTY (recolher processo antes de drenar e forçar fechamento), cancelamento do sudo opt-in (escalada para SIGKILL), resolução do script na auditoria de uso, validação do binário de reinício e segurança do redutor de eventos.

- Corrigido o status nativo: o runner somente leitura agora permite as sondas fixas `pacman -Qq`, `findmnt` e `xfconf-query`, exibindo contagem de pacotes e filesystem em vez de "indisponível".

- Catálogo Indie ganhou 16 ferramentas genéricas de terminal/controle observadas no host do mantenedor (bat, eza, fd, fzf, zoxide, lazygit, yazi, jq, dive, lazydocker, btop, ncdu, starship, tmux, fastfetch, tldr). Entradas com escopo Arch, somente leitura e links upstream; nenhum caminho ou dado pessoal foi copiado. Diagnóstico do Darsh agora lista essas ferramentas como opcionais.

- Adicionado `scripts/install-go-app.sh --parallel`: o checkout pode ser instalado como `darfinos-dev` sem substituir um launcher `darfinos` alheio. O instalador verifica colisões antes de compilar e mantém separados os ponteiros de snapshot das instalações paralelas.
- Catálogos/planejamentos Indie, desktop/setup e repositório agora são nativos em Go a partir de JSON/tabelas/inventário local; somente leitura e escopo Arch. Apenas o catálogo genérico legado ainda usa o bridge Python.

- Catálogo Indie agora é lido e validado em Go a partir de `indie-catalog.json`; escopo Arch, planos somente leitura com limites para AUR e guias.

- `darfinos control status` e `control xfce-look` agora são relatório/prévia nativos em Go, somente leitura; sem bridge Python nessas rotas do dashboard.

- Catálogo e plano das ferramentas do Workspace agora são builders Go somente leitura a partir do registro local; sem bridge Python nessa consulta.

- As prévias nativas de aparência agora truncam em limites UTF-8 válidos. Catálogos de restauração legada exibem somente caminhos da allowlist do perfil, e índices de arquivo malformados/não canônicos são recusados antes do planejamento.

- A formatação dos relatórios agora trunca valores longos em limites UTF-8 válidos, preservando o limite de bytes e evitando texto corrompido no terminal.

- Os comandos nativos somente leitura `doctor`, `suite settings` e `performance list|plan` agora são despachados antes da descoberta do backend legado; instalações Go independentes não precisam dos scripts Python do instalador para essas consultas.

- Endurecidos os relatórios nativos de sistema/configuração: allowlist de comandos somente leitura, timeout de 5 segundos, limite de saída de 6 KiB e testes de regressão para comandos recusados e truncamento.
- O truncamento dos relatórios agora respeita os limites dos caracteres UTF-8, evitando texto inválido quando o teto de 6 KiB corta um caractere multibyte.

- Prévia de perfis portáteis no painel nativo e catálogo legado de desfazer de temas agora são construídos em Go a partir de manifests/perfil locais; sem bridge Python nessas consultas.

- Rotas do dashboard para visão geral e configuração agora usam os builders Go somente leitura; `python3` não é mais necessário nesses relatórios.

- SonicDE/Kvantum agora tem prévia somente leitura em Go puro ligada ao catálogo nativo de aparência (`preview`); aplicação transacional segue não homologada. Escopo de aparência nativa: Arch/systemd.

- Labs, auditoria de seleção, auditoria de uso, paleta por imagem e restauração seletiva de arquivos de tema são lidos/gerados em Go a partir do Bash local, sem bridge Python; todos os planos continuam somente leitura e exigem revisão.

### Homologação da versão 1.0.0

- Iniciada a linha de candidatos `1.0.0-rcN`. Os candidatos permanecem como pré-lançamentos; a release estável 0.1.0 e seus artefatos fixados não foram alterados.
- O suporte da versão 1.0 fica limitado ao Arch Linux original. Homologação manual em VM, testes gráficos, hardware físico e plataformas não-Arch permanecem em uma trilha beta separada; isso não certifica nem promete suporte a CachyOS, Omarchy, Artix ou Termux. A matriz automatizada do núcleo Arch continua sendo o gate da release.
- Catálogos nativos Go de pacotes, serviços, Labs, recomendações, desempenho e recuperação de temas agora aplicam a mesma política exclusiva do Arch original; derivados e Termux permanecem isolados nas trilhas beta.
- Adicionados `darfinos labs list` e `darfinos labs plan LAB...` como comandos CLI nativos em Go, sem bridge Python, somente leitura e com autocompletar.
- Relatório de manutenção, catálogo/plano de recomendações e prévia de recuperação portados para Go puro, com leitores injetados e testes offline; `darfinos maintenance`, `usage` e `snapshot` expõem relatórios nativos somente leitura, sem bridge Python.
- Adicionados comandos diretos na CLI Go/Bubble Tea para instalação, status, manutenção, uso, snapshots, atualização autenticada do app e upgrade protegido do Arch. `update` e `upgrade` têm funções distintas.

- Matriz automatizada P4 valida os oito presets em Arch/systemd e rejeita distribuições incompatíveis; a prontidão também falha de forma segura quando o init não é detectado ou dependências executáveis estão ausentes. Homologação manual em VM permanece pendente.
- Catálogo e prévias de resolução dos perfis de desempenho migrados para Go/Bubble Tea; `darfinos performance list|plan` usa o caminho Go nativo no Arch; CachyOS permanece uma integração beta. Instalação, execução via GameMode e alterações de energia continuam bloqueadas ou no caminho legado.
- i3 compacto, Terminal Gruvbox · Starship, i3 Notebook e Workstation 1995 migrados para renderização Go e motor transacional nativo: prévia revisável, escrita atômica, backups privados, verificação por hash, histórico e desfazer com detecção de divergências. Os outros cinco perfis continuam disponíveis pelo backend legado até a migração dos renderizadores e das transações.
- Iniciado o renderizador Go do SonicDE · Kvantum: atualiza somente as chaves gerenciadas em `kdeglobals` e no seletor Kvantum, preserva as demais configurações e copia o SVG KvDark sem alterações. Ainda não está conectado ao catálogo nem ao aplicador transacional.
- O terminal embutido do Darsh filtra controles C1 crus e em UTF-8, preservando texto UTF-8 fragmentado e cores SGR.

- Reforçado o `dweb` do Darsh: rejeita esquemas fora de HTTP/HTTPS, URLs com credenciais e endereços longos antes de abrir qualquer navegador; Lynx/w3m aparecem no diagnóstico `dtools`.
- Browsh opcional no Workspace, com validação estrita de URL HTTP/HTTPS e argumentos fixos; dependência do Firefox e limite de instalação AUR/manual documentados.
- `darfinos update` passa a ser o atalho para atualizar o app pelo canal autenticado; `update check` continua somente leitura. Atualização de pacotes do sistema permanece separada.
- Darsh ganhou atalhos de navegação (`up`, `ll`, `la`, `lt`, `dweb`), fallback Eza/navegadores e autocompletar ampliado.
- Documentados o pipeline Chafa com fallback ASCII, os requisitos de confiança do atualizador e o rollback.

[🇺🇸 English (default)](CHANGELOG.md) · **🇧🇷 Português (Brasil)**

## 1.1.0-rc1 · qualificação de release (dezembro de 2026)

- Iniciada a série de candidatos 1.1.0. Os candidatos continuam como pré-lançamentos; a base estável e o instalador fixado permanecem em v0.1.0.
- Adicionado o kit beta de homologação em VM: confirmação de ambiente descartável, bloqueio de root, testes Go offline, checagens somente leitura, logs por verificação, código de saída não zero em falhas e evidências ignoradas pelo Git. Não instala pacotes nem chama sudo.
- Portada a apresentação compacta do Termux da branch beta: banner desktop oculto em mobile, banner compacto e rodapé focado em navegação, com testes de regressão para telas estreitas. Isso continua sendo uma trilha beta, não uma declaração de suporte estável ao Termux.
- O atualizador autenticado de prévias agora reconhece tags RC semânticas, incluindo v1.1.0-rcN. A verificação de procedência GitHub/Sigstore e o SHA-256 do pacote continuam obrigatórios.
- A publicação estável 1.1 continua bloqueada até existirem a chave independente Ed25519, o provisionamento confiável da chave pública, manifestos estáveis assinados e uma revisão separada do instalador/atualizador. Homologação não-Arch, gráfica, de hardware e recuperação permanece beta.

# Changelog · DarfinOS

O projeto segue desenvolvimento contínuo. Esta lista destaca mudanças verificáveis, sem prometer suporte universal a todas as combinações de Arch/derivados.

## 0.1.1 em preparação · perfis portáteis e Darsh (dezembro 2026)

- Schema v2 de perfis portáteis com alvos por distribuição, gerenciador de pacotes, init, pacotes necessários, dependências, serviços, desktop, arquivos gerenciados e preferências.
- `darfinos native portable-plan PERFIL` gera prévia somente leitura com distribuição efetiva, pré-requisitos, diff, revisão e IDs de ações nativas. O plano nunca autoriza execução.
- Importação JSON rejeita campos desconhecidos/ausentes, valores nulos, adulteração e chaves duplicadas inclusive dentro dos alvos de distribuição.
- Aplicação e reversão transacionais disponíveis apenas para os quatro perfis nativos revisados; onze perfis legados continuam somente prévia. Instalação privilegiada de pacotes não é habilitada.
- Matriz automatizada P4 cobre minimal/desktop/i3/retro/workstation/gaming/full/safe em Arch/systemd. Homologação manual em VM permanece pendente.
- Terminal embutido do Darsh filtra controles OSC/DCS/CSI e C1, preservando cores SGR e texto UTF-8 fragmentado.


## 0.1.1 em preparação · opt-in sudo experimental (dezembro 2026)

- Adicionada rota privilegiada explícita e desligada por padrão: `DARFINOS_ALLOW_SUDO=1 darfinos packages sudo-plan|sudo-apply install|upgrade|remove ...`.
- Prévia do argv exato, confirmação digitada `EXECUTAR`, comandos fixos do pacman sem `-y`/`--noconfirm`, prazo de 15 min e Ctrl+C. A senha fica no prompt nativo do sudo na PTY; o Go nunca a lê.
- Avisos de risco na ajuda da CLI, em `docs/SEGURANCA.md` (EN/PT), `docs/transactions.md` e no roadmap. Laboratórios libalpm/Polkit seguem experimentais; não há homologação em VM.

## 0.1.1 em preparação · escrita controlada no workspace (dezembro 2026)

- `internal/workspace` agora tem prévia e escrita validada de notas: diretórios permitidos dentro do HOME, sem links simbólicos, sem sobrescrever, limite de 16 KiB e permissão `0600`. A CLI exige `--apply`; Git continua somente leitura. Roadmap W5 concluído.

## 0.1.1 em preparação · Darsh embarcado (dezembro 2026)

- Darsh agora tem terminal real embutido na interface Go (rota `darsh-embedded` e tecla **S** na tela de status), reaproveitando a PTY do Go com histórico privado e ambiente isolado.
- Sessões PTY repassam o tamanho do terminal; instalação/desinstalação do launcher e fallback de FZF/Zoxide já cobertos pelo laboratório PTY existente. Roadmap W1/W2/W4 concluídos.

## 0.1.1 em preparação · executor Go (dezembro 2026)

- A prévia de módulos em Go agora pode executar o plano revisado pelo backend legado numa PTY própria: **X** habilita após a leitura completa, **Enter** confirma e Ctrl+C sinaliza o grupo inteiro. Sem handoff para curses e sem `tea.ExecProcess` contínua.
- O monitor ao vivo mostra eventos `STEP_*`, `PKG:*` e prompts do FD dedicado; roadmap G1/G3 concluídos.

## 0.1.1 em preparação · camada PTY em Go (dezembro 2026)

- Adicionado `internal/install/pty.go`: sessão PTY em Linux com FD de eventos separado, sinais para o grupo de processos, eco do terminal e detector de senha sudo que nunca lê senhas do canal de eventos.
- Teste Go com processo auxiliar verifica ordem dos eventos, detecção do prompt, eco de stdin e código de saída; roadmap G2 marcado como concluído.

## 0.1.1 em preparação · contrato de eventos Go (dezembro 2026)

- Novo pacote `go-app/internal/install`: parser e redutor versionados do protocolo Bash (`STEP_*`, `PKG:*`, `PROMPT_*`), preservando `STEP_ALREADY` e ignorando linhas malformadas.
- O monitor de execução em Go agora mostra eventos ao vivo além do replay do journal legado; linhas desconhecidas não alteram estado.
- Fechada a rota latente `darfinos_go_bridge.py apply → stream_install_v4`; nenhum caminho normal do Go abre o instalador curses antigo.
- Roadmap: G3/G4 concluídos, G1 parcial; camada PTY (G2) é o próximo passo.

## 0.1.1 em preparação · consolidação (dezembro 2026)

- Criado o plano único de execução, [ROADMAP-0.1.1](docs/ROADMAP-0.1.1.md), com critérios de aceite verificáveis, dependências entre etapas e regra explícita: nenhuma operação privilegiada de pacotes na 0.1.1.
- Corrigida a última falha offline: o teste Flatpak/Rofi agora usa temas de ícone temporários em vez de copiar o Papirus do sistema.
- Contagens de etapas/presets corrigidas no README, índice de docs, guias de testes e TUI (65 etapas, 11 presets, 29 Labs); tabela de presets completada.
- Adicionados guias em português para distribuições, OpenMono, Termux e roadmap 0.1.1, todos linkados nos dois índices.
- Documentação defasada reconciliada: matriz de paridade marcada como histórica, app Go e auditoria de dezembro apontando para o roadmap atual, e nota do smoke X11 sem afirmar falha já corrigida no CI (validação em monitor 720p real continua pendente).

## DarfinOS Suite 0.1.0 (dezembro 2026)

- Suíte Go/Bubble Tea com Darsh opt-in, workspace com navegação/busca, Git somente leitura e descoberta do Obsidian.
- Preset i3 compacto nativo; diagnóstico X11 com geometria e cursor estritos.
- Prévia pacman, laboratório DF4 com fixture assinada, diagnósticos tipados e helper experimental 0.2.0 com ações Polkit separadas de capacidades e revisão.
- Sem commit produtivo, canal estável ou instalação automática do helper. Homologação bem-sucedida segundo o mantenedor; logs independentes não fornecidos.

## DarfinOS App · prévia Go (dezembro de 2026)

- Frontend Bubble Tea permanente, catálogos pesquisáveis, perfis de desktop e Termux.
- Recomendações adaptativas, cinco temas, navegação compacta e perfis de desempenho revisáveis.
- Infraestrutura de atualização assinada, rollback, quatro binários, PKGBUILD local e autocompletar.
- Chave oficial, publicação assinada e testes reais Android pendentes. A TUI clássica permanece disponível.

## Em preparação · integração local e multidistro (dezembro de 2026)

- TUI V5.3 reorganizada, auditoria de uso, comandos de consulta e Oficina Gruvbox Dark integrados à política de Arch, CachyOS, Omarchy e Termux.
- Instalação da OpenMono/OpenMono Nerd, detecção conservadora e verificação dos padrões do Fontconfig.
- Pyroclear com fallback para clear, Gruvbox Rainbow, Fastfetch somente interativo e opções OpenCode/Ollama sem baixar modelos ou ativar serviço automaticamente.
- Fixtures atualizadas e template Starship Gruvbox substituto. Validação gráfica completa e arquivos locais não enviados permanecem pendentes.

## Em preparação · desktop i3 Notebook (novembro de 2026)

- Tema Notebook grafite/dourado refinado com inspiração nos dotfiles do iamabhas: destaque da área focada, bordas coerentes, Rofi, Dunst e fundo com a marca DarfinOS.
- Labs Notebook instala o cursor Bibata Modern Ice v2.0.7 oficial com checksum fixo e preserva temas existentes; recarregar atualiza o provedor XSETTINGS do próprio perfil.
- Seletor de fundo permite restaurar o padrão. O 720p confirmado usa escala 1:1, restaura a transformação anterior em recusa/timeout e explica quando a tela interna não oferece o modo.

## Em preparação — detecção de módulos e Chicago95 (novembro de 2026)

- Checagem `--check-modules` no Bash (TSV) e TUI (JSON) antes de instalar,
  distinguindo módulos completos, parciais, ausentes e desconhecidos.
- Omitir apenas módulos comprovadamente completos; evento `STEP_ALREADY`
  e estado `ALREADY` no histórico e retomada.
- `--reinstall` no Bash e tecla X na TUI para reexecutar etapas, preservando
  confirmações e políticas de não sobrescrita.
- Etapa Xfce com pacotes oficiais, Chicago95 opcional com cópia segura dos
  temas/ícones do upstream e novo preset `retro`.
- 41 etapas, seis presets e 13 projetos Labs no catálogo.

## Em preparação — DarfinOS Labs e i3 (novembro de 2026)

- Catálogo de 13 projetos externos, upstream e níveis de risco via `--labs`,
  `--lab-info` e tecla L da TUI.
- Integração do i3 nos repositórios oficiais e novo preset com XLibre.
- Etapas opcionais AUR para NsCDE, JuNest, Decman e Metapac, com confirmação
  especial e sem automatizar execução de seus gerenciadores.
- Guias somente leitura para Conty, nix-portable, Trinity, yserver, xomposite,
  Wayback e Booster. Nenhuma alteração automática de boot ou desktop por esses guias.
- 41 etapas no manifesto e documentação de experimentos/VM.

## Em preparação — Control Center, segurança e release (novembro de 2026)

- O instalador Bash passa a exigir seleção explícita (`--only`, `--skip` ou `--all`): executar sem opções não instala todas as etapas.
- `--preflight` verifica condições básicas sem sudo.
- A etapa `maintenance` depende de `aur_helper`; presets comuns incluem essa dependência. Ausência dos atualizadores essenciais marca a etapa como incompleta.
- Control Center com estado do sistema, auditoria parcial de pacotes, inspeção de Topgrade/Arch-Update e comparação declarativa de presets.
- Perfis exportáveis, importáveis com `yes=false` e comparáveis.
- Backups locais de configurações com SHA256, proteção contra substituição acidental e tentativa de reverter operações interrompidas por erro; **não é rollback de pacotes/sistema**.
- Testes Bash e Python ampliados, smoke em contêiner Arch, workflow manual de instalação Base e pacote candidato com SHA256.
- Checklist de VM e documentação de publicação: release estável bloqueada até validar a instalação real e a recuperação.

## Em preparação — atualização e TUI de novembro de 2026

- Topgrade integrado à TUI: **T** abre o atualizador com confirmação e preserva a interação nativa no terminal.
- **`topgrade-bin`** e **`arch-update-bin`** passam para a etapa `maintenance` em vez de dependerem do pacote opcional de extras.
- `arch-update-bin` entrega Arch-Update e o aplicativo `arch-update-tray` juntos; configuração do XDG Autostart e verificação periódica tentada com avisos claros.
- `maintenance` passa a ser selecionada nos presets básicos, de desktop e jogos.
- Inspeção e revisão da TUI mostram descrições longas, prévia parcial dos pacotes por origem e escondem dependências quando não há pendências.
- Testes offline para a integração e as novas informações da interface.

## Em preparação — auditoria de outubro de 2026

### Segurança e estabilidade
- Seleção inicial da TUI reduzida ao preset `minimal`; o `full` passa a ser escolha explícita.
- Código de saída do Bash não sinaliza mais sucesso se houver etapas falhas ou bloqueadas.
- Ajuste de tema Flatpak deixou de forçar globalmente o Breeze.

### Ferramentas
- Comandos `--doctor`, `--doctor-json` e `--plan` para diagnóstico e planejamento sem modificações.
- Filtro de etapas da TUI reconhece aproximações e pequenos erros de digitação.

### Manutenção
- Documentação sincronizada com as **41 etapas** do instalador.
- Guia de segurança e cobertura adicional de testes.
- Consolidação prevista das verificações de CI.

Histórico anterior: [commits](https://github.com/AlanDarfin/DarfinOS/commits/main) · [releases](https://github.com/AlanDarfin/DarfinOS/releases)

- Added the native Go `darfinos services list|plan` CLI, shell completions, focused single-service inspection, and explicit read-only/Arch-upstream guards. No service action is executed.

- CLI nativo de manutenção em Go com inventário/revisão não executável, sondagens fixas com timeout e limite de saída, e bloqueio explícito fora do Arch Linux upstream.
