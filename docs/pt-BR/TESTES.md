[🇺🇸 English (default)](../TESTES.md) · **🇧🇷 Português (Brasil)**

<div align="center">

# ⚡ Testes & Qualidade

**DarfinOS — Seu Arch, minhas regras.**

[← README](../../README.pt-BR.md) · [📚 Documentação](../README.md) · [🌐 Site](https://github.com/AlanDarfin/darfinos-website)

</div>

---

O suporte da versão 1.0 é limitado ao Arch Linux original x86_64 com systemd e pacman. Esta camada adiciona testes **sem instalar pacotes**, sem chamar `sudo` e sem alterar o sistema do usuário. CachyOS, Omarchy, outros derivados, Artix e Termux permanecem em trilha beta separada.

![GitHub Actions](https://img.shields.io/github/actions/workflow/status/AlanDarfin/DarfinOS/tests.yml?branch=main&label=Testes&style=for-the-badge&labelColor=171717&color=FFCB2E)

> [!NOTE]
> Os testes automatizados validam componentes do projeto, **não** substituem uma instalação de teste em VM nem garantem compatibilidade com todo hardware.

## 🧪 Executar localmente

Requer Python 3.10+ e Bash; `curses` precisa estar disponível na instalação do Python.

```bash
bash -n DarfinOSInstallScript.sh
python3 -m py_compile DarfinOSInstallScript-TUI.py
python3 -m unittest discover -s tests -v
bash DarfinOSInstallScript.sh --list
```

Para rodar a análise opcional, se `shellcheck` estiver instalado:

```bash
shellcheck -S warning DarfinOSInstallScript.sh
```

## O que é testado

- Parser de `STEPS`, `STEP_DESC` e `STEP_DEPS`; ordem e nomes únicos das 65 etapas.
- Dependências, seleção, comando `--only` e proteção contra execução vazia.
- Prévia estática de pacotes, sem instalação.
- Perfis salvos e carregados, validação dos nomes.
- Diário JSON: permissões, transições `PEND/RUN/DONE/FAIL/SKIP`, estado `INCOMPLETE` mesmo com exit code 0.
- Retomada: dependências, etapas já concluídas, estados incertos e proteção SHA-256.
- Funções reais Bash `darfinos_event`, `run_step`, `confirm` e `choose` executadas isoladamente com funções simuladas. O teste **não faz `source` do instalador completo** e nunca alcança o laço real de instalação.
- `--help`, `--runs` e `--list` em subprocessos não interativos.

## GitHub Actions

O workflow `.github/workflows/tests.yml` roda em push para `main`, pull requests e manualmente (`workflow_dispatch`). A matriz usa Python 3.10, 3.12, 3.13 e 3.14.

O job **validate** bloqueia alterações com falhas de sintaxe ou testes. O job **shellcheck** produz um artifact com os avisos e **não bloqueia**, porque o Bash já tem código legado que pode precisar de revisão gradual. Isso não significa que todos os avisos sejam irrelevantes.

## Limitações

Os testes **não** validam uma instalação real do Arch, pacman/AUR/Flatpak, integração do SonicDE/XLibre/Bedrock, conexão de rede ou fluxo completo de `curses`/PTY em um terminal humano. Esses cenários exigem testes manuais e/ou uma VM descartável. Não use CI como garantia de que o script é seguro para executar em qualquer máquina.

Para alterações futuras: acrescente testes offline sempre que modificar a seleção, o protocolo de eventos ou a lógica de retomada.


## Novas verificações

Os testes verificam o diagnóstico estático de dependências, a presença das funções do Bash, a busca aproximada de etapas e as novas opções CLI `--doctor`, `--doctor-json` e `--plan`.

A auditoria `--doctor` é somente leitura. O Bash agora retorna erro quando termina com etapas falhas ou bloqueadas, facilitando o acompanhamento automatizado.


## Smoke test em ambiente Arch

O workflow `.github/workflows/arch-smoke.yml` (DarfinOS · Arch CI smoke) usa um contêiner
`archlinux:latest` descartável. Ele instala Python/Git/sudo/curl **dentro
do contêiner** e executa `tests/integration_arch_smoke.sh` para:
validar sintaxe, testes unitários, `--preflight`, `--doctor-json`, manifesto,
plano e estado de sistema. O script não chama o instalador sem `--list`
ou `--preflight` e não altera o Arch do usuário.

O job `package` do workflow normal verifica que o pacote candidato
pode ser gerado e que seu SHA256 confere. Isso não é publicar um release.

A validação manual de instalação efetiva, serviços gráficos e recuperação permanece beta. Veja [VALIDACAO_VM.md](VALIDACAO_VM.md) para Arch e [BETA-HOMOLOGACAO.md](BETA-HOMOLOGACAO.md) para outras plataformas.

O workflow manual **DarfinOS · Beta graphical homologation** concentra os testes i3/X11 virtual e prévias de temas GTK/Qt. Ele não bloqueia a release e não comprova suporte físico a 720p.

A opção `--audit` compara pacotes literais previstos por um perfil com o inventário local. A ausência de detecção **não é** prova de falha da etapa ou de ausência de pacotes condicionais.

## Teste de instalação real, isolado e opt-in

O workflow [`install-base-manual.yml`](../.github/workflows/install-base-manual.yml)
(`workflow_dispatch`) instala pacotes reais da **etapa Base** dentro de um
contêiner novo Arch Linux, utilizando um usuário comum com sudo restrito ao
ambiente descartável. Após executar o Bash com `--only base`, ele confere
pacotes via `pacman -Qi`. Não executa no host, não valida inicialização
com systemd, nem testes de login com SonicDE/XLibre. **Este workflow é manual**.

O `darfinos_control.py maintenance --json` detecta a existência dos
atualizadores, entradas de autostart e timers do usuário, mas não executa
Topgrade, Arch-Update ou uma atualização real.

A opção `--compare-presets minimal gaming` produz um plano declarativo de
transição, com indicação das etapas que merecem revisão; não faz alterações.

## Testes do DarfinOS Labs

Os testes offline verificam o catálogo de 29 URLs HTTPS, diferenciação entre
instalação e guias manuais, novo preset i3, exclusão de módulos AUR no `full`,
proteção contra instalações por `--all` e `--skip`, e consultas `--labs`
sem sudo. O smoke no contêiner Arch executa diagnósticos e planos de leitura,
**não** instala NsCDE, JuNest, Decman, Metapac, i3 ou outros Labs.

A instalação real desses projetos e a recuperação de desktop/boot permanecem
pendentes do roteiro em [VALIDACAO_VM.md](VALIDACAO_VM.md).

## Checagens conservadoras de módulos

A suíte testa os estados de módulos detectáveis, a consulta de 65 módulos sem
sudo, a opção `--reinstall`, a omissão automática com `STEP_ALREADY` e a
retomada que entende `ALREADY`. O preset `retro` acrescenta Xfce e Chicago95.
O smoke em contêiner Arch não executa a instalação gráfica ou o clone upstream;
esses passos dependem de validação real em VM e dos cuidados em
[MODULOS.md](MODULOS.md).
