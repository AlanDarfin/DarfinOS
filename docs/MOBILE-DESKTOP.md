# Mobile Desktop · fase 2

## Pré-requisitos

Android com Termux, Arch PRoot existente e o aplicativo oficial Termux:X11 instalado manualmente.
APK: https://github.com/termux/termux-x11/releases/tag/nightly
Documentação: https://github.com/termux/termux-x11 e https://github.com/termux/proot-distro.

A partir do checkout DarfinOS, execute:

```bash
python3 darfinos_suite.py x11 status
python3 darfinos_suite.py x11 host --apply
python3 darfinos_suite.py x11 install xfce --apply
```

O host instala o repositório X11 oficial e o pacote complementar. O guest instala Xfce/terminal ou i3/i3status/dmenu/xterm, fontes, dbus e xdpyinfo com pacman -Syu --needed dentro do Arch; não faz upgrade parcial. Revise a transação e possíveis mudanças do guest. A identidade Arch ou Arch Linux ARM é verificada antes da mutação. Nenhum APK ou driver é instalado automaticamente. Disponibilidade de pacotes depende dos repositórios da arquitetura.

## Iniciar

Em uma sessão Termux dedicada:

```bash
python3 darfinos_suite.py x11 server --apply
```

Abra outra sessão Termux e execute:

```bash
python3 darfinos_suite.py x11 start xfce --apply
# ou
python3 darfinos_suite.py x11 start i3 --apply
```

O display padrão é :1, DPI 120. É possível ajustar --display 1..9 e --dpi 72..240; use o mesmo display em ambos os comandos. DPI e opções --legacy-drawing / --force-bgra têm efeito no servidor. O cliente não reinicia servidor existente. Abra o app Termux:X11 manualmente caso necessário. Encerre o desktop pelo próprio ambiente e o servidor pelo terminal dedicado (Ctrl+C). O servidor fica em primeiro plano, sem pkill, limpeza automática de sockets ou processos externos; não há garantia de encerrar processos órfãos após queda do Android. Não oferecemos persistência em segundo plano nesta fase.

O compartilhamento prefere --shared-x11 quando a versão suporta; versões antigas usam --shared-tmp. Requer --isolated, sem solicitar compartilhamento de HOME ou armazenamento. PRoot não é VM nem isolamento de segurança. X11 pode permitir que clientes do mesmo display inspecionem outros clientes. O servidor solicita -nolisten tcp. DISPLAY é passado ao comando interno, não ao ambiente host. Uma conexão xdpyinfo real deve funcionar antes de iniciar dbus-run-session e o desktop. Não inicia systemd, servidor de áudio, login manager, compositor Wayland, aceleração de GPU, nem altera SELinux.

Mobile Home: item Mobile Desktop. Menu Suite: opção 7. O diagnóstico consulta presença de binário, APK (quando visível ao Android) e socket; não declara sucesso gráfico a partir desses indicadores.

Testes offline validam opções, limites, comando de instalação, identidade guest, ausência de operações na prévia e falha de conexão. Testes Android reais, entrada por toque, DPI e GPU permanecem pendentes.
