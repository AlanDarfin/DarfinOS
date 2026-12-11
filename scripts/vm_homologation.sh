#!/usr/bin/env bash
# DarfinOS · kit de homologação em VM descartável (SOMENTE LEITURA + testes offline).
# Não instala pacotes, não muda serviços, não altera HOME real. Requer snapshot.
set -uo pipefail

OUT="${1:-homologation-results}"
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 1

if (( EUID == 0 )); then
  echo "Não execute a homologação como root. Use uma conta comum na VM descartável." >&2
  exit 2
fi

cat <<'BANNER'
DarfinOS · homologação em VM descartável
=======================================
1) Confirme que você está numa VM/sessão descartável COM SNAPSHOT.
2) Confirme que este checkout está no commit a ser homologado.
3) Rode como usuário comum. Este kit não pede sudo nem instala nada.

As verificações são locais; a suíte Go será executada sem acesso à rede.
BANNER

mkdir -p "$OUT"
LOG="$OUT/homologation-$(date +%Y%m%d-%H%M%S).log"
FAILURES=0
run() {
  local name="$1"; shift
  local -a pipeline_status
  local rc=0
  echo
  echo "=== $name ==="
  {
    echo "=== $name ==="
    printf '+'
    printf ' %q' "$@"
    echo
  } >> "$LOG"
  "$@" 2>&1 | tee -a "$LOG"
  pipeline_status=("${PIPESTATUS[@]}")
  if (( pipeline_status[0] != 0 || pipeline_status[1] != 0 )); then
    rc="${pipeline_status[0]}"
    (( rc == 0 )) && rc="${pipeline_status[1]}"
    ((FAILURES += 1))
    echo "FALHOU: $name (rc=$rc)" | tee -a "$LOG"
  else
    echo "OK: $name" | tee -a "$LOG"
  fi
  return 0
}

cat <<'BANNER'
DarfinOS · homologação em VM descartável
=======================================
1) Confirme que você está numa VM/sessão descartável COM SNAPSHOT.
2. Confirme que este checkout está no commit a ser homologado.
3. Rode como usuário comum. Este kit não pede sudo nem instala nada.

As verificações abaixo são somente leitura/offline. Evidências gravadas em arquivo.
BANNER

if [[ "${DARFINOS_VM_DISPOSABLE:-}" != "1" ]]; then
  read -rp "Digite DESCARTAVEL para confirmar VM disposable com snapshot: " answer
  [[ "${answer,,}" == "descartavel" || "${answer,,}" == "descartável" ]] || { echo "Cancelado."; exit 2; }
fi

echo "commit: $(git rev-parse HEAD 2>/dev/null || echo 'sem git')" | tee -a "$LOG"
echo "distro:" | tee -a "$LOG"
if [[ -r /etc/os-release ]]; then (. /etc/os-release; echo "ID=${ID:-?} PRETTY=${PRETTY_NAME:-?}") | tee -a "$LOG"; fi
echo "init: $(ps -p 1 -o comm= 2>/dev/null | tr -d ' ' || echo '?')" | tee -a "$LOG"

# --- testes offline + verificação ---
run "bash syntax" bash -n DarfinOSInstallScript.sh
run "bash syntax install" bash -n install.sh
run "python tests" python3 -m unittest discover -s tests
if command -v go >/dev/null; then
  run "go tests (offline)" env GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local bash -c 'cd go-app && go test ./...'
fi

DARFINOS="${DARFINOS:-}"
if [[ -z "$DARFINOS" ]]; then
  if [[ -x "$ROOT/darfinos" ]]; then DARFINOS="$ROOT/darfinos";
  elif command -v darfinos >/dev/null; then DARFINOS=darfinos; fi
fi
if [[ -n "$DARFINOS" ]]; then
  run "tui doctor" env "DARFINOS_ROOT=$ROOT" python3 DarfinOSInstallScript-TUI.py --doctor
  run "module checks" bash DarfinOSInstallScript.sh --check-modules
  run "plan minimal" python3 DarfinOSInstallScript-TUI.py --plan --preset minimal
  if [[ "$DARFINOS" == *darfinos* ]]; then
    run "portable list" env "DARFINOS_ROOT=$ROOT" "$DARFINOS" native portable-list
    for p in minimal desktop i3 retro workstation gaming full safe; do
      run "portable plan $p" env "DARFINOS_ROOT=$ROOT" "$DARFINOS" native portable-plan "$p"
    done
  fi
else
  echo "darfinos/darfinos binary não encontrado; pule testes do app." | tee -a "$LOG"
fi

cat <<'CHECKLIST'

=== Checklist manual (Etapa 4) ===
[ ] V1 VM Arch limpa: preset minimal revisado e aplicado? logs salvos?
[ ] V1 app Go: eventos STEP_* PKG_* PROMPT_*, STEP_ALREADY, X+Enter com confirmação?
[ ] V1 prompts/sudo nativos, Ctrl+C, retomada e desfazer verificados?
[ ] V2 CachyOS + Omarchy: política, nada nativo sobrescrito?
[ ] V3 Artix: init detectado (OpenRC/Runit/s6/dinit), serviços preservados?
[ ] V4 Android ARM64 + Termux:X11 em aparelho real (não build cruzado)?
[ ] V5 i3 Notebook em monitor 720p: escala, brilho, suspensão, notificações, bandeja, GTK/Qt/Flatpak?
[ ] V6 canal estável Ed25519: chave independente, instalação/atualização/rollback reais?

=== Perfis portáveis (P4/Etapa 3) ===
[ ] native portable-plan <perfil> schema 2, alvo por distro, prerequisites_met, diff, executable=false
[ ] export/import round-trip + rejeição de adulteração
[ ] aplicação transacional de arquivos gerenciados + undo + parcial reportado
[ ] pacotes/serviços NÃO implícitos; rota sudo exige DARFINOS_ALLOW_SUDO=1 + EXECUTAR + riscos
CHECKLIST

echo
echo "Log salvo em: $LOG"
echo "Falhas: $FAILURES"
echo "Registre a evidência em docs/VALIDACAO_VM.md / docs/ROADMAP-0.1.1.md só com teste real."
if (( FAILURES > 0 )); then
  exit 1
fi
