# DarfinOS V6 · Indie Workstation (fase 1)

76 entradas em oito grupos, separadas do instalador legado. Candidatos a pacotes são validados no índice local; não garantimos disponibilidade em todos os sistemas. AUR somente opt-in em Arch/CachyOS, com helper existente. Omarchy preserva seu ambiente. Termux usa pkg. Nenhuma ferramenta é selecionada automaticamente.

## CLI/TUI

```bash
python3 darfinos_indie.py list
python3 darfinos_indie.py list --group Terminal
python3 darfinos_indie.py plan atuin zellij gum
python3 darfinos_indie.py install atuin zellij gum --apply
```

E abre o catálogo TUI; Tab alterna grupos, / busca, Espaço marca, R revisa, X solicita instalação, Esc volta. --dry-run bloqueia instalação. Atualize a distribuição pelo método nativo antes de instalar; o módulo não executa -Sy ou upgrade automaticamente. AUR pode executar PKGBUILDs e deve ser revisado.

## Automata

```bash
python3 darfinos_indie.py automata list
python3 darfinos_indie.py automata run system-report
python3 darfinos_indie.py automata run updates
python3 darfinos_indie.py automata run storage
python3 darfinos_indie.py automata run backup
python3 darfinos_indie.py automata timer-plan storage --frequency weekly
```

Relatórios locais e backup privado limitado a arquivos DarfinOS selecionados. Timers são apenas prévia de unidades systemd de usuário; requerem checkout persistente e ativação manual. Nenhuma automação ativa por padrão. Backup interativo não cobre toda a HOME; pode conter dados privados. Não há restauração automática. Sincronização de dotfiles, pausa de serviços e troca automática de tema permanecem guias.

## MCP experimental

```json
{"mcpServers":{"darfinos":{"command":"python3","args":["/caminho/absoluto/darfinos/darfinos_indie.py","mcp"]}}}
```

Nove ferramentas de consulta e planos. Instalação, automações e rollback retornam orientações, nunca executam mutações pelo MCP. Validação com clientes reais pendente.

## Roadmap

- Catálogo de pacotes e guias, TUI, CLI, relatórios e MCP inicial: implementados.
- Templates de tema adicionais e integração nos menus i3/SonicDE; ativação segura de timers, histórico e rollback; ajustes de sistema específicos por distribuição; bootstrap dedicado e testes reais em Arch/CachyOS/Omarchy/Termux: pendentes.
- A disponibilidade dos pacotes candidatos não foi verificada em todas as arquiteturas. Guias não equivalem à instalação; não habilitar serviços ou mudar sessões automaticamente. Não mesclar antes de CI.

## Fase 2 · automações e paletas (substitui limitações iniciais)

```bash
python3 darfinos_indie.py automata schedule storage --frequency weekly --apply
python3 darfinos_indie.py automata schedule backup --apply
python3 darfinos_indie.py automata disable storage --apply
python3 darfinos_indie.py diagnose boot
python3 darfinos_indie.py diagnose services
python3 darfinos_indie.py theme list
python3 darfinos_indie.py theme export midnight --apply
```

Timers passam a ter ativação/desativação local com confirmação, snapshot persistente por hash, unidades próprias sem sudo. Backup automático, quando escolhido explicitamente, tem limite de 20 arquivos e não apaga nenhum. Termux continua manual. Relatório em diretório privado ~/.local/state/darfinos-indie. Quatro paletas exportam Starship, Fish e Termux em pasta própria, sem sobrescrever configuração atual. Diagnósticos de boot e serviços somente leitura. Integração visual global, dotfiles sync, pausa de serviços em jogos, histórico avançado, rollback de pacotes e validação real permanecem pendentes.

## Bootstrap

Após integrar a V6 na main, também será possível usar `curl -fsSL https://raw.githubusercontent.com/AlanDarfin/DarfinOS/main/install.sh | bash -s -- --indie list --group Terminal`. Instalações continuam exigindo terminal interativo e confirmação. MCP requer checkout persistente e não funciona via pipe do bootstrap. O empacotamento verifica a inclusão dos três arquivos Indie.

## Fase 3 · integração de sessões

`desktop --apply` cria atalho XDG opt-in para Rofi drun e KDE/SonicDE, com snapshot persistente; `hub` abre ferramentas instaladas. H abre hub dentro da TUI Indie. `compatibility` consulta índice local em lote. `game run --service syncthing.service --apply -- jogo` pausa somente serviços de usuário explicitamente permitidos e registra recuperação antes de parar; `game recover --apply` restaura pendências. Não desativa serviços de sistema; containers e sincronizações podem ser afetados. `dotfiles-review ~/dotfiles` mostra estado local, sem enviar arquivos. `theme-select monochrome --night midnight --apply` seleciona paletas dia/noite; `theme-restore --apply` desfaz seleção. Para Fish, revisar a saída de `theme-fish` e adicionar explicitamente `python3 /caminho/persistente/darfinos_indie.py theme-fish | source` à configuração. Não altera GTK/KDE nem o Starship de sessões existentes. Testes reais e sincronização remota ainda pendentes.

## Fase 4 · Tweaks

Todos os 14 ajustes agora possuem inspeção local individual (`tweak list`, `tweak inspect bbr`). `tweak apply bbr bbr` é prévia, acrescentar `--apply` exige confirmação, verifica algoritmo disponível e só permite Arch puro. `tweak apply power-profiles balanced --apply` verifica perfil e conflitos TLP/tuned em Arch/CachyOS. `tweak rollback bbr --apply` (ou power-profiles) verifica journal e alterações externas. Não escreve sysctl.conf nem habilita daemons. Demais tweaks continuam instalação de pacote existente ou diagnóstico/guia, sem migração de rede/boot ou ajuste de RAM automático; testes reais pendentes.

## Fase 5 · sincronização voluntária e integração Fish

`dotfiles-sync ~/dotfiles pull` ou `push` apresenta plano de sincronização do upstream existente; `--apply` exige confirmação SINCRONIZAR. Sem force, sem staging, sem commits automáticos, sem submódulos e sem expor URL/credenciais. Pull apenas fast-forward. Revise conteúdo de commits e destino antes de enviar. `theme-select` exporta as paletas em diretório isolado; `theme-hook enable --apply` instala gancho próprio do Fish, com seleção de Starship e cores ao iniciar sessão. `theme-hook disable --apply` remove apenas o arquivo gerenciado. Não altera configurações globais e não troca temas de sessões abertas. Ainda precisa de teste real de Fish, Starship, KDE/Rofi e serviços de usuário.

## Fase 6 · Gaming

Categoria Gaming com LSFG-VK (Qt6), Gamescope, MangoHud, GOverlay, ProtonUp-Qt, Lutris, Heroic e Vulkan Tools. O plano LSFG-VK seleciona um pacote estável disponível (`lsfg-vk`/`lsfg-vk-bin`) e inclui Qt6 Base/Declarative; fontes AUR só após opção explícita em Arch/CachyOS. TUI E > Gaming, A para autorizar AUR, R plano, X instalar. Omarchy usa somente seus repositórios nativos; Termux bloqueado. `python3 darfinos_indie.py install lsfg-vk --aur --apply`; `python3 darfinos_indie.py launch lsfg-vk --apply`; `python3 darfinos_indie.py gaming-health`. Requer Lossless Scaling no Steam, branch lsfg-vk. Steam Flatpak tem instalação de camada separada. Não redistribui DLL, não habilita camada global, não altera configuração ou drivers. Referências: https://lsfg-vk.dev/docs/installation/ e https://lsfg-vk.dev/docs/configuration/. A interface oficial é lsfg-vk-ui; verificação CLI da série v2. O desempenho e a compatibilidade gráfica dependem de hardware, drivers, jogo e versão instalada. Sem garantia de FPS. Catálogo TUI agora é lido uma vez por sessão; AUR é opt-in na própria interface.

## Revisão Gaming e desempenho

O atalho do Indie Hub ganha ações XDG para abrir Configurar LSFG-VK e o diagnóstico de jogos em terminal. Reinstale/atualize o atalho com `desktop --apply` para receber as ações; não muda menus de sessão. MCP expõe a décima ferramenta `darfinos_gaming_health`, somente leitura. `theme-fish` passa por caminho rápido sem parser de CLI ou leitura do catálogo, diminuindo trabalho por sessão Fish. CI offline agora também está configurado para pushes no branch V6 e executa smoke dos comandos de consulta. O smoke não valida geração de frames nem a GUI Qt6; esses testes requerem GPU, driver, sessão gráfica e licença Steam.

## Experiência TUI V6

65 etapas Bash e 84 entradas Indie receberam títulos e exemplos, mantendo IDs de execução. Busca sem acentos na TUI. Interface principal e catálogo Indie com botões clicáveis; clique no nome foca, caixa marca, duplo clique abre detalhes, roda navega. Clique em Instalar no Indie abre plano; execução exige X e confirmação local. Revisão principal continua com execução pelo teclado. Labs, leitor e lista de pacotes recebem navegação de mouse. Testes offline de metadados e geometria; terminal real, tmux, Termux e interação gráfica ainda precisam de validação.
