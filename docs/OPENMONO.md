# OpenMono / OpenMono Nerd

DarfinOS uses the official OpenMono 1.001 families (SIL OFL 1.1). Run `bash DarfinOSInstallScript.sh --only fonts` to install the regular, bold, italic and bold italic TTFs of both families and apply system/user defaults. Existing Noto, DejaVu and JetBrains fonts remain available as fallbacks. Upstream release assets are pinned by SHA-256; no downloaded code is executed.

The Notebook lab installs the font assets without changing the active desktop. Apply the Notebook profile to use its OpenMono GTK, Qt, Rofi, Polybar and xterm settings. Curses TUIs inherit the terminal font; they do not control terminal typography. Open a new terminal or log out/in to see changes. Existing explicit settings in other terminal emulators may need manual selection of `OpenMono Nerd`. Linux virtual consoles cannot load TTFs directly.

The fonts module writes a system Fontconfig rule and updates selected keys in GTK and KDE/Konsole user configuration. Existing configuration files are backed up once with `.pre-openmono` suffix. To revert, remove `/etc/fonts/conf.d/99-darfinos-openmono.conf` and restore the backed-up preferences (or select your preferred fonts). No font files from other families are removed.

Check: `fc-match OpenMono`, `fc-match 'OpenMono Nerd'`, `fc-match sans-serif`, `fc-match monospace`. The upstream project is https://openmono.com/.
