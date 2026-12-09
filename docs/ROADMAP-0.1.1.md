# Roadmap 0.1.1 · consolidação verificável

**Base:** `96b3ec0` · **Atualizado em:** 2026-12-06

Este é o plano único de execução da 0.1.1. Ele prioriza **terminar e validar** o que já existe em vez de ampliar o catálogo de funcionalidades.

## Regras de escopo

- A 0.1.1 **não libera operações reais de pacotes no host**. Instalação/remoção privilegiada com libalpm continua experimental e em frente separada (Etapa 5).
- O núcleo de suporte da 1.0 é somente Arch Linux upstream (systemd + pacman).
- Homologação manual/gráfica e compatibilidade com CachyOS, Omarchy, Artix, outros derivados e Termux ficam em trilha beta separada; não bloqueiam nem ampliam o contrato de suporte Arch.
- CI comprova somente os testes automatizados descritos no workflow; nunca declarar homologação física sem evidência.
- Nenhuma branch antiga (PR #20, PR #25) é mesclada integralmente: funções úteis são reconciliadas uma a uma na base atual.
- Cada tarefa abaixo tem critério de aceite verificável por comando, teste ou evidência documentada.

Legenda: `[ ]` pendente · `[~]` parcial · `[x]` concluído nesta rodada.

---

## Etapa 0 · Documentação e base de execução

| ID | Tarefa | Critério de aceite | Depende |
| --- | --- | --- | --- |
| D1 | `[x]` Criar este roadmap com tarefas, aceite e dependências | Arquivo versionado e linkado no índice de docs | — |
| D2 | `[x]` Corrigir contagens e afirmações obsoletas | `README`, `docs/README`, `docs/TESTES`, `docs/TUI_V5`, guias pt-BR e `CHANGELOG` refletem 65 etapas, 11 presets e 29 Labs; `grep` não encontra "64 stages", "seven presets" ou "Six built-in" | D1 |
| D3 | `[x]` Atualizar `docs/native-parity.md` para depois dos PRs #53–57 | Matriz distingue implementado, preview e pendente; referências a PR #34/#20/#25 marcadas como histórico | D1 |
| D4 | `[x]` Atualizar `docs/go-app.md`, `docs/AUDITORIA-2026-12.md` e `docs/VALIDACAO_VM.md` | Texto não descreve recursos já integrados como pendentes; status do smoke X11 reflete o CI atual sem afirmar teste em hardware | D3 |
| D5 | `[x]` Indexar `DISTRIBUTIONS.md`, `OPENMONO.md`, `TERMUX.md`, `ROADMAP-0.1.1.md` e criar equivalentes pt-BR | `docs/README.md` e `docs/pt-BR/README.md` linkam todos os guias | D1 |
| D6 | `[x]` Suíte offline verde | `python3 -m unittest discover -s tests` → OK; `cd go-app && go test ./...` → OK | — |

## Etapa 1 · Interface única e monitor de instalação

| ID | Tarefa | Critério de aceite | Depende |
| --- | --- | --- | --- |
| G1 | `[x]` Completar monitor de instalação em Go | Eventos `STEP_*`, `PKG:*` e prompts são exibidos no frontend Go sem perder `STEP_ALREADY` | D6 |
| G2 | `[x]` Camada PTY para prompts/sudo | `go test` cobre stdin/stdout, sinais e autenticação interativa; nenhum prompt é lido de stream de download | G1 |
| G3 | `[x]` Executar módulos antigos sem suspender a UI | Nenhum caminho normal de instalação chama `curses.wrapper`; `tea.ExecProcess` não é usado para execução contínua | G1, G2 |
| G4 | `[x]` Consolidar contrato Go ↔ Python/Bash | `go-app/internal/suite/runner.go` e backends usam o mesmo protocolo de eventos; teste de contrato cobre os três tipos de evento | G1 |
| G5 | `[ ]` Homologar instalador atual | Checklist `VALIDACAO_VM.md` preenchido com evidência de VM Arch limpa | G3, G4 |

## Etapa 2 · Darsh e Workspace

| ID | Tarefa | Critério de aceite | Depende |
| --- | --- | --- | --- |
| W1 | `[x]` Terminal embutido no Darsh | Darsh abre terminal próprio, sem depender de sessão Bash externa; teste de integração cobre entrada/saída | G5 |
| W2 | `[x]` Instalação e desinstalação do Darsh homologadas | Comandos documentados, reversíveis e com teste offline | G5 |
| W3 | `[ ]` Histórico privado em ambiente real | Teste em máquina real confirma isolamento e não exportação de histórico | W1 |
| W4 | `[x]` FZF/Zoxide com fallback validado | Inicialização funciona com e sem as ferramentas; fallback não trava o shell | W1 |
| W5 | `[x]` Workspace em Go + Obsidian/Git seguros | Operações de escrita do Obsidian exigem confirmação; Git permanece somente leitura | G5 |
| W6 | `[x]` Arte adaptativa do dashboard | Chafa real validado no CI; fallback ASCII, limites de saída, tamanho mínimo e status do backend cobertos por testes | W1 |
| W7 | `[x]` Browsh opcional no Workspace | Launcher desktop com Firefox detectado, URL HTTP(S) validada e argumentos fixos; instalação AUR/manual não executada pela suíte | W5 |
| W8 | `[x]` Atalho do atualizador e comandos Darsh | `darfinos update` normaliza para install autenticado; `dweb` rejeita esquemas não web/credenciais; helpers e completions cobertos por CI | W1 |

## Etapa 3 · Perfis portáteis completos

| ID | Tarefa | Critério de aceite | Depende |
| --- | --- | --- | --- |
| P1 | `[x]` Esquema de perfil de máquina | JSON versionado cobre pacotes, dependências, serviços/init, desktop, arquivos, preferências e pré-requisitos por distro | D2 |
| P2 | `[x]` Import/export de planos completos | Diff legível antes de aplicar; perfis atuais continuam importáveis | P1 |
| P3 | `[x]` Aplicação e reversão transacionais de preset | Prévia → confirmação → aplicação → desfazer dos arquivos gerenciados nos três perfis nativos revisados; pacotes/serviços fora do executor padrão | P1, P2 |
| P4 | `[~]` Homologação dos presets minimal/desktop/i3/retro/workstation/gaming/full/safe | Matriz automatizada verifica plano Arch/systemd, pré-requisitos e bloqueio de execução; homologação manual em VM ainda pendente | G5, P3 |

## Etapa 4 · Homologação beta e capacidades independentes (fora do suporte de plataforma 1.0)

| ID | Tarefa | Critério de aceite | Depende |
| --- | --- | --- | --- |
| V1 | `[ ]` VM Arch limpa · validação manual beta | Evidência opcional em `VALIDACAO_VM.md` | G5 |
| V2 | `[ ]` CachyOS e Omarchy · compatibilidade beta | Preservação de ferramentas nativas; sem promessa de suporte | V1 |
| V3 | `[ ]` Artix (OpenRC/Runit/s6/dinit) e serviços | Detecção de init e preservação de serviços testadas | V1 |
| V4 | `[ ]` Android ARM64 físico + Termux:X11 · beta | Entrada, DPI, GPU e rootfs PRoot validados; não apenas build cruzado | W1 |
| V5 | `[ ]` i3 Notebook em monitor 720p físico · beta | Escala, brilho, suspensão, notificações, bandeja e GTK/Qt/Flatpak verificados | V1 |
| V6 | `[ ]` Canal de atualização Ed25519 · capacidade separada | Chave provisionada por canal independente; instalação, atualização e rollback revisados | — |

## Etapa 5 · Motor transacional (experimental, fora da 0.1.1)

| ID | Tarefa | Critério de aceite | Depende |
| --- | --- | --- | --- |
| T1 | `[ ]` Worker produtivo conectado ao app | Selo de "experimental" removido somente após homologação | V1 |
| T2 | `[ ]` Polkit real em sessão gráfica | Autenticação confirmada sem prompts manuais inseguros | T1 |
| T3 | `[ ]` Preparo e commit na mesma sessão libalpm | Lock global, assinaturas e políticas do Pacman respeitadas | T1 |
| T4 | `[ ]` Cancelamento seguro e recuperação de transação | Journal cobre commit interrompido; testes de falha injetada | T3 |
| T5 | `[ ]` Auditoria de segurança independente | Relatório revisado antes de qualquer liberação produtiva | T2–T4 |

---

## Dependências entre etapas

```text
Etapa 0 (docs + CI verde)
   └── Etapa 1 (interface única Go)
         ├── Etapa 2 (Darsh/Workspace)
         ├── Etapa 3 (perfis portáteis)
         └── Etapa 4 (homologação)
               └── Etapa 5 (motor transacional — separado)
```

## Definição de pronto da 0.1.1

- [ ] Etapas 0–3 concluídas para o núcleo Arch.
- [ ] Etapa 4 permanece beta e não é gate da release Arch 1.0.
- [ ] `go test ./...` e `unittest discover` verdes no commit final.
- [ ] Nenhuma operação privilegiada de pacotes habilitada por padrão.
- [ ] Documentação e changelogs consistentes com o código.
- [ ] Release candidato gerado somente após os itens acima.

## Mudança de política: sudo opt-in experimental

A pedido do mantenedor, a 0.1.1 passa a ter uma rota privilegiada **experimental**, separada do motor libalpm/Polkit:

```bash
DARFINOS_ALLOW_SUDO=1 darfinos packages sudo-plan install git curl
DARFINOS_ALLOW_SUDO=1 darfinos packages sudo-apply install git curl
```

- `[x]` Desligada por padrão; exige `DARFINOS_ALLOW_SUDO=1` e confirmação digitada `EXECUTAR`.
- `[x]` Prévia do argv exato, sem `-y`/`--noconfirm`/`--nodeps`/`--force` e sem remoção recursiva.
- `[x]` Autenticação no prompt nativo do sudo via PTY; nenhuma senha é lida, gravada ou enviada pelo Go.
- `[x]` Avisos de risco e recuperação no CLI e em `docs/SEGURANCA.md` (EN/PT).
- `[ ]` Homologação em VM descartável — obrigatória antes de qualquer uso em máquina principal (Etapa 4).

A rota padrão continua somente leitura e os laboratórios DF/libalpm permanecem experimentais.

## Referências

- [Auditoria de dezembro](AUDITORIA-2026-12.md)
- [Matriz de paridade nativa](native-parity.md)
- [Transações experimentais](transactions.md)
- [Checklist de VM](VALIDACAO_VM.md)
- [Homologação do helper](system-helper-homologation.md)
