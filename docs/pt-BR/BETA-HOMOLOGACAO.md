# Homologação beta e compatibilidade de plataformas

**Status: BETA / EXPERIMENTAL. Este documento não é uma promessa de suporte.**

O DarfinOS 1.1 terá como alvo **somente o Arch Linux original**. O instalador principal, os presets, a CI e a qualificação da release serão orientados a Arch Linux com systemd e pacman. Outras distribuições e integrações Android/Termux ficam fora do contrato de suporte da versão 1.1.

## O que faz parte do núcleo 1.1

- Arch Linux upstream, x86_64, com pacman e systemd.
- Diagnósticos somente leitura, inspeção de módulos e geração de planos.
- Os oito presets orientados ao Arch: `minimal`, `desktop`, `i3`, `retro`, `workstation`, `gaming`, `safe` e `full`.
- Testes automatizados Python/Bash, testes Go, verificação de pacotes e smoke tests em contêiner Arch descartável.

Um contêiner de CI não certifica uma máquina física nem uma instalação gráfica completa. Mudanças de servidor gráfico, substituição de desktop e operações privilegiadas de pacotes continuam explicitamente opcionais e exigem plano de recuperação.

## Trilha beta separada de compatibilidade

Estas integrações podem continuar visíveis no código, mas **não são plataformas suportadas pelo DarfinOS 1.1**:

| Plataforma | Escopo beta | Política atual |
| --- | --- | --- |
| CachyOS | Preservar kernel, mirrors, repositórios e atualizador nativos | Experimental; sem garantia de compatibilidade |
| Omarchy | Preservar Hyprland, Wayland, repositórios e atualizador nativo | Experimental; sem garantia de compatibilidade |
| Outros derivados Arch | Detecção e diagnósticos somente leitura quando possível | Melhor esforço |
| Artix / init sem systemd | Detecção de OpenRC, runit, s6 e dinit | Não suportado; apenas pesquisa |
| Android / Termux | Backend separado orientado a terminal e builds do app | Projeto beta separado, fora do núcleo Arch |

Não descreva essas plataformas como oficialmente suportadas, estáveis, certificadas ou homologadas. Build ou teste unitário aprovado não muda esse status.

## Checklist de homologação beta

**Kit local opcional:** execute `bash scripts/vm_homologation.sh` no checkout como usuário comum. Exige confirmação explícita de VM descartável, recusa root, executa testes Go offline, realiza apenas diagnósticos somente leitura, salva logs em `homologation-results/` (ignorada pelo Git) e retorna erro quando alguma checagem falha. Não instala pacotes nem chama sudo.

A validação manual, de desktop virtual e em hardware continua sendo uma atividade beta separada:

- VMs descartáveis CachyOS e Omarchy, preservando desktop e ferramentas nativas.
- VMs Artix com cada sistema init, somente se essa pesquisa continuar.
- Aparelho Android ARM64 e Termux:X11, independentemente da compilação cruzada.
- CI manual de X11 virtual/i3 Notebook em `beta-graphical-homologation.yml`; não é gate de release.\n- Testes físicos do i3 Notebook em 720p: escala, brilho, suspensão, notificações, bandeja e consistência GTK/Qt/Flatpak.
- Login gráfico, reinicialização, restauração de snapshot e recuperação manual dos presets experimentais de desktop.

Registre commit exato, imagem/VM, hardware, comandos, logs e resultado antes de declarar um teste aprovado. Não inclua credenciais, chaves privadas de assinatura ou dados pessoais nos artefatos.

## Política de lançamento

O pipeline da versão 1.1 qualifica somente o núcleo Arch. Testes beta de outras plataformas não bloqueiam a release Arch, e seus resultados não podem ser usados para sugerir suporte a essas plataformas. Falhas na matriz de testes do núcleo Arch continuam bloqueando o lançamento.

Consulte o [checklist de validação Arch](VALIDACAO_VM.md), [notas beta de distribuições](DISTRIBUTIONS.md), [testes automatizados](TESTES.md) e [política de lançamento](LANCAMENTO.md).
