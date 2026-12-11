[🇺🇸 English (default)](../LANCAMENTO.md) · **🇧🇷 Português (Brasil)**

# Downloads e pré-lançamentos do DarfinOS

O DarfinOS **não é uma distribuição ISO**. Antes, a página de releases do GitHub estava vazia porque a automação criava apenas artifacts temporários do Actions, que não são releases publicadas.

## Onde baixar

- **[ZIP da branch main](https://github.com/AlanDarfin/DarfinOS/archive/refs/heads/main.zip)**: está sempre disponível, mas corresponde ao código em desenvolvimento, **não a uma versão estável**.
- **[Pré-lançamentos no GitHub](https://github.com/AlanDarfin/DarfinOS/releases)**: arquivos `darfinos-1.1.0-rcN.tar.gz` e seus `sha256`, quando publicados.
- **[Página bilíngue de downloads](https://darfinos.vercel.app/pt-br/downloads/)**: apresenta imediatamente o ZIP da main e detecta candidatos publicados pela API pública do GitHub. Se não houver candidato, exibe uma mensagem em vez de apontar silenciosamente para uma página vazia.

## Nova automação de release

O workflow `.github/workflows/publish-development.yml` é ativado depois que o smoke no contêiner Arch termina com sucesso em um push na `main`. Antes de publicar, ele exige a aprovação **dos testes Python/Bash para o mesmo SHA** e verifica novamente a sintaxe, o Doctor e o pacote/arquivo de checksum.

A publicação usa `gh release create` com `--prerelease`, **nunca como versão estável**. A release 1.1 inclui somente o pacote de aplicativo Arch Linux x86_64 com procedência; experimentos de binários ARM64 e Android não são anexados e ficam em workflow beta manual. A nova linha é `1.1.0-rcN`; a release estável `v0.1.0` continua sendo a base atual enquanto a qualificação automatizada do núcleo Arch e a preparação do canal estável não forem concluídas. O instalador fixado em `v0.1.0` não será apontado para um candidato. O pacote contém arquivos versionados gerados com `git archive HEAD`. A versão de candidato segue `v1.1.0-rcN`. Se o Actions não tiver permissão para criar a release, o usuário poderá consultar o log; o ZIP de código continua disponível.

O workflow manual `release-candidate.yml` continua produzindo apenas artifact de CI para revisão, com validade limitada, sem publicar release.

## Estabilidade

O escopo estável da versão 1.1 é somente o Arch Linux original. O gate da release é a suíte automatizada Python/Bash, os testes Go, a verificação de pacote/checksum e o smoke de CI no Arch para o mesmo commit da release. Homologação manual em VM, testes gráficos, hardware físico, recuperação e plataformas não-Arch/Termux formam uma trilha **beta** separada; ela é opcional para a release do núcleo Arch e nunca deve ser apresentada como concluída sem evidências registradas. Módulos de alto impacto continuam experimentais e opt-in independentemente da versão.

**A versão estável 1.1 ainda não está pronta.** A chave independente Ed25519 do canal estável e o provisionamento confiável da chave pública ainda não existem. Antes de publicar uma release sem `-rc`, será necessário assinar e verificar o manifesto/pacote estável, revisar e atualizar separadamente o `install-suite.sh` (atualmente fixado em `v0.1.0`) e validar o caminho de atualização/rollback. Até cumprir esse gate, somente pré-lançamentos `1.1.0-rcN` devem ser publicados.

[Voltar à documentação em português](README.md) · [Guia de segurança](SEGURANCA.md)
