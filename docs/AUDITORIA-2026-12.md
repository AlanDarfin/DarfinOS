# DarfinOS — estabilização de dezembro

Base: `0ae213d` (PR #26). A auditoria de uso, Gruvbox, `--keys` e `--explain` já estavam integrados; testes offline da main aprovados. A integração X11 ainda falhou e as PRs #20 e #25 estavam abertas.

## Mudanças deste lote

- Redutor único de eventos de instalação para painel e replay: inclui STEP_ALREADY e PKG.
- Escolhas de prompt respeitam opções e padrão; CIDR permanece sujeito à validação do Bash. Cancelamento mantém aviso de espera; T abre o terminal integral.
- Bloqueio de teclas destrutivas/seleção em terminais menores que 54x16; inspeção `?`, F1 ajuda, rolagem e quebra de linhas, diagnóstico J.
- Atualização de fonte mantém seleção, perfil, flags e busca; vínculo de retomada só é preservado se SHA não mudar.
- Retomada usa dependências efetivas e rejeita incompatibilidades; comando bloqueado em distribuição não suportada. Plano externo continua hipotético, auditoria informa bloqueios e etapas executáveis.
- Nome sugerido de perfil válido, exclusão e seleção ampla de risco confirmadas por texto.
- Manifesto tolera presets incompatíveis e relata erro por preset; opção de distribuição valida arquivo.
- Dry-run e risco visíveis; CI compila Python adicional e amplia ShellCheck; documentação Termux corrigida.

## Segurança e validação

Auditoria de uso permanece somente leitura; não executar remoções automaticamente. Os testes novos simulam protocolo, seleção, escolhas e compatibilidade. Não foi realizada instalação, remoção de pacotes ou teste em máquina do usuário. A PR deve passar CI antes de integrar.

## Pendências

- Comparar e integrar PRs #20 e #25 sem regredir o código recuperado; teste real Android.
- Corrigir smoke X11 (falha no job i3 Notebook; identificar asserção exata antes de modificar fixtures).
- Cache de detecção com invalidação por ambiente e script, preset seguro, inventário Termux derivado da fonte, checksum do bootstrap, contagens automáticas e auditoria de telas menores.
- Validação em VMs Arch/CachyOS/Omarchy e Termux nativo.

## Compatibilidade e desempenho

- Preset `safe` aplica o perfil apropriado à distribuição, elimina riscos, avisos e dependências incompletas.
- TUI adia detecção de módulos até I; `--check-startup` preserva comportamento antigo. Cache da prévia por conteúdo; detecção recente apenas informativa e nunca usada para decidir pular instalação.
- Termux tem metadados compartilhados e consulta em lote aos pacotes instalados.
- Smoke X11 atualiza asserções para OpenMono e instala os arquivos verificados por SHA256 no contêiner.
