# DarfinOS documentation

**🇺🇸 English (default) · [🇧🇷 Português (Brasil)](pt-BR/README.md)**

DarfinOS is an opinionated Arch Linux post-install toolkit with **65 installer stages**, **eight Arch core presets + three beta integrations**, the **Control Center** terminal interface and **29 experimental Labs projects**. It is not an independently bootable Linux distribution.

Start with the [English README](../README.md), or browse these guides:

| Topic | English | Português |
| --- | --- | --- |
| Installation and terminal UI | [TUI / Control Center](TUI_V5.md) | [TUI / Control Center](pt-BR/TUI_V5.md) |
| Installed-module checks | [Module verification](MODULOS.md) | [Checagem de módulos](pt-BR/MODULOS.md) |
| Presets and static package inventory | [Presets and manifest](MANIFESTO_PRESETS.md) | [Presets e manifesto](pt-BR/MANIFESTO_PRESETS.md) |
| Experimental projects | [DarfinOS Labs](LABS.md) | [DarfinOS Labs](pt-BR/LABS.md) |
| Security and recovery | [Security](SEGURANCA.md) | [Segurança](pt-BR/SEGURANCA.md) |
| Arch manual validation (beta) | [Arch VM checklist](VALIDACAO_VM.md) | [Checklist Arch](pt-BR/VALIDACAO_VM.md) |
| Automated testing | [Tests](TESTES.md) | [Testes](pt-BR/TESTES.md) |
| Publishing | [Releases and development candidates](LANCAMENTO.md) | [Lançamentos](pt-BR/LANCAMENTO.md) |
| Beta platform compatibility | [Distributions](DISTRIBUTIONS.md) | [Distribuições](pt-BR/DISTRIBUTIONS.md) |
| Beta homologation | [Beta homologation](BETA-HOMOLOGATION.md) | [Homologação beta](pt-BR/BETA-HOMOLOGACAO.md) |
| Typography | [OpenMono](OPENMONO.md) | [OpenMono](pt-BR/OPENMONO.md) |
| Mobile (beta) | [Termux](TERMUX.md) | [Termux](pt-BR/TERMUX.md) |
| Native Go application | [Go app](go-app.md) | — |
| Go command reference | [CLI commands](CLI.md) | [Comandos da CLI](pt-BR/CLI.md) |
| Package transactions (experimental) | [Transactions](transactions.md) | — |
| Release 0.1.1 plan | [Roadmap](ROADMAP-0.1.1.md) | [Roadmap](pt-BR/ROADMAP-0.1.1.md) |

## Read-only first steps

```bash
git clone https://github.com/AlanDarfin/DarfinOS.git
cd DarfinOS
python3 DarfinOSInstallScript-TUI.py --doctor
python3 DarfinOSInstallScript-TUI.py --check-modules
python3 DarfinOSInstallScript-TUI.py --plan --preset minimal
```

`--doctor`, `--check-modules` and `--plan` are not installation commands. Open the TUI with `python3 DarfinOSInstallScript-TUI.py --local`; review the plan before any selected stage is executed.

## Downloads

- [Main source ZIP](https://github.com/AlanDarfin/DarfinOS/archive/refs/heads/main.zip), always available, not a stable release.
- [GitHub development prereleases](https://github.com/AlanDarfin/DarfinOS/releases), created only after matching Arch smoke and offline tests pass.
- [Website downloads and status](https://darfinos.vercel.app/downloads/), bilingual with browser-language detection.

No ISO is provided. The 1.0 qualification targets the Arch core through automated CI; manual graphical VM, physical-hardware, recovery and non-Arch/Termux homologation remain a separate beta track.

[Theme Workshop and post-install automation](CUSTOMIZATION.md)
