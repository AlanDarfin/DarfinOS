# Roadmap 0.1.1 · consolidação verificável

**Base:** `96b3ec0` · **Versão canônica:** [English](../ROADMAP-0.1.1.md)

Plano único de execução da 0.1.1: **terminar e validar** o que existe antes de ampliar o catálogo.

## Regras de escopo

- A 0.1.1 **não libera operações reais de pacotes no host**. libalpm continua experimental em frente separada.
- O núcleo de suporte da 1.0 é somente Arch Linux upstream (systemd + pacman).
- Homologação manual/gráfica e compatibilidade com CachyOS, Omarchy, Artix, outros derivados e Termux ficam em trilha beta separada; não bloqueiam nem ampliam o contrato de suporte Arch.
- CI comprova somente os testes automatizados descritos no workflow; nunca declarar homologação física sem evidência.
- PRs antigos (#20, #25) não são mesclados inteiros: apenas funções úteis são reconciliadas na base atual.
- Cada tarefa tem critério de aceite verificável.

Legenda: `[ ]` pendente · `[~]` parcial · `[x]` concluído.

## Etapa 0 · Documentação e base

- `[x]` **D1** Roadmap criado e linkado no índice.
- `[x]` **D2** Contagens coerentes: 65 etapas, 11 presets, 29 Labs; sem "64 stages"/"seven presets".
- `[x]` **D3** `docs/native-parity.md` com matriz vigente dos PRs #53–57 e histórico preservado.
- `[x]` **D4** `go-app.md`, `AUDITORIA-2026-12.md` e `VALIDACAO_VM.md` sem recursos antigos descritos como pendentes.
- `[x]` **D5** Índice de docs com todos os guias e versões pt-BR.
- `[x]` **D6** Suíte verde: `unittest discover` e `go test ./...`.

## Etapa 1 · Interface única Go

- `[x]` **G1** Monitor de instalação em Go com `STEP_*`, `PKG:*` e prompts; `STEP_ALREADY` preservado e eventos ao vivo ligados ao PTY.
- `[x]` **G2** PTY para prompts/sudo com teste de stdin/stdout, eventos em FD separado e detecção de senha.
- `[x]` **G3** Executor Go usa o PTY sem suspender a interface; ponte `apply` do bridge fechada e nenhum caminho normal abre a TUI curses.
- `[x]` **G4** Contrato único Go ↔ Python/Bash (`internal/install`) com teste dos três eventos.
- `[ ]` **G5** Instalador homologado em VM Arch limpa.

## Etapa 2 · Darsh e Workspace

- `[x]` **W1** Terminal embutido no Darsh via PTY do Go (rota `darsh-embedded` e tecla S no status).
- `[x]` **W2** Instalação/desinstalação do launcher com revisão, token e teste de launcher externo preservado.
- `[ ]` **W3** Histórico privado testado em ambiente real (o laboratório PTY cobre isolamento e `--no-history`).
- `[x]` **W4** FZF/Zoxide e Starship opcionais com guardas `command -v` e timeout no perfil Darsh.
- `[x]` **W5** Workspace em Go; Git somente leitura e escrita controlada de notas em diretório allowlisted (`darfinos workspace note ... --apply`), sem sobrescrever arquivos.
- `[x]` **W6** Arte adaptativa no dashboard: Chafa real, fallback ASCII, limites de saída e status do backend cobertos por testes.
- `[x]` **W7** Browsh opcional no Workspace: launcher desktop, Firefox detectado, URL HTTP(S) validada e instalação AUR/manual separada.
- `[x]` **W8** Atalho `darfinos update` e melhorias no Darsh: `dweb` com validação estrita, helpers, diagnóstico de ferramentas e autocompletar Bash/Fish/Zsh.

## Etapa 3 · Perfis portáteis

- `[x]` **P1** Esquema v2 com pacotes, serviços/init, desktop, arquivos, preferências e pré-requisitos por distro.
- `[x]` **P2** Import/export de planos completos com diff legível; `darfinos native portable-plan PERFIL` gera plano efetivo somente leitura.
- `[x]` **P3** Aplicação transacional e desfazer dos arquivos gerenciados nos três perfis nativos revisados; pacotes/serviços permanecem fora do executor padrão.
- `[~]` **P4** Matriz automatizada valida os oito presets em Arch/systemd e rejeita alvos incompatíveis; homologação manual em VM ainda pendente.

## Etapa 4 · Homologação beta e capacidades independentes (fora do suporte de plataforma 1.0)

- `[ ]` **V1** VM Arch · validação manual beta · `[ ]` **V2** CachyOS/Omarchy beta · `[ ]` **V3** Artix/init alternativo, pesquisa beta
- `[ ]` **V4** Android ARM64 físico, Termux:X11 e PRoot · beta · `[ ]` **V5** Notebook 720p em monitor real · beta
- `[ ]` **V6** Canal de atualização Ed25519 · capacidade separada, com chave independente e testes reais de instalação/rollback.

## Etapa 5 · Motor transacional (fora da 0.1.1)

`[ ]` **T1** worker produtivo · `[ ]` **T2** Polkit real · `[ ]` **T3** commit libalpm · `[ ]` **T4** cancelamento e recuperação · `[ ]` **T5** auditoria de segurança.

## Dependências

```text
Etapa 0 → Etapa 1 → {Etapa 2, Etapa 3, Etapa 4} → Etapa 5 (separada)
```

## Definição de pronto

Os gates automatizados do núcleo Arch descritos em `docs/LANCAMENTO.md` devem passar no commit candidato; tarefas pendentes deste roadmap mantêm seu próprio status. Etapa 4 permanece beta e não é gate da release Arch 1.0; testes Go e Python verdes; nenhuma operação privilegiada habilitada por padrão; documentação e changelogs coerentes; candidato gerado somente depois disso.

## Mudança de política: sudo opt-in experimental

A pedido do mantenedor, a 0.1.1 passa a ter rota privilegiada **experimental**, separada do motor libalpm/Polkit:

```bash
DARFINOS_ALLOW_SUDO=1 darfinos packages sudo-plan install git curl
DARFINOS_ALLOW_SUDO=1 darfinos packages sudo-apply install git curl
```

- `[x]` Desligada por padrão; exige `DARFINOS_ALLOW_SUDO=1` e confirmação digitada `EXECUTAR`.
- `[x]` Prévia do argv exato, sem `-y`/`--noconfirm`/`--nodeps`/`--force` e sem remoção recursiva.
- `[x]` Autenticação no prompt nativo do sudo via PTY; nenhuma senha é lida, gravada ou enviada pelo Go.
- `[x]` Avisos de risco e recuperação na CLI e em `docs/SEGURANCA.md` (EN/PT).
- `[ ]` Homologação em VM descartável — obrigatória antes de uso em máquina principal (Etapa 4).

A rota padrão continua somente leitura; os laboratórios DF/libalpm seguem experimentais.

Referências: [Auditoria](../AUDITORIA-2026-12.md) · [Paridade](../native-parity.md) · [Transações](../transactions.md) · [VM](VALIDACAO_VM.md).
