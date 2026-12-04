# DarfinOS para Termux

Execute no aplicativo Termux nativo, não dentro de proot ou como root. Instale os pré-requisitos com `pkg install curl tar python`.

```bash
curl -fsSL https://raw.githubusercontent.com/AlanDarfin/DarfinOS/main/install.sh | bash -s -- --preset termux
```

O perfil é selecionado automaticamente no Termux. `--bash --only fonts,terminal_extras` instala apenas fonte/tema. `dev_tools` é opcional. A instalação usa exclusivamente `pkg`, sem sudo, pacman, systemd, permissões Android ou desktop. Atualizações do próprio Termux são manuais via `pkg update` / `pkg upgrade`.

OpenMono Nerd 1.001 com SHA-256 fixo e licença OFL, fonte em `~/.termux/font.ttf`; paleta em `~/.termux/colors.properties`. Os arquivos preexistentes recebem backup `.pre-darfinos`; o Fish usa um fragmento isolado e Starship uma configuração própria. Execute `fish` ou escolha `chsh -s fish` manualmente. Nenhuma troca automática de shell. Para Bash, veja mensagem do módulo terminal_extras. Restaure os backups e execute `termux-reload-settings` para desfazer fonte/cores. Se o arquivo era inexistente, remova o arquivo criado.

Os testes offline não substituem instalação real em Android. Pacotes dependem dos repositórios/arquitetura; ausências são informadas. O bootstrap e a compatibilidade Termux já estão integrados à main; valide o resultado no Android nativo.
