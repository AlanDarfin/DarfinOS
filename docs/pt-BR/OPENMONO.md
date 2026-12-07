# OpenMono / OpenMono Nerd

O DarfinOS usa as famílias oficiais OpenMono 1.001 (SIL OFL 1.1). Rode `bash DarfinOSInstallScript.sh --only fonts` para instalar os TTFs regular, bold, itálico e bold itálico de ambas as famílias e aplicar os padrões do sistema/usuário. Noto, DejaVu e JetBrains permanecem como fallback. Os assets upstream são fixados por SHA-256; nenhum código baixado é executado.

O Labs do Notebook instala os arquivos da fonte sem alterar o desktop ativo. Aplique o perfil Notebook para usar as configurações OpenMono em GTK, Qt, Rofi, Polybar e xterm. As TUIs curses herdam a fonte do terminal; elas não controlam a tipografia dele. Abra um terminal novo ou entre novamente na sessão para ver as mudanças. Preferências explícitas em outros emuladores podem exigir seleção manual de `OpenMono Nerd`. Consoles virtuais Linux não carregam TTFs diretamente.

O módulo `fonts` escreve uma regra Fontconfig do sistema e atualiza chaves selecionadas em configurações GTK e KDE/Konsole do usuário. Arquivos existentes recebem backup único com sufixo `.pre-openmono`. Para reverter, remova `/etc/fonts/conf.d/99-darfinos-openmono.conf` e restaure as preferências salvas (ou escolha suas fontes). Nenhuma fonte de outras famílias é removida.

Verificação: `fc-match OpenMono`, `fc-match 'OpenMono Nerd'`, `fc-match sans-serif`, `fc-match monospace`. Projeto upstream: https://openmono.com/.
