# Matriz de paridade e auditoria — fatia nativa

## Atualização da revisão nativa (11/12/2026)

- Corrigido o truncamento de linhas de prévia de aparência para preservar caracteres UTF-8 multibyte.
- Catálogos de restauração legada agora contam/exibem somente arquivos pertencentes à allowlist do perfil, em vez de confiar em qualquer chave presente no manifest.
- Índices de restauração seletiva agora exigem representação decimal canônica; entradas como `0junk`, `+0`, `00` e `-0` são recusadas.
- A restauração seletiva continua somente leitura e bloqueada. Hash atual, diff, confirmação e recuperação transacional seguem como requisitos antes de habilitar aplicação.

**Base histórica:** 2026-12-04, PR #34 (`b86fee4c`), main `2d43dacc`. **Base de integração desta rodada:** PRs #58–60 em cadeia; PR #61 foi incorporado à branch base de #60; PR #65 reúne perfis portáteis, plano somente leitura e endurecimento do Darsh. A cadeia ainda aguarda merge em `main`.

As seções abaixo registram a auditoria original e continuam úteis como histórico de decisões. PRs #20 e #25 **não** devem ser mesclados integralmente: apenas funções úteis são reconciliadas na base atual.

## Matriz vigente (PRs #53–65 em cadeia)

| Área | PR | Estado na base `96b3ec0` |
| --- | --- | --- |
| Painel de paridade/estado da suíte | #53 | Implementado na interface Go; leitura local, sem sudo |
| Perfis portáteis (JSON versionado, diff, histórico) | #54/#65 | Schema 2 com targets por distro, plano somente leitura, importação estrita e revisão local; quatro perfis nativos aplicam/desfazem arquivos gerenciados, onze ficam em prévia; pacotes/serviços não são aplicados |
| Curadoria de TUIs e roadmap | #55 | Implementado; perfis Terminal Gruvbox e i3 Notebook com aplicação/reversão nativas |
| Starship Gruvbox nativo | #56 | Implementado com prévia e desfazer |
| i3 Notebook nativo (aplicar/recuperar grupos de arquivos) | #57 | Implementado; validação em monitor 720p físico pendente |
| Monitor de instalação e PTY em Go | #58/#59 | Implementado: eventos `STEP_*`/`PKG:*`/`PROMPT_*` no monitor e PTY com FD separado; executor Go com confirmação explícita (Etapa 1) |
| Terminal embutido no Darsh | #60/#61/#65 | PTY Go, entrada de teclas, buffer limitado e filtro de saída OSC/DCS/CSI/C1; UTF-8 e SGR preservados; homologação física ainda pendente |
| Execução privilegiada de pacotes com libalpm | — | Experimental, fora da 0.1.1 (Etapa 5) |
| Homologação em VM e Android físico | — | Pendente (Etapa 4; ver [VALIDACAO_VM.md](VALIDACAO_VM.md)) |

Não confundir "implementado no código" com "homologado". Critérios de aceite e dependências: [Roadmap 0.1.1](ROADMAP-0.1.1.md).

## Auditoria antes da implementação

- main: Go, Python, pacote e smoke Arch aprovados (47368190034, 47368190011, 47368190121, 47368190093).
- PR #34: Go 47404979829, Python 47404979789 e pacote 47404979771 aprovados; 47404979919 falhou no job gráfico i3 Notebook (145293010721, etapa de perfil/notificações). Logs mostram erros de portal/Polybar/IPC; causa raiz não estabelecida. Não desativar o teste.
- PR #20: head d44f209220fd27fa2342bf1c6fb36866138e0f85, 1 commit à frente/47 atrás de main. Reflow com âncora e inspeção já existem na revisão-base (scroll_screen, inspection_lines). Não cherry-pick.
- PR #25: head 2de5e17964f97eadffe008b3ed370b926fdf9227, 6 à frente/39 atrás. Paleta, Starship e migração de hook de startup já reconciliados em main; termux_pyroclear/ollama/opencode e alterações de testes/fontes não são equivalentes a módulos presentes. Não cherry-pick, validar individualmente depois.
- Revisados main.go, modules.go, art.go, darfinos_go_bridge.py, darfinos_go_catalog.py, darfinos_workspace.py, shell/darsh.bash, darfinos_suite.py e a TUI/Bash legados. A ponte v1 antiga chama stream_install_v4; execução via tea.ExecProcess suspendia a TUI. Ambas as rotas de execução foram bloqueadas no app experimental, sem editar os scripts originais.
- Sloth-Bash: helper adaptado de psygreg/sloth-bash@c8ff041033710298043e7c815a0292a1b6e79b99 (MIT, shell/LICENSE.sloth-bash). LinuxToys: referência conceitual para recomendações, não fork vendorizado nesta fatia. Archinstall: referência GPL-3.0; sem fork ou instalação de disco. Revisão específica do upstream e decisão de fork ficam no bloco de máquina nova. Não reaproveitar código GPL no MIT sem revisão.

## Fluxos funcionais

Legenda: N = nativo; L = consulta/planejamento legado somente leitura; B = bloqueado no aplicativo experimental, backend antigo preservado. Compatibilidade indicada é política histórica, não homologação nesta revisão. Testes listados são suítes relacionadas, não prova de cada ação real.

| Fluxo | Backend atual / origem | Privilégio | Ambiente | Teste relacionado | Estado |
|---|---|---|---|---|---|
| i3-compacto | internal/suite · template e executor Go | usuário | somente Arch Linux upstream com ferramentas; sem guest | runner_test, native_ui_test, test_native_bridge, native-preset CI | N, homologação VM pendente |
| Seleção/presets, filtros, detalhes | catálogo legado v1 e modules.go | usuário | detecção histórica | test_manifest_presets, test_go_bridge, presets_test | L |
| Plano de módulos, dependências, auditoria | Bash/legacy State | usuário (prévia) | política por ID | test_frontend, test_manifest_presets, test_distribution | L, mutação B |
| Execução, prompts, sudo, recuperação de módulos | stream_install_v4 / Bash | usuário + sudo | política por ID | test_bash_protocol, test_frontend | B; PTY específico ainda não homologado |
| Indie apps, AUR, workflows, tweaks | darfinos_indie / indie_workflow / indie_tweaks | usuário + sudo conforme ação | Arch-based e subset Termux | test_indie, test_indie_workflow, test_indie_tweaks | L/B |
| Desktop e perfis de sistema | darfinos_suite | sudo pacote/serviço | host; Omarchy preservado; Artix exige init | test_arch_suite, test_go_catalog | L/B |
| Inventário de serviços | catálogo, inspeção e plano start/stop somente leitura em Go; CLI `darfinos services list\|plan` com completions e inspeção focada no serviço selecionado | usuário; sem start/stop/enable | somente Arch Linux upstream; demais distribuições em beta separado | services_test, test_go_catalog | N catálogo/inspeção/plano; B mutação |
| Recomendações, multilib e ajustes | Go `buildRecommendedCatalog`/`buildRecommendedPlan` | Go puro (somente leitura) | Arch Linux upstream; Termux e derivados em beta separado | recommended_test.go | G: catálogo e plano; B: execução fora |
| Perfis de desempenho / GameMode | catálogo e resolução de pacotes dos perfis em Go; status/GameMode/energia legados | usuário; sem alteração de energia ou instalação | somente Arch Linux upstream; guest/mobile e derivados em beta separado | performance_test, test_profiles_go | N catálogo/plano somente leitura; L status/GameMode/energia; B instalação e alterações |
| Aparência i3-compacto, Terminal Gruvbox · Starship, i3 Notebook e Workstation 1995 | `internal/suite` + `go-app/styles.go` | usuário, sem sudo | somente host Arch Linux upstream; dependências específicas por perfil | `runner_test`, `starship_test`, `workstation_test`, `notebook_test`, `styles_test.go`, Go frontend CI | N: renderização, prévia, aplicação atômica, backup privado, histórico e desfazer com detecção de divergência; Notebook revisa cada arquivo do conjunto |\n| Terminal completo/Fish/Fastfetch, SonicDE Kvantum (renderizador Go em testes), GTK/Qt/Adwaita Yellow e Gruvbox Dark | `darfinos_control style_*` (legado) + `internal/suite/kvantum.go` | usuário, sem sudo | Kvantum/KvDark instalado para renderização | `kvantum_test.go` e testes Python legados | G: SonicDE/Kvantum tem prévia somente leitura gerada pelo renderer Go puro (`sonic_preview.go`), com catálogo marcado `preview`; aplicação transacional ainda não homologada |
| Auditoria/diagnóstico/manutenção | darfinos_control / TUI | usuário para leitura; sudo para manutenção | host/Termux conforme ação | test_control_center, test_termux_status | L/B |
| Topgrade e atualização de pacotes | Bash/legacy launch_topgrade | sudo conforme etapa | host | test_control_center, test_bash_protocol | B; transação integral futura |
| Histórico de execução legado | runMonitor Go + `buildRecoveryPlan` | Go puro (somente leitura) | local | runs_test, recovery_test | G: journal e prévia; B: reexecução |
| Histórico e recuperação nativos | internal/suite | usuário | mesma política do preset | runner_test | N |
| Repositórios e workspace | darfinos_workspace / Suite inventory | usuário para leitura; sudo para pacote | host/subset mobile | test_workspace | L/B |
| Obsidian CLI | darfinos_workspace | usuário | desktop registrado | test_workspace (bloqueio mobile) | status/help L; escrita B |
| Darsh | shell/darsh.bash + PTY Go | usuário | perfil opt-in | bash -n, go test | CLI e terminal embutido Go; saída filtrada contra controles hostis e UTF-8 preservado |
| Termux mobile-home/X11/PRoot/config | darfinos_mobile / Suite / termux.sh | usuário Android | auxiliar, sem host Arch | test_termux, test_mobile_home, test_mobile_x11 | L/B; Android físico pendente |
| Bootstrap/atualização do app | darfinos_update / installer | usuário | snapshots gerenciados | test_go_update | preservado, startup exige opt-in DARFINOS_AUTO_UPDATE=1 |
| Integrações desktop/completion | darfinos_integration | usuário | desktop/shell | go frontend / completion | consulta preservada; instalação B |
| Máquina nova, disco, boot | não implementado | root | separado | nenhum | B |

## Módulos Bash individuais

Cada linha mapeia um ID existente. Privilégio conservador: **misto** significa que a receita pode chamar sudo e/ou alterar arquivos do usuário; não é aprovação para execução. Todos os IDs desta tabela são L (catálogo/prévia) / B (execução). A fatia i3-compacto é perfil de aparência distinto do módulo Bash i3. Nenhuma transação pacman foi liberada.

| ID | Fluxo / backend | Privilégio | Compatibilidade histórica | Teste relacionado | Migração |
|---|---|---|---|---|---|
| pacman_conf | step_pacman_conf / Bash | misto | Arch | test_frontend/test_distribution | L/B |
| mirrors | step_mirrors / Bash | misto | Arch | test_frontend/test_distribution | L/B |
| repo_cachyos | step_repo_cachyos / Bash | misto | Arch | test_frontend/test_distribution | L/B |
| repo_xlibre | step_repo_xlibre / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| repo_sonicde | step_repo_sonicde / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| repo_chaotic | step_repo_chaotic / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| sysupgrade | step_sysupgrade / Bash | misto | Arch, CachyOS*, Omarchy* | test_frontend/test_distribution | L/B |
| base | step_base / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| aur_helper | step_aur_helper / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| fonts | step_fonts / Bash | misto | Arch, CachyOS*, Omarchy*, Termux* | test_frontend/test_distribution, test_termux | L/B |
| hardware | step_hardware / Bash | misto | Arch | test_frontend/test_distribution | L/B |
| xlibre | step_xlibre / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| sonicde | step_sonicde / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| desktop_extras | step_desktop_extras / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| bluetooth | step_bluetooth / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| icons | step_icons / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| i3 | step_i3 / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| xfce | step_xfce / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| cli_tools | step_cli_tools / Bash | misto | Arch, CachyOS*, Omarchy*, Termux* | test_frontend/test_distribution, test_termux | L/B |
| dev_tools | step_dev_tools / Bash | misto | Arch, CachyOS*, Omarchy*, Termux* | test_frontend/test_distribution, test_termux | L/B |
| pkg_managers | step_pkg_managers / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| shells | step_shells / Bash | misto | Arch, CachyOS*, Termux* | test_frontend/test_distribution, test_termux | L/B |
| git_setup | step_git_setup / Bash | misto | Arch, CachyOS*, Omarchy* | test_frontend/test_distribution | L/B |
| zerotier | step_zerotier / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| hamachi | step_hamachi / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| syncthing | step_syncthing / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| docker | step_docker / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| flatpak | step_flatpak / Bash | misto | Arch, CachyOS*, Omarchy* | test_frontend/test_distribution | L/B |
| apps | step_apps / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| gaming | step_gaming / Bash | misto | Arch, CachyOS*, Omarchy* | test_frontend/test_distribution | L/B |
| browser | step_browser / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| maintenance | Go `buildMaintenanceReport` (relatório) | Go puro somente leitura | Arch, CachyOS*, Omarchy* | maintenance_test.go | G: relatório; B: timers/Topgrade |
| firewall | step_firewall / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| cleanup | step_cleanup / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| bobagens | step_bobagens / Bash | misto | Arch, CachyOS* | test_frontend/test_distribution | L/B |
| bedrock | step_bedrock / Bash | misto | Arch | test_frontend/test_distribution | L/B |
| terminal_extras | step_terminal_extras / Bash | misto | Arch, CachyOS*, Termux* | test_frontend/test_distribution, test_termux | L/B |
| lab_nscde | step_lab_nscde / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_junest | step_lab_junest / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_decman | step_lab_decman / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_metapac | step_lab_metapac / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_chicago95 | step_lab_chicago95 / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_conty | step_lab_conty / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_nix_portable | step_lab_nix_portable / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_trinity | step_lab_trinity / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_yserver | step_lab_yserver / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_xomposite | step_lab_xomposite / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_wayback | step_lab_wayback / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_booster | step_lab_booster / Bash | misto | Arch | test_labs_installers | L/B |
| lab_windowmaker | step_lab_windowmaker / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_notion | step_lab_notion / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_e16 | step_lab_e16 / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_xpra | step_lab_xpra / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_opengamepadui | step_lab_opengamepadui / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_wmutils | step_lab_wmutils / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_pkgsrc | step_lab_pkgsrc / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_pipeworld | step_lab_pipeworld / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_chezmoi | step_lab_chezmoi / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_matugen | step_lab_matugen / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_autorandr | step_lab_autorandr / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_desktop_config | step_lab_desktop_config / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_etckeeper | step_lab_etckeeper / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_rustic | step_lab_rustic / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_kvantum | step_lab_kvantum / Bash | misto | Arch, CachyOS* | test_labs_installers | L/B |
| lab_i3_notebook | step_lab_i3_notebook / Bash | misto | Arch, CachyOS* | test_i3_notebook* | L/B |

\* Conforme condições e avisos de compatibility_reason / compatibility_warning. Artix e PRoot bloqueiam o Bash legado; não reconhecido somente diagnóstico. O teste geral de catálogo não demonstra execução segura de um módulo. No Termux a branch experimental não executa módulos host; filtros móveis históricos são auxiliares somente leitura.

## Inventário de funções da TUI antiga

Mapeamento dos símbolos de nível superior de DarfinOSInstallScript-TUI.py. As funções auxiliares herdam o fluxo, risco e teste da categoria; esta lista não implica cobertura unitária individual. Ações reais não migradas estão bloqueadas no app.

| Função / classe | Fluxo | Backend / privilégio | Compatibilidade | Teste relacionado | Estado |
|---|---|---|---|---|---|
| Step | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| step_title | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| step_explanation | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| display_title | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| display_explanation | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| installer_icons | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| installer_marker | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| installer_groups | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| normalize_search | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| enable_mouse | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| mouse_event | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| mouse_list_action | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| dashboard_layout | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| installer_small | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| installer_compact | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| footer_controls | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| footer_key | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| indie_controls | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| indie_footer_key | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| block | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| parse_script | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| labs_catalog | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| preset_selection | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| compare_presets | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| apply_preset | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| build_manifest | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| diagnose_script | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| distribution_compatibility | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| State | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| command | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| inventory | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| _inventory_cached | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| _audit_inventory | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| termux_installed_packages | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| termux_package_rows | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| audit_selected | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| package_match_score | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| load_package_preview | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| package_summary | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| inspection_lines | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| module_checks | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| inspect_steps | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| installed_packages | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| maintenance_items | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| safe_maintenance | execução/entrada | curses/Bash / misto | política histórica | test_bash_protocol/test_tui_experience | B |
| atomic_json | estado/histórico/perfis | Python / usuário | política histórica | test_frontend/test_control_center | L/B |
| read_json | estado/histórico/perfis | Python / usuário | política histórica | test_frontend/test_control_center | L/B |
| sha | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| fetch_version | download de versão | Python / usuário | política histórica | test_bootstrap | B |
| profile_paths | estado/histórico/perfis | Python / usuário | política histórica | test_frontend/test_control_center | L/B |
| save_named | estado/histórico/perfis | Python / usuário | política histórica | test_frontend/test_control_center | L/B |
| load_named | estado/histórico/perfis | Python / usuário | política histórica | test_frontend/test_control_center | L/B |
| latest_run | estado/histórico/perfis | Python / usuário | política histórica | test_frontend/test_control_center | L/B |
| prepare_run | estado/histórico/perfis | Python / usuário | política histórica | test_frontend/test_control_center | L/B |
| update_run | estado/histórico/perfis | Python / usuário | política histórica | test_frontend/test_control_center | L/B |
| recovery_selection | estado/histórico/perfis | Python / usuário | política histórica | test_frontend/test_control_center | L/B |
| init_darfinos_palette | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| colors | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| put | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| line | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| prompt | execução/entrada | curses/Bash / misto | política histórica | test_bash_protocol/test_tui_experience | B |
| progress_meter | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| visual_status | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| scroll_screen | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| choice_response | execução/entrada | curses/Bash / misto | política histórica | test_bash_protocol/test_tui_experience | B |
| _modal | execução/entrada | curses/Bash / misto | política histórica | test_bash_protocol/test_tui_experience | B |
| draw_v3 | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| indie_screen | catálogo especializado | Python/Bash / misto | política histórica | test_go_catalog/test_indie/test_arch_suite/test_customization | L/B |
| suite_screen | catálogo especializado | Python/Bash / misto | política histórica | test_go_catalog/test_indie/test_arch_suite/test_customization | L/B |
| ui_v3 | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| help_screen | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| labs_screen | catálogo especializado | Python/Bash / misto | política histórica | test_go_catalog/test_indie/test_arch_suite/test_customization | L/B |
| profile_screen | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| preset_screen | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| styles_screen | catálogo especializado | Python/Bash / misto | política histórica | test_go_catalog/test_indie/test_arch_suite/test_customization | L/B |
| usage_screen | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| control_center_screen | apresentação/seleção | Python curses / usuário | política histórica | test_tui_experience/test_visual_v5 | L/B |
| audit_screen | catálogo/plano | Python/Bash consulta / usuário | política histórica | test_frontend/test_manifest_presets/test_distribution | L/B |
| maintenance_screen | execução/entrada | curses/Bash / misto | política histórica | test_bash_protocol/test_tui_experience | B |
| history_screen | estado/histórico/perfis | Python / usuário | política histórica | test_frontend/test_control_center | L/B |
| apps_screen | catálogo especializado | Python/Bash / misto | política histórica | test_go_catalog/test_indie/test_arch_suite/test_customization | L/B |
| recovery_screen | estado/histórico/perfis | Python / usuário | política histórica | test_frontend/test_control_center | L/B |
| launch_topgrade | execução/entrada | curses/Bash / misto | política histórica | test_bash_protocol/test_tui_experience | B |
| _install_draw | execução/entrada | curses/Bash / misto | política histórica | test_bash_protocol/test_tui_experience | B |
| apply_event | execução/entrada | curses/Bash / misto | política histórica | test_bash_protocol/test_tui_experience | B |
| stream_install_v4 | execução/entrada | curses/Bash / misto | política histórica | test_bash_protocol/test_tui_experience | B |
| main | execução/entrada | curses/Bash / misto | política histórica | test_bash_protocol/test_tui_experience | B |

## Fluxo e próxima fatia

Detectar → Planejar (sem escrita persistente) → Revisar → Revalidar → Executar (backup + commit atômico) → Verificar hash → Registrar. Recuperação é um novo plano. Cancelamento aceito antes de commit; não mata escrita em curso. Históricos contêm hashes e eventos sem conteúdo de configuração; backup separado, privado. Sem transação pacman. Na revisão histórica desta fatia não havia PTY embutido. Status atual: terminal Darsh foi integrado em Go (#60/#61) e a saída foi endurecida em #65. A próxima frente é homologação manual em VM; não marcar Artix, Omarchy, PRoot ou Termux como homologados.

## Evidência de execução intermediária

SHA 33aa0c0a1aba4e5697a181e44e7020f727816fb6: Go 47407822950, Python/empacotamento 47407823093, quatro binários 47407823021 e integração Arch descartável 47407823026 aprovados. O job 145302983299 executou como native-test: prévia manteve `# original fixture`, apply confirmou `gaps inner 4`, undo restaurou `# original fixture`, eventos chegaram a 100%. Não confundir contêiner com VM. Na revisão anterior, o job Arch falhou na coleta do estado VCS do Go (corrigido com -buildvcs=false); o teste inicial do bridge falhou por requisito chezmoi ausente (corrigido). Android físico e VM CachyOS/Arch indisponíveis neste ambiente.

## Etapa 2 — planejador de pacotes

Base PR #35 SHA 78a588de982f8af8eefa7f025d17fb010e1e5d60: todos os checks passaram (Go 47408226185, Python 47408225836, binários 47408225740, integração Arch 47408225832, smoke 47408225690). Nenhuma validação em VM. Novo pacote Go internal/packages: catálogo e plano de instalação/atualização integral/remoção exata, leitura exclusiva de índices locais, metadados de dependências/conflitos/substituições, rejeição de drift e lock, UI e CLI comuns. Estado N para consulta/prévia, B para execução. Referência pacman(8): https://man.archlinux.org/man/pacman.8. Não confundir --print com a preparação final de uma transação libalpm. Não mesclar/publicar. 

## Etapa 3 — transações

Todos os checks do PR #36 f36d2c8 passaram, inclusive o teste de hashes e lock. Coordenador Go com sessão exclusiva, revisão expirada, eventos, commit não cancelável e verificação: implementado/testes falsos. Laboratório libalpm de preparação de remoção sem commit em DB copiado. Autenticação polkit proposta, preflight somente leitura; worker produtivo e integração TUI de execução permanecem B. Consulte [transactions.md](transactions.md). VM Arch/CachyOS ainda pendente. Não publicar.

Journal transacional privado e imutável em XDG_STATE_HOME/darfinos/transactions, sem saída livre ou credenciais. Cancelamento concorrente e falha de liberação da sessão cobertos por testes. Nenhum worker real habilitado.

## Etapa 4 — worker de laboratório

PR #37 676bd7f4 aprovado integralmente. Transporte DF1 privado e worker libalpm não privilegiado para remoção de pacote sintético em raiz descartável. Commit real somente no laboratório. UI/CLI produtivos permanecem em prévia; autenticação e helper root-owned ainda B. Não mesclar/publicar.

## Etapa 5 — revisão transacional Go

PR #38 d4dba05 aprovado. Tela de segunda revisão integrada ao modelo de pacotes com Runner injetado somente em testes; produção continua bloqueada. Worker de laboratório DF2 cobre instalação/upgrade sintéticos além de remoção; não constitui atualização integral real. Autenticação Polkit, worker de host e homologação VM pendentes. Não mesclar/publicar.

## Etapa 6 — fronteira Polkit e configuração

PR #39 4f833d22 aprovado integralmente. Auditoria nativa da política Pacman e probe autorizado somente leitura, sem integração de execução produtiva. Política experimental separada; autenticação humana, configuração integral da libalpm e validação VM continuam pendentes. Não mesclar/publicar.

## Etapas 7–8

PR #41 cb0d593f já implementa a preparação libalpm com política efetiva; todos os checks aprovados. Novo contrato de escolhas de provedores, revisão e teste de drift; execução de host continua bloqueada. Sem merge/release.

## Etapa 9

PR #42 274098be: checks nativos aprovados, smoke X11 virtual falhou no teste de cursor. IPC DF3 de preparação real de laboratório, com escolhas tipadas e prévia final não executável. Worker de host, sessão libalpm mantida durante revisão de commit, autenticação humana e VM ainda B.

## Etapa 10

PR #43 885bbf42 aprovado integralmente. DF4 e sessão libalpm retida para revisão, com commit restrito à fixture assinada, sem execução no host. Worker real privilegiado e homologação continuam B.

## Etapa 11 — diagnóstico DF4

Implementado nesta branch separada da #45, a partir de #44 2e1b703a. Diagnóstico estruturado e testes da sessão retida em laboratório; CI novo pendente, VM pendente, não publicado. Nenhuma mutação produtiva. X11 separado. Darsh/workspace não reaplicado.

## Etapa 13 — helper de sistema

Base #46 2ea87e1f, branch independente de X11 e Darsh. Implementado: executável compilado separado, receita de pacote experimental, ação Polkit de capacidades e cliente explícito somente leitura. CI pendente; homologação VM pendente; não publicado. Execução de pacotes continua B (somente prévia no host). Consulte transactions.md.

## Etapa 14 — sessão privilegiada de revisão

Implementado na branch independente de X11, base #48 fb74eb6: sessão de revalidação somente leitura, autorização Polkit específica, vínculo à prévia e à identidade, CLI/TUI, pacote experimental e matriz de homologação. CI novo pendente; VM pendente; não publicado. Sem commit produtivo; não confundir verified-preview com transação verificada.

## Darsh — etapa independente

Registro histórico da etapa inicial. Status atual: Darsh tem terminal embutido Go via PRs #60/#61, com filtro de controles de saída incorporado no PR #65. Workspace e PTY não devem mais ser descritos como pendentes na matriz vigente. Homologação física/VM permanece pendente.

## Darsh / workspace — fatia de navegação

Base exata `d915a7e8abd0aa09c5227601c238d9fa7ecd2cec` (#45), checks Darsh [47430450073](https://github.com/AlanDarfin/DarfinOS/actions/runs/47430450073) e Go [47430449886](https://github.com/AlanDarfin/DarfinOS/actions/runs/47430449886) aprovados na base, não nesta alteração. Implementado na branch: navegador Bubble Tea e CLI com motor Go compartilhado, busca limitada por nome sem seguir links simbólicos, indicação de projetos Git, status sem locks opcionais e detecção de registro Obsidian sem execução. Catálogo legado de ferramentas segue disponível em rota própria. Sem terminal/editor embutido, sem execução de arquivos, sem worker privilegiado. CI desta alteração pendente; VM Arch/CachyOS e Android físico não homologados; não publicado. Testes físicos adicionais de Darsh ficam a cargo do usuário. Não mesclar/publicar.

## Etapa 12 — X11 independente

Base #46 2ea87e1f. Falha histórica de XFixes: [job 145363873388](https://github.com/AlanDarfin/DarfinOS/actions/runs/47425233887/job/145363873388), NULL pointer access em check_cursor barra. Implementado: leitura segura do ponteiro, readiness de Xvfb/i3/Polybar/Xresources/XSETTINGS com prazo, diagnóstico de geometria e artefatos de falha, teste de rejeição de altura errada e amostras nulas. Asserções de altura 28/32/28/29 e igualdade de pixels permanecem; nenhum skip. CI novo pendente; VM pendente; não publicado. Não é alteração do worker; reprodução do timeout histórico de altura ainda não confirmada.

## Integração da suíte · dezembro 2026

PRs #34–49 reunidos preservando os commits originais. CI integrado e da main exigido antes da publicação. Homologação física/VM ainda não comprovada. Helper experimental somente revalidação; nenhuma operação de commit no host. A release de desenvolvimento não implica canal estável.

## Homologação e release 0.1.0

Em 04/12/2026 o mantenedor informou que a homologação foi concluída com sucesso e autorizou release regular. Evidência reportada pelo mantenedor, sem logs independentes anexados. A publicação exige CI completo no SHA da main. O helper continua somente leitura; canal Ed25519 independente não provisionado. Não há backend produtivo de commit.

## Próxima etapa — paridade total orientada ao aplicativo

Base 164f769: todos os 12 workflows main aprovados. Auditoria confirma que catálogo não equivale a execução. A interface Go é o produto principal; os scripts originais serão preservados como backends enquanto migram, sem abrir curses como atalho. Critério de conclusão: para cada ID do manifesto, comando e fluxo da TUI original, seleção/validação/revisão/execução/resultado/recuperação dentro da Suite, ou bloqueio explícito por incompatibilidade real. Não remover funcionalidades para obter paridade artificial.

| Entrega | Estado nesta branch | Pendente |
|---|---|---|
| Dashboard e aparência | seis categorias desktop, quatro mobile, fundo, arte Chafa responsiva, preferências, CLI | validação visual real em terminais, wallpaper customizado |
| Presets e módulos | todos os presets declarados, compatibilidade, detalhes, comparação, status via verificador Bash, auditoria, perfis Go e leitura dos antigos | execução das 65 etapas, reinstalação, opções específicas, export/import de arquivos externos |
| Labs | Go `parseLabs/buildLabsCatalog/buildLabsPlan` lê o Bash sem executá-lo | usuário; prévia somente leitura | somente Arch Linux upstream; derivados e Termux em beta separado | labs_test.go | N catálogo e prévia; execução B |
| Temas | aplicação dos perfis existentes, restauração com prévia/backup, `darfinos palette IMAGEM` e catálogo `style-file-undo` via Go | cor custom, backup ZIP e restauração genérica |
| Histórico | monitor existente e plano de recuperação validado por hash | execução/resume com eventos, prompts, cancelamento, logs |
| Serviços | inventário e planos start/stop por init, relatório de sistema | autorização e execução, hostname/timezone/locale/keymap, timer |
| Pacotes/Indie/Desktop | prévia nativa e catálogo | execução produtiva libalpm, AUR, Flatpak, dependências, serviços, workflows e tweaks; não delegar a TUI antiga |
| Termux | menu próprio, perfis, inventário PRoot e recursos/diagnósticos | instalação, configuração e controle de PRoot/X11, Mobile Home completo, funções pendentes do PR #25; testar dispositivo físico |
| Manutenção | diagnóstico e auditoria de uso; CLI Go `maintenance report/list/plan`, sondagens fixas com timeout/limite de saída e revisão não executável | execução Topgrade/Arch-Update, recuperação completa, integração desktop e shell, notificações |
| Distribuição | binário regular 0.1.0 não alterado | instalador com atualização autenticada em lugar, release nova e documentação/site após CI |

PR #20: reflow/inspeção antiga já reconciliados; #25: funções de Termux ainda requerem análise por delta, sem cherry-pick indiscriminado. PRs antigos #34–49 já integram main via #50; não reaplicar. A homologação anterior reportada pelo mantenedor não cobre novos fluxos. Nenhum commit de pacotes no host é habilitado nesta entrega.

## Refinamento de UX — referências e dependências

Referências consultadas: https://aashish-k.medium.com/8-beautiful-tui-apps-that-made-me-forget-guis-exist-28e22568464b (Lazygit: painéis e atalhos; Btop: dashboard; Yazi: prévias; K9s: filtros; Glow: leitura), https://github.com/rothgar/awesome-tuis (organização por categoria), https://www.reddit.com/r/linux/comments/1j3mgsx/what_are_folks_favorite_tui_apps/ (navegação e prévias em gerenciadores). Implementação original; não copia código ou ativos dessas ferramentas.

Chezmoi deixou de ser obrigatório para renderizar os templates internos de cor e para i3-compacto. Chafa recebe PNG gerado do banner PPM, saída SGR validada e fallback interno; teste real Chafa passou em cc26a79. Busca global de ações, contexto/inspeção em painel lateral, prévia explícita de texto no workspace (16 KiB, recusa binários e links finais), gerenciamento revisado do launcher Darsh. Próximos lotes: backup ZIP/importação/restauração geral, seleção por arquivo e cor dos temas, ações Termux e configuração de sistema, executor legado estruturado sem TUI externa, homologação do helper produtivo. Nenhuma mutação privilegiada liberada.

## Roadmap pós-0.1.1 — quatro frentes

1. **Perfis portáveis (archinstall):** schema 2 com targets tipados por distribuição, gerenciador de pacotes, init, pacotes, dependências e serviços; arquivos relativos, preferências e ações nativas identificadas, sem segredos. `portable-plan` gera revisão local somente leitura; quatro perfis nativos aplicam/desfazem arquivos gerenciados e onze presets permanecem apenas catálogo/prévia. Sem particionamento, bootloader, ISO, comandos arbitrários ou instalação automática de pacotes/serviços.
2. **Recomendações explicáveis (LinuxToys):** ampliar recommended existente com detectado → sugestão → efeito → reversão; notebook, jogos, escrita e desenvolvimento; nativo primeiro, Flathub identificado, AUR opt-in separado. Não importar scripts multi-distro.
3. **Desempenho por sessão (CachyOS):** inventário real energia/kernel/sched-ext/zram/zswap; sessão temporária de jogos com restauração verificável; kernel somente diagnóstico inicialmente. Não forçar tuning global nem instalar kernel CachyOS em Arch.
4. **Manutenção e recuperação (Omarchy):** diffs, atualização e restauração seletiva de arquivos gerenciados; snapshots apenas se mecanismo compatível e configurado. Respeitar atualizador e temas Omarchy. Não prometer recuperação de HOME pelo snapshot do sistema.

Base #53 7de29c4 (CI gráfico aprovado); evolução pós-0.1.1 em PR #65, ainda sem merge/publicação. `PortableSchema 2` usa lista fechada de metadados por distro; importação rejeita campos desconhecidos, duplicatas inclusive em targets aninhados, nulos e divergências do catálogo. CLI/TUI export/import/review recalculam compatibilidade, init, dependências, hashes e token no destino. O plano nunca é executável e não autoriza instalação de pacotes ou ativação de serviços. Execução não privilegiada dos arquivos gerenciados continua restrita aos quatro perfis nativos revisados; XDG_CONFIG_HOME não padrão segue bloqueado por política existente. Referências: https://archinstall.archlinux.page/installing/guided.html, https://github.com/psygreg/linuxtoys, https://wiki.cachyos.org/configuration/gaming/, https://learn.omacom.io/2/the-omarchy-manual/101/system-snapshots.

## Continuação do roadmap · fila de revisão

Auditoria de base: #53 no SHA `7de29c4` e #54 no SHA `68b1e50`, cada um com 11 workflows aprovados. A migração do launcher #52 já está em main; não deve ser reaplicada. As etapas abaixo continuam o #54, não substituem o binário 0.1.0.

| Frente | Entrega nesta branch | Limite que não deve virar promessa |
|---|---|---|
| 1 · Perfis | Schema 2, targets por distro, plano somente leitura, validação estrita e matriz Arch/systemd para oito presets | Três perfis nativos aplicam/desfazem arquivos gerenciados; onze presets continuam apenas prévia; homologação manual em VM pendente |
| 2 · Recomendações | evidência, efeito, origem e recuperação; seleções opcionais de notebook, escrita, Git/desenvolvimento e diagnóstico de jogos | nenhuma seleção automática, AUR não é habilitado e a UI de pacotes continua em prévia |
| 3 · Desempenho | diagnóstico de kernel/energia/sched-ext/zram/zswap e CLI opt-in para GameMode/perfil temporário do daemon existente | sem tuning global; ponta a ponta com GameMode e daemon da sessão ainda precisa de homologação em host |
| 4 · Recuperação | diff e restauração de um arquivo do journal quando independente; inventário de snapshots e indicação de Snapper raiz já configurado quando acessível | os bundles mantêm restauração conjunta; sem criar snapshots nem prometer rollback de HOME ou portabilidade entre Btrfs/LVM |

Trilha Awesome TUIs: lnav, jless, GitUI e Trippy foram acrescentados como ferramentas opcionais. Consulte a disponibilidade na fonte nativa da distro; nenhuma é dependência da Suite. Trippy não dispara sondagens pelo app. Para JSON e logs locais regulares a tecla X abre explicitamente a ferramenta instalada e volta ao Workspace ao fechar. Shell Genie original está arquivado, portanto consta como referência. As sugestões locais usam tópicos fixos, mostram comandos e não os executam nem enviam dados.

Pendências de paridade: execução produtiva de pacotes e serviços; migração segura dos demais módulos com prompts e recuperação; homologação física/VM; integração do atualizador estável e site. Não marcar essas frentes como concluídas por existirem no catálogo.

### Segundo preset realmente executável
`terminal-gruvbox` usa o mesmo planejamento, backup e recuperação de `i3-compacto`.
Selecione com ←/→ no painel de presets nativos, revise até o fim e confirme.
O perfil valida o TOML empacotado sem executar módulos do prompt. O alvo é somente
`~/.config/starship.toml`. A trilha oficial desta etapa é exclusivamente Arch Linux
upstream x86_64; não instala pacotes, não inicializa Starship no shell, não toca
em Fish, Bash ou i3 e recusa destinos XDG alternativos e links simbólicos.
O histórico conserva o perfil original para restaurar o arquivo correto.
Há 15 perfis exportáveis; quatro são aplicáveis, os 11 restantes continuam
somente revisão. Homologação em VM e liberação de módulos privilegiados continuam pendentes.

### Restauração seletiva de arquivos de tema

O catálogo e o plano Go leem manifests locais privados e mostram somente arquivos
gerenciados que pertencem à allowlist do perfil. Esta fatia é **somente leitura**:
o plano mantém a restauração bloqueada até existir um fluxo Go que valide o hash
do arquivo atual, apresente o diff e confirme a gravação com recuperação. O escopo
desta trilha é somente Arch Linux upstream x86_64. CachyOS, Omarchy, Artix,
Termux e outras distribuições permanecem em trilhas beta separadas.

### Terceiro preset executável: i3 Notebook (arquivos locais)

O i3 Notebook usa o renderizador de temas empacotado em modo somente leitura,
e o Go controla a revisão, hashes, cópias privadas, escrita e recuperação.
A prévia mostra criar, manter, substituir ou remover para cada destino. Os
arquivos auxiliares são escritos antes de publicar a configuração do i3; ao
desfazer, ela é restaurada primeiro. Uma falha reverte o que foi escrito
sempre que os arquivos continuarem intactos. Em caso de interrupção, um registro
em commit pode ser revisado no histórico; mudanças externas são preservadas.

Não usa sudo, não instala pacotes, não recarrega o i3, e não assume controle do
seletor global do Kvantum, do Fastfetch padrão, de preferências pré-existentes,
fontes ou cursor. O SVG opcional do Kvantum só é renderizado se KvDark estiver
disponível. O i3 valida a configuração empacotada usando um HOME temporário,
sem ler o include de preferências do usuário. O primeiro uso numa sessão
gráfica ainda merece homologação. O total passa a 15 perfis exportáveis:
quatro aplicáveis, onze somente revisão.
