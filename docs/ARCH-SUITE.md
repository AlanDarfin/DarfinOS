# DarfinOS Arch Suite · primeira fase

Instalador pós-instalação modular, inspirado no Archinstall, sem formatação ou mudança automática de boot, init, login, serviços ou drivers.

## Termux
```bash
python3 darfinos_suite.py mobile list
python3 darfinos_suite.py mobile install essentials files network productivity --apply
python3 darfinos_suite.py quiet-login --apply
python3 darfinos_suite.py mobile install proot --apply
python3 darfinos_suite.py proot install --apply
python3 darfinos_suite.py proot enter
python3 darfinos_suite.py proot update --apply
```
PRoot v4 usa alias nativo; v5 usa rootfs publicado pelo projeto na v4.34.2 com SHA256 fixado (AArch64, ARM, x86_64). Não apaga instalações existentes. O snapshot é antigo e requer atualização completa dentro do guest após instalação; não use como imagem atualizada sem executar pacman -Syu. ARM usa Arch Linux ARM, distinto do Arch x86_64. PRoot não oferece systemd funcional ou isolamento de segurança equivalente a VM; não use perfis de host nele. Termux:API requer aplicativo complementar compatível e permissões individuais. Alguns candidatos podem não estar no índice; instalação parcial requer confirmação separada. Não executa pkg upgrade automaticamente.

## Desktop e sistema
```bash
python3 darfinos_suite.py desktop list
python3 darfinos_suite.py desktop plan plasma
python3 darfinos_suite.py desktop install xfce --apply
python3 darfinos_suite.py setup list
python3 darfinos_suite.py setup install audio-pipewire network --apply
python3 darfinos_suite.py doctor
```
Perfis candidatos, não equivalentes à configuração integral do Archinstall. Expande grupos nativos quando disponíveis; não configura tema, greeter ou sessão automaticamente. Kernel apenas Arch/systemd. Omarchy preserva sessão atual.

## Artix
```bash
python3 darfinos_suite.py doctor
python3 darfinos_suite.py service sshd
python3 darfinos_suite.py service sshd --apply
```
Detecta OpenRC, runit, s6, dinit; se ambíguo não executa ações relacionadas ao init. Consulta somente repositórios Artix conhecidos para novas transações (não adiciona repositórios Arch). Pacotes de serviço específicos do init são candidatos, validados localmente; não ativa serviços automaticamente. A saída inclui comando de consulta e orientação. Backend legado bloqueado em Artix até portar todos os módulos, especialmente timers, XLibre/SonicDE e ajustes systemd. Nenhum init é substituído. A compatibilidade real dos desktops, grupos, nomes de serviços, PRoot e diferentes instalações Android ainda exige testes.

## Integração ao instalador

Tecla S na TUI principal abre Arch Suite, e `install.sh --suite desktop list` oferece CLI. `--dry-run` bloqueia o menu mutável. Backend legado reconhece Artix e PRoot, bloqueando todos os módulos antigos por segurança. O perfil terminal_extras do Termux cria ~/.hushlogin sem sobrescrever arquivo existente, instala configuração Fastfetch compacta isolada, saudação Fish e funções arch-enter/arch-list, com backup pelo mecanismo existente. Reabra uma sessão para aplicar. A configuração não desativa outros scripts de saudação pessoais, que podem precisar de revisão. Não altera teclas extras ainda.
