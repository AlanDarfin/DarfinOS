# Documentação do DarfinOS

**[🇺🇸 English (default)](../README.md) · 🇧🇷 Português (Brasil)**

O DarfinOS é um projeto de personalização e pós-instalação do Arch Linux com **65 etapas**, **oito presets do núcleo Arch + três integrações beta** e um catálogo de **29 entradas no Labs**. Não é uma distribuição com ISO própria.

Leia o [README completo em português](../../README.pt-BR.md) e os guias:

- [TUI e Control Center](TUI_V5.md), navegação, instalação e acompanhamento.
- [Checagem de módulos](MODULOS.md) e opção de reinstalação.
- [Manifesto e presets](MANIFESTO_PRESETS.md).
- [DarfinOS Labs](LABS.md), com links originais e riscos.
- [Segurança e recuperação](SEGURANCA.md).
- [Validação manual do Arch em VM (beta)](VALIDACAO_VM.md).
- [Homologação beta de outras plataformas](BETA-HOMOLOGACAO.md).
- [Testes e qualidade](TESTES.md).
- [Lançamentos e candidatos](LANCAMENTO.md).
- [Compatibilidade beta entre distribuições](DISTRIBUTIONS.md).
- [OpenMono](OPENMONO.md), tipografia da suíte.
- [Termux (beta)](TERMUX.md), perfil experimental para Android.
- [Comandos da CLI Go](CLI.md), incluindo update do app e upgrade do Arch.
- [Roadmap da 0.1.1](ROADMAP-0.1.1.md), tarefas e critérios de aceite.

## Antes de instalar

```bash
git clone https://github.com/AlanDarfin/DarfinOS.git
cd DarfinOS
python3 DarfinOSInstallScript-TUI.py --doctor
python3 DarfinOSInstallScript-TUI.py --check-modules
python3 DarfinOSInstallScript-TUI.py --local
```

Os diagnósticos são somente leitura. A TUI não inicia instalações ao abrir.

## Downloads

[Baixar ZIP atual da main](https://github.com/AlanDarfin/DarfinOS/archive/refs/heads/main.zip) ·
[Ver pré-lançamentos no GitHub](https://github.com/AlanDarfin/DarfinOS/releases) ·
[Página de downloads em português](https://darfinos.vercel.app/pt-br/downloads/).

**Atenção:** candidatos de desenvolvimento não são releases estáveis. A qualificação da versão 1.1 tem como alvo somente o núcleo Arch por CI automatizada; homologação gráfica manual, hardware físico e outras plataformas permanecem beta e separadas.

[Oficina de Temas e pós-instalação](CUSTOMIZATION.md)
