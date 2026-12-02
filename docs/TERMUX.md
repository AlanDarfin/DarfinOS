# DarfinOS para Termux

Execute no aplicativo Termux nativo, não dentro de proot ou como root. Instale os pré-requisitos com `pkg install curl tar python`.

```bash
curl -fsSL https://raw.githubusercontent.com/AlanDarfin/DarfinOS/main/install.sh | bash -s -- --preset termux
```

O perfil é selecionado automaticamente no Termux. `--bash --only fonts,terminal_extras` instala apenas fonte/tema. `dev_tools` é opcional. A instalação usa exclusivamente `pkg`, sem sudo, pacman, systemd, permissões Android ou desktop. Atualizações do próprio Termux são manuais via `pkg update` / `pkg upgrade`.

OpenMono Nerd 1.001 com SHA-256 fixo e licença OFL, fonte em `~/.termux/font.ttf`; paleta em `~/.termux/colors.properties`. Os arquivos preexistentes recebem backup `.pre-darfinos`; o Fish usa um fragmento isolado e Starship uma configuração própria. Execute `fish` ou escolha `chsh -s fish` manualmente. Nenhuma troca automática de shell. Para Bash, veja mensagem do módulo terminal_extras. Restaure os backups e execute `termux-reload-settings` para desfazer fonte/cores. Se o arquivo era inexistente, remova o arquivo criado.

Os testes offline não substituem instalação real em Android. Pacotes dependem dos repositórios/arquitetura; ausências são informadas. A main contém o bootstrap; permanece em desenvolvimento.

## Aparência e início

O módulo `terminal_extras` usa o preset oficial `starship preset gruvbox-rainbow`, oculta o MOTD com `~/.hushlogin` e instala um Fastfetch compacto em `~/.config/darfinos/termux-fastfetch.jsonc`. Reaplique com `--bash --only shells,terminal_extras`. A configuração normal de Fastfetch é preservada; o hook legado exato é migrado, outros hooks personalizados permanecem. Pyroclear já instalado é detectado pelo Fish, sem instalar Rust automaticamente nem sobrescrever uma função `clear` existente. Remova `.hushlogin` para reativar o MOTD (se não existia antes).

O módulo `shells` instala e aplica o mesmo `themes/fish/DarfinOS.theme` do desktop, sem duplicar a paleta. As cores de sintaxe do Fish e o prompt Gruvbox Rainbow do Starship são independentes. O arquivo original de tema é preservado em `.pre-darfinos` se for substituído. Para reaplicar só a sintaxe, execute `--bash --only shells`.

## Ferramentas opcionais

Selecione `termux_pyroclear`, `termux_ollama` ou `termux_opencode` na TUI, ou use `--bash --only termux_ollama,termux_opencode`. Nenhum entra no preset Termux ou `--all`. Pyroclear tenta pkg e depois Cargo (`--locked`). Ollama usa pkg; inicie manualmente com `OLLAMA_HOST=127.0.0.1:11434 ollama serve`. OpenCode preserva uma instalação existente; se pkg não disponibilizar, oferece o pacote comunitário Android ARM64 fixado em guysoft/opencode-termux v0.2.1 (OpenCode 1.17.9, não o mais recente), com consentimento, SHA-256 e validação de arquitetura/metadados. Nenhum repositório externo é adicionado. A disponibilidade e execução real dependem do aparelho.
