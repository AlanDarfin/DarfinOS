# Compatibilidade entre distribuições

Detecta Arch, CachyOS e Omarchy (inclusive `ID=arch` com marcadores nativos), além do Termux nativo. Outros derivados ficam em modo de consulta. `bash DarfinOSInstallScript.sh --distribution` e `python3 DarfinOSInstallScript-TUI.py --distribution` mostram as restrições; os presets `cachyos`, `omarchy` e `termux` selecionam complementos. × indica bloqueio e ! indica aviso. Seleção explícita incompatível falha antes de sudo; modos em lote ignoram etapas protegidas.

CachyOS preserva `pacman.conf`, mirrors, repositórios, kernel e drivers. SonicDE/XLibre são opcionais e exigem seleção explícita. Use as ferramentas nativas para atualizações offline e drivers de 32 bits.

Omarchy preserva Hyprland e Wayland, repositórios e atualizador. `sysupgrade` usa o atualizador nativo, `maintenance` não instala Topgrade e OpenMono usa o seletor de fontes nativo. Labs e módulos não homologados ficam bloqueados. Steam/Wine é opcional apenas em x86_64. As transações precisam de revisão; não há certificação de todas as combinações de pacotes nem testes em VMs reais ainda.

Termux usa backend próprio (`scripts/termux.sh`): sem sudo, pacman, systemd, permissões Android ou desktop. Veja [Termux](TERMUX.md).

**Compatibilidade declarada não é homologação.** Consulte o [roadmap da 0.1.1](ROADMAP-0.1.1.md) e o [checklist de VM](VALIDACAO_VM.md).
