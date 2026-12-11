# DarfinOS App — interface nativa em consolidação

Frontend Bubble Tea e Lip Gloss, sem Qt ou servidor gráfico. A interface usa Gruvbox e delega os processos aos módulos Python/Bash existentes. A migração da interface está em andamento: o instalador clássico permanece disponível enquanto a paridade não é concluída. Pendências e critérios de aceite: [Roadmap 0.1.1](ROADMAP-0.1.1.md).

## Testar a partir deste checkout

Requer Go 1.24+, Python 3, Git, Bash e ferramentas básicas do sistema.

```sh
cd go-app
go mod tidy
go build -o ../darfinos .
cd ..
./darfinos
```

Instalação persistente, por usuário, a partir de um commit revisado:
```sh
bash scripts/install-go-app.sh
darfinos
```

Se já existe outro comando `darfinos` no seu PATH, instale a cópia deste checkout em paralelo, sem tocar no launcher existente:
```sh
bash scripts/install-go-app.sh --parallel
darfinos-dev
```
O modo paralelo usa um nome de comando e um ponteiro de snapshot próprios. O instalador não usa sudo, mantém snapshots por commit e troca o link do executável somente depois da compilação. No Termux usa PREFIX/bin; no Linux, ~/.local/bin por padrão. Não execute como root.

## CLI

O dashboard Bubble Tea abre com `darfinos`; use comandos diretos para tarefas frequentes:

```sh
darfinos install
darfinos doctor
darfinos status
darfinos maintenance
darfinos usage
darfinos snapshot
darfinos update check
darfinos update
darfinos upgrade
```

`darfinos maintenance`, `usage` e `snapshot` são relatórios Go nativos e somente leitura. `darfinos status` é um atalho para o Control Center. `darfinos install` abre o instalador Go/Bubble Tea.

A referência completa dos comandos está em [CLI.md](CLI.md) e [CLI em português](pt-BR/CLI.md).


## Atualizar a própria suíte

O comando curto atualiza **somente o aplicativo DarfinOS** instalado no diretório gerenciado pelo atualizador. Ele não executa `pacman`, `pkg`, Topgrade nem atualiza o restante do sistema.

```sh
darfinos update          # aplica a atualização autenticada disponível
darfinos update check    # apenas verifica; não troca o executável
darfinos update rollback # volta ao snapshot anterior e pausa atualizações automáticas
darfinos update pause
darfinos update resume
```

O atalho `darfinos update` equivale a `darfinos update install`. A instalação exige um canal de confiança já provisionado: chave Ed25519 independente no canal estável ou adesão explícita ao canal de prévia verificado por GitHub/Sigstore. Sem confiança configurada, o comando falha sem baixar nem substituir arquivos. Instalações feitas pelo pacman devem continuar sendo atualizadas pelo pacman. Após atualizar uma instalação gerenciada, encerre e abra `darfinos` novamente para usar o novo binário.

A atualização é atômica por snapshots: valida manifesto/atestado, SHA-256, arquitetura e conteúdo do pacote, recusa downgrade e mantém o snapshot anterior para rollback. Não há fallback para binário sem assinatura nem atualização automática da branch `main`.

## Upgrade do sistema Arch

`darfinos upgrade` e `darfinos upgrade --check` mostram uma prévia somente leitura da atualização completa dos pacotes do Arch. Isso é separado de `darfinos update`, que atualiza somente o aplicativo DarfinOS.

A execução `darfinos upgrade --apply` continua experimental: exige `DARFINOS_ALLOW_SUDO=1`, usa o executor transacional privilegiado existente e pede a confirmação digitada `EXECUTAR`. Não usa `--noconfirm`, não esconde prompts e não oferece rollback automático. Revise o plano e garanta uma rota de recuperação antes de executar. O app deve ser iniciado como usuário normal, nunca com sudo. A operação integra o caminho oficial Arch x86_64, mas o executor privilegiado permanece explicitamente opt-in.


## Navegador e ferramentas de terminal

- **Chafa** renderiza o banner local do Darsh na interface Go. A imagem PPM incluída é convertida para PNG temporário e entregue ao Chafa; se o programa não estiver instalado ou falhar, a suíte usa uma silhueta ASCII interna. A saída externa aceita apenas sequências SGR, com limites de tamanho e tempo. **A** alterna a arte; `darfinos ui art auto|off` controla a preferência. Nenhuma configuração do emulador de terminal é alterada.
- **Browsh** está disponível como ferramenta opcional do Workspace e como atalho direto em **Terminal e workspace**: `darfinos workspace tool browsh [URL]`. É um navegador interativo que usa Firefox como motor; exige Firefox e um terminal com suporte a true color. No Arch, a referência de pacote é `browsh` no AUR, fora do instalador nativo padrão. A Suite não instala o AUR nem baixa binários por conta própria. Consulte o [projeto Browsh](https://github.com/browsh-org/browsh) e o [pacote browsh no AUR](https://aur.archlinux.org/packages/browsh). O launcher aceita apenas URL HTTP/HTTPS sem credenciais e encaminha o endereço como argumento, nunca como shell.
- No Darsh, `dweb [URL]` aceita somente HTTP/HTTPS sem credenciais e tenta Browsh primeiro (com Firefox presente), recuando para Lynx ou w3m. `up [N]` sobe N diretórios; `ll`, `la` e `lt` usam Eza quando instalado e comandos básicos como fallback. `dtools` lista também os navegadores alternativos e suas dependências. Essas funções não instalam dependências.
## Relatórios nativos

Os relatórios de sistema e configurações usam sondagens com argv fixo e allowlist explícita, sem shell ou sudo. Cada processo tem timeout de 5 segundos e saída limitada a 6 KiB. O truncamento preserva limites de UTF-8 válidos, evitando texto corrompido quando uma saída termina no meio de um caractere multibyte. Comandos fora da allowlist são recusados.

## Etapas
- Preview: navegação, páginas de consulta, execução dos menus legados, instalação local persistente.
- Seleção de módulos, catálogo Indie, desktops e perfis de sistema com busca, Tab (categoria), F (estado), Espaço (seleção), I (inspeção) e Enter (plano). Termux é uma integração beta separada.
- Catálogo usa inventário local, distingue estado desconhecido, parcial e detectado; não atualiza índices nem ativa serviços. AUR e instalação parcial mobile permanecem na CLI clássica. Planos são revalidados antes da execução.
- Monitor de instalação, PTY e executor do backend legado migrados para Go: na prévia de módulos, **X** habilita a execução após a leitura completa e **Enter** confirma. Nenhuma `tea.ExecProcess` contínua nem TUI curses é usada nesse caminho (Etapa 1 do [Roadmap 0.1.1](ROADMAP-0.1.1.md)). Demais telas legadas permanecem em avaliação.
- Empacotar o alvo oficial Arch Linux x86_64; builds Linux ARM64 e Android ficam no workflow beta manual.
- Atualizador do app: verificação autenticada, snapshots e rollback implementados. Canal estável Ed25519 ainda depende de provisionar a chave pública; canal de prévia exige adesão explícita e verificação GitHub/Sigstore.
- Validar o atalho de desktop opcional e concluir a homologação do autocomplete em Bash, Fish e Zsh.
- Testes de terminal pequeno e plataformas não-Arch/Termux permanecem beta; não fazem parte da qualificação estável 1.0.

Atualizações automáticas continuam desativadas por padrão. A interface original e o bootstrap atual continuam intactos.

## Recomendações adaptativas

Inspiradas na detecção inicial do [LinuxToys](https://github.com/psygreg/linuxtoys/blob/master/p3/app/tui/startup_recommendation.py) e em [CachyOS Settings](https://wiki.cachyos.org/features/cachyos_settings/). Implementação independente: inventário local, plano revisável e confirmação; nenhuma configuração de kernel copiada.

```sh
darfinos recommended
bash DarfinOSInstallScript.sh --recommended
bash DarfinOSInstallScript.sh --recommended --apply flathub maintenance
```

Sem argumentos, apenas relatório. No menu Go, selecione itens com Espaço e revise o plano. Instala pacotes nativos disponíveis e, quando selecionado, adiciona Flathub ao usuário sem substituir remotes. Não ativa firewall, zram, daemons, timers, schedulers nem altera sysctl, kernel ou bootloader. A única alteração de repositório oferecida é multilib no Arch nativo mediante confirmação separada. Multilib pode ser habilitado separadamente em Arch x86-64 nativo, apenas com seção oficial reconhecida, backup, validação e pacman -Syu completo; zram/zswap, I/O e energia têm orientações contextuais; não se presume que a configuração CachyOS sirva para todos. Os caminhos Artix, Omarchy, CachyOS e Termux são beta, fora do suporte 1.0 e sem garantia de compatibilidade. Quando usados experimentalmente, devem preservar a política nativa da plataforma; Termux usa pkg e PRoot não altera o host.

## Atualizador autenticado (infraestrutura de release pendente)

```sh
darfinos update check
darfinos update install
darfinos update rollback
darfinos update pause
darfinos update resume
```

O updater só gerencia instalações persistentes do DarfinOS App. A chave pública Ed25519 confiável deve ser distribuída oficialmente, por canal independente, em `$XDG_CONFIG_HOME/darfinos-app/update-public.pem` (fallback ~/.config). Sem chave não há download nem atualização automática. Requer openssl. O startup consulta o manifesto assinado quando a chave estiver configurada; offline mantém a instalação atual. Após rollback, pausa a automação. DARFINOS_NO_UPDATE=1 desativa a consulta naquele processo.

Contrato de atualização: o canal oficial 1.0 mira `linux-amd64` (Arch x86_64). O schema também reconhece alvos Linux ARM64 e Android, mas esses builds ficam na trilha beta manual e não são artefatos da release Arch. JSON schema 1, sequence monotônica positiva, target, asset `darfinos-app-<sequence>-<target>.tar.gz`, sha256 e size. Arquivo tar.gz com executável e backend na raiz, sem links. A chave privada nunca deve ficar no repositório. Exemplo de assinatura local: `openssl pkeyutl -sign -inkey private.pem -rawin -in manifest.json -out manifest.json.sig`. Publicação e chave oficial ainda não provisionadas; não é uma atualização operacional da release estável. Os testes não executam atualizações reais.

### DarfinOS Labs em Go

O catálogo e a prévia dos 29 Labs podem ser consultados sem iniciar Python:
`darfinos labs list` e `darfinos labs plan i3`. A implementação Go lê o catálogo
declarativo do `DarfinOSInstallScript.sh` sem executá-lo, valida URLs HTTPS,
bloqueia IDs desconhecidos/duplicados e emite um plano com token e aviso de
somente leitura. O núcleo estável aceita apenas Arch Linux upstream; derivados
e Termux continuam em trilhas beta separadas. A execução dos instaladores ainda
usa o fluxo legado revisado, não este comando.

## Fase 5: aparência e perfis

T alterna Gruvbox, DarfinOS, Breeze, Gruvbox Light e monocromático; C alterna layout. Preferências em `$XDG_CONFIG_HOME/darfinos-app/ui.json`. Auto reduz a interface em telas estreitas/baixas; mouse/toque quando o terminal envia eventos, scroll, Home/End e Page Up/Down. O menu mobile oferece configuração das teclas e login via Suite. Temas do sistema são separados da aparência da TUI, usam prévia do backend Control e exigem confirmação adicional; reversão via `darfinos control style-undo RUN --apply`.

```sh
darfinos ui theme breeze
darfinos ui layout compact
darfinos performance list
darfinos performance plan gaming
darfinos performance apply gaming
darfinos performance game -- ./meu-jogo
```

Balanced/Gaming/Laptop/Workstation/Minimal são perfis de **ferramentas nativas**, não mudanças globais de desempenho. GameMode pode ser usado explicitamente por processo em hosts suportados. Termux recebe equivalentes de diagnóstico/produtividade; PRoot não recebe alterações no host. Nenhum perfil troca kernel, governador, scheduler, sysctl, serviços ou repositórios. Pacotes indisponíveis aparecem na prévia; a seleção restante exige consentimento. CachyOS e Omarchy preservam as políticas originais nos caminhos beta; isso não equivale a suporte oficial.

Para uso temporário do gerenciador de energia existente (sem instalar daemon, sem trocar governador permanentemente):
```sh
darfinos performance energy performance -- make -j4
darfinos performance energy power-saver -- sleep 300
```
O modo precisa ser oferecido por `powerprofilesctl list`. Em telas compactas, Plano/Info/Busca/Voltar são acionáveis por toque se o terminal transmitir eventos de mouse.

## Fase 6: distribuição

O workflow oficial Binary packages gera somente o artefato Linux amd64 para o núcleo Arch 1.0. O workflow manual `beta-platform-packages.yml` pode gerar Linux ARM64 e Android amd64/arm64, sem atestação oficial; Android usa NDK/API 24 e compilação cruzada não é teste físico. O executável não exige Go no dispositivo; o backend ainda exige Python 3, Bash e as ferramentas nativas necessárias.

Instalação universal autenticada: obtenha e revise `darfinos_update.py` de uma revisão confiável e obtenha a chave pública oficial por canal independente. Quando os assets assinados existirem:
```sh
python3 darfinos_update.py bootstrap --key update-public.pem
# offline, arquivos de release já baixados:
python3 darfinos_update.py bootstrap --key update-public.pem --directory ./dist
```
Nenhum download ocorre sem chave fornecida. Não use a chave baixada junto dos assets como prova de autenticidade. O instalador recusa sobrescrever comandos existentes. Não há chave oficial nem publicação assinada nesta fase.

Para empacotar e assinar offline, em checkout revisado:
```sh
bash scripts/package-go-app.sh 1 linux-amd64
bash scripts/sign-go-release.sh /caminho/privado.pem dist/darfinos-update-linux-amd64.json
```
O workflow gera também PKGBUILD local para Linux; verifique o manifesto assinado antes de usar makepkg. Instalações por pacman devem ser atualizadas pelo pacman, não pelo updater do usuário. Não publicado no AUR. O go.sum está versionado e acompanha os artefatos; os builds usam dependências fixadas e modo readonly.

Integração opcional:
```sh
darfinos completion fish
darfinos integrate fish --apply
darfinos integrate bash --apply
darfinos integrate zsh --apply
darfinos integrate desktop --apply
```
A integração não altera os arquivos de inicialização do shell e não sobrescreve arquivos existentes. Zsh pode precisar adicionar o diretório indicado ao fpath. O atalho usa Terminal=true e o terminal padrão da sessão.

## Release gate

The preview is not a stable release. The 1.0 support target is upstream Arch Linux x86_64. The Arch container gate now installs Go and validates the Go frontend in the native Arch toolchain: it checks the committed go.mod/go.sum, verifies the pinned Bubble Tea 1.3.10 and Lip Gloss 1.1.0 modules, runs `go test -mod=readonly ./...`, `go vet`, builds the CLI and checks its help entry point. This proves that the Bubble Tea application compiles and its Go tests pass on Arch; it does not claim interactive desktop or physical-terminal homologation. The separate Go frontend workflow continues testing bridge, catalog, updater and profile integration.

Before publishing, pass the matching Go, Python/Bash, Arch CI smoke, native safety and Linux-amd64 package/checksum workflows on the same SHA. Manual graphical VM and physical hardware remain beta. Non-Arch distributions and Termux remain in separate beta tracks. The stable Ed25519 updater channel is a separate capability and stays disabled until its trust material and rollback are independently reviewed. Do not publish a private signing key or enable unsigned fallback. Source installations refuse to replace a signed installation.
## Public development candidate

The main-branch publisher requires matching Go tests, offline tests, Arch container smoke and the official Linux-amd64 package before publishing. The public prerelease includes the source archive, Arch x86_64 app package and SHA256SUMS. Preview manifests use a different filename from signed updater manifests. ARM64/Android packages are available only through the separate manual beta workflow. Checksums are not authenticity signatures; the Ed25519 updater remains disabled without official trust material. The Go UI preserves the legacy interactive installer for sudo/password and arbitrary prompts; no credentials are captured by Go.

## Authenticated preview channel (GitHub/Sigstore)

The first public Go preview can use GitHub's keyless build attestations, independent of the offline Ed25519 stable channel. The attestation workflow runs only on a main-branch push after the four builds. Publication verifies each manifest against the exact commit, workflow and main ref. The local updater validates that same signer workflow and main ref, checks SHA256 and rejects downgrades. No automatic trust downgrade/fallback.

From a reviewed main source checkout, install Python and GitHub CLI (on Arch, github-cli; on Termux, gh if available), authenticate gh if required, and opt into prereleases:
```sh
python3 darfinos_update.py bootstrap --preview
darfinos
```
This path requires no Go compiler. It requires network access for attestation verification; offline startup continues with the installed version. The official offline Ed25519 stable channel is separate and remains unprovisioned. Do not install preview packages without verification. Existing installations are not silently migrated between trust models.

## Monitoramento e integração de PRs antigos

A tela Go "Progresso e histórico de instalação" lê apenas os registros locais estruturados, atualizando automaticamente a execução mais recente e permitindo consultar as anteriores. Não lê nem captura senhas. As instalações interativas continuam delegadas ao monitor PTY clássico para preservar prompts arbitrários, sudo e recuperação. A integração beta Termux reutiliza a paleta Fish e o preset Starship Gruvbox Rainbow, com fallback local e migração apenas do hook Fastfetch legado reconhecido. A rolagem clássica mantém a posição textual após redimensionar.

## Ícones Nerd Font

A TUI usa ícones Nerd Font (Font Awesome) por padrão nos menus, catálogo, planos e histórico. OpenMono Nerd ou outra Nerd Font precisa estar selecionada no terminal. Na tela inicial, I alterna Nerd Font, ASCII e sem ícones; o estado das seleções continua visível. A preferência é persistente. Também disponível por `darfinos ui icons nerd`, `darfinos ui icons ascii` e `darfinos ui icons off`. Não instala nem modifica fontes automaticamente.

## Correção da experiência de uso

A central Go abre com o instalador completo (TUI original) em primeiro lugar, preservando presets, Labs, revisão, recuperação, auditoria, temas e prompts existentes. Também pode abrir diretamente com `darfinos tui` (ou `darfinos legacy`). Os relatórios de Visão geral (`darfinos control status`), Diagnóstico (`darfinos doctor`), Configuração (`darfinos suite settings`), Manutenção, Auditoria de uso, Snapshots, Prévia Chicago95 (`xfce-look`) e Recursos do Termux são formatados e gerados em Go (somente leitura), e JSON permanece disponível nos comandos CLI. Na integração beta Termux, diagnóstico usa dpkg e não apresenta ferramentas exclusivas do host Arch como falhas. Módulos incompatíveis ficam ocultos por padrão no catálogo nativo (B alterna). A TUI original continua sendo o caminho completo enquanto a paridade nativa não estiver homologada.

## Instalador completo: interface compacta

A TUI clássica preserva a instalação, os presets, Labs, perfis, revisão, histórico e recuperação. Por padrão mostra apenas etapas compatíveis; ] alterna as bloqueadas, Tab alterna categorias e F filtra as marcadas. Na integração beta Termux, os cinco módulos nativos recebem nomes e descrições próprias. A seleção é preservada ao filtrar. A tela principal funciona a partir de 36×14; algumas telas auxiliares ainda exigem mais espaço. A aparência segue a preferência de ícones do app (Nerd Font/ASCII/off, com caixas de seleção textuais como fallback). Nenhuma seleção é executada sem passar pela revisão e confirmação originais.

## Darsh e instalação nativa (desenvolvimento)

A primeira opção abre diretamente o seletor Bubble Tea; `darfinos tui` também abre essa tela. O seleciona presets nativos; Termux/CachyOS/Omarchy são seleções beta separadas conforme ambiente; demais começam manuais. A prévia é revisada antes de executar. A execução interativa ainda usa o PTY clássico para sudo e prompts arbitrários. `darfinos legacy` continua disponível até a paridade completa. Darsh é o nome do novo perfil Bash do projeto.

### Darsh — DarfinOS Shell

`darfinos darsh` inicia Bash com perfil separado, histórico próprio, Starship Gruvbox, FZF, Zoxide e busca explícita de apps Flatpak. Na interface, a rota **Darsh · terminal embutido** (ou **S** na tela de status) abre a mesma sessão dentro do app, usando a PTY do Go, sem iniciar um terminal externo e sem alterar o shell de login. Não altera o shell de login nem comandos de arquivos destrutivos. Helper adaptado de https://github.com/psygreg/sloth-bash/tree/c8ff041033710298043e7c815a0292a1b6e79b99, com licença original em shell/LICENSE.sloth-bash. Não é um fork GitHub independente. Terminal Workspace e explorador pesquisam os candidatos nativos do índice local (catálogo/plano agora em Go), sem AUR ou alteração de repositórios. Obsidian CLI requer desktop em execução e registro em Configurações > Geral; `darfinos obsidian help` encaminha ao binário registrado. Escrita controlada de notas: `darfinos workspace note TÍTULO --dir DIR --body TEXTO` mostra a prévia; `--apply` cria o arquivo em diretório allowlisted dentro do HOME, sem links, sem sobrescrever e com permissão `0600`. A Suite ganhou cinco perfis de desktop adicionais, sujeitos à disponibilidade. Archinstall (GPL-3.0) serve de inspiração; a Suite MIT não incorpora seu código. Um fork separado precisará preservar a licença original.

### Arte no terminal

Chafa, quando instalado, renderiza o banner Darsh incluído no projeto em modo símbolos ANSI (sem Kitty/Sixel obrigatório). A arte aparece ao lado do menu em terminais largos (92×18 ou maiores); telas compactas e tema monocromático mantêm o layout simples. O app aceita somente sequências de cor SGR e limita dimensões/tempo de geração. Não há wallpaper sobrepondo texto. Fundos e imagens configuráveis ficam para uma segunda etapa.

## Fatia nativa — branch experimental

O primeiro painel de instalação e `darfinos tui` abrem o fluxo nativo i3-compacto. O catálogo legado continua navegável e somente leitura; nenhuma confirmação chama a TUI Python. Outras mutações ainda estão indisponíveis, não removidas dos scripts originais. Darsh permanece um comando explícito; menu interativo antigo bloqueado. A atualização no startup exige DARFINOS_AUTO_UPDATE=1, além da confiança provisionada. O perfil exige i3, i3status, dmenu_run, i3-sensible-terminal, chezmoi, pacman e repositórios locais, host Arch upstream, HOME padrão e usuário normal; CachyOS é beta e não integra o alvo 1.0. Nenhum pacote, serviço, sessão ou login é modificado. CLI e UI compartilham internal/suite: `darfinos native plan i3-compacto`, `darfinos native apply i3-compacto TOKEN`, `darfinos native history`, `darfinos native undo-plan ID`, `darfinos native undo ID TOKEN`. H abre histórico na interface. Não use sudo. Backups privados em XDG_STATE_HOME/darfinos/native. Antes do commit, C solicita cancelamento; após o commit, aguarda verificação.

Auditoria de compatibilidade, upstreams e matriz de módulos/fluxos: [native-parity.md](native-parity.md).

No host Termux (beta), o menu experimental só apresenta catálogos e diagnóstico auxiliares. A entrada em PRoot e Mobile Home permanece indisponível até migração; não oferece presets desktop. A recuperação do i3 não exige que as ferramentas de renderização continuem instaladas, mas exige host e alvo compatíveis e backup íntegro.

## Planejador nativo de pacotes (preview, sem execução)

O menu desktop Pacotes usa internal/packages em Go, com busca por origem e nome, versões instaladas, prévia de instalação junto a atualização integral, atualização integral isolada (U) e remoção exata (sem cascata). CLI: `darfinos packages search htop`, `darfinos packages installed tree`, `darfinos packages plan install extra/htop`, `darfinos packages plan upgrade`, `darfinos packages plan remove tree`. Apenas repositórios configurados e índices locais. Nenhuma operação -Sy, sudo, AUR, download, remoção ou escrita é executada; o --print do pacman não comprova resolução final de conflitos, remoções implícitas, espaço, hooks ou assinaturas. Metadados declarados são exibidos, não avaliados como shell. O token identifica a prévia, não concede autorização de execução. Configuração e inventários são conferidos antes/depois, lock existente bloqueia; nunca é removido. Ainda não homologado em VM Arch; CachyOS e outros hosts permanecem beta, e Proot fica bloqueado. Próxima fatia: preparação transacional com libalpm/worker privilegiado aprovado, revisão de removals/providers, fila/lock e autenticação nativa; só então liberar execução.

## Etapa 3: preparação transacional

`darfinos packages readiness` informa o estado do mecanismo de execução; não solicita privilégégio nem modifica o sistema. O coordenador experimental está em `internal/transactions`, sem worker produtivo conectado. Veja [contrato e laboratório](transactions.md). Nenhuma execução de pacotes foi habilitada.

## Darsh nativo — perfil opt-in

O launcher agora pertence ao Go, sem Python na inicialização. `darfinos darsh` preserva o diretório atual e abre Bash explícito; `darfinos darsh start --minimal`, `--plain`, `--no-history` oferecem alternativas. `darfinos darsh status` e o painel Go mostram disponibilidade real. `darfinos darsh install --confirm` cria apenas ~/.local/bin/darsh se ausente, `uninstall --confirm` remove somente o launcher gerenciado, preservando histórico, Fish, .bashrc e shell de login. Histórico privado no XDG_STATE_HOME/darfinos-darsh; falha explícita se inseguro, nunca fallback para .bash_history. O menu é diagnóstico e instruções, não terminal embutido. Nenhum pacote instalado automaticamente. Mantido crédito Sloth-Bash. Ambiente Arch upstream é o núcleo; Termux permanece beta auxiliar, sem homologação física.

O atalho independente só é oferecido no host Arch Linux upstream (shebang /bin/sh); Termux usa `darfinos darsh` diretamente na trilha beta. O teste PTY dedicado verifica diretório atual, perfis, isolamento do histórico, instalação/remoção e preservação dos dotfiles. `--no-history` desliga o histórico da sessão. A remoção do launcher é permitida mesmo quando o ambiente deixa de ser elegível.

## Workspace e revisão autorizada

`darfinos workspace list [DIR]`, `search QUERY [DIR]`, `git [DIR]` e `obsidian` consultam o motor Go compartilhado com a interface. O catálogo de ferramentas permanece separado. O helper de sistema experimental 0.2.0 é opcional; `darfinos packages authorize-capabilities` consulta capacidades; `darfinos packages review-authorized TOKEN MODE [PACOTES...]` revalida uma prévia. Na interface: leia até o final e pressione H. Nenhuma dessas ações inicia commit. Veja [homologação](system-helper-homologation.md).

## Instalação e migração em um comando

```bash
curl -fsSL https://raw.githubusercontent.com/AlanDarfin/DarfinOS/main/install-suite.sh | bash
```

Instala somente a release regular 0.1.0, verificando o tamanho e SHA-256 fixados no instalador. Dados em ~/.local/share/darfinos-suite, comando darfinos em ~/.local/bin (Termux: PREFIX/bin), launcher anterior preservado como darfinos.before-suite. Reutiliza a instalação paralela se corresponder à release oficial e remove apenas seu link darfinos-suite gerenciado. --parallel mantém os comandos separados; --rollback restaura o launcher anterior ou remove somente o link novo se não havia launcher local. Atualização automática desativada; nenhuma alteração em PATH, shell, pacotes ou personalizações. Comandos globais permanecem no sistema. Não é sandbox: presets e outras ações explícitas podem alterar o host.

## Suite como entrada principal · dashboard e paridade

O menu principal Go passa a usar categorias: Instalação e presets, Pacotes e aplicativos, Aparência e desempenho, Terminal e workspace, Sistema e serviços, Manutenção e recuperação. Termux possui categorias próprias. O relatório de manutenção, o catálogo/plano de recomendações e a prévia de recuperação são construídos em Go com leitores injetados e testes offline; os comandos `darfinos maintenance`, `darfinos usage` e `darfinos snapshot` não dependem da bridge Python. `darfinos tui` abre a categoria de instalação do mesmo app. T alterna temas, B fundo, A arte, C layout, I ícones. Chafa opcional: lateral a partir de 72 colunas; banner compacto a partir de 44 colunas e 18 linhas. `darfinos ui background solid|terminal` e `darfinos ui art auto|off`. Sem alterações na configuração do terminal externo.

Presets completos: O abre todos os presets definidos pelo backend original, incluindo os incompatíveis (bloqueados e explicados); I detalhes, D compara com a seleção atual, Enter seleciona compatíveis. F verifica estado, E audita pacotes da seleção, V salva perfil, L carrega perfis Go ou antigos somente leitura, X duas vezes remove somente perfil Go. ? ajuda. Histórico: R mostra recuperação revisada (hash do Bash deve coincidir). Labs e serviços têm catálogo e prévia. Temas do sistema e recuperação: escolha um item, Espaço, Enter, leia até End, A e Enter para confirmar; aplica apenas arquivos do HOME via backend de personalização com backup e proteção contra divergência. Não instala pacotes nem usa sudo. Recuperação preserva alterações posteriores. Os demais planos privilegiados permanecem bloqueados até integração de um executor produtivo.

### Interface contextual

/ no dashboard busca ações em todas as categorias; ? abre a ajuda interna. A partir de 72 colunas, o dashboard apresenta contexto; catálogos com 88 ou mais colunas apresentam inspeção ao lado da seleção. Workspace: Enter ou P visualiza explicitamente texto regular, até 16 KiB, sem executar arquivos. Chezmoi é opcional para temas internos; Chafa usa PNG e arte ASCII de fallback. Launcher Darsh: escolha instalar/remover no catálogo, revise até End, A e Enter. Sem sudo; launcher de terceiros preservado.

## Perfis portáveis (pós-0.1.1)

```bash
darfinos native export i3-compacto perfil.json
darfinos native review-profile perfil.json
# Após revisar o JSON e a configuração local:
darfinos native apply-profile perfil.json TOKEN_LOCAL
```

Sem caminho, export escreve JSON no stdout. O arquivo usa schema 2 e não contém credenciais, conteúdo de dotfiles, HOME, tokens, comandos ou inventário pessoal. Cada entrada em `targets` descreve uma distribuição específica, seu gerenciador de pacotes, sistemas de inicialização, pacotes necessários, dependências e serviços. O perfil também declara compatibilidade, desktop, caminhos relativos gerenciados e identificadores de preferências. Esses campos são metadados revisados do catálogo, não comandos nem autorização para instalar pacotes, ativar serviços ou alterar o init. O destino recalcula compatibilidade, dependências, conteúdo local, hashes e token antes de qualquer aplicação. Não instala pacotes. Importação rejeita campos extras, duplicatas, valores nulos, divergências e versões desconhecidas. TUI: Instalação e presets → i3 compacto → E exportar / I importar; digite o caminho em diretório existente; revise até End antes de Enter. O motor verifica compatibilidade, init detectado, dependências executáveis, conteúdo local e token a cada aplicação. A política atual requer XDG_CONFIG_HOME padrão para escrever ~/.config/i3/config; não contorna a proteção da instalação isolada. Histórico e recuperação existentes continuam válidos.

## Perfis, ferramentas opcionais e manutenção

- `darfinos native portable-list` mostra os 14 perfis exportáveis. `darfinos native portable-plan PERFIL` imprime o alvo efetivo, pré-requisitos, diff, revisão e IDs de ações nativas em modo somente leitura; `executable` permanece sempre `false`. No painel nativo, ←/→ escolhem o perfil; E exporta, I importa e Enter revisa. `i3-compacto` e `terminal-gruvbox` permitem aplicação revisada. O segundo só altera `~/.config/starship.toml`, requer Starship e Python já disponíveis e não altera o shell. O terceiro, `i3-notebook`, revisa e aplica os arquivos locais do i3, Polybar e tema como um conjunto, sem instalar dependências, trocar configurações globais ou recarregar a sessão. Os outros 11 são somente prévia. Use H para rever e desfazer pelo histórico.
- Em Workspace, X abre jless para JSON ou lnav para logs regulares quando instalados. CLI: `darfinos workspace tool jless ARQUIVO`, `darfinos workspace tool lnav ARQUIVO` ou `darfinos workspace tool gitui`. Sem instalar nada. `darfinos workspace suggest logs` só imprime uma referência local.
- `darfinos performance status` consulta o host suportado. `darfinos performance energy performance -- PROGRAMA` usa a concessão temporária do daemon existente durante o processo, não altera o padrão permanentemente. `darfinos performance game -- PROGRAMA` delega ao GameMode já instalado. Nenhum comando é inventado pela Suite.
- Em Manutenção e recuperação, a restauração seletiva se limita a arquivos independentes que a Suite registrou, mostra diff e exige nova revisão quando há divergência. A consulta de snapshot detecta ferramentas e, se acessível, a configuração Snapper de `/`; não confirma cobertura do HOME ou inicia criação/restauração de snapshot.


## CLI nativo de serviços

`darfinos services list` consulta o estado dos serviços conhecidos e imprime um catálogo JSON. `darfinos services plan SERVIÇO` produz uma prévia para um único serviço, com contexto do pacote e comandos fixos de referência. Os dois comandos são Go nativo e não exigem a bridge Python. A consulta usa somente `systemctl show` ou `rc-service status`; não inicia, para, habilita, desabilita ou instala nada. A política estável aceita exclusivamente Arch Linux upstream em host não móvel/não convidado. Outros ambientes recebem itens explicitamente bloqueados. A execução permanece indisponível até o executor de serviços ter revisão transacional, autorização e recuperação próprias.


## CLI nativo de manutenção

`darfinos maintenance`, `darfinos maintenance report` e `darfinos maintenance list` exibem o inventário local em JSON. `darfinos maintenance plan` gera uma ordem de revisão não executável para Topgrade, Arch-Update e arquivos de configuração pendentes. A coleta usa somente argumentos fixos, sem shell ou sudo, com timeout de oito segundos e saída limitada a 64 KiB por sondagem. A política estável exige Arch Linux upstream em host local; derivados, convidados e ambientes móveis não executam sondagens desta trilha. Nenhum atualizador, pacdiff em modo de aplicação ou transação de pacotes é iniciado.


### Relatórios do sistema e configurações

Os relatórios nativos usam somente sondagens de leitura com executáveis e argumentos em allowlist, timeout de 5 segundos e saída limitada a 6 KiB por comando. Não usam shell, `sudo` nem argumentos fornecidos pelo usuário. Comandos fora da lista são recusados. A inspeção de bootloader e keymap só é consultada quando o init detectado é systemd.
