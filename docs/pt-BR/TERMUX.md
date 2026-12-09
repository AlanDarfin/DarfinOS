# DarfinOS para Termux · BETA

**Integração beta experimental; fora do contrato de suporte Arch Linux 1.0.** Execute no aplicativo Termux nativo, não em proot nem como root. Instale os pré-requisitos com `pkg install curl tar python`.

```bash
curl -fsSL https://raw.githubusercontent.com/AlanDarfin/DarfinOS/main/install.sh | bash -s -- --preset termux
```

O perfil é selecionado automaticamente no Termux. `--bash --only fonts,terminal_extras` instala apenas fonte/tema. `dev_tools` é opcional. A instalação usa exclusivamente `pkg`, sem sudo, pacman, systemd, permissões Android ou desktop. Atualizações do próprio Termux são manuais via `pkg update` / `pkg upgrade`.

OpenMono Nerd 1.001 com SHA-256 fixo e licença OFL, fonte em `~/.termux/font.ttf`; paleta em `~/.termux/colors.properties`. Arquivos preexistentes recebem backup `.pre-darfinos`; o Fish usa um fragmento isolado e o Starship uma configuração própria. Execute `fish` ou escolha `chsh -s fish` manualmente. Não há troca automática de shell. Para Bash, veja a mensagem do módulo `terminal_extras`. Para desfazer, restaure os backups e execute `termux-reload-settings`. Se o arquivo não existia antes, remova o arquivo criado.

Os testes offline não substituem instalação real em Android. Pacotes dependem dos repositórios/arquitetura; ausências são informadas. O bootstrap via `curl | bash` já está integrado na main. Consulte também [Distribuições](DISTRIBUTIONS.md) e o [roadmap da 0.1.1](ROADMAP-0.1.1.md).
