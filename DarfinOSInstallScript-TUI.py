#!/usr/bin/env python3
"""DarfinOS TUI+ — frontend curses sem dependências externas.

A lógica de instalação permanece no DarfinOSInstallScript.sh oficial.
Use --help para opções, --keys para atalhos e ? na interface para ajuda.
"""
from __future__ import annotations

import argparse
import bisect
import collections
import curses
import difflib
import functools
import hashlib
import json
import locale
import os
import pty
import re
import select
import shlex
import shutil
import signal
import subprocess
import sys
import tempfile
import termios
import textwrap
import time
import urllib.request
from dataclasses import dataclass, field
from datetime import datetime, timezone
from pathlib import Path

import darfinos_control as control

# ----------------------------------------------------------------------
# Constantes, versão e ajuda compartilhada (CLI e TUI usam o mesmo texto).
# ----------------------------------------------------------------------
NAME = "DarfinOSInstallScript.sh"
RAW = "https://raw.githubusercontent.com/AlanDarfin/DarfinOS/main/" + NAME
CACHE = Path.home() / ".cache/darfinos-tui"
CONFIG = Path.home() / ".config/darfinos-tui"
LOCAL = Path(__file__).resolve().parent / NAME
C = {"pink": 1, "green": 2, "red": 3, "yellow": 4, "muted": 5, "blue": 6}
HISTORY = CACHE / 'history.json'
PROFILE_DIR = CONFIG / 'profiles'
LOG_DIR = Path.home() / '.local/state/darfinos-tui/logs'
MAX_DOWNLOAD = 2_000_000
RUN_DIR = Path.home() / '.local/state/darfinos-tui/runs'
PRESETS = {
    'termux': ('Termux · fonte, tema, Fish, Starship e CLI', ('fonts', 'cli_tools', 'shells', 'terminal_extras')),
    'cachyos': ('CachyOS · preserva otimizações e desktop', ('base', 'aur_helper', 'fonts', 'cli_tools', 'dev_tools', 'flatpak', 'gaming', 'maintenance')),
    'omarchy': ('Omarchy · complementos Hyprland/Wayland', ('fonts', 'cli_tools', 'dev_tools', 'maintenance')),
    'minimal': ('Base, mirrors, upgrade e ferramentas essenciais', ('pacman_conf', 'mirrors', 'sysupgrade', 'base', 'aur_helper', 'fonts', 'hardware', 'cli_tools', 'maintenance')),
    'desktop': ('SonicDE/XLibre com repositórios gráficos e apps', ('pacman_conf', 'mirrors', 'repo_xlibre', 'repo_sonicde', 'sysupgrade', 'base', 'aur_helper', 'fonts', 'hardware', 'xlibre', 'sonicde', 'desktop_extras', 'bluetooth', 'icons', 'cli_tools', 'shells', 'flatpak', 'apps', 'maintenance')),
    'i3': ('i3 + XLibre, sem SonicDE nem repositório SonicDE', ('pacman_conf', 'mirrors', 'repo_xlibre', 'sysupgrade', 'base', 'aur_helper', 'fonts', 'hardware', 'xlibre', 'i3', 'icons', 'cli_tools', 'maintenance')),
    'retro': ('Xfce + Chicago95 (temas copiados para o HOME)', ('base', 'xfce', 'lab_chicago95')),
    'workstation': ('Window Maker + chezmoi, estilo Workstation 1995', ('base', 'lab_windowmaker', 'lab_chezmoi')),
    'gaming': ('Desktop + Steam/Wine e utilitários de jogo', ('pacman_conf', 'mirrors', 'repo_xlibre', 'repo_sonicde', 'sysupgrade', 'base', 'aur_helper', 'fonts', 'hardware', 'xlibre', 'sonicde', 'desktop_extras', 'bluetooth', 'icons', 'cli_tools', 'flatpak', 'gaming', 'maintenance')),
    'safe': ('Seleção conservadora sem etapas de alto impacto ou avisos', tuple()),
    'full': ('Todas as etapas convencionais; Labs fora; inclui Bedrock', tuple()),
}
CURRENT_SCRIPT = LOCAL
RISK_STEPS = frozenset({'bedrock', 'cleanup', 'firewall', 'lab_chicago95', 'xfce',
                        'repo_cachyos', 'repo_xlibre', 'repo_sonicde', 'xlibre',
                        'sonicde', 'terminal_extras'})
ANSI_ESCAPE = re.compile(r'\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07]*(?:\x07|\x1b\\))')
__version__ = '6.0.0-dev'
KEY_HELP = """ATALHOS DA TUI · V6

NAVEGAÇÃO E SELEÇÃO
  Mouse      clique no nome para focar; caixa para marcar; duplo clique detalhes
             roda para navegar; botões inferiores clicáveis
  ↑↓ / j k   mover entre etapas
  PgUp/PgDn  pular uma página          Home/End  início/fim
  Espaço     marcar ou desmarcar a etapa atual
  G          marcar/desmarcar o grupo atual
  A / N      marcar todas / limpar seleção
  /          buscar (nome, descrição, grupo, detalhe)
  F          mostrar apenas selecionadas
  ]          mostrar/ocultar etapas incompatíveis
  Tab        alternar categoria
  Esc        voltar/sair do instalador
  D          incluir dependências conhecidas
  ?          Inspeção completa da etapa (F1: ajuda)
  J          Diagnóstico da fonte e compatibilidade
  E          Catálogo V6 Indie Workstation
  S          Arch Suite · desktops, sistema, Artix e Termux

SEGURANÇA E PLANO
  I          checar módulos já instalados
  X          forçar reinstalação das etapas marcadas
  Y          alternar modo automático (-y)
  R / Enter  revisar o plano antes de executar
  O          presets oficiais          P  perfis salvos
  V          auditoria de pacotes      B  aplicativos
  M          manutenção local          C  central de controle
  K          auditoria de uso (sem remover nada)
  W          oficina de temas          T  Topgrade
  L          catálogo Labs             Z  retomar execução
  H          histórico local           U  atualizar fonte
  Q          sair

DURANTE A INSTALAÇÃO
  ↑↓         rolar o log               L  painel/log completo
  T          terminal interativo (Ctrl+] volta ao painel)
  Ctrl+C     interromper o grupo inteiro de processos

REGRAS IMPORTANTES
  · Abrir a TUI não instala nada: a execução exige revisão e confirmação.
  · A prévia de pacotes é parcial; variáveis e condicionais não são resolvidos.
  · Labs exige confirmação interativa mesmo com -y ativo.
  · Estados partial/unknown nunca autorizam pular uma etapa automaticamente.
"""

# ----------------------------------------------------------------------
# LEITURA DO INSTALADOR, CATÁLOGOS E PRESETS
# ----------------------------------------------------------------------
@dataclass
class Step:
    name: str
    desc: str
    group: str
    deps: list[str] = field(default_factory=list)
    detail: str = ''

STEP_PRESENTATION = {
  "pacman_conf": [
    "Gerenciador de pacotes",
    "Downloads paralelos, cores e multilib; mantém backup.",
    "Instalar bibliotecas 32 bits para Steam."
  ],
  "mirrors": [
    "Servidores de download",
    "Seleciona mirrors brasileiros e prepara renovação periódica.",
    "Reduzir a demora dos downloads do pacman."
  ],
  "repo_cachyos": [
    "Repositórios CachyOS",
    "Fontes opcionais de pacotes otimizados.",
    "Consultar versões otimizadas no Arch compatível."
  ],
  "repo_xlibre": [
    "Repositório XLibre",
    "Registra fonte e chave do servidor gráfico.",
    "Preparar uma sessão X11 com XLibre."
  ],
  "repo_sonicde": [
    "Repositório SonicDE",
    "Registra a fonte assinada do desktop.",
    "Disponibilizar pacotes do SonicDE."
  ],
  "repo_chaotic": [
    "Chaotic-AUR",
    "Adiciona binários comunitários pré-compilados.",
    "Evitar compilar certos pacotes AUR localmente."
  ],
  "sysupgrade": [
    "Atualização do sistema",
    "Atualiza o conjunto de pacotes Arch em uma transação completa.",
    "Manter kernel e bibliotecas sincronizados."
  ],
  "base": [
    "Essenciais do sistema",
    "Utilitários básicos de administração e recuperação.",
    "Diagnosticar problemas e trabalhar com arquivos."
  ],
  "aur_helper": [
    "Pacotes comunitários · AUR",
    "Prepara paru ou yay; receitas exigem revisão.",
    "Pesquisar um aplicativo fora dos repositórios oficiais."
  ],
  "fonts": [
    "Fontes e tipografia",
    "OpenMono, Nerd Fonts e alternativas.",
    "Exibir símbolos do Starship corretamente."
  ],
  "hardware": [
    "Drivers, CPU e memória",
    "Microcode, drivers e zram conforme o hardware.",
    "Preparar vídeo e swap comprimida em notebook."
  ],
  "xlibre": [
    "Servidor gráfico XLibre",
    "Substitui componentes X.Org quando selecionado.",
    "Experimentar XLibre após preparar recuperação."
  ],
  "sonicde": [
    "Desktop SonicDE",
    "Ambiente KDE alternativo e serviços associados.",
    "Usar painel e aplicativos Qt em X11."
  ],
  "desktop_extras": [
    "Integração do desktop",
    "Portais, energia e utilitários gráficos.",
    "Integrar aplicativos sandbox e celular."
  ],
  "bluetooth": [
    "Bluetooth e dispositivos",
    "Prepara componentes e serviço Bluetooth.",
    "Conectar fones e mouse sem fio."
  ],
  "icons": [
    "Ícones Papirus Yellow",
    "Aplica ícones com pastas amarelas ao usuário.",
    "Unificar a aparência de GTK e Qt."
  ],
  "i3": [
    "Gerenciador i3",
    "Sessão X11 em mosaico sem trocar a sessão atual.",
    "Organizar terminal e navegador lado a lado."
  ],
  "xfce": [
    "Desktop Xfce",
    "Sessão alternativa sem trocar o tema ou login.",
    "Usar desktop compacto em hardware modesto."
  ],
  "cli_tools": [
    "Ferramentas do terminal",
    "Utilitários de busca, navegação e produtividade.",
    "Pesquisar arquivos com fzf e navegar com Yazi."
  ],
  "dev_tools": [
    "Programação e compilação",
    "Editores, compiladores e linguagens.",
    "Compilar C ou executar scripts Python e Node."
  ],
  "pkg_managers": [
    "Gerenciadores de linguagens",
    "Prepara pip, pipx, cargo, npm e Go.",
    "Instalar utilitário Python isolado com pipx."
  ],
  "shells": [
    "Shell e prompt DarfinOS",
    "Fish, Zsh e Starship com complementos.",
    "Prompt com contexto Git e navegação Zoxide."
  ],
  "git_setup": [
    "Git e autenticação SSH",
    "Identidade de commits e autenticação local.",
    "Preparar um checkout pessoal do GitHub."
  ],
  "zerotier": [
    "Rede virtual ZeroTier",
    "Cliente de redes privadas virtuais.",
    "Acessar servidor pessoal em rede autorizada."
  ],
  "hamachi": [
    "Rede virtual Hamachi",
    "Cliente e interfaces de rede virtual.",
    "Conectar máquinas de uma rede privada de jogo."
  ],
  "syncthing": [
    "Sincronização Syncthing",
    "Sincroniza arquivos entre dispositivos autorizados.",
    "Manter notas em computador e celular."
  ],
  "docker": [
    "Contêineres Docker / Podman",
    "Prepara o motor escolhido pelo usuário.",
    "Executar ambiente de desenvolvimento isolado."
  ],
  "flatpak": [
    "Aplicativos Flatpak",
    "Prepara Flatpak, Flathub e integração.",
    "Instalar aplicativos com runtime próprio."
  ],
  "apps": [
    "Aplicativos do cotidiano",
    "Aplicativos opcionais de comunicação e multimídia.",
    "Instalar Discord conforme seleção."
  ],
  "gaming": [
    "Jogos e compatibilidade",
    "Steam, Wine, GameMode e MangoHud; extras em Indie.",
    "Executar jogos Proton e medir FPS."
  ],
  "browser": [
    "Vivaldi e chaveiro",
    "Prepara Vivaldi e preserva backend de credenciais escolhido.",
    "Abrir o mesmo perfil em desktops diferentes."
  ],
  "maintenance": [
    "Atualizações e manutenção",
    "Topgrade e Arch-Update conforme distribuição.",
    "Revisar atualizações pela bandeja."
  ],
  "firewall": [
    "Firewall e regras de rede",
    "Configura UFW após consentimento.",
    "Restringir conexões de entrada."
  ],
  "cleanup": [
    "Limpeza de pacotes e cache",
    "Revisa órfãos e caches antes de excluir.",
    "Identificar versões antigas no cache."
  ],
  "bobagens": [
    "Extras experimentais",
    "Personalizações opcionais com perguntas próprias.",
    "Experimentar complementos fora do perfil básico."
  ],
  "bedrock": [
    "Bedrock Linux · avançado",
    "Integração opcional de alto impacto.",
    "Combinar componentes de distribuições; prepare recuperação."
  ],
  "terminal_extras": [
    "Terminal avançado",
    "Tmux, Ranger, OpenCode e extras.",
    "Dividir terminal e usar ferramentas de desenvolvimento."
  ],
  "lab_nscde": [
    "NsCDE · UNIX clássico",
    "Sessão alternativa inspirada no CDE.",
    "Experimentar interface de workstation clássica."
  ],
  "lab_junest": [
    "JuNest · Arch no HOME",
    "Ambiente Arch em espaço de usuário.",
    "Testar ferramentas separadas do host."
  ],
  "lab_decman": [
    "Decman · sistema declarativo",
    "Instala ferramenta de configuração, sem aplicá-la.",
    "Versionar lista de software em Python."
  ],
  "lab_metapac": [
    "Metapac · pacotes declarativos",
    "Instala gerenciador sem sincronizar.",
    "Reproduzir lista de aplicativos em outra máquina."
  ],
  "lab_chicago95": [
    "Chicago95 · Xfce retrô",
    "Tema, fontes, ícones e cursores clássicos.",
    "Aparência inspirada no Windows 95."
  ],
  "lab_conty": [
    "Conty · Linux portátil",
    "Ambiente portátil verificado no HOME.",
    "Testar um conjunto independente de aplicativos."
  ],
  "lab_nix_portable": [
    "Nix Portable",
    "Nix em espaço de usuário, sem daemon global.",
    "Testar ferramenta sem configurar /nix."
  ],
  "lab_trinity": [
    "Trinity Desktop",
    "Desktop Qt clássico como sessão alternativa.",
    "Experimentar interface inspirada no KDE 3."
  ],
  "lab_yserver": [
    "yserver · X11 experimental",
    "Servidor X11 alternativo com Vulkan.",
    "Avaliar compatibilidade sem trocar a sessão padrão."
  ],
  "lab_xomposite": [
    "Xomposite · compositor X11",
    "Compila versão fixada em espaço de usuário.",
    "Testar composição sem ativação automática."
  ],
  "lab_wayback": [
    "Wayback · X11 sobre Wayland",
    "Camada experimental sem substituir X padrão.",
    "Testar sessão X11 sobre Wayland."
  ],
  "lab_booster": [
    "Booster · initramfs",
    "Gerador alternativo em paralelo.",
    "Avaliar imagens de boot sem trocar bootloader."
  ],
  "lab_windowmaker": [
    "Window Maker",
    "Sessão X11 inspirada no NeXTSTEP.",
    "Experimentar dock de workstation clássica."
  ],
  "lab_notion": [
    "Notion WM",
    "Mosaico estático e abas X11.",
    "Agrupar editores em áreas fixas."
  ],
  "lab_e16": [
    "Enlightenment E16",
    "Sessão retrô X11 alternativa.",
    "Experimentar efeitos e temas clássicos."
  ],
  "lab_xpra": [
    "Xpra · janelas remotas",
    "Encaminha aplicações X11 sem abrir portas.",
    "Usar aplicação gráfica em sessão remota configurada."
  ],
  "lab_opengamepadui": [
    "OpenGamepadUI",
    "Launcher e overlay para controle.",
    "Navegar pelos jogos com gamepad."
  ],
  "lab_wmutils": [
    "wmutils · automação de janelas",
    "Utilitários de controle X11 por comandos.",
    "Criar script de posicionamento de janelas."
  ],
  "lab_pkgsrc": [
    "pkgsrc · pacotes portáteis",
    "Prefixo separado no HOME.",
    "Testar ferramentas de outro ecossistema."
  ],
  "lab_pipeworld": [
    "Arcan / Pipeworld",
    "Ambiente gráfico experimental.",
    "Explorar interfaces não convencionais."
  ],
  "lab_chezmoi": [
    "Chezmoi · dotfiles",
    "Motor de configuração pessoal e prévia.",
    "Versionar configurações de terminal e editor."
  ],
  "lab_matugen": [
    "Matugen · paletas",
    "Extrai cores de imagens.",
    "Gerar destaque a partir do wallpaper."
  ],
  "lab_autorandr": [
    "Autorandr · monitores",
    "Perfis de monitores X11.",
    "Alternar layout ao conectar tela externa."
  ],
  "lab_desktop_config": [
    "Xfconf / KConfig",
    "Ajustes pontuais de Xfce e Qt.",
    "Modificar preferência visual sem trocar desktop."
  ],
  "lab_etckeeper": [
    "Etckeeper · histórico de /etc",
    "Versionamento local de configurações.",
    "Revisar alterações nos arquivos de /etc."
  ],
  "lab_rustic": [
    "Rustic · backups",
    "Backup criptografado em destino escolhido.",
    "Guardar cópias incrementais de documentos."
  ],
  "lab_kvantum": [
    "Kvantum · temas Qt",
    "Motor de temas SVG para Qt.",
    "Harmonizar janelas Qt com a paleta DarfinOS."
  ],
  "lab_i3_notebook": [
    "i3 Notebook · 720p",
    "Ferramentas de perfil compacto, sem alterar sessão.",
    "Polybar e controles rápidos em tela 1280×720."
  ]
}

def step_title(step):
    return STEP_PRESENTATION.get(step.name,(step.name.replace("_"," ").title(),step.desc,""))[0]

def step_explanation(step):
    return STEP_PRESENTATION.get(step.name,("",step.detail or step.desc,""))[1:]

MOBILE_PRESENTATION = {
    'fonts': ('Fonte OpenMono Nerd', 'Instala a fonte do terminal Android.', 'Ícones e glifos Nerd Font no Termux.'),
    'cli_tools': ('Ferramentas de terminal', 'Utilitários nativos para arquivos, busca e terminal.', 'Navegar e pesquisar arquivos no HOME.'),
    'dev_tools': ('Ferramentas de desenvolvimento', 'Compiladores e ferramentas para programar no Android.', 'Preparar projetos locais sem alterar o host.'),
    'shells': ('Fish e Starship', 'Shell, prompt Gruvbox e cores quentes do desktop.', 'Comandos laranja e argumentos amarelos.'),
    'terminal_extras': ('Tema e inicialização', 'Paleta Gruvbox, saudação, Fastfetch e atalhos.', 'Personaliza o Termux com backup.'),
}

def display_title(st, step):
    return MOBILE_PRESENTATION[step.name][0] if st.distribution == 'termux' and step.name in MOBILE_PRESENTATION else step_title(step)

def display_explanation(st, step):
    if st.distribution == 'termux' and step.name in MOBILE_PRESENTATION:
        return MOBILE_PRESENTATION[step.name][1:]
    if step.name in st.blocked:
        return st.blocked[step.name], ''
    return step_explanation(step)

@functools.lru_cache(maxsize=1)
def installer_icons():
    mode = os.environ.get('DARFINOS_TUI_ICONS', '')
    if mode in ('nerd','ascii','off'):
        return mode
    try:
        path = Path(os.environ.get('XDG_CONFIG_HOME') or Path.home()/'.config')/'darfinos-app/ui.json'
        if path.is_file() and path.stat().st_size <= 4096:
            mode = json.loads(path.read_text()).get('icons', '')
            if mode in ('nerd','ascii','off'):
                return mode
    except (OSError, ValueError, AttributeError):
        pass
    return 'ascii'

def installer_marker(mode, selected, blocked, warned):
    if mode == 'nerd':
        return '' if blocked else '' if selected else ''
    return 'x' if blocked else '[x]' if selected else '[ ]'

def installer_groups(st):
    return [''] + list(dict.fromkeys(step.group for step in st.steps
                    if st.show_blocked or step.name not in st.blocked))

def normalize_search(value):
    import unicodedata
    return "".join(c for c in unicodedata.normalize("NFKD",value.casefold()) if not unicodedata.combining(c))


def enable_mouse():
    try:
        curses.mousemask(curses.ALL_MOUSE_EVENTS)
        curses.mouseinterval(180)
    except curses.error:
        pass

def mouse_event():
    try:
        _,x,y,_,flags=curses.getmouse()
    except curses.error:
        return None
    if flags & getattr(curses,"BUTTON4_PRESSED",0): return ("up",x,y)
    if flags & getattr(curses,"BUTTON5_PRESSED",0): return ("down",x,y)
    if flags & getattr(curses,"BUTTON1_DOUBLE_CLICKED",0): return ("double",x,y)
    if flags & getattr(curses,"BUTTON1_CLICKED",0): return ("click",x,y)
    return None

def mouse_list_action(event,top,count,first_y,height,right,checkbox_x=4):
    """Hit tests use the same geometry as drawing; blank rows never activate."""
    if not event: return (None,None)
    kind,x,y=event
    if kind in ("up","down"): return (kind,None)
    if not (0<=x<right and first_y<=y<first_y+height): return (None,None)
    index=top+y-first_y
    if not 0<=index<count: return (None,None)
    if kind=="double": return ("details",index)
    if kind=="click": return ("toggle" if 2<=x<=checkbox_x else "focus",index)
    return (None,None)

def dashboard_layout(h,w):
    wide=w>=100 and h>=18
    pane=w*54//100 if wide else w-2
    compact=h<18 or w<54
    return wide,pane,max(1,h-(9 if wide else 12 if compact else 14))

def installer_small(h,w):
    return h<14 or w<36

def installer_compact(h,w):
    return h<18 or w<54

def footer_controls(width):
    rows=[]
    if width<54:
        layout=((0,[("[S] Suite","s"),("[/] Busca","/"),("[R] Plano","r")]),
                (1,[("[?] Info","?"),("[]] Filtro","]"),("[F1] Ajuda",curses.KEY_F1)]))
    else:
        layout=((0,[("[S] Suite","s"),("[/] Busca","/"),("[R] Plano","r"),("[O] Presets","o"),("[E] Indie","e")]),
                (1,[("[?] Info","?"),("[]] Filtro","]"),("[I] Checar","i"),("[P] Perfis","p"),("[F1] Ajuda",curses.KEY_F1),("[W] Temas","w"),("[Q] Sair","q")]))
    for y,items in layout:
        x=2
        for label,key in items:
            if x+len(label)>=width-1: break
            rows.append((y,x,x+len(label),label,ord(key) if isinstance(key,str) else key))
            x+=len(label)+2
    return rows

def footer_key(event,h,w):
    if not event or event[0]!="click": return None
    _,x,y=event
    for row,left,right,_,key in footer_controls(w):
        if y==h-2+row and left<=x<right: return key
    return None

def indie_controls(width):
    rows=[]
    for y,items in ((0,[("[/] Busca","/"),("[Tab] Grupo",9),("[A] AUR","a"),("[H] Hub","h")]),
                    (1,[("[R] Plano","r"),("[X] Tecla","x"),("[Esc] Voltar",27)])):
        x=2
        for label,key in items:
            if x+len(label)>=width-1: break
            rows.append((y,x,x+len(label),label,ord(key) if isinstance(key,str) else key))
            x+=len(label)+2
    return rows

def indie_footer_key(event,h,w):
    if not event or event[0]!="click": return None
    _,x,y=event
    for row,left,right,_,key in indie_controls(w):
        if y==h-2+row and left<=x<right:
            # Clicking installation only opens a plan; X remains keyboard-only.
            return ord("r") if key==ord("x") else key
    return None

def block(source: str, key: str) -> str:
    pattern = rf"^\s*(?:(?:declare|typeset)\s+-[a-zA-Z]+\s+)?{re.escape(key)}=\(\s*\n(.*?)^\s*\)\s*$"
    match = re.search(pattern, source, re.M | re.S)
    if not match:
        raise ValueError(f"Bloco {key} não encontrado no script. O formato pode ter mudado.")
    return match.group(1)

def parse_script(path: Path) -> list[Step]:
    source = path.read_text(encoding="utf-8").replace("\r\n", "\n")
    pair = re.compile(r'^\s*\[([\w-]+)\]\s*=\s*["\'](.*)["\']\s*(?:#.*)?$', re.M)
    desc = dict(pair.findall(block(source, "STEP_DESC")))
    deps = {k: v.split() for k, v in pair.findall(block(source, "STEP_DEPS"))}
    try:
        details = dict(pair.findall(block(source, "STEP_INFO")))
    except ValueError:
        details = {}  # Compatibilidade com versões anteriores do Bash.
    result: list[Step] = []
    group = "GERAL"
    for raw in block(source, "STEPS").splitlines():
        line = raw.strip()
        if not line:
            continue
        if line.startswith("#"):
            group = line.lstrip("# ").strip() or group
            continue
        for name in line.split("#", 1)[0].split():
            if not re.fullmatch(r"[\w-]+", name):
                raise ValueError(f"Nome de etapa inesperado: {name}")
            result.append(Step(name, desc.get(name, "Sem descrição"), group, deps.get(name, []),
                               details.get(name, desc.get(name, "Sem descrição"))))
    if not result or len({s.name for s in result}) != len(result):
        raise ValueError("Lista de etapas vazia ou com nomes duplicados.")
    return result

def labs_catalog(script: Path) -> list[dict]:
    """Lê o catálogo do Bash sem executar comandos ou baixar dados."""
    source = script.read_text(encoding='utf-8')
    pair = re.compile(r'^\s*\[([\w-]+)\]\s*=\s*["\'](.*)["\']\s*(?:#.*)?$', re.M)
    projects = []
    for raw in block(source, 'LABS').splitlines():
        projects += raw.split('#', 1)[0].split()
    tables = {attribute: dict(pair.findall(block(source, key))) for key, attribute in (
        ('LABS_URL', 'url'), ('LABS_INFO', 'description'), ('LABS_RISK', 'risk'),
        ('LABS_MODE', 'mode'), ('LABS_STEP', 'step'))}
    if not projects or len(projects) != len(set(projects)):
        raise ValueError('Catálogo Labs vazio ou duplicado.')
    result = []
    for name in projects:
        data = {'id': name}
        for attribute in ('url', 'description', 'risk', 'mode'):
            if name not in tables[attribute]:
                raise ValueError(f'Lab {name}: metadado {attribute} ausente.')
            data[attribute] = tables[attribute][name]
        if not data['url'].startswith('https://'):
            raise ValueError('Lab sem URL HTTPS: ' + name)
        data['step'] = tables['step'].get(name)
        result.append(data)
    return result

def preset_selection(name: str, steps: list[Step]) -> set[str]:
    if name not in PRESETS:
        raise ValueError('Preset desconhecido: ' + name)
    known = {step.name for step in steps}
    if name == 'safe':
        chosen = (known & set(PRESETS['minimal'][1])) - RISK_STEPS
    else:
        chosen = set((step for step in known if not step.startswith('lab_')) if name == 'full' else PRESETS[name][1])
    unknown = chosen - known
    if unknown:
        raise ValueError('Preset incompatível com o Bash: ' + ', '.join(sorted(unknown)))
    return chosen

def compare_presets(steps: list[Step], base: str, target: str) -> dict:
    """Plano de transição somente declarativo, sem inferir estado real do sistema."""
    before = preset_selection(base, steps)
    after = preset_selection(target, steps)
    ordered = [step.name for step in steps]
    to_add = [name for name in ordered if name in after - before]
    return {'source': base, 'target': target,
            'add': to_add,
            'remove': [name for name in ordered if name in before - after],
            'unchanged': len(before & after),
            'review_required': [name for name in to_add if name in RISK_STEPS or name.startswith('lab_')],
            'note': 'Comparação declarativa entre presets; não detecta instalação real e não executa ações.'}

def apply_preset(st: State, name: str) -> None:
    if name in ('termux', 'omarchy', 'cachyos') and name != st.distribution:
        raise ValueError('Preset exige a distribuição ' + name)
    if name == 'safe':
        base = st.distribution if st.distribution in ('termux', 'cachyos', 'omarchy') else 'minimal'
        st.selected = preset_selection(base, st.steps) - RISK_STEPS - st.warnings.keys() - st.blocked.keys()
        while True:
            incomplete = {step.name for step in st.steps if step.name in st.selected and any(dep not in st.selected for dep in st.required_deps(step))}
            if not incomplete: break
            st.selected -= incomplete
    else:
        st.selected = preset_selection(name, st.steps)
    if st.distribution != 'arch' and name in ('full', 'desktop', 'i3', 'gaming', 'minimal'):
        st.selected -= {n for n in st.warnings if n.startswith('repo_') or n in ('xlibre', 'sonicde', 'desktop_extras', 'sysupgrade')}
    st.enforce_compatibility()
    st.profile_name = 'preset:' + name
    st.message = f'Preset {name} aplicado: {len(st.selected)} etapas. Revise antes de instalar.'

def build_manifest(script: Path) -> dict:
    steps = parse_script(script)
    rows = inventory(script, {s.name for s in steps})
    packages = {s.name: [] for s in steps}
    for step, manager, name in rows:
        packages[step].append({'manager': manager, 'name': name})
    preset_reports = {}
    for name, (description, _) in PRESETS.items():
        try:
            chosen = preset_selection(name, steps)
            preset_reports[name] = {'description': description, 'steps': [step.name for step in steps if step.name in chosen]}
        except ValueError as exc:
            preset_reports[name] = {'description': description, 'steps': [], 'error': str(exc)}
    return {
        'schema_version': 1,
        'script_sha256': sha(script),
        'accuracy': 'partial_static',
        'warning': 'Prévia estática: variáveis, arrays, condicionais e chamadas indiretas não são resolvidos; não é lista exaustiva.',
        'steps': [
            {'id': s.name, 'description': s.desc, 'group': s.group,
             'dependencies': s.deps, 'packages': packages[s.name]}
            for s in steps
        ],
        'presets': preset_reports,
    }

def diagnose_script(script: Path) -> dict:
    """Auditoria estática e segura: não chama sudo, pacman ou instaladores."""
    steps = parse_script(script)
    source = script.read_text(encoding='utf-8')
    known = {step.name for step in steps}
    errors = []
    warnings = []
    graph = {step.name: step.deps for step in steps}
    for step in steps:
        if not re.search(r'^step_' + re.escape(step.name) + r'\(\)\s*\{', source, re.M):
            errors.append(f'Função ausente: step_{step.name}')
        for dependency in step.deps:
            if dependency not in known:
                errors.append(f'Dependência desconhecida: {step.name} -> {dependency}')
    visiting, visited = set(), set()

    def visit(name: str) -> None:
        if name in visiting:
            errors.append(f'Ciclo de dependências: {name}')
            return
        if name in visited:
            return
        visiting.add(name)
        for dep in graph.get(name, []):
            if dep in known:
                visit(dep)
        visiting.remove(name)
        visited.add(name)

    for name in graph:
        visit(name)
    # Um link upstream faltante/sem HTTPS é um erro no manifesto, não um detalhe visual.
    projects = []
    try:
        projects = labs_catalog(script)
        for project in projects:
            # Guide-only Labs intentionally have no install stage.
            if project['step'] and project['step'] not in known:
                errors.append('Etapa Labs ausente: ' + project['step'])
    except ValueError as exc:
        errors.append('Catálogo Labs inválido: ' + str(exc))
    if shutil.which('bash'):
        try:
            result = subprocess.run(['bash', '-n', str(script)], capture_output=True, text=True,
                                    timeout=20, check=False)
        except (OSError, subprocess.TimeoutExpired) as exc:
            errors.append('Não foi possível validar a sintaxe Bash: ' + str(exc)[:200])
        else:
            if result.returncode:
                errors.append('Sintaxe Bash inválida: ' + result.stderr.strip()[:350])
    else:
        warnings.append('Bash indisponível para validação de sintaxe.')
    for program in ('pacman', 'sudo', 'git', 'curl'):
        if not shutil.which(program):
            warnings.append(f'{program} não encontrado neste ambiente.')
    if not Path('/etc/arch-release').exists():
        warnings.append('Este ambiente não parece ser Arch Linux.')
    return {
        'script': str(script), 'script_sha256': sha(script), 'steps': len(steps),
        'presets': list(PRESETS), 'labs': len(projects), 'errors': errors, 'warnings': warnings,
        'ready': not errors,
    }


# ----------------------------------------------------------------------
# ESTADO, SELEÇÃO E ANÁLISE DE PACOTES
# ----------------------------------------------------------------------
def distribution_compatibility(script: Path):
    """Use the Bash policy for all actual installations."""
    if not script.is_file():
        raise ValueError(f'Arquivo não encontrado: {script}')
    try:
        result = subprocess.run(['bash', str(script), '--distribution'], capture_output=True,
                                text=True, timeout=20, check=True)
        rows = result.stdout.splitlines()
        first = rows[0].split('\t') if rows else []
        if len(first) != 2 or first[0] != 'distribution' or first[1] not in ('arch', 'cachyos', 'omarchy', 'termux', 'artix', 'proot', 'unsupported'):
            raise ValueError('Invalid distribution')
        blocked, warnings, seen = {}, {}, set()
        for row in rows[1:]:
            name, status, reason = row.split('\t', 2)
            if status not in ('available', 'blocked', 'warning') or name in seen:
                raise ValueError('Invalid compatibility row')
            seen.add(name)
            if status == 'blocked': blocked[name] = reason
            if status == 'warning': warnings[name] = reason
        if seen != {s.name for s in parse_script(script)}:
            raise ValueError('Incomplete compatibility policy')
        return first[1], blocked, warnings
    except (OSError, ValueError, subprocess.SubprocessError):
        return 'unsupported', {s.name: 'Bash sem política válida; atualize o instalador.' for s in parse_script(script)}, {}


@dataclass
class State:
    steps: list[Step]
    source: str
    selected: set[str] = field(default_factory=set)
    cursor: int = 0
    search: str = ""
    yes: bool = False
    force_modules: bool = False
    show_selected: bool = False
    show_blocked: bool = False
    group_filter: str = ''
    message: str = ""
    statuses: dict[str, str] = field(default_factory=dict)
    packages: dict[str, list[tuple[str, str]]] = field(default_factory=dict)
    profile_name: str = "default"
    distribution: str = "arch"
    blocked: dict[str, str] = field(default_factory=dict)
    warnings: dict[str, str] = field(default_factory=dict)
    recovery_parent: str | None = None
    dry_run: bool = False
    checked_at: float | None = None

    def enforce_compatibility(self):
        rejected = self.selected & self.blocked.keys()
        if rejected:
            self.selected -= rejected
            self.message = "Bloqueadas em " + self.distribution + ": " + ", ".join(sorted(rejected))

    @property
    def lookup(self):
        return {s.name: s for s in self.steps}

    def required_deps(self, step: Step) -> list[str]:
        # Atualizar o Arch não exige ativar repositórios gráficos opcionais.
        # Se um repositório foi escolhido e falhou, o Bash ainda bloqueia sysupgrade.
        if step.name == 'sysupgrade':
            return [dep for dep in step.deps if dep not in ('repo_xlibre', 'repo_sonicde') and dep not in self.blocked]
        return [dep for dep in step.deps if dep not in self.blocked]

    def missing(self) -> dict[str, list[str]]:
        result = {}
        for step in self.steps:
            if step.name in self.selected:
                missing = [dep for dep in self.required_deps(step) if dep not in self.selected]
                if missing:
                    result[step.name] = missing
        return result

    def add_deps(self):
        known = self.lookup
        stack = list(self.selected)
        while stack:
            for dep in self.required_deps(known[stack.pop()]):
                if dep in known and dep not in self.selected:
                    self.selected.add(dep)
                    stack.append(dep)
        self.message = "Dependências conhecidas incluídas na seleção."

    def _search_text(self, index: int, step: Step) -> str:
        """Normalized searchable text cached per step to avoid work on every key."""
        cache = getattr(self, '_search_cache', None)
        if cache is None:
            cache = {}
            self._search_cache = cache
        key = (index, step.name, self.distribution, self.yes)
        text = cache.get(key)
        if text is None:
            fields = (step.name, step_title(step), display_title(self, step), step.desc,
                      step.group, step.detail, *display_explanation(self, step))
            text = normalize_search(" ".join(fields))
            cache[key] = text
        return text

    def filtered(self):
        """Busca por nome, grupo ou descrição; tolera pequenos erros de digitação."""
        query = normalize_search(self.search).strip()
        if getattr(self, '_cache_query', None) != query or not hasattr(self, '_fuzzy_cache'):
            self._cache_query = query
            self._fuzzy_cache = {}
        matches = []
        for index, step in enumerate(self.steps):
            if not self.show_blocked and step.name in self.blocked:
                continue
            if self.group_filter and step.group != self.group_filter:
                continue
            if self.show_selected and step.name not in self.selected:
                continue
            if not query:
                matches.append((0, index))
                continue
            joined = self._search_text(index, step)
            if step.name.casefold() == query:
                score = 100
            elif step.name.casefold().startswith(query):
                score = 95
            elif query in joined:
                score = 85
            elif len(query) >= 3:
                score = self._fuzzy_cache.get((index, query))
                if score is None:
                    words = re.findall(r"[\w-]+", joined)
                    score = round(70 * max((difflib.SequenceMatcher(None, query, word).ratio()
                                            for word in words), default=0))
                    self._fuzzy_cache[(index, query)] = score
                if score < 48:
                    continue
            else:
                continue
            matches.append((score, index))
        if query:
            matches.sort(key=lambda item: (-item[0], item[1]))
        return [index for _, index in matches]

def command(path: Path, state: State) -> list[str]:
    if state.distribution == 'unsupported' or state.selected & state.blocked.keys():
        raise ValueError("Seleção incompatível com " + state.distribution)
    ordered = [s.name for s in state.steps if s.name in state.selected]
    if not ordered:
        raise ValueError("Nenhuma etapa selecionada")
    # Sempre enviar --only: evita executar tudo se o conjunto estiver vazio.
    result = ["bash", str(path), "--only", ",".join(ordered)]
    if state.yes:
        result.append("-y")
    if state.force_modules:
        result.append("--reinstall")
    return result

def inventory(script: Path, selected: set[str]):
    """Cache limitado por conteúdo; não persiste informações da máquina."""
    source = script.read_text(encoding='utf-8')
    return [row for row in _inventory_cached(source) if row[0] in selected]


@functools.lru_cache(maxsize=4)
def _inventory_cached(source: str):
    """Extrai argumentos literais uma vez por versão do Bash."""
    selected = set(re.findall(r'(?m)^step_([\w-]+)\(\)\s*\{', source))
    result = []
    call = re.compile(r'^\s*(install_pkgs_replace|install_pkgs|aur_install|lab_aur_install|flatpak_install)(?=\s|$)')
    package = re.compile(r'[a-zA-Z0-9][a-zA-Z0-9_.+@/-]*\Z')
    for step in sorted(selected):
        m = re.search(r'^step_' + re.escape(step) + r'\(\)\s*\{', source, re.M)
        if not m:
            continue
        # Limita ao corpo da etapa; a extração é uma prévia, não um parser Bash.
        begin = m.end()
        depth, pos = 1, begin
        while pos < len(source) and depth:
            if source[pos] == '{':
                depth += 1
            elif source[pos] == '}':
                depth -= 1
            pos += 1
        body = source[begin:pos - 1]
        lines = body.splitlines()
        i = 0
        while i < len(lines):
            line = lines[i]
            found = call.match(line)
            i += 1
            if not found:
                continue
            kind = found.group(1)
            statement = line[found.end():]
            # Somente a continuação explícita com barra invertida pertence à chamada.
            while statement.rstrip().endswith('\\') and i < len(lines):
                statement = statement.rstrip()[:-1] + ' ' + lines[i].strip()
                i += 1
            # Evita atribuir tokens de estruturas de controle a pacotes.
            statement = re.split(r'\s*(?:&&|\|\||[;|<>])\s*', statement, maxsplit=1)[0]
            try:
                args = shlex.split(statement, comments=True)
            except ValueError:
                continue
            if kind == 'lab_aur_install':
                args = args[1:]  # Primeiro argumento é o ID do projeto.
            if not args or any(not package.fullmatch(arg) or arg in {
                'if', 'then', 'fi', 'else', 'local', 'return', 'confirm',
                'info', 'printf', 'chmod', 'enable_service', 'aur_install',
                'install_pkgs', 'flatpak_install',
            } for arg in args):
                continue
            origin = 'flatpak' if kind == 'flatpak_install' else 'aur' if kind in ('aur_install', 'lab_aur_install') else 'pacman'
            result.extend((step, origin, arg.rsplit('/', 1)[-1] if origin == 'pacman' else arg) for arg in args)
    # Trinity só fica disponível após validar o repositório e usar -Syu.
    if 'lab_trinity' in selected and re.search(r'(?m)^step_lab_trinity\(\)\s*\{', source):
        result.append(('lab_trinity', 'pacman', 'tde-meta'))
    # Opções de cliente Discord selecionadas dinamicamente em step_apps.
    if 'apps' in selected and re.search(r'(?m)^step_apps\(\)\s*\{', source):
        for client in ('dev.vencord.Vesktop', 'io.github.Legcord.Legcord',
                       'com.discordapp.Discord'):
            if client in source:
                result.append(('apps', 'flatpak', client))
    return tuple(dict.fromkeys(result))

def _audit_inventory() -> dict[str, set[str] | None]:
    """Retorna None quando a ferramenta falhou; não confunde erro com pacote ausente."""
    commands = {
        'pacman': ['pacman', '-Qq'],
        'flatpak': ['flatpak', 'list', '--app', '--columns=application'],
    }
    result: dict[str, set[str] | None] = {}
    for name, cmd in commands.items():
        if not shutil.which(cmd[0]):
            result[name] = None
            continue
        try:
            response = subprocess.run(cmd, capture_output=True, text=True, timeout=8)
            result[name] = set(response.stdout.splitlines()) if response.returncode == 0 else None
        except (OSError, subprocess.TimeoutExpired):
            result[name] = None
    return result

def termux_installed_packages():
    try:
        result = subprocess.run(['dpkg-query', '-W', '-f=${Package}\\t${Status}\\n'], capture_output=True, text=True, timeout=8)
        if result.returncode != 0:
            return None
        return {line.split('\t', 1)[0] for line in result.stdout.splitlines() if line.endswith('\tinstall ok installed')}
    except (OSError, subprocess.TimeoutExpired):
        return None


def termux_package_rows(st: State, script: Path):
    load_package_preview(st, script)
    return [(step.name, manager, name) for step in st.steps if step.name in st.selected
            for manager, name in st.packages.get(step.name, [])]


def audit_selected(st: State, script: Path,
                   installed: dict[str, set[str] | None] | None = None) -> dict:
    """Compara a prévia literal com pacotes locais; jamais declara etapa concluída."""
    known = installed if installed is not None else ({'pkg': termux_installed_packages()} if st.distribution == 'termux' else _audit_inventory())
    grouped: dict[str, list[dict]] = {step.name: [] for step in st.steps
                                      if step.name in st.selected}
    counts = {'instalado': 0, 'não detectado': 0, 'indisponível': 0}
    packages = termux_package_rows(st, script) if st.distribution == 'termux' else inventory(script, st.selected)
    for step, kind, name in packages:
        candidates = known.get(kind if kind in ('flatpak', 'pkg') else 'pacman')
        status = ('indisponível' if candidates is None else
                  'instalado' if name in candidates else 'não detectado')
        counts[status] += 1
        grouped.setdefault(step, []).append({'manager': kind, 'name': name, 'status': status})
    return {'accuracy': 'partial_static', 'selected_steps': len(st.selected),
            'packages_previewed': len(packages), 'counts': counts, 'steps': grouped,
            'note': 'Não detectado não significa que a etapa esteja pendente; lista parcial e condicional.'}

def package_match_score(query: str, name: str):
    """Prioriza coincidências literais; tolera erros pequenos de digitação."""
    query, name = query.casefold().strip(), name.casefold()
    if not query:
        return 100
    short = name.rsplit('.', 1)[-1]
    if short == query or name == query:
        return 100
    if short.startswith(query):
        return 95
    if query in short:
        return 90
    if query in name:
        return 80
    tokens = re.split(r'[._/+\-]', name)
    if any(token.startswith(query) for token in tokens):
        return 75
    if len(query) < 3:
        return None
    ratio = max((difflib.SequenceMatcher(None, query, token).ratio()
                 for token in tokens if token), default=0)
    if ratio >= 0.72:
        return round(ratio * 70)
    return None

def load_package_preview(st: State, script: Path) -> None:
    """Prévia estática e parcial; a instalação depende de escolhas e condições."""
    if st.distribution == 'termux':
        # --fetch stores only DarfinOSInstallScript.sh in CACHE; resolve the
        # Termux metadata from the original checkout when the snapshot is cached.
        backend = script.parent / 'scripts' / 'termux.sh'
        if not backend.is_file():
            backend = LOCAL.parent / 'scripts' / 'termux.sh'
        st.packages = {}
        try:
            rows = block(backend.read_text(encoding='utf-8'), 'TERMUX_PACKAGES')
            for step, names in re.findall(r'^\s*\[([\w-]+)\]="([a-zA-Z0-9_.+@ -]*)"\s*$', rows, re.M):
                st.packages[step] = [('pkg', p) for p in names.split()]
        except (OSError, ValueError):
            st.message = 'Metadados Termux indisponíveis; use o snapshot completo.'
        return
    grouped = {step.name: [] for step in st.steps}
    for step, manager, package in inventory(script, set(grouped)):
        grouped[step].append((manager, package))
    st.packages = grouped

def package_summary(packages: list[tuple[str, str]], limit: int = 5) -> str:
    """Resumo compacto, nunca apresentado como lista completa de downloads."""
    if not packages:
        return 'sem pacotes literais nesta etapa (configuração/ações condicionais)'
    items = [f'{name} ({manager})' for manager, name in packages[:limit]]
    if len(packages) > limit:
        items.append(f'+{len(packages)-limit} outros')
    return ', '.join(items)

def inspection_lines(st: State, step: Step) -> list[str]:
    """Informações suficientes para a inspeção, sem mostrar dependências satisfeitas."""
    explanation,example=display_explanation(st, step)
    lines = [display_title(st, step), 'ID: '+step.name+'  /  '+step.group, '', explanation]
    if example: lines.extend(['', 'EXEMPLO: '+example])
    if step.name in st.blocked: lines.extend(['', 'BLOQUEADO: ' + st.blocked[step.name]])
    elif step.name in st.warnings: lines.extend(['', 'AVISO: ' + st.warnings[step.name]])
    if st.distribution != 'termux' and step.name not in st.blocked and step.detail and step.detail != step.desc:
        lines.extend(['', step.detail])
    if step.name in RISK_STEPS or step.name.startswith('lab_'):
        lines.extend(['', 'ATENÇÃO  etapa de alto impacto: revise o diff e tenha uma rota de recuperação.'])
    lines.extend(['', 'DETECÇÃO  ' + st.statuses.get(step.name, 'não consultado')])
    missing = [name for name in st.required_deps(step) if name not in st.selected]
    if missing:
        lines.extend(['', 'DEPENDÊNCIAS PENDENTES  ' + ', '.join(missing)])
    packages = st.packages.get(step.name, [])
    lines.extend(['', f'PACOTES PREVISTOS (PARCIAL · {len(packages)})'])
    if packages:
        for manager in ('pacman', 'aur', 'flatpak', 'pkg'):
            names = [name for kind, name in packages if kind == manager]
            if names:
                lines.append(manager.upper() + ': ' + ', '.join(names))
    else:
        lines.append('Sem pacotes literais detectados; possíveis ações condicionais.')
    return lines

def module_checks(script: Path) -> dict[str, dict[str, str]]:
    """Consulta o verificador Bash sem privilégios. Não infere estado por nome da etapa."""
    try:
        result = subprocess.run(['bash', str(script), '--check-modules'],
                                capture_output=True, text=True, timeout=25)
    except (OSError, subprocess.TimeoutExpired) as exc:
        raise ValueError('Falha ao verificar módulos: ' + str(exc)) from exc
    if result.returncode:
        raise ValueError('Verificação de módulos falhou: ' + result.stderr.strip()[:250])
    checks = {}
    for line in result.stdout.splitlines():
        if line == 'module\tstatus\treason':
            continue
        parts = line.split('\t', 2)
        if len(parts) != 3 or parts[1] not in ('installed', 'partial', 'missing', 'unknown'):
            raise ValueError('Resposta inválida do verificador de módulos')
        checks[parts[0]] = {'status': parts[1], 'reason': parts[2]}
    known = {step.name for step in parse_script(script)}
    if set(checks) != known:
        raise ValueError('Verificação incompleta: lista difere das etapas do Bash')
    return checks

def inspect_steps(st: State) -> None:
    """Mostra os resultados do mesmo verificador usado para pular módulos."""
    try:
        checks = module_checks(CURRENT_SCRIPT)
    except ValueError as exc:
        st.statuses = {}
        st.checked_at = None
        st.message = str(exc)
        return
    st.statuses = {name: item['status'] + ': ' + item['reason']
                   for name, item in checks.items()}
    st.checked_at = time.monotonic()
    complete = sum(item['status'] == 'installed' for item in checks.values())
    partial = sum(item['status'] == 'partial' for item in checks.values())
    st.message = f'Checagem: {complete} instalados, {partial} parciais; só instalados serão pulados.'

def installed_packages() -> tuple[set[str] | None, set[str] | None]:
    """None means the package manager is unavailable, not that nothing is installed."""
    native, flat = None, None
    try:
        r = subprocess.run(['pacman', '-Qq'], capture_output=True, text=True, timeout=8)
        if r.returncode == 0:
            native = set(r.stdout.splitlines())
    except (OSError, subprocess.TimeoutExpired):
        pass
    try:
        r = subprocess.run(['flatpak', 'list', '--app', '--columns=application'],
                           capture_output=True, text=True, timeout=8)
        if r.returncode == 0:
            flat = set(r.stdout.splitlines())
    except (OSError, subprocess.TimeoutExpired):
        pass
    return native, flat

def maintenance_items() -> list[tuple[str, str, list[str]]]:
    return [
        ('Pacotes instalados', 'Consulta pacman -Q', ['pacman', '-Q']),
        ('Órfãos', 'Somente listar, sem remover', ['pacman', '-Qdt']),
        ('Atualizações disponíveis', 'Consulta pacman -Qu (base local)', ['pacman', '-Qu']),
        ('Flatpaks', 'Lista aplicativos instalados', ['flatpak', 'list', '--app']),
        ('Serviços com falha', 'Consulta systemctl --failed', ['systemctl', '--failed', '--no-pager']),
        ('Uso do disco', 'Consulta df -h', ['df', '-h']),
        ('Espaço em cache', 'Consulta du -sh /var/cache/pacman/pkg', ['du', '-sh', '/var/cache/pacman/pkg']),
    ]

def safe_maintenance(command_: list[str]) -> str:
    try:
        r = subprocess.run(command_, capture_output=True, text=True, timeout=20)
        output = (r.stdout + '\n' + r.stderr).strip()
        return output[:15000] or f'Sem resultados (código {r.returncode}).'
    except (OSError, subprocess.TimeoutExpired) as exc:
        return f'Falha: {exc}'


# ----------------------------------------------------------------------
# ARMAZENAMENTO LOCAL, PERFIS E DIÁRIO DE EXECUÇÃO
# ----------------------------------------------------------------------
def atomic_json(path: Path, value: object) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    temp = None
    try:
        with tempfile.NamedTemporaryFile('w', encoding='utf-8', dir=path.parent,
                                         delete=False) as tmp:
            temp = Path(tmp.name)
            json.dump(value, tmp, ensure_ascii=False, indent=2)
        os.replace(temp, path)
    finally:
        if temp is not None:
            temp.unlink(missing_ok=True)

def read_json(path: Path, default):
    try:
        return json.loads(path.read_text(encoding='utf-8'))
    except (OSError, ValueError):
        return default

def sha(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()

def fetch_version() -> tuple[Path, str, str]:
    """Update from GitHub; retain numbered copies and a readable diff."""
    CACHE.mkdir(parents=True, exist_ok=True)
    target = CACHE / NAME
    versions = CACHE / 'versions'
    versions.mkdir(exist_ok=True)
    try:
        previous = target.read_bytes() if target.exists() else b''
    except OSError as exc:
        raise RuntimeError(f'Cache local ilegível: {exc}') from exc
    deadline = time.monotonic() + 45
    try:
        req = urllib.request.Request(RAW, headers={'User-Agent': 'DarfinOS-TUI/6.0',
                                                   'Cache-Control': 'no-cache'})
        with urllib.request.urlopen(req, timeout=18) as response:
            data = response.read(MAX_DOWNLOAD + 1)
        if len(data) > MAX_DOWNLOAD or not data.lstrip().startswith(b'#'):
            raise ValueError('Resposta inválida ou arquivo grande demais')
        if time.monotonic() > deadline:
            raise TimeoutError('Tempo total de download excedido')
    except (urllib.error.URLError, TimeoutError, OSError, ValueError) as exc:
        # Only transport/download failures mean "offline"; a bad positive
        # response (or a local parse error) must surface with its real cause.
        if target.exists():
            parse_script(target)
            return target, f'CACHE OFFLINE · {exc}', 'offline'
        raise RuntimeError(f'Sem conexão e sem cache: {exc}') from exc

    temp = None
    try:
        with tempfile.NamedTemporaryFile(dir=CACHE, delete=False) as tmp:
            tmp.write(data)
            temp = Path(tmp.name)
        parse_script(temp)
        digest = hashlib.sha256(data).hexdigest()
        old_digest = hashlib.sha256(previous).hexdigest() if previous else None
        if old_digest != digest:
            temp.replace(target)
            temp = None
            if previous:
                (versions / f'{old_digest}.sh').write_bytes(previous)
            (versions / f'{digest}.sh').write_bytes(data)
            diff = ''.join(difflib.unified_diff(
                previous.decode('utf-8', 'replace').splitlines(True),
                data.decode('utf-8', 'replace').splitlines(True),
                fromfile=old_digest[:12] if old_digest else 'vazio',
                tofile=digest[:12]))
            (CACHE / 'last.diff').write_text(diff[:1_000_000], encoding='utf-8')
            action = 'Atualizado' if previous else 'Primeira versão'
        else:
            action = 'Sem alterações'
        history = read_json(HISTORY, [])
        if not isinstance(history, list):
            history = []
        history.append({'time': datetime.now(timezone.utc).isoformat(),
                        'sha256': digest, 'status': action, 'source': RAW})
        atomic_json(HISTORY, history[-100:])
        return target, f'GitHub/main · {action}', action
    finally:
        if temp is not None:
            temp.unlink(missing_ok=True)

def profile_paths() -> list[Path]:
    PROFILE_DIR.mkdir(parents=True, exist_ok=True)
    return sorted(PROFILE_DIR.glob('*.json'))

def save_named(st: State, name: str) -> None:
    if not re.fullmatch(r'[\w-]{1,40}', name):
        raise ValueError('Nome inválido; use letras, números, _ ou -')
    atomic_json(PROFILE_DIR / f'{name}.json', {'selected': sorted(st.selected),
                                             'yes': st.yes, 'version': 1})
    st.profile_name = name
    st.message = f'Perfil {name} salvo.'

def load_named(st: State, name: str) -> None:
    if not re.fullmatch(r'[\w-]{1,40}', name):
        raise ValueError('Nome inválido; use letras, números, _ ou -')
    data = read_json(PROFILE_DIR / f'{name}.json', None)
    if (not isinstance(data, dict) or not isinstance(data.get('selected'), list)
            or not all(isinstance(x, str) for x in data['selected'])):
        raise ValueError('Perfil não encontrado ou inválido')
    st.selected = set(data['selected']) & set(st.lookup)
    st.yes = bool(data.get('yes', False))
    st.enforce_compatibility()
    st.profile_name = name
    st.message = f'Perfil {name} carregado.'

def latest_run():
    files = sorted(RUN_DIR.glob('run-*.json'), reverse=True)
    for path in files:
        data = read_json(path, None)
        if isinstance(data, dict) and data.get('schema') == 1:
            return path, data
    return None, None

def prepare_run(script: Path, names: list[str], log: Path, parent: str | None = None):
    RUN_DIR.mkdir(parents=True, exist_ok=True)
    stamp = datetime.now(timezone.utc).strftime('%Y%m%dT%H%M%S%fZ')
    path = RUN_DIR / f'run-{stamp}.json'
    data = {'schema': 1, 'started_at': datetime.now(timezone.utc).isoformat(),
            'script_sha256': sha(script), 'script_path': str(script),
            'selected': names, 'statuses': {n:'PEND' for n in names},
            'log': str(log), 'exit_code': None, 'parent_run': parent,
            'events': [], 'state': 'RUNNING'}
    atomic_json(path, data)
    path.chmod(0o600)
    return path, data

def update_run(path: Path, data: dict, event: str | None = None, code: int | None = None):
    if event:
        parts = event.split(':', 2)
        status_map = {'STEP_START':'RUN','STEP_DONE':'DONE',
                      'STEP_ALREADY':'ALREADY','STEP_FAIL':'FAIL','STEP_SKIP':'SKIP'}
        known_step = parts[0] in status_map and parts[1] in data['statuses']
        if known_step:
            data['statuses'][parts[1]] = status_map[parts[0]]
        # Record protocol events (including PKG and PROMPT_*) while ignoring
        # unknown lines; bounded to keep the journal small.
        if (known_step or parts[0] in ('PKG', 'PROMPT_CONFIRM', 'PROMPT_CHOOSE')):
            events = data.setdefault('events', [])
            if len(events) < 4000:
                events.append({'time':datetime.now(timezone.utc).isoformat(), 'event':event[:1000]})
    if code is not None:
        data['exit_code'] = code
        data['finished_at'] = datetime.now(timezone.utc).isoformat()
        data['state'] = 'DONE' if code == 0 and all(v in ('DONE','ALREADY') for v in data['statuses'].values()) else 'INCOMPLETE'
    atomic_json(path, data)

def recovery_selection(st: State, script: Path, record: dict) -> tuple[set[str], str]:
    if not isinstance(record.get('statuses'), dict):
        raise ValueError('Registro sem estados válidos.')
    if record.get('script_sha256') != sha(script):
        raise ValueError('O Bash mudou desde a execução. Retomada bloqueada; revise o diff ou use a versão anterior.')
    known = st.lookup
    previous = record.get('statuses', {})
    original = set(record.get('selected', []))
    if not original or not original <= set(known):
        raise ValueError('O histórico contém etapas ausentes ou inválidas.')
    # RUN significa interrupção em etapa possivelmente parcialmente aplicada.
    retry = {name for name in original if previous.get(name) not in ('DONE', 'ALREADY')}
    if not retry:
        raise ValueError('Todas as etapas registradas já foram concluídas.')
    # Dependências concluídas não precisam ser executadas de novo.
    queue = list(retry)
    while queue:
        name = queue.pop()
        for dep in st.required_deps(known[name]):
            if dep in known and dep not in retry and previous.get(dep) not in ('DONE', 'ALREADY'):
                retry.add(dep)
                queue.append(dep)
    incompatible = retry & st.blocked.keys()
    if incompatible:
        raise ValueError('Retomada incompatível com ' + st.distribution + ': ' + ', '.join(sorted(incompatible)))
    uncertain = [n for n in retry if previous.get(n) in ('RUN', 'PEND', None)]
    warning = ('ATENÇÃO: etapas RUN/PEND podem ter sido aplicadas parcialmente: ' + ', '.join(uncertain)) if uncertain else 'Etapas falhas/ignoradas selecionadas para nova tentativa.'
    return retry, warning


# ----------------------------------------------------------------------
# PRIMITIVAS DE INTERFACE
# ----------------------------------------------------------------------
def init_darfinos_palette():
    """Paleta dourada: 256 cores quando disponível, fallback ANSI de 8 cores."""
    if not curses.has_colors():
        return
    curses.start_color()
    try:
        curses.use_default_colors()
        background = -1
    except curses.error:
        background = curses.COLOR_BLACK
    if curses.COLORS >= 256:
        # Dourado elétrico, âmbar, mel, creme e amarelo suave.
        palette = {'pink': 220, 'green': 142, 'red': 167,
                   'yellow': 214, 'muted': 144, 'blue': 178}
    else:
        palette = {'pink': curses.COLOR_YELLOW, 'green': curses.COLOR_YELLOW,
                   'red': curses.COLOR_YELLOW, 'yellow': curses.COLOR_YELLOW,
                   'muted': curses.COLOR_WHITE, 'blue': curses.COLOR_YELLOW}
    for name, number in C.items():
        curses.init_pair(number, palette[name], background)

def colors(name: str) -> int:
    return curses.color_pair(C[name]) if curses.has_colors() else 0

def put(win, y: int, x: int, value: str, attr=0):
    h, w = win.getmaxyx()
    if y < 0 or y >= h or x >= w - 1 or x < 0:
        return
    try:
        win.addnstr(y, x, value, max(0, w - x - 1), attr)
    except curses.error:
        pass

def line(win, y, ch="─"):
    put(win, y, 0, ch * max(0, win.getmaxyx()[1] - 1), colors("muted"))

def prompt(win, title: str, initial: str = "") -> str | None:
    h, w = win.getmaxyx()
    if h < 12 or w < 36:
        put(win, max(0, min(h - 1, 2)), 2, 'Amplie o terminal (mínimo 36x12) para responder.', colors('yellow'))
        try: win.refresh()
        except curses.error: pass
        return None
    box_w = min(w - 6, 70)
    box = curses.newwin(5, box_w, (h - 5) // 2, (w - box_w) // 2)
    box.keypad(True)
    box.bkgd(" ", colors("blue"))
    box.box()
    put(box, 1, 2, title, curses.A_BOLD)
    put(box, 3, 2, "Enter confirma · Esc cancela", curses.A_DIM)
    text = initial
    try:
        curses.curs_set(1)
    except curses.error:
        pass
    try:
        while True:
            put(box, 2, 2, " " * (box_w - 4))
            put(box, 2, 2, text[-(box_w - 5):])
            box.move(2, min(box_w - 3, 2 + len(text)))
            box.refresh()
            key = box.get_wch()
            if key in ("\n", "\r"):
                return text
            if key == "\x1b":
                return None
            if key in (curses.KEY_BACKSPACE, "\x7f", "\b"):
                text = text[:-1]
            elif isinstance(key, str) and key.isprintable() and len(text) < 160:
                text += key
    finally:
        try:
            curses.curs_set(0)
        except curses.error:
            pass

def progress_meter(completed: int, total: int, width: int) -> str:
    """Pure visual helper; does not infer installation success."""
    width = max(0, width)
    filled = round(width * max(0, min(completed, total)) / max(1, total))
    return '█' * filled + '░' * (width - filled)

def visual_status(flag: str) -> tuple[str, str]:
    return {
        'DONE': ('✓', 'green'), 'ALREADY': ('≡', 'green'), 'FAIL': ('✗', 'red'),
        'SKIP': ('–', 'yellow'), 'RUN': ('◌', 'blue'),
        'PEND': ('·', 'muted'),
    }.get(flag, ('?', 'muted'))

def scroll_screen(win, title: str, content: str, *, allow_help: bool = True) -> None:
    source_lines = content.expandtabs(4).splitlines() or ['(vazio)']
    lines = []
    offset = 0
    last_width = None
    positions = []
    while True:
        h, w = win.getmaxyx()
        width = max(1, w - 4)
        if width != last_width:
            anchor = positions[min(offset, len(positions)-1)] if positions else (0, 0)
            lines, positions = [], []
            for index, row in enumerate(source_lines):
                start = 0
                for part in textwrap.wrap(row, width, replace_whitespace=False, drop_whitespace=False, break_on_hyphens=False) or ['']:
                    positions.append((index, start)); lines.append(part); start += len(part)
            offset = max(0, min(len(lines)-max(1,h-4), bisect.bisect_right(positions,anchor)-1))
            last_width = width
        win.erase()
        put(win, 0, 2, title, curses.A_BOLD | colors('pink'))
        line(win, 1)
        height = max(1, h - 4)
        for y, row in enumerate(lines[offset:offset + height], 2):
            put(win, y, 2, row)
        put(win, h - 1, 2, '↑↓/PgUp/PgDn rolar · ? ajuda · Esc/Q voltar', colors('muted'))
        win.refresh()
        key = win.getch()
        if key in (27, ord('q'), ord('Q')):
            return
        if key==curses.KEY_MOUSE:
            event=mouse_event()
            if event and event[0] in ('up','down'): offset=max(0,min(offset+(-3 if event[0]=='up' else 3),max(0,len(lines)-height)))
            continue
        if allow_help and key in (ord('?'), curses.KEY_F1):
            help_screen(win)
            continue
        if key in (curses.KEY_DOWN, ord('j')): offset += 1
        if key in (curses.KEY_UP, ord('k')): offset -= 1
        if key == curses.KEY_NPAGE: offset += height
        if key == curses.KEY_PPAGE: offset -= height
        if key == curses.KEY_HOME: offset = 0
        if key == curses.KEY_END: offset = len(lines)
        offset = max(0, min(offset, max(0, len(lines) - height)))

def choice_response(value, options, default):
    """None is cancellation; empty input uses the Bash default."""
    if value is None:
        return None
    value = value.strip().lower()
    if not value:
        return default
    if options.lower() == 'cidr/vazio':
        return value  # Bash validates the network before applying firewall rules.
    if value not in options.lower().split('/'):
        raise ValueError('Escolha uma das opções: ' + options)
    return value


def _modal(win, title, detail, choices=None, secret=False, allowed=None, default=''):
    """Modal responsivo; nunca escreve conteúdo secreto no terminal ou log."""
    h,w=win.getmaxyx()
    width=min(max(34,w-8),86); height=9 if choices else 8
    if h<height+2 or w<40:
        put(win, max(0, min(h - 1, 2)), 2, 'Terminal pequeno: use T para responder no modo terminal.', colors('yellow'))
        try: win.refresh()
        except curses.error: pass
        return None
    box=curses.newwin(height,width,(h-height)//2,(w-width)//2)
    box.keypad(True)
    value=''
    try:
        curses.curs_set(0 if choices else 1)
    except curses.error:
        pass
    try:
        while True:
            box.erase(); box.box()
            put(box,1,2,title,curses.A_BOLD|colors('pink'))
            for idx,line_ in enumerate(textwrap.wrap(detail,width-5)[:2]): put(box,2+idx,2,line_)
            if choices:
                put(box,5,2,'[S] Sim     [N] Não     [Enter] padrão: '+choices,colors('yellow'))
                put(box,7,2,'Esc = cancelar resposta / voltar ao terminal',colors('muted'))
            else:
                put(box,5,2,'Resposta: '+ ('•'*len(value) if secret else value[-(width-16):]))
                put(box,6,2,('Enter: '+(default or '(vazio)')+' · Esc: terminal') if allowed is not None else 'Enter confirma · Esc cancela',colors('muted'))
            box.refresh(); key=box.get_wch()
            if key=='\x1b': return None
            if choices:
                if key in ('s','S','y','Y'): return 's'
                if key in ('n','N'): return 'n'
                if key in ('\n','\r'): return choices
            else:
                if key in ('\n','\r'):
                    if allowed is None: return value
                    try: return choice_response(value, allowed, default)
                    except ValueError: value = ''
                if key in ('\x7f','\b',curses.KEY_BACKSPACE): value=value[:-1]
                elif isinstance(key,str) and key.isprintable() and len(value)<250: value+=key
    finally:
        try:
            curses.curs_set(0)
        except curses.error:
            pass


# ----------------------------------------------------------------------
# TELAS E NAVEGAÇÃO
# ----------------------------------------------------------------------
def draw_v3(win, st: State, visible: list[int], cursor: int, top: int,
            mode: str, review_scroll: int, digest: str) -> None:
    """V6 responsive dashboard; stable execution IDs and keyboard actions."""
    h, w = win.getmaxyx()
    win.erase()
    if installer_small(h,w):
        put(win, 1, 2, 'Mínimo 36x14. Q sai.', colors('yellow'))
        win.refresh()
        return
    wide,pane,list_height = dashboard_layout(h,w)
    selected = len(st.selected)
    compatible = sum(step.name not in st.blocked for step in st.steps)
    icon_mode = installer_icons()
    compact = installer_compact(h,w)
    heading = (' ' if icon_mode == 'nerd' else '') + 'DARFINOS'
    put(win, 0, 2, heading, curses.A_BOLD | colors('pink'))
    counter = f'{selected}/{compatible} marcadas'
    put(win, 0, w-len(counter)-2, counter, colors('green') | curses.A_BOLD)
    if w>=65:
        put(win, 0, 17, 'PRÉVIA' if st.dry_run else 'INSTALADOR', curses.A_BOLD)
    line(win, 1)
    profile = st.profile_name or 'personalizado'
    if st.distribution in ('artix','proot'): profile='S: Arch Suite (backend legado bloqueado)'
    put(win, 2, 2, f'{st.distribution.upper()} · {profile}' if compact else f'{st.distribution.upper()} · {profile} · {st.source}', colors('muted'))
    flags = ('AUTO' if st.yes else 'INTERATIVO')+' · '+('REINSTALAR' if st.force_modules else 'DETECTAR')
    put(win, 3, 2, flags, colors('muted'))
    bar_x=len(flags)+4
    put(win, 3, bar_x, progress_meter(selected,compatible,max(0,w-bar_x-2)),colors('green'))
    line(win, 4)
    if mode == 'list':
        scope = 'Marcadas' if st.show_selected else 'Todas' if st.show_blocked else 'Compatíveis'
        filter_label = st.search or st.group_filter or scope
        put(win, 5, 2, f'{len(visible)} etapas · {filter_label}'[:pane-4], curses.A_BOLD | colors('pink'))
        for pos in range(top, min(len(visible), top + list_height)):
            step = st.steps[visible[pos]]
            y = 6 + pos - top
            active = pos == cursor
            checked = step.name in st.selected
            attr = curses.A_REVERSE if active else 0
            if active:
                put(win, y, 1, ' ' * (pane - 2), attr)
            marker = installer_marker(icon_mode, checked, step.name in st.blocked, step.name in st.warnings)
            status_tag = (' ' if icon_mode == 'nerd' else 'OK ') if st.statuses.get(step.name, '').startswith('installed:') else ''
            risk_tag = '! ' if step.name in st.warnings or step.name in RISK_STEPS or step.name.startswith('lab_') else ''
            label = f'{marker} {risk_tag}{status_tag}{display_title(st, step)}'
            if wide:
                label += ' · ' + step.group.split(' (')[0]
            put(win, y, 2, label[:pane-4], attr | colors('muted' if step.name in st.blocked else 'yellow' if step.name in st.warnings else 'green' if checked else 'pink' if active else 'muted'))
        if not visible:
            put(win, 6, 2, 'Sem resultados. ] mostra bloqueadas.', colors('yellow'))
        if wide:
            x = pane + 1
            for y in range(5, h-3): put(win, y, x, '│', colors('muted'))
            put(win, 5, x+2, '02  INSPEÇÃO DA ETAPA', curses.A_BOLD | colors('pink'))
            if visible:
                step = st.steps[visible[cursor]]
                details = inspection_lines(st, step)
                yy = 7
                for item in details:
                    for part in textwrap.wrap(item, max(12, w-x-5),
                                              break_long_words=False) or ['']:
                        if yy >= h-3:
                            break
                        put(win, yy, x+2, part)
                        yy += 1
        else:
            detail_y = h-6 if compact else h-8
            line(win, detail_y)
            if visible:
                step = st.steps[visible[cursor]]
                explanation, example = display_explanation(st, step)
                put(win, detail_y+1, 2, display_title(st, step), curses.A_BOLD | colors('pink'))
                detail = st.blocked.get(step.name) or st.warnings.get(step.name) or explanation
                if not compact and step.name not in st.blocked:
                    detail += ' · ' + ('Pacotes: ' + package_summary(st.packages.get(step.name, []), 3))
                available = h-3-(detail_y+2)
                for i, part in enumerate(textwrap.wrap(detail, max(1,w-4))[:available]):
                    put(win, detail_y+2+i, 2, part)
        for row,left,_,label,_ in footer_controls(w):
            put(win,h-2+row,left,label,colors('yellow')|curses.A_BOLD)
    else:
        put(win, 5, 2, 'REVISÃO · Enter executar', curses.A_BOLD | colors('pink'))
        chosen = [step for step in st.steps if step.name in st.selected]
        rows = []
        risky = [step.name for step in chosen
                 if step.name in RISK_STEPS or step.name.startswith('lab_')]
        if risky:
            rows.append(f'ALTO IMPACTO ({len(risky)}): ' + ', '.join(risky[:5]) +
                        ('…' if len(risky) > 5 else ''))
            rows.append('')
        for step in chosen:
            risk = '!' if step.name in RISK_STEPS or step.name.startswith('lab_') else ' '
            rows.append(f' {risk}{display_title(st, step)} [{step.name}]')
            rows.append('    '+display_explanation(st, step)[0])
            if step.name in st.statuses:
                rows.append('    Estado local: ' + st.statuses[step.name])
            packages = st.packages.get(step.name, [])
            rows.append('    Pacotes (prévia parcial): ' + package_summary(packages, 7))
        missing = st.missing()
        if missing:
            rows += ['', 'DEPENDÊNCIAS PENDENTES']
            rows += [f' ! {name}: {", ".join(deps)}' for name, deps in missing.items()]
        if st.yes and any(name.startswith('lab_') for name in st.selected):
            rows += ['', 'Labs exige modo interativo. Pressione Y para desligar -y.']
        rows += ['', '! = etapa de alto impacto (Labs ou mudança profunda do sistema).',
                 'D: incluir dependências   Y: alternar -y   X: forçar reinstalação   B: aplicativos',
                 'Termux: instalação via pkg, sem sudo.' if st.distribution == 'termux' else 'ATENÇÃO: o instalador pode executar comandos com sudo.']
        wrapped = []
        for row in rows:
            wrapped.extend(textwrap.wrap(row, max(12, w-4), break_long_words=False,
                                         replace_whitespace=False) or [''])
        offset = min(review_scroll, max(0, len(wrapped) - max(1, h - 9)))
        for i, row in enumerate(wrapped[offset:offset + h - 9]):
            put(win, 6+i, 2, row)
        put(win, h-2, 2, 'Enter executar · Esc voltar · ↑↓ rolar', colors('muted'))
    put(win, h-1 if mode == 'review' else h-3, 2, st.message[:w-4], colors('yellow'))
    win.refresh()

def indie_screen(win, st, allow_changes=True):
    """Separate V6 catalog, never changes the legacy installer selection."""
    try:
        import darfinos_indie as indie
        groups = ["Todos"] + indie.catalog()["groups"]
    except (ImportError, ValueError, OSError) as exc:
        st.message = "Indie: " + str(exc)
        return
    group = cursor = top = 0
    search = ""
    selected = set()
    use_aur = False
    catalog_items = indie.catalog()["tools"]
    while True:
        query = normalize_search(search)
        items = [x for x in catalog_items if (group == 0 or x["group"] == groups[group]) and query in normalize_search(" ".join((x["id"],x["title"],x.get("display_title",""),x["description"],x.get("example",""),x["group"])))]
        h, w = win.getmaxyx()
        win.erase()
        if h < 14 or w < 44:
            put(win, 1, 1, "Indie: mínimo 44x14; Esc volta.")
            win.refresh()
            if win.getch() in (27, ord("q"), ord("Q")): return
            continue
        height = max(1,h-10)
        cursor = max(0,min(cursor,len(items)-1))
        top = max(0,min(top,max(0,len(items)-height)))
        if cursor < top: top = cursor
        if cursor >= top+height: top = cursor-height+1
        put(win,0,2,"◆ DARFINOS V6 / INDIE WORKSTATION",curses.A_BOLD | colors("pink"))
        line(win,1)
        put(win,2,2,f"{groups[group]} · {len(items)} itens · {len(selected)} marcados · {st.distribution} · AUR: {'ON' if use_aur else 'OFF'}",colors("yellow"))
        put(win,3,2,"Busca: "+(search or "(todos)"))
        for pos in range(top,min(len(items),top+height)):
            item = items[pos]
            supported = st.distribution in item["distros"]
            marker = "×" if not supported else "■" if item["id"] in selected else "◇" if item["mode"] != "package" else "□"
            put(win,4+pos-top,2,f"{marker} {item.get('display_title',item['title'])} · {item['group']}",curses.A_REVERSE if pos == cursor else 0)
        if items:
            item=items[cursor]
            details=textwrap.wrap(item["description"],max(10,w-4))[:2]
            for i,part in enumerate(details): put(win,h-6+i,2,part,colors("muted"))
            put(win,h-4,2,"Ex.: "+item.get("example",""),colors("yellow"))
        else: put(win,4,2,"Nenhum resultado · / para buscar",colors("muted"))
        line(win,h-3)
        for row,left,_,label,_ in indie_controls(w):
            put(win,h-2+row,left,label,colors("yellow")|curses.A_BOLD)
        win.refresh()
        key=win.getch()
        if key in (27,ord("q"),ord("Q")): return
        if key==curses.KEY_MOUSE:
            event=mouse_event()
            shortcut=indie_footer_key(event,h,w)
            if shortcut is not None: key=shortcut
            else:
                action,index=mouse_list_action(event,top,len(items),4,height,w-1)
                if action in ("up","down"): cursor+=-3 if action=="up" else 3; continue
                if index is None: continue
                cursor=index
                if action=="focus": continue
                key=ord(" ") if action=="toggle" else 10
        if key==27: return
        if key in (ord("a"),ord("A")):
            if st.distribution not in ("arch","cachyos"):
                scroll_screen(win,"AUR","Desabilitado nesta distribuição.")
            elif use_aur: use_aur=False
            else: use_aur=prompt(win,"AUR pode executar PKGBUILDs. Digite AUR para autorizar:")=="AUR"
        elif key in (9,curses.KEY_BTAB): group=(group+(1 if key==9 else -1))%len(groups); cursor=top=0
        elif key in (curses.KEY_DOWN,ord("j")): cursor+=1
        elif key in (curses.KEY_UP,ord("k")): cursor-=1
        elif key in (curses.KEY_NPAGE,curses.KEY_PPAGE): cursor+=height if key==curses.KEY_NPAGE else -height
        elif key==curses.KEY_HOME: cursor=top=0
        elif key==curses.KEY_END: cursor=max(0,len(items)-1)
        elif key==ord("/"):
            value=prompt(win,"Buscar no catálogo Indie:",search)
            if value is not None: search=value; cursor=top=0
        elif key==ord(" ") and items:
            item=items[cursor]
            if item["id"] in selected: selected.remove(item["id"])
            elif item["mode"]=="package" and st.distribution in item["distros"]: selected.add(item["id"])
        elif key in (10,13) and items:
            item=items[cursor]
            scroll_screen(win,item.get("display_title",item["title"]),"\n".join([item["description"],"", "EXEMPLO: "+item.get("example",""),"ID: "+item["id"],"Modo: "+item["mode"],"Distribuições: "+", ".join(item["distros"]),"Arch: "+", ".join(item["arch"]),"AUR: "+", ".join(item["aur"]),"Dependências: "+", ".join(item.get("extra_arch",[])),"Termux: "+", ".join(item["termux"]),item["note"],item["upstream"]]))
        elif key in (ord("h"),ord("H")):
            if not allow_changes:
                scroll_screen(win,"INDIE · DRY-RUN","Hub bloqueado em dry-run.")
                continue
            curses.def_prog_mode()
            curses.endwin()
            try:
                subprocess.run([sys.executable,str(LOCAL.parent/"darfinos_indie.py"),"hub"],check=False)
            finally:
                curses.reset_prog_mode()
                win.refresh()
        elif key in (ord("r"),ord("R"),ord("x"),ord("X")) and selected:
            action="install" if key in (ord("x"),ord("X")) else "plan"
            if action=="install" and not allow_changes:
                scroll_screen(win,"INDIE · DRY-RUN","Instalação bloqueada no modo dry-run.")
                continue
            curses.def_prog_mode()
            curses.endwin()
            try:
                argv=[sys.executable,str(LOCAL.parent/"darfinos_indie.py"),action,*sorted(selected)]
                if use_aur: argv.append("--aur")
                if action=="install": argv.append("--apply")
                result=subprocess.run(argv,check=False)
                print("\nCódigo:",result.returncode)
                input("Enter para voltar...")
            except (OSError,EOFError,KeyboardInterrupt):
                pass
            finally:
                curses.reset_prog_mode()
                win.refresh()


def suite_screen(win, st, allow_changes=True):
    path=LOCAL.parent/"darfinos_suite.py"
    if not path.is_file():
        scroll_screen(win,"ARCH SUITE","Snapshot incompleto. Atualize o checkout completo.")
        return
    if not allow_changes or st.dry_run:
        scroll_screen(win,"ARCH SUITE · DRY-RUN","Menu de instalação bloqueado em dry-run. Use darfinos_suite.py doctor, desktop list, setup list ou mobile list.")
        return
    curses.def_prog_mode()
    curses.endwin()
    try:
        subprocess.run([sys.executable,str(path),"menu"],check=False)
    except (OSError,KeyboardInterrupt):
        pass
    finally:
        curses.reset_prog_mode()
        enable_mouse()
        win.refresh()


def ui_v3(win, st: State, digest: str, allow_updates: bool = True) -> str:
    try:
        curses.curs_set(0)
    except curses.error:
        pass
    win.keypad(True)
    init_darfinos_palette()
    enable_mouse()
    mode, current, top, scroll = 'list', 0, 0, 0
    while True:
        h, w = win.getmaxyx()
        st.enforce_compatibility()
        visible = st.filtered()
        current = max(0, min(current, len(visible)-1))
        wide,pane,height = dashboard_layout(h,w)
        top = max(0, min(top, max(0, len(visible)-height)))
        if current < top: top = current
        if current >= top+height: top = current-height+1
        draw_v3(win, st, visible, current, top, mode, scroll, digest)
        key = win.getch()
        if key == curses.KEY_RESIZE: continue
        if key in (ord('q'), ord('Q')): return 'quit'
        if installer_small(h,w):
            if mode == 'review' and key in (27, curses.KEY_LEFT): mode = 'list'
            continue
        if key == curses.KEY_MOUSE:
            event=mouse_event()
            if mode=='review':
                if event and event[0] in ('up','down'): scroll=max(0,scroll+(-3 if event[0]=='up' else 3))
                continue
            shortcut=footer_key(event,h,w)
            if shortcut is not None: key=shortcut
            else:
                action,index=mouse_list_action(event,top,len(visible),6,height,pane)
                if action in ('up','down'): current+=-3 if action=='up' else 3; continue
                if index is None: continue
                current=index
                if action=='focus': continue
                key=ord(' ') if action=='toggle' else ord('?')
        if key == ord('q'): return 'quit'
        if mode == 'list' and key == 27: return 'quit'
        if mode == 'list' and key == ord(']'):
            st.show_blocked = not st.show_blocked
            st.group_filter = ''
            current = top = 0
            st.message = 'Bloqueadas visíveis' if st.show_blocked else 'Somente etapas compatíveis'
            continue
        if mode == 'list' and key == 9:
            groups = installer_groups(st)
            pos = groups.index(st.group_filter) if st.group_filter in groups else 0
            st.group_filter = groups[(pos+1)%len(groups)]
            current = top = 0
            st.message = 'Grupo: '+(st.group_filter or 'Todos')
            continue
        if mode=='list' and key in (ord('s'),ord('S')):
            suite_screen(win,st,allow_updates)
            continue
        if st.distribution in ('artix','proot') and mode=='list' and key not in (ord('?'),curses.KEY_F1,curses.KEY_DOWN,curses.KEY_UP,curses.KEY_NPAGE,curses.KEY_PPAGE,curses.KEY_HOME,curses.KEY_END,ord('j'),ord('k'),ord('/')):
            st.message='Use S para Arch Suite; módulos antigos bloqueados neste ambiente.'
            continue
        if mode == 'review':
            if key in (ord('?'), curses.KEY_F1): help_screen(win)
            elif key in (27, curses.KEY_LEFT): mode = 'list'
            elif key in (curses.KEY_DOWN, ord('j')): scroll += 1
            elif key in (curses.KEY_UP, ord('k')): scroll = max(0, scroll-1)
            elif key in (ord('d'), ord('D')): st.add_deps()
            elif key in (ord('y'), ord('Y')): st.yes = not st.yes
            elif key in (ord('x'), ord('X')): st.force_modules = not st.force_modules
            elif key in (ord('b'), ord('B')): apps_screen(win, st, CURRENT_SCRIPT)
            elif key in (10, 13) and st.selected:
                if st.yes and any(name.startswith('lab_') for name in st.selected):
                    st.message = 'Labs exige modo interativo. Pressione Y para desligar -y.'
                else:
                    return 'run'
            continue
        if key == ord('?') and visible:
            scroll_screen(win, 'INSPEÇÃO DA ETAPA', '\n'.join(inspection_lines(st, st.steps[visible[current]])))
        elif key in (ord('?'), curses.KEY_F1): help_screen(win)
        elif key in (curses.KEY_DOWN, ord('j')): current += 1
        elif key in (curses.KEY_UP, ord('k')): current -= 1
        elif key == curses.KEY_NPAGE: current += height
        elif key == curses.KEY_PPAGE: current -= height
        elif key == curses.KEY_HOME: current = 0
        elif key == curses.KEY_END: current = len(visible)-1
        elif key == ord(' ') and visible:
            name = st.steps[visible[current]].name
            if name in st.blocked: st.message = st.blocked[name]
            elif name in st.selected: st.selected.remove(name)
            else: st.selected.add(name)
        elif key in (ord('g'), ord('G')) and visible:
            group = st.steps[visible[current]].group
            names = {s.name for s in st.steps if s.group == group and s.name not in st.blocked and s.name not in st.warnings}
            if group.startswith('DarfinOS Labs'):
                st.message = 'Labs: selecione projetos individualmente com L ou Espaço.'
            elif names <= st.selected: st.selected -= names
            else: st.selected |= names
        elif key in (ord('a'), ord('A')):
            candidates = {name for name in st.lookup if not name.startswith('lab_') and name not in st.blocked and name not in st.warnings}
            if candidates & RISK_STEPS and prompt(win, 'Etapas de alto impacto. Digite MARCAR para confirmar:') != 'MARCAR':
                st.message = 'Seleção ampla cancelada.'
                continue
            st.selected = candidates
            st.message = 'Marcadas etapas tradicionais. Labs requer seleção individual.'
        elif key in (ord('n'), ord('N')): st.selected.clear()
        elif key in (ord('f'), ord('F')): st.show_selected = not st.show_selected; current = top = 0
        elif key == ord('/'):
            value = prompt(win, 'Buscar etapas:', st.search)
            if value is not None: st.search = value; current = top = 0
        elif key in (ord('d'), ord('D')): st.add_deps()
        elif key in (ord('p'), ord('P')): profile_screen(win, st)
        elif key in (ord('o'), ord('O')): preset_screen(win, st)
        elif key in (ord('i'), ord('I')):
            st.message = 'Consultando módulos locais…'
            draw_v3(win, st, visible, current, top, mode, scroll, digest)
            inspect_steps(st)
        elif key in (ord('x'), ord('X')):
            st.force_modules = not st.force_modules
            st.message = 'Reinstalação: ' + ('FORÇADA' if st.force_modules else 'com detecção automática')
        elif key in (ord('b'), ord('B')): apps_screen(win, st, CURRENT_SCRIPT)
        elif key in (ord('m'), ord('M')):
            if st.distribution == 'termux': st.message = 'Termux: use pkg update / pkg upgrade.'
            else: maintenance_screen(win)
        elif key in (ord('l'), ord('L')):
            if st.distribution == 'termux': st.message = 'Labs gráficos desabilitados no Termux.'
            else: labs_screen(win, st, CURRENT_SCRIPT)
        elif key in (ord('c'), ord('C')):
            if st.distribution == 'termux':
                detected = termux_installed_packages()
                scroll_screen(win, 'TERMUX · SISTEMA', '\n'.join(['Android / Termux nativo', 'Pacotes: ' + str(len(detected) if detected is not None else 'indisponível'), 'HOME: ' + str(Path.home()), 'Atualizações: pkg update / pkg upgrade']))
            else: control_center_screen(win)
        elif key == ord('J'):
            report = diagnose_script(CURRENT_SCRIPT)
            lines = ['Distribuição: ' + st.distribution, 'SHA256: ' + report['script_sha256'], f"Etapas: {report['steps']} · Labs: {report['labs']} · Presets: {len(report['presets'])}", '', 'ERROS:', *report['errors'], '', 'AVISOS:', *report['warnings'], '', 'BLOQUEADAS:', *[n + ': ' + reason for n, reason in sorted(st.blocked.items())], '', 'REVISÃO:', *[n + ': ' + reason for n, reason in sorted(st.warnings.items())], '', '--manifest · --compare-presets · --runs · --doctor-json']
            scroll_screen(win, 'DIAGNÓSTICO · SOMENTE LEITURA', '\n'.join(lines))
        elif key == ord('K'):
            if st.distribution == 'termux': st.message = 'Use V para auditoria de pacotes no Termux.'
            else: usage_screen(win)
        elif key in (ord('e'), ord('E')): indie_screen(win, st, allow_updates)
        elif key in (ord('w'), ord('W')): styles_screen(win, st, allow_updates)
        elif key in (ord('v'), ord('V')): audit_screen(win, st)
        elif key in (ord('t'), ord('T')): launch_topgrade(win, st, allow_updates)
        elif key in (ord('z'), ord('Z')): recovery_screen(win, st, CURRENT_SCRIPT)
        elif key in (ord('h'), ord('H')): history_screen(win)
        elif key in (ord('y'), ord('Y')): st.yes = not st.yes
        elif key in (ord('r'), ord('R'), 10, 13): mode = 'review'; scroll = 0
        elif key in (ord('u'), ord('U')): return 'refresh'

def help_screen(win) -> None:
    """Ajuda em contexto, aberta com ? ou F1 em qualquer tela."""
    scroll_screen(win, 'AJUDA · TECLAS E SEGURANÇA', KEY_HELP, allow_help=False)

def labs_screen(win, st: State, script: Path) -> None:
    """Catálogo navegável. Espaço apenas marca etapa opcional."""
    try:
        projects = labs_catalog(script)
    except (OSError, ValueError) as exc:
        st.message = 'Labs: ' + str(exc)
        return
    cursor, top = 0, 0
    while True:
        h, w = win.getmaxyx()
        win.erase()
        if h < 13 or w < 48:
            put(win, 1, 2, 'Labs exige 48x13. Esc retorna.')
            win.refresh()
            if win.getch() in (27, ord('q'), ord('Q')): return
            continue
        height = max(1, h-8)
        if cursor < top: top = cursor
        if cursor >= top+height: top = cursor-height+1
        put(win, 0, 2, '◆ DARFINOS LABS · PROJETOS ORIGINAIS', curses.A_BOLD | colors('pink'))
        line(win, 1)
        put(win, 2, 2, 'Instalações Labs são opcionais e interativas.', colors('yellow'))
        for idx in range(top, min(len(projects), top+height)):
            project = projects[idx]
            step = project['step']
            selected = bool(step and step in st.selected)
            marker = '■' if selected else '□' if step else '·'
            label=step_title(st.lookup[step]) if step in st.lookup else project['id']
            caption = f'{marker} {label} [{project["risk"]}] {project["mode"]}'
            put(win, 3+idx-top, 2, caption[:w-4],
                (curses.A_REVERSE if idx == cursor else 0) |
                (colors('green') if selected else 0))
        current = projects[cursor]
        line(win, h-5)
        put(win, h-4, 2, current['description'][:w-4])
        put(win, h-3, 2, current['url'][:w-4], colors('yellow'))
        put(win, h-2, 2, '↑↓ mover · Enter detalhes · Espaço selecionar · Esc sair'[:w-4],
            colors('muted'))
        put(win, h-1, 2, 'Selecionar não executa; revisar antes da instalação.'[:w-4], colors('muted'))
        win.refresh()
        key = win.getch()
        if key in (27, ord('q'), ord('Q')): return
        if key==curses.KEY_MOUSE:
            action,index=mouse_list_action(mouse_event(),top,len(projects),3,height,w-1)
            if action in ('up','down'): cursor=max(0,min(len(projects)-1,cursor+(-3 if action=='up' else 3))); continue
            if index is None: continue
            cursor=index; current=projects[cursor]
            if action=='focus': continue
            key=ord(' ') if action=='toggle' else 10
        if key in (curses.KEY_DOWN, ord('j')): cursor = min(len(projects)-1, cursor+1)
        elif key in (curses.KEY_UP, ord('k')): cursor = max(0, cursor-1)
        elif key == curses.KEY_NPAGE: cursor = min(len(projects)-1, cursor+height)
        elif key == curses.KEY_PPAGE: cursor = max(0, cursor-height)
        elif key in (10, 13):
            detail = '\n'.join([
                'PROJETO: ' + current['id'],
                'NÍVEL: ' + current['risk'],
                'MÉTODO: ' + current['mode'],
                'ETAPA: ' + (current['step'] or 'guia manual'), '',
                current['description'],
                'EXEMPLO: '+step_explanation(st.lookup[current['step']])[1] if current['step'] in st.lookup else '',
                st.lookup[current['step']].detail if current['step'] in st.lookup else '', '',
                'LINK UPSTREAM:', current['url'], '',
                'Projetos independentes. O catálogo não instala nada ao abrir.'
            ])
            scroll_screen(win, 'DARFINOS LABS · '+current['id'], detail)
        elif key == ord(' '):
            step = current['step']
            if not step or step not in st.lookup:
                st.message = current['id'] + ': somente guia manual.'
            elif step in st.blocked:
                st.message = st.blocked[step]
            elif step in st.selected:
                st.selected.remove(step)
                st.message = step + ' desmarcado.'
            else:
                st.selected.add(step)
                st.message = step + ' marcado; confirme dependências e riscos.'

def profile_screen(win, st: State) -> None:
    profiles = [p.stem for p in profile_paths()]
    text = 'Perfis: ' + (', '.join(profiles) or '(nenhum)')
    value = prompt(win, text[:60] + ' · nome do perfil:', st.profile_name.replace(':', '-'))
    if value is None: return
    action = prompt(win, 'S salvar / L carregar / E excluir:', 'S')
    if action is None: return
    try:
        if action.lower() == 's': save_named(st, value)
        elif action.lower() == 'l': load_named(st, value)
        elif action.lower() == 'e':
            if re.fullmatch(r'[\w-]{1,40}', value):
                if prompt(win, f'Digite EXCLUIR para apagar {value}:') != 'EXCLUIR':
                    st.message = 'Exclusão cancelada.'
                    return
                (PROFILE_DIR / f'{value}.json').unlink()
                st.message = f'Perfil {value} excluído.'
    except (OSError, ValueError) as exc:
        st.message = str(exc)

def preset_screen(win, st: State) -> None:
    lines = ['PRESETS OFICIAIS · nenhum executa comandos ao selecionar', '']
    for index, (name, (description, _)) in enumerate(PRESETS.items(), 1):
        count = len(preset_selection(name, st.steps))
        lines.append(f'{index}. {name:<12} {count:>2} etapas · {description}')
    lines.extend(['', 'Full inclui etapas arriscadas (Bedrock, firewall), mas NÃO inclui Labs.',
                  'Chicago95 e Workstation são Labs: use retro/workstation ou a tecla L.',
                  'Todos os presets exigem revisão antes de executar.'])
    scroll_screen(win, 'PRESETS', '\n'.join(lines))
    value = prompt(win, 'Preset (' + '/'.join(PRESETS) + '):')
    if value:
        try:
            apply_preset(st, value.strip().lower())
        except ValueError as exc:
            st.message = str(exc)

def styles_screen(win, st: State, allow_changes: bool) -> None:
    if st.distribution in ('omarchy', 'termux', 'unsupported'):
        st.message = 'Termux: selecione terminal_extras e fonts.' if st.distribution == 'termux' else 'Use os temas nativos; a Oficina está desabilitada nesta distribuição.'
        return
    profiles = list(control.STYLE_PROFILES)
    options = {str(i): key for i, key in enumerate(profiles, 1)}
    lines = [f"1–{len(profiles)}: prévia de perfil · P: paleta · H: histórico · U: desfazer · X: Xfce", ""]
    lines += [f"{i}. {key} · {control.STYLE_PROFILES[key]}" for i, key in enumerate(profiles, 1)]
    lines += ["", "Os presets instalam pacotes. Os perfis abaixo alteram arquivos selecionados no HOME.",
              "No SonicDE, reinicie os aplicativos Qt ou a sessão para ver o Kvantum.",
              "Window Maker: selecione DarfinOS-1995 no menu de estilos após aplicar.",
              "i3 Notebook: instale lab_i3_notebook em Labs. Entre novamente na sessão i3 após aplicar.",
              "Gruvbox Dark: uma paleta para GTK, Qt/Kvantum, KDE, shell e Notebook; requer lab_kvantum."]
    scroll_screen(win, "◆ DARFINOS · PERFIS DE PERSONALIZAÇÃO", "\n".join(lines))
    action = prompt(win, f"Perfil 1–{len(profiles)} / P paleta / H histórico / U desfazer / X Xfce:")
    if not action:
        return
    try:
        action = action.strip().lower()
        if action == 'x':
            scroll_screen(win, "PRÉVIA · CHICAGO95 NO XFCE", control.xfce_look())
            if allow_changes and (prompt(win, "Digite APLICAR para mudar tema e cursor:") or "").lower() == 'aplicar':
                scroll_screen(win, "CHICAGO95", control.xfce_look(apply=True))
        elif action == 'p':
            path = prompt(win, "Caminho do wallpaper:")
            if path:
                report = control.theme_palette(Path(path))
                scroll_screen(win, "PALETA · MATUGEN",
                              "\n".join(f"{k}: {v}" for k, v in report.items()) +
                              "\n\nUse a cor primary na prévia de um perfil.")
        elif action == 'h':
            scroll_screen(win, "HISTÓRICO DE PERSONALIZAÇÃO", "\n".join(control.style_history()) or "Sem aplicações.")
        elif action == 'u':
            history = control.style_history()
            if not history:
                st.message = 'Nenhuma aplicação para desfazer.'
                return
            run = prompt(win, "Identificador da aplicação:", history[0])
            if run:
                scroll_screen(win, "PRÉVIA · DESFAZER", control.style_undo(run))
                if allow_changes and (prompt(win, "Digite DESFAZER para aplicar:") or "").lower() == 'desfazer':
                    scroll_screen(win, "PERSONALIZAÇÃO · RESTAURADA", control.style_undo(run, apply=True))
        elif action in options:
            profile = options[action]
            default_accent = control.GRUV_ACCENT if profile == "gruvbox-dark" else control.DEFAULT_ACCENT
            accent = prompt(win, "Cor de destaque (#RRGGBB):", default_accent)
            if accent is None:
                return
            plan, preview = control.style_preview(profile, accent)
            scroll_screen(win, "PRÉVIA DE PERSONALIZAÇÃO", preview)
            if not allow_changes:
                st.message = '--dry-run ativo. A prévia não alterou arquivos.'
                return
            if profile in ("i3-notebook", "adwaita-yellow", "gruvbox-dark"):
                count = sum(old != new for old, new in plan.values())
                label = {"i3-notebook": "i3 Notebook", "adwaita-yellow": "Adwaita Yellow global",
                         "gruvbox-dark": "Gruvbox Dark global"}[profile]
                if count and (prompt(win, f"Digite APLICAR para atualizar {count} arquivos de {label}:") or "").lower() == "aplicar":
                    report = control.style_apply(profile, plan, list(plan))
                    scroll_screen(win, "PERSONALIZAÇÃO", report)
                return
            selected = []
            for rel, (old, new) in plan.items():
                if old == new:
                    continue
                answer = prompt(win, ("Substituir " if old is not None else "Criar ") + rel + "? S/n", "n")
                if (answer or "").lower() in ('s', 'sim'):
                    selected.append(rel)
            if selected and (prompt(win, f"Digite APLICAR para alterar {len(selected)} arquivos:") or "").lower() == 'aplicar':
                scroll_screen(win, "PERSONALIZAÇÃO", control.style_apply(profile, plan, selected))
    except (OSError, ValueError, RuntimeError, TypeError, KeyError, subprocess.TimeoutExpired) as exc:
        scroll_screen(win, "PERSONALIZAÇÃO · ERRO", str(exc))

def usage_screen(win) -> None:
    """Auditoria de uso: relatório somente leitura, sem sudo e sem remoções."""
    try:
        report = control.usage_report(control.usage_audit())
    except (OSError, ValueError, RuntimeError, subprocess.TimeoutExpired) as exc:
        report = f"Não foi possível concluir a auditoria: {exc}\nNenhum pacote foi alterado."
    scroll_screen(win, "AUDITORIA DE USO · SOMENTE LEITURA", report)


def control_center_screen(win) -> None:
    """Resumo local somente leitura. Ferramentas de recuperação são opt-in no CLI."""
    status = control.system_status()
    maintenance = control.maintenance_status()
    lines = [
        "DarfinOS · Control Center  /  diagnóstico de estado",
        "",
        "Distribuição: " + status.get("distribution", "desconhecida"),
        "Gerenciador: " + str(status.get("package_manager") or "indisponível"),
        "Pacotes instalados: " + str(status["packages_installed"] if status["packages_installed"] is not None else "indisponível"),
        "Sistema de arquivos /: " + str(status["filesystem"] or "indisponível"),
        "Espaço livre no HOME (GiB): " + str(status["free_home_gib"]),
        "Última execução: " + str(status["last_run"] or "nenhum histórico"),
        "Perfis: " + (", ".join(status["profiles"]) or "nenhum"),
        "",
        "Ferramentas encontradas:"
    ]
    lines += ["  " + name + ": " + ("sim" if installed else "não")
              for name, installed in status["tools"].items()]
    pending = maintenance["config_review"]["pending"]
    lines += ["", "Revisão de .pacnew/.pacsave: " + ("indisponível" if pending is None else str(len(pending))),
              *["  " + entry for entry in (pending or [])],
              "", "Atualizadores (somente detecção):",
              "  Topgrade: " + ("disponível" if maintenance["tools"]["topgrade"] else "ausente"),
              "  Arch-Update: " + ("disponível" if maintenance["tools"]["arch-update"] else "ausente"),
              "  Applet: " + ("disponível" if maintenance["tools"]["arch-update-tray"] else "ausente"),
              "  Autostart: " + (", ".join(maintenance["arch_update_autostart_entries"]) or "não detectado"),
              "  Timer de usuário: " + str(maintenance["user_timers"]["arch_update_detected"]),
              "  Verificação detalhada: python3 darfinos_control.py maintenance --json",
              "", "Controle de perfis e cópias de segurança (terminal):",
              "  python3 darfinos_control.py profile-export NOME perfil.json",
              "  python3 darfinos_control.py profile-import perfil.json NOME",
              "  python3 darfinos_control.py profile-diff BASE DESTINO",
              "  python3 darfinos_control.py backup ~/darfinos-config.zip",
              "  python3 darfinos_control.py restore ~/darfinos-config.zip",
              "  W · Oficina de Temas / perfis de personalização",
              "  python3 darfinos_control.py maintenance --json · pendências pacnew/pacsave",
              "  python3 darfinos_control.py maintenance-timer enable · aviso semanal opcional",
              "",
              "Restauração é prévia por padrão; --apply e --overwrite exigem decisão explícita.",
              "Cópias podem conter dados privados: não compartilhe os arquivos ZIP."]
    scroll_screen(win, "◆ DARFINOS · CONTROL CENTER", "\n".join(lines))

def audit_screen(win, st: State) -> None:
    report = audit_selected(st, CURRENT_SCRIPT)
    rows = [
        "Auditoria local de pacotes / prévia estática parcial",
        f"{report['selected_steps']} etapas · {report['packages_previewed']} pacotes previstos",
        "Instalado: " + str(report["counts"]["instalado"]) +
        " · Não detectado: " + str(report["counts"]["não detectado"]) +
        " · Indisponível: " + str(report["counts"]["indisponível"]),
        "",
    ]
    for step, packages in report["steps"].items():
        rows.append("[" + step + "]")
        if not packages:
            rows.append("  (sem pacotes literais na prévia; não significa instalado)")
        for item in packages:
            rows.append(f"  {item['manager']}: {item['name']} · {item['status']}")
    rows += ["", "Não é garantia de integridade nem de uma etapa ter sido concluída.",
             "Pacotes opcionais, condicionais e variáveis podem ficar fora da lista."]
    scroll_screen(win, "◆ CONTROL CENTER · AUDITORIA", "\n".join(rows))

def maintenance_screen(win) -> None:
    items = maintenance_items()
    index = top = 0
    while True:
        h, w = win.getmaxyx()
        win.erase()
        put(win, 0, 2, '◆ CENTRAL DE MANUTENÇÃO  ·  somente leitura',
            curses.A_BOLD | colors('pink'))
        line(win, 1)
        if h < 10 or w < 36:
            put(win, 3, 2, 'Amplie o terminal (mínimo 36x10). Q sai.', colors('yellow'))
            put(win, h - 2, 2, 'Esc voltar · Q sair', colors('muted'))
            win.refresh()
            key = win.getch()
            if key in (27, ord('q'), ord('Q')): return
            continue
        visible = max(1, (h - 4) // 2)
        top = max(0, min(top, max(0, len(items) - visible)))
        if index < top: top = index
        if index >= top + visible: top = index - visible + 1
        for slot, (title, desc, _) in enumerate(items[top:top + visible]):
            i = top + slot
            attr = curses.A_REVERSE if i == index else 0
            put(win, 3 + slot * 2, 3, ('▶ ' if i == index else '  ') + title, attr)
            put(win, 4 + slot * 2, 6, desc, colors('muted'))
        put(win, h - 2, 2, 'Enter consultar · ↑↓ navegar · Esc voltar', colors('muted'))
        win.refresh()
        key = win.getch()
        if key in (27, ord('q'), ord('Q')): return
        if key in (curses.KEY_DOWN, ord('j')): index = min(len(items)-1, index+1)
        if key in (curses.KEY_UP, ord('k')): index = max(0, index-1)
        if key in (10, 13) and items:
            title, _, cmd = items[index]
            scroll_screen(win, title + '  ·  ' + shlex.join(cmd), safe_maintenance(cmd))

def history_screen(win) -> None:
    records = read_json(HISTORY, [])
    lines = ['Histórico de downloads (SHA-256, UTC):', '']
    for rec in reversed(records[-40:]):
        lines.append(f"{rec.get('time', '?')[:19]}  {rec.get('sha256', '?')[:16]}  {rec.get('status', '?')}")
    lines += ['', 'Diff mais recente:', '']
    diff = CACHE / 'last.diff'
    if diff.exists():
        lines += diff.read_text(encoding='utf-8', errors='replace').splitlines()[:1000]
    else:
        lines.append('Nenhuma diferença registrada ainda.')
    scroll_screen(win, 'HISTÓRICO DO GITHUB', '\n'.join(lines))

def apps_screen(win, st: State, script: Path):
    """Pesquisa fuzzy pelo nome; origem e etapa têm filtros separados."""
    if st.distribution == 'termux':
        rows = termux_package_rows(st, script)
        native, flat = termux_installed_packages(), None
    else:
        rows = inventory(script, st.selected)
        native, flat = installed_packages()
    def status(origin: str, pkg: str) -> str:
        available = flat if origin == 'flatpak' else native
        if available is None:
            return 'indisponível'
        return 'instalado' if pkg in available else 'não encontrado'
    entries = [(step, origin, pkg, status(origin, pkg)) for step, origin, pkg in rows]
    search, origin_filter, offset = '', 'todos', 0
    origins = ('todos', 'pkg') if st.distribution == 'termux' else ('todos', 'pacman', 'aur', 'flatpak')
    while True:
        ranked = []
        for entry in entries:
            if origin_filter != 'todos' and entry[1] != origin_filter:
                continue
            score = package_match_score(search, entry[2])
            if score is not None:
                ranked.append((score, entry))
        ranked.sort(key=lambda item: (-item[0], item[1][2].casefold()))
        filtered = [entry for _, entry in ranked]
        h, w = win.getmaxyx()
        height = max(1, h - 7)
        offset = max(0, min(offset, max(0, len(filtered) - height)))
        win.erase()
        put(win, 0, 2, f'◆ PACOTES · {len(filtered)}/{len(entries)} resultados',
            curses.A_BOLD | colors('pink'))
        line(win, 1)
        put(win, 2, 2, (f'Busca: {search or "(todos)"}  |  Origem: {origin_filter}')[:max(0, w - 4)],
            colors('yellow'))
        put(win, 3, 2, f'{"ETAPA":<17} {"ORIGEM":<9} {"PACOTE":<38} STATUS'[:max(0,w-4)],
            curses.A_BOLD)
        for index, (step, origin, pkg, status) in enumerate(filtered[offset:offset + height]):
            row = f'{step:<17} {origin:<9} {pkg:<38} {status}'
            put(win, 4 + index, 2, row[:max(0, w - 4)])
        if not filtered:
            put(win, 4, 2, 'Nenhum pacote corresponde à pesquisa.', colors('muted'))
        put(win, h - 2, 2, 'Prévia: escolhas dinâmicas podem depender da instalação.'[:max(0,w-4)],
            colors('muted'))
        put(win, h - 1, 2, '/ buscar · O origem · C limpar · ↑↓ rolar · Esc voltar'[:max(0,w-4)],
            colors('yellow'))
        win.refresh()
        key = win.getch()
        if key in (27, ord('q'), ord('Q')):
            return
        if key==curses.KEY_MOUSE:
            event=mouse_event()
            if event and event[0] in ('up','down'): offset+=-3 if event[0]=='up' else 3
            continue
        if key == ord('/'):
            value = prompt(win, 'Pesquisar nome do pacote:', search)
            if value is not None:
                search, offset = value.strip(), 0
        elif key in (ord('o'), ord('O')):
            origin_filter = origins[(origins.index(origin_filter) + 1) % len(origins)]
            offset = 0
        elif key in (ord('c'), ord('C')):
            search, origin_filter, offset = '', 'todos', 0
        elif key in (curses.KEY_DOWN, ord('j')):
            offset += 1
        elif key in (curses.KEY_UP, ord('k')):
            offset -= 1
        elif key == curses.KEY_NPAGE:
            offset += height
        elif key == curses.KEY_PPAGE:
            offset -= height
        elif key == curses.KEY_HOME:
            offset = 0
        elif key == curses.KEY_END:
            offset = max(0, len(filtered) - height)

def recovery_screen(win, st: State, script: Path):
    path, record = latest_run()
    if record is None:
        st.message = 'Nenhuma instalação anterior registrada na V4.2.'
        return
    try:
        selection, warning = recovery_selection(st, script, record)
    except ValueError as exc:
        scroll_screen(win, 'RECUPERAÇÃO BLOQUEADA', str(exc) + '\n\nRegistro: ' + str(path))
        return
    details = [f'Registro: {path.name}', f'Origem: {record.get("started_at", "?")}',
               f'Estado: {record.get("state", "?")}', f'SHA256: {record["script_sha256"][:20]}', '',
               'Concluídas anteriormente: ' + ', '.join(n for n,v in record['statuses'].items() if v in ('DONE','ALREADY')),
               '', 'Serão selecionadas para nova tentativa:', *('  - '+n+' ['+record['statuses'].get(n,'?')+']' for n in sorted(selection)),
               '', warning, '', 'A retomada NÃO desfaz mudanças anteriores.']
    scroll_screen(win, 'DIAGNÓSTICO DA ÚLTIMA INSTALAÇÃO', '\n'.join(details))
    answer = prompt(win, 'Selecionar etapas pendentes? Digite RETOMAR para confirmar:')
    if answer == 'RETOMAR':
        st.selected = selection
        st.message = f'Retomada de {path.name}: {len(selection)} etapas. Revise antes de executar.'
        st.recovery_parent = path.name

def launch_topgrade(win, st: State, allow_updates: bool = True) -> None:
    """Execução interativa no terminal real; sem sudo automático ou shell."""
    if not allow_updates:
        st.message = 'Modo --dry-run ativo; Topgrade não será executado.'
        return
    if st.distribution != 'arch':
        st.message = 'Use o atualizador nativo da distribuição; Topgrade desabilitado aqui.'
        return
    executable = shutil.which('topgrade')
    if not executable:
        st.message = 'Topgrade não instalado. Execute a etapa maintenance primeiro.'
        return
    curses.def_prog_mode()
    curses.endwin()
    try:
        print('\nDARFINOS · ATUALIZAR SISTEMA COM TOPGRADE')
        print('O Topgrade pode atualizar pacman/AUR, Flatpak e outras ferramentas detectadas.')
        print('Revise as solicitações de senha e as transações apresentadas pelo atualizador.')
        answer = input('Iniciar Topgrade agora? [s/N]: ').strip().lower()
        if answer in ('s', 'sim'):
            try:
                status = subprocess.run([executable], check=False).returncode
                st.message = f'Topgrade terminou com código {status}.'
            except OSError as exc:
                st.message = f'Falha ao executar Topgrade: {exc}'
        else:
            st.message = 'Atualização cancelada.'
        input('\nPressione Enter para retornar à TUI...')
    except (EOFError, KeyboardInterrupt):
        st.message = 'Atualização cancelada.'
    finally:
        curses.reset_prog_mode()
        win.refresh()


# ----------------------------------------------------------------------
# EXECUÇÃO ACOMPANHADA
# ----------------------------------------------------------------------
def _install_draw(win, names, status, current, tail, elapsed, log_mode, count, waiting, packages):
    """V5 live installation cockpit; statuses come only from Bash events."""
    h, w = win.getmaxyx()
    win.erase()
    if h < 15 or w < 48:
        put(win, 0, 1, 'Terminal pequeno. Amplie para 48x15.', colors('yellow'))
        win.refresh()
        return
    done = sum(status.get(n) in ('DONE','ALREADY') for n in names)
    fail = sum(status.get(n) == 'FAIL' for n in names)
    skip = sum(status.get(n) == 'SKIP' for n in names)
    total = len(names)
    finished = done + fail + skip
    spinner = '◐◓◑◒'[int(time.monotonic()*5)%4]
    put(win, 0, 2, '◆ DARFINOS  /  V5 LIVE', curses.A_BOLD | colors('pink'))
    put(win, 0, max(29, w-22), f'{int(elapsed)//60:02d}:{int(elapsed)%60:02d}  {spinner}', colors('yellow'))
    line(win, 1)
    put(win, 2, 2, f'AGORA  {current or "Preparando ambiente / autenticação"}'[:w-4], curses.A_BOLD)
    put(win, 3, 2, f'✓ {done} concluídas', colors('green'))
    put(win, 3, 22, f'✗ {fail} falhas', colors('red'))
    put(win, 3, 39, f'– {skip} ignoradas', colors('yellow'))
    put(win, 4, 2, progress_meter(finished, total, max(8, w-6)), colors('green'))
    put(win, 5, 2, f'{finished}/{total} etapas encerradas  ·  {len(packages)} pacotes registrados  ·  progresso por etapa', colors('muted'))
    line(win, 6)
    available = max(1, h-11)
    if log_mode:
        put(win, 7, 2, 'LOG AO VIVO  /  L VOLTA  /  T RESPONDE PROMPTS', curses.A_BOLD | colors('pink'))
        display = [(str(t), 'muted') for t in list(tail)[-available:]]
    else:
        put(win, 7, 2, 'ESTADO DAS ETAPAS  /  L MOSTRA LOGS', curses.A_BOLD | colors('pink'))
        display = []
        for name in names:
            flag = status.get(name, 'PEND')
            sym, color = visual_status(flag)
            display.append((f'{sym} {name:<23} {flag}', color))
        if len(display) > available:
            idx = names.index(current) if current in names else 0
            offset = max(0, min(idx-available//2, len(display)-available))
            display = display[offset:offset+available]
    for i, (entry, color) in enumerate(display):
        put(win, 8+i, 2, entry[:w-4], colors(color))
    line(win, h-3)
    put(win, h-2, 2, ('● AGUARDANDO RESPOSTA  ·  ' if waiting else '') + 'L painel/logs · T terminal · Ctrl+C interrompe', colors('yellow'))
    put(win, h-1, 2, 'Prompts reconhecidos abrem modais; T abre o terminal para prompts desconhecidos.', colors('muted'))
    win.refresh()

def apply_event(evt, statuses, packages, current):
    """Single state reducer for live and replayed Bash protocol events."""
    parts = evt.split(':', 2)
    transitions = {'STEP_START':'RUN', 'STEP_DONE':'DONE', 'STEP_ALREADY':'ALREADY', 'STEP_FAIL':'FAIL', 'STEP_SKIP':'SKIP'}
    if len(parts) >= 2 and parts[0] in transitions and parts[1] in statuses:
        statuses[parts[1]] = transitions[parts[0]]
        if parts[0] == 'STEP_START': current = parts[1]
    elif len(parts) == 3 and parts[0] == 'PKG':
        packages.update((parts[1], p) for p in parts[2].split())
    return current


def stream_install_v4(cmd: list[str], step_names: list[str], logfile: Path, journal=None, run_data=None) -> int:
    """PTY para stdin/stdout; pipe dedicado para eventos; curses para monitoramento."""
    logfile.parent.mkdir(parents=True,exist_ok=True)
    master,slave=pty.openpty()
    er,ew=os.pipe()
    os.set_inheritable(ew,True)
    env=os.environ.copy(); env['DARFINOS_EVENT_FD']=str(ew)
    try:
        proc=subprocess.Popen(cmd,stdin=slave,stdout=slave,stderr=slave,
                              start_new_session=True,pass_fds=(ew,),env=env)
    except BaseException:
        for fd in (master,slave,er,ew):
            try: os.close(fd)
            except OSError: pass
        raise
    os.close(slave);os.close(ew)
    for fd in (master,er): os.set_blocking(fd,False)
    statuses={n:'PEND' for n in step_names}; tail=collections.deque(maxlen=1200)
    packages=set(); current=''; log_mode=False; waiting=False
    started=time.monotonic(); event_buf=b''; output_buf=''
    active_fds={master,er}
    def feed_master(data: bytes) -> None:
        """Write to a nonblocking PTY without aborting on EAGAIN/EIO."""
        view=memoryview(data)
        while view:
            try:
                written=os.write(master,view)
                view=view[written:]
            except BlockingIOError:
                select.select([],[master],[],0.05)
            except OSError:
                return
    def run(win):
        nonlocal current,log_mode,waiting,event_buf,output_buf
        try: curses.curs_set(0)
        except curses.error: pass
        try: win.keypad(True);win.nodelay(True)
        except curses.error: pass
        init_darfinos_palette()
        with logfile.open('wb') as log:
            while True:
                _install_draw(win,step_names,statuses,current,tail,time.monotonic()-started,
                              log_mode,0,waiting,packages)
                for fd in select.select(list(active_fds),[],[],0.12)[0] if active_fds else []:
                    if fd==er:
                        try: chunk=os.read(er,65536)
                        except BlockingIOError: chunk=b''
                        if not chunk:
                            active_fds.discard(er)
                        event_buf+=chunk
                        while b'\n' in event_buf:
                            raw,event_buf=event_buf.split(b'\n',1)
                            evt=raw.decode('utf-8','replace').strip()
                            if journal is not None: update_run(journal, run_data, event=evt)
                            parts=evt.split(':',2); typ=parts[0]
                            current=apply_event(evt,statuses,packages,current)
                            if typ.startswith('STEP_'): waiting=False
                            if typ=='PROMPT_CONFIRM' and len(parts)==3:
                                default=parts[1];question=parts[2]
                                waiting=True;_install_draw(win,step_names,statuses,current,tail,time.monotonic()-started,log_mode,0,waiting,packages)
                                response=_modal(win,'Confirmação do instalador',question,'s' if default=='s' else 'n')
                                if response is not None:
                                    feed_master((response+'\n').encode()); waiting=False
                                else: log_mode=True
                            elif typ=='PROMPT_CHOOSE' and len(parts)==3:
                                opts=parts[2].split(':',1)
                                default=parts[1]; question=opts[1] if len(opts)>1 else parts[2]
                                waiting=True
                                response=_modal(win,'Escolha uma opção',question+'  ['+opts[0]+']',allowed=opts[0],default=default)
                                if response is not None:
                                    feed_master((response+'\n').encode()); waiting=False
                                else:log_mode=True
                    else:
                        try:chunk=os.read(master,65536)
                        except (BlockingIOError,OSError):chunk=b''
                        if not chunk:
                            active_fds.discard(master)
                        if chunk:
                            log.write(chunk);log.flush()
                            clean=ANSI_ESCAPE.sub('',chunk.decode('utf-8','replace')).replace('\r','\n')
                            output_buf+=clean
                            if len(output_buf)>100000:output_buf=output_buf[-50000:]
                            while '\n' in output_buf:
                                row,output_buf=output_buf.split('\n',1)
                                if row.strip():tail.append(row[-500:])
                            # Password prompt is not emitted by Bash; detect common sudo text.
                            probe=output_buf[-250:]
                            if not waiting and re.search(r'(?i)(?:\[sudo\].*password|\[sudo\].*senha|senha para .*:|password for .*:)\s*$',probe):
                                waiting=True
                                password=_modal(win,'Senha do sudo','Digite a senha para autenticar o instalador.',secret=True)
                                if password is not None:
                                    feed_master((password+'\n').encode()); waiting=False
                                else:log_mode=True
                                output_buf=''
                try:key=win.getch()
                except curses.error:key=-1
                if key in (ord('l'),ord('L')):log_mode=not log_mode
                elif key in (ord('t'),ord('T')):
                    # Use curses suspension for full fidelity with arbitrary prompts.
                    curses.def_prog_mode();curses.endwin()
                    print('\n[Terminal interativo: Ctrl+] volta ao painel; Ctrl+C interrompe]\n',flush=True)
                    import tty
                    old=termios.tcgetattr(sys.stdin.fileno())
                    tty.setraw(sys.stdin.fileno())
                    try:
                        while proc.poll() is None:
                            ready,_,_=select.select([sys.stdin.fileno(),master,er],[],[],0.1)
                            if sys.stdin.fileno() in ready:
                                data=os.read(sys.stdin.fileno(),1024)
                                if b'\x1d' in data:break
                                if b'\x03' in data:
                                    try:os.killpg(proc.pid,signal.SIGINT)
                                    except ProcessLookupError:pass
                                elif data:feed_master(data)
                            if master in ready:
                                try:chunk=os.read(master,65536)
                                except OSError:chunk=b''
                                if chunk:
                                    os.write(sys.stdout.fileno(),chunk)
                                    log.write(chunk);log.flush()
                            if er in ready:
                                try:chunk=os.read(er,65536)
                                except OSError:chunk=b''
                                event_buf+=chunk
                                # Eventos serão processados ao voltar ao painel.
                                if len(event_buf)>200000:event_buf=event_buf[-100000:]
                    finally:
                        termios.tcsetattr(sys.stdin.fileno(),termios.TCSADRAIN,old)
                        # Processa eventos recebidos durante o terminal integral.
                        while b'\n' in event_buf:
                            raw,event_buf=event_buf.split(b'\n',1)
                            evt=raw.decode('utf-8','replace').strip()
                            if journal is not None: update_run(journal, run_data, event=evt)
                            current=apply_event(evt,statuses,packages,current)
                            if evt.startswith('STEP_'): waiting=False
                        curses.reset_prog_mode();win.refresh()
                elif key==3:
                    try:os.killpg(proc.pid,signal.SIGINT)
                    except ProcessLookupError:pass
                if proc.poll() is not None:
                    # Drain pending output/events before leaving.
                    if not active_fds or not select.select(list(active_fds),[],[],0.15)[0]:break
            while b'\n' in event_buf:
                raw,event_buf=event_buf.split(b'\n',1)
                evt=raw.decode('utf-8','replace').strip()
                if journal is not None: update_run(journal, run_data, event=evt)
                apply_event(evt,statuses,packages,current)
            for n in step_names:
                if statuses[n]=='RUN':statuses[n]='FAIL'
            _install_draw(win,step_names,statuses,current,tail,time.monotonic()-started,True,0,False,packages)
            put(win,win.getmaxyx()[0]-1,2,'Finalizado. Pressione qualquer tecla para sair.',colors('yellow'))
            win.nodelay(False);win.getch()
    try:
        curses.wrapper(run)
    finally:
        for fd in (master,er):
            try:os.close(fd)
            except OSError:pass
        if proc.poll() is None:
            try:os.killpg(proc.pid,signal.SIGINT)
            except ProcessLookupError:pass
            try:proc.wait(timeout=3)
            except subprocess.TimeoutExpired:
                try:os.killpg(proc.pid,signal.SIGKILL)
                except ProcessLookupError:pass
                proc.kill();proc.wait()
    result = proc.wait()
    if journal is not None: update_run(journal, run_data, code=result)
    return result


# ----------------------------------------------------------------------
# LINHA DE COMANDO (somente leitura por padrão)
# ----------------------------------------------------------------------
def main() -> int:
    ap = argparse.ArgumentParser(
        description='DarfinOS TUI V6 · curses · sem pip',
        epilog=('Exemplos (todos sem instalar):\n'
                '  python3 DarfinOSInstallScript-TUI.py --plan --preset i3\n'
                '  python3 DarfinOSInstallScript-TUI.py --explain lab_i3_notebook\n'
                '  python3 DarfinOSInstallScript-TUI.py --check-modules\n'
                '  python3 DarfinOSInstallScript-TUI.py --keys\n\n'
                'Abra sem opções para a interface interativa; tecle ? dentro dela para ajuda.'),
        formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument('--version', action='version', version=f'DarfinOS TUI {__version__}')
    ap.add_argument('--keys', action='store_true', help='Lista os atalhos do TUI sem abrir a interface')
    ap.add_argument('--list-steps', action='store_true', help='Lista etapas, grupos e descrições sem sudo')
    ap.add_argument('--explain', metavar='ETAPA', help='Detalha uma etapa (deps, pacotes e estado local)')
    ap.add_argument('script', nargs='?', type=Path, help='Script Bash local (opcional)')
    ap.add_argument('--local', action='store_true', help='Usa script Bash ao lado do TUI')
    ap.add_argument('--fetch', action='store_true', help='Consulta o GitHub em vez do Bash local')
    ap.add_argument('--dry-run', action='store_true', help='Não executa instalação')
    ap.add_argument('--empty', action='store_true', help='Inicia sem selecionar etapas')
    ap.add_argument('--profile', help='Carrega perfil salvo')
    ap.add_argument('--history', action='store_true', help='Mostra histórico em texto')
    ap.add_argument('--resume', action='store_true', help='Pré-seleciona etapas não concluídas da última execução')
    ap.add_argument('--runs', action='store_true', help='Lista execuções registradas')
    ap.add_argument('--preset', choices=tuple(PRESETS), help='Pré-seleciona um preset oficial')
    ap.add_argument('--distribution', action='store_true', help='Compatibilidade JSON sem sudo')
    ap.add_argument('--list-presets', action='store_true', help='Lista os presets sem abrir a TUI')
    ap.add_argument('--labs', action='store_true', help='Catálogo Labs JSON (somente leitura)')
    ap.add_argument('--lab-info', metavar='NOME', help='Dados de um projeto Labs em JSON')
    ap.add_argument('--manifest', action='store_true', help='Imprime manifesto JSON parcial, sem executar o Bash')
    ap.add_argument('--doctor', action='store_true', help='Audita Bash, etapas e dependências sem instalar')
    ap.add_argument('--doctor-json', action='store_true', help='Emite diagnóstico estruturado em JSON')
    ap.add_argument('--status-json', action='store_true', help='Mostra estado local sem sudo ou alterações')
    ap.add_argument('--audit', action='store_true', help='Audita pacotes de um perfil/preset sem instalar')
    ap.add_argument('--check-modules', action='store_true', help='Consulta módulos verificáveis; JSON sem sudo')
    ap.add_argument('--check-startup', action='store_true', help='Verifica módulos antes da TUI; por padrão, I consulta sob demanda')
    ap.add_argument('--compare-presets', nargs=2, metavar=('ORIGEM', 'DESTINO'),
                    help='Compara dois presets sem modificar o sistema')
    ap.add_argument('--plan', action='store_true', help='Mostra as etapas de um preset sem executar')
    args = ap.parse_args()

    def cli_script():
        """Resolve the Bash backend for interactive and non-interactive flags."""
        if args.script:
            script = args.script.expanduser().resolve()
            if not script.is_file(): ap.error(f'Não encontrado: {script}')
            return script
        if args.fetch and not args.local:
            try: return fetch_version()[0]
            except (OSError, RuntimeError, ValueError) as exc: ap.error(str(exc))
        script = LOCAL.expanduser().resolve()
        if not script.is_file(): ap.error(f'Não encontrado: {script}')
        return script

    if args.distribution:
        script = cli_script()
        distro, blocked, warnings = distribution_compatibility(script)
        print(json.dumps({'distribution': distro, 'blocked': blocked, 'warnings': warnings}, ensure_ascii=False, indent=2))
        return 0
    if args.keys:
        print(KEY_HELP)
        return 0
    if args.list_steps or args.explain:
        script = cli_script()
        try:
            steps = parse_script(script)
            if args.list_steps:
                for step in steps:
                    print(f'{step.name:<20} {step.group:<24} {step.desc}')
                return 0
            step = next((s for s in steps if s.name == args.explain), None)
            if step is None: ap.error('Etapa desconhecida: ' + args.explain)
            st = State(steps=steps, source='Consulta local', selected={step.name})
            st.distribution, st.blocked, st.warnings = distribution_compatibility(script)
            load_package_preview(st, script)
            try:
                checks = module_checks(script)
                if step.name in checks:
                    item = checks[step.name]
                    st.statuses[step.name] = item['status'] + ': ' + item['reason']
            except ValueError:
                pass
            print('\n'.join(inspection_lines(st, step)))
            reverse = [s.name for s in steps if step.name in s.deps and s.name != step.name]
            if reverse:
                print('\nNECESSÁRIA PARA: ' + ', '.join(reverse))
            return 0
        except (OSError, ValueError) as exc:
            ap.error(str(exc))
    if args.check_modules:
        script = cli_script()
        try:
            checks = module_checks(script)
            print(json.dumps({'schema': 1, 'modules': checks,
                              'complete': sum(x['status'] == 'installed' for x in checks.values()),
                              'note': 'Apenas installed permite pular; partial e unknown exigem revisão.'},
                             ensure_ascii=False, indent=2))
            return 0
        except ValueError as exc:
            ap.error(str(exc))
    if args.status_json:
        print(json.dumps(control.system_status(), ensure_ascii=False, indent=2))
        return 0
    if args.labs or args.lab_info:
        script = cli_script()
        try:
            projects = labs_catalog(script)
            if args.lab_info:
                project = next((p for p in projects if p['id'] == args.lab_info), None)
                if not project: ap.error('Projeto desconhecido: '+args.lab_info)
                print(json.dumps(project, ensure_ascii=False, indent=2))
            else:
                print(json.dumps({'schema': 1, 'projects': projects}, ensure_ascii=False, indent=2))
            return 0
        except (OSError, ValueError) as exc:
            ap.error(str(exc))
    if args.list_presets:
        for name, (description, _) in PRESETS.items():
            print(f'{name:<12} {description}')
        return 0
    if args.manifest:
        script = cli_script()
        print(json.dumps(build_manifest(script), ensure_ascii=False, indent=2))
        return 0
    if args.compare_presets:
        script = cli_script()
        try:
            report = compare_presets(parse_script(script), *args.compare_presets)
            print(json.dumps(report, ensure_ascii=False, indent=2))
            return 0
        except (OSError, ValueError) as exc:
            ap.error(str(exc))
    if args.audit:
        script = cli_script()
        try:
            steps = parse_script(script)
            distro, blocked, warnings = distribution_compatibility(script)
            initial = args.preset or (distro if distro in ('termux', 'omarchy', 'cachyos') else 'minimal')
            st = State(steps, 'Auditoria local', selected=preset_selection(initial, steps))
            if distro != 'unsupported':
                st.distribution, st.blocked, st.warnings = distro, blocked, warnings
                apply_preset(st, initial)
            if args.profile:
                load_named(st, args.profile)
                st.enforce_compatibility()
            report = audit_selected(st, script)
            report.update({'distribution': distro, 'blocked': blocked, 'warnings': warnings, 'executable_steps': sorted(st.selected - blocked.keys()), 'hypothetical': distro == 'unsupported'})
            print(json.dumps(report, ensure_ascii=False, indent=2))
            return 0
        except (OSError, ValueError) as exc:
            ap.error(str(exc))
    if args.doctor or args.doctor_json or args.plan:
        script = cli_script()
        try:
            if args.doctor or args.doctor_json:
                report = diagnose_script(script)
                if args.doctor_json:
                    print(json.dumps(report, ensure_ascii=False, indent=2))
                else:
                    print(f"DarfinOS Doctor · {report['steps']} etapas · SHA256 {report['script_sha256'][:12]}")
                    print(f"Presets: {len(report['presets'])} · Labs: {report['labs']} · "
                          f"Erros: {len(report['errors'])} · Avisos: {len(report['warnings'])}")
                    for error in report['errors']:
                        print('ERRO:', error)
                    for warning in report['warnings']:
                        print('AVISO:', warning)
                    if report['ready']:
                        print('OK: estrutura de etapas e sintaxe do instalador válidas.')
                        print('Dica: --keys lista os atalhos; --plan --preset i3 mostra um plano.')
                return 0 if report['ready'] else 1
            steps = parse_script(script)
            state = State(steps, 'Plano local')
            distro, blocked, warnings = distribution_compatibility(script)
            state.distribution, state.blocked, state.warnings = distro, blocked, warnings
            initial = args.preset or (distro if distro in ('termux', 'omarchy', 'cachyos') else 'minimal')
            if distro == 'unsupported':
                state.selected = preset_selection(initial, steps)
            else:
                apply_preset(state, initial)
            if args.profile:
                load_named(state, args.profile)
                if distro != 'unsupported': state.enforce_compatibility()
            selected = state.selected
            print('Distribuição:', distro, '· consulte --distribution para restrições')
            if distro == 'unsupported': print('Plano hipotético: execução bloqueada neste ambiente.')
            load_package_preview(state, script)
            source = f'perfil: {args.profile}' if args.profile else f'preset: {initial}'
            print(f"Plano DarfinOS · {source} · {len(selected)} etapas")
            for step in steps:
                if step.name in selected:
                    print(f"  {step.name:<20} {step.desc}")
                    print("    " + (step.detail or step.desc))
                    print("    Pacotes (prévia parcial): " + package_summary(state.packages.get(step.name, []), 8))
            missing = state.missing()
            if missing:
                print('Dependências ausentes na seleção:', missing)
            try:
                print('Comando: ' + shlex.join(command(script, state)))
            except ValueError:
                pass
            print('Somente leitura. Nenhuma instalação foi iniciada.')
            return 2 if missing else 0
        except (OSError, ValueError) as exc:
            ap.error(str(exc))
    if args.runs:
        for path in sorted(RUN_DIR.glob('run-*.json'), reverse=True):
            data = read_json(path, {})
            print(path.name, data.get('state'), data.get('exit_code'), data.get('started_at'))
        return 0
    if args.history:
        for rec in read_json(HISTORY, []): print(rec)
        return 0
    if os.geteuid() == 0 and not args.dry_run:
        ap.error('Execute como usuário normal, não como root')
    if not sys.stdin.isatty() or not sys.stdout.isatty():
        ap.error('Precisa de um terminal interativo')
    try:
        locale.setlocale(locale.LC_ALL, '')
    except locale.Error:
        pass
    os.environ.setdefault('ESCDELAY', '25')
    script = cli_script()
    origin = 'GitHub/main' if args.fetch and not args.script and not args.local else 'Arquivo local'
    parse_script(script)
    previous_state = None
    previous_digest = None
    while True:
        global CURRENT_SCRIPT
        CURRENT_SCRIPT = script
        digest = sha(script)
        steps = parse_script(script)
        # Nunca marcar Bedrock, firewall ou alterações avançadas por padrão.
        distro, blocked, warnings = distribution_compatibility(script)
        initial = distro if distro in ('cachyos', 'omarchy', 'termux') else 'minimal'
        st = State(steps=steps, source=origin, selected=set(),
                   profile_name='manual', distribution=distro, blocked=blocked, warnings=warnings, dry_run=args.dry_run)
        if previous_state is not None:
            st.selected = previous_state.selected & st.lookup.keys()
            st.yes = previous_state.yes
            st.force_modules = previous_state.force_modules
            st.profile_name = previous_state.profile_name
            st.search = previous_state.search
            st.show_selected = previous_state.show_selected
            st.show_blocked = previous_state.show_blocked
            st.group_filter = previous_state.group_filter
            st.recovery_parent = previous_state.recovery_parent if previous_digest == digest else None
            st.enforce_compatibility()
        elif not args.empty:
            apply_preset(st, initial)
        load_package_preview(st, script)
        if previous_state is not None and previous_digest == digest and previous_state.distribution == distro and previous_state.checked_at is not None and time.monotonic() - previous_state.checked_at < 60:
            st.statuses = previous_state.statuses.copy()
            st.checked_at = previous_state.checked_at
            st.message = 'Detecção recente (prévia); I atualiza. Bash verifica ao instalar.'
        elif args.check_startup:
            print('Consultando módulos locais…', file=sys.stderr, flush=True)
            inspect_steps(st)
        else:
            st.message = 'Inicialização rápida: I consulta módulos; Bash verifica ao instalar.'
        if args.preset and previous_state is None:
            try: apply_preset(st, args.preset)
            except ValueError as exc: ap.error(str(exc))
        if args.profile and previous_state is None:
            try: load_named(st, args.profile)
            except ValueError as exc: st.message = str(exc)
        if args.resume and previous_state is None:
            _, old = latest_run()
            if not old: ap.error('Nenhuma execução anterior registrada')
            try:
                st.selected, st.message = recovery_selection(st, script, old)
            except ValueError as exc: ap.error(str(exc))
            st.recovery_parent = latest_run()[0].name
        st.enforce_compatibility()
        try: action = curses.wrapper(ui_v3, st, digest, not args.dry_run)
        except KeyboardInterrupt: return 130
        if action == 'quit': return 0
        if action == 'refresh':
            previous_state, previous_digest = st, digest
            if args.script or args.local:
                print('Fonte local: atualize o arquivo manualmente ou rode sem --local.')
                input('Enter para continuar...')
            else:
                try: script, origin, _ = fetch_version()
                except Exception as exc:
                    print('Erro de atualização:', exc)
                    input('Enter para continuar...')
            continue
        if action == 'run':
            cmd = command(script, st)
            print('Fonte:', origin)
            print('SHA256:', digest)
            print('Comando:', shlex.join(cmd))
            print('Etapas:', len(st.selected))
            if args.dry_run: return 0
            answer = input('Executar este script (pode pedir sudo)? [s/N]: ').strip().lower()
            if answer not in ('s', 'sim'): return 0
            timestamp = datetime.now().strftime('%Y%m%d-%H%M%S')
            log = LOG_DIR / f'install-{timestamp}.log'
            names = [s.name for s in steps if s.name in st.selected]
            journal, run_data = prepare_run(script, names, log, getattr(st, 'recovery_parent', None))
            code = stream_install_v4(cmd, names, log, journal, run_data)
            print(f'\nCódigo de saída: {code} | Log: {log}')
            return code


if __name__ == '__main__':
    sys.exit(main())
