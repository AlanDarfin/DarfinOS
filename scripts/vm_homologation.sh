#!/usr/bin/env bash
# DarfinOS · kit beta de homologação em VM descartável (SOMENTE LEITURA + testes offline).
# Não instala pacotes, não muda serviços, não altera o HOME real. Requer snapshot.
set -uo pipefail

OUT="${1:-homologation-results}"
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 1

if (( EUID == 0 )); then
  echo "Não execute a homologação como root. Use uma conta comum na VM descartável." >&2
  exit 2
fi
if [[ -L "$OUT" ]]; then
  echo "A pasta de evidências não pode ser um link simbólico." >&2
  exit 2
fi

cat <<'BANNER'
DarfinOS · homologação beta em VM descartável
=============================================
1) Confirme que está numa VM/sessão descartável COM SNAPSHOT.
2) Confirme que este checkout está no commit a ser homologado.
3) Rode como usuário comum. Este kit não pede sudo nem instala nada.

As verificações são locais; a suíte Go será executada sem acesso à rede.
BANNER

if [[ "${DARFINOS_VM_DISPOSABLE:-}" != "1" ]]; then
  read -rp "Digite DESCARTAVEL para confirmar VM disposable com snapshot: " answer
  [[ "${answer,,}" == "descartavel" || "${answer,,}" == "descartável" ]] || { echo "Cancelado."; exit 2; }
fi

mkdir -p -- "$OUT" || { echo "Não foi possível criar a pasta de evidências: $OUT" >&2; exit 2; }
LOG="$OUT/homologation-$(date +%Y%m%d-%H%M%S).log"
FAILURES=0
SKIPPED=0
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

echo "commit: $(git rev-parse HEAD 2>/dev/null || echo 'sem git')" | tee -a "$LOG"
echo "distro:" | tee -a "$LOG"
if [[ -r /etc/os-release ]]; then (. /etc/os-release; echo "ID=${ID:-?} PRETTY=${PRETTY_NAME:-?}") | tee -a "$LOG"; fi
echo "init: $(ps -p 1 -o comm= 2>/dev/null | tr -d ' ' || echo '?')" | tee -a "$LOG"

# --- testes offline + verificações somente leitura ---
run "homologation script syntax" bash -n scripts/vm_homologation.sh
run "bash syntax" bash -n DarfinOSInstallScript.sh
run "bash syntax install" bash -n install.sh
run "python tests" python3 -m unittest discover -s tests
if command -v go >/dev/null; then
  run "go tests (offline)" env GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local bash -c 'cd go-app && go test ./...'
else
  ((SKIPPED += 1))
  echo "PULADO: Go não está instalado nesta VM." | tee -a "$LOG"
fi

DARFINOS="${DARFINOS:-}"
if [[ -z "$DARFINOS" ]]; then
  if [[ -x "$ROOT/darfinos" ]]; then DARFINOS="$ROOT/darfinos"
  elif command -v darfinos >/dev/null; then DARFINOS=darfinos
  fi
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
  ((SKIPPED += 1))
  echo "PULADO: binário darfinos não encontrado; testes do app não foram executados." | tee -a "$LOG"
fi

cat <<'CHECKLIST'

=== Checklist manual beta ===
[ ] Arch VM limpa: preset minimal revisado e aplicado; logs salvos.
[ ] App Go: eventos STEP_*, PKG_*, PROMPT_*, STEP_ALREADY e confirmações verificados.
[ ] Prompts/sudo nativos, Ctrl+C, retomada e recuperação verificados.
[ ] CachyOS/Omarchy: política beta e componentes nativos preservados.
[ ] Artix: init detectado (OpenRC/Runit/s6/dinit) e serviços preservados.
[ ] Android ARM64 + Termux:X11 testados em aparelho real, não apenas build cruzado.
[ ] i3 Notebook 720p: escala, brilho, suspensão, notificações, bandeja e GTK/Qt/Flatpak.
[ ] Canal estável Ed25519: chave independente, instalação/atualização/rollback reais.

=== Perfis portáveis (P4) ===
[ ] native portable-plan <perfil>: schema 2, alvo, pré-requisitos, diff e executable=false.
[ ] export/import round-trip e rejeição de adulteração.
[ ] aplicação transacional de arquivos gerenciados, undo e falha parcial reportada.
[ ] pacotes/serviços não implícitos; sudo exige DARFINOS_ALLOW_SUDO=1 + EXECUTAR.
CHECKLIST

echo
echo "Log salvo em: $LOG"
echo "Falhas: $FAILURES"
echo "Verificações puladas: $SKIPPED"
echo "Registre evidências em docs/VALIDACAO_VM.md somente após execução real."
if (( FAILURES > 0 )); then
  exit 1
fi
