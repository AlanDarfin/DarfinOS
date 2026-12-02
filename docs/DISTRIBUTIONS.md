# Compatibilidade de distribuições

Detecta Arch, CachyOS e Omarchy (inclusive ID=arch com marcadores nativos). Outros derivados ficam em modo de consulta. Bash `--distribution` e TUI `--distribution` mostram restrições; `--preset cachyos` e `--preset omarchy` selecionam complementos. × indica bloqueio e ! indica aviso. Seleção explícita incompatível falha antes de sudo; modos em lote ignoram etapas protegidas.

CachyOS preserva pacman.conf, mirrors, repositórios, kernel e drivers. SonicDE/XLibre são opcionais e precisam de seleção explícita. Use ferramentas nativas para atualizações offline e drivers de 32 bits.

Omarchy preserva Hyprland e Wayland, repositórios e atualizador. sysupgrade usa o atualizador nativo, manutenção não instala Topgrade, OpenMono usa o seletor nativo. Labs e módulos não homologados ficam bloqueados. Steam/Wine opcional apenas x86_64. As transações precisam ser revistas; não há certificação de todas as combinações de pacotes nem testes em VMs reais ainda.
