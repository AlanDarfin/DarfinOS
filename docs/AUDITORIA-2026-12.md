# Auditoria tripla de release — 2026-12-11

## Ciclo 1 — inventário GitHub

- Repositório e branch padrão confirmados: `AlanDarfin/DarfinOS`, `main`.
- Último commit de `main` antes da integração desta auditoria: `17ae4900d86a872f825f4bfedbf6311027a4bb3c` (qualificação Arch 1.0.0 RC).
- Última release publicada observada: `v1.0.0-rc380`, marcada como prerelease. A última versão estável continua `v0.1.0`.
- Oito PRs abertas foram inventariadas: #78, #71, #70, #60, #59, #58, #25 e #20. Não havia issues abertas no resultado da consulta.
- #78 era a frente atual de paridade Go, base `main`, 44 arquivos alterados e 126 commits no momento da consulta. #71 é o kit de homologação em VM descartável (beta) e tinha conflito/mergeability pendente. #70 e #25 são Termux/beta. #60 e #59 são PRs empilhadas sobre bases antigas; #58 e #20 não estavam prontas para merge direto. PRs históricas já integradas ou substituídas não devem ser reaplicadas por cima da main.
- A PR #78 foi integrada como merge commit `dc39fd180908c6012fd4b9574d0446de32e9c656`. O merge foi observado no GitHub durante a auditoria; não é atribuído a esta execução.

## Ciclo 2 — código, segurança e documentação

- Revisados os arquivos e testes centrais adicionados pela #78: Labs (parser HTTPS e 29 entradas), relatórios com comandos fixos/timeout/limite de saída, prévias de Workspace e SonicDE, catálogo de restauração restrito a allowlist e bloqueado para escrita, e rotas Go nativas de status/diagnóstico.
- A restauração seletiva de temas continua corretamente negada: ainda falta um fluxo completo Go de hash do estado atual, diff revisável, confirmação e recuperação transacional.
- Relatórios de sistema/manutenção e prévias são somente leitura; planos de Labs, Workspace e aparência não executam instalação ou mutação.
- Corrigida a inconsistência entre o guia de segurança e o guia de lançamento: homologação gráfica, VM, hardware, recuperação e plataformas fora do Arch ficam na trilha beta separada; não se afirma que foram concluídas nem que representam suporte estável.
- Documentada a condição real para a 1.0 estável: chave independente Ed25519, provisionamento confiável da chave pública, manifesto/pacote assinado e verificado, instalador versionado revisado e atualização/rollback validados. O instalador atual continua fixado na release `v0.1.0`.

## Ciclo 3 — CI e decisão de release

- Head da PR #78 consultado antes do merge: `e6e3d8e97283facc9c76e9c3aa4a55dfce1a6566`.
- Os 12 workflows de Pull Request associados a esse SHA concluíram com sucesso; os dois workflows de push consultados (Go frontend e Binary packages) também concluíram com sucesso.
- Após o merge, os 13 workflows de push consultados para `dc39fd180908c6012fd4b9574d0446de32e9c656` concluíram com sucesso, incluindo testes, Go, pacotes, laboratórios nativos e smoke Arch.
- O resultado cobre CI automatizada nos SHAs explicitados; não equivale à homologação manual beta nem valida um canal estável Ed25519 que ainda não foi provisionado.
- O workflow de publicação existente cria apenas `1.0.0-rcN` prereleases e não promove candidatos para estável.
- Decisão: não publicar uma release estável falsa/inverificável. Manter a linha RC até que o gate criptográfico e o instalador estável estejam preparados. O escopo estável permanece Arch Linux upstream x86_64; Termux e demais plataformas ficam beta.

## Evidências e ressalvas

Esta auditoria é um retrato do GitHub e dos workflows observados em 2026-12-11. Os resultados de CI pertencem aos SHAs explicitados, não automaticamente a commits posteriores. Nenhum teste gráfico, VM manual, rollback físico ou teste em hardware do usuário foi executado por esta auditoria.

Base original: `0ae213d` (PR #26). Base atual: `96b3ec0`. A auditoria de uso, Gruvbox, `--keys` e `--explain` estão integrados; testes offline da main aprovados. O smoke X11 do CI está aprovado na base atual; as PRs #20 e #25 continuam para reconciliação pontual (sem merge integral).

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
- Confirmar o smoke X11 na revisão final: o job do i3 Notebook passou no CI atual com as asserções OpenMono; a validação em monitor 720p físico continua pendente (Etapa 4 do [Roadmap 0.1.1](ROADMAP-0.1.1.md)).
- Cache de detecção com invalidação por ambiente e script, preset seguro, inventário Termux derivado da fonte, checksum do bootstrap, contagens automáticas e auditoria de telas menores.
- Validação em VMs Arch/CachyOS/Omarchy e Termux nativo.

## Compatibilidade e desempenho

- Preset `safe` aplica o perfil apropriado à distribuição, elimina riscos, avisos e dependências incompletas.
- TUI adia detecção de módulos até I; `--check-startup` preserva comportamento antigo. Cache da prévia por conteúdo; detecção recente apenas informativa e nunca usada para decidir pular instalação.
- Termux tem metadados compartilhados e consulta em lote aos pacotes instalados.
- Smoke X11 atualiza asserções para OpenMono e instala os arquivos verificados por SHA256 no contêiner.
