# Validação manual do Arch Linux · BETA

**Status: BETA. Este checklist é um exercício manual opcional, não um gate de release nem prova de suporte a outras distribuições.**

O núcleo do DarfinOS 1.0 tem como alvo o Arch Linux upstream x86_64 com pacman e systemd. A CI automatizada continua sendo a base obrigatória dos candidatos. Este checklist manual serve para mantenedores que desejam inspecionar a instalação e o comportamento gráfico em uma VM isolada.

Nunca experimente mudanças de alto impacto no servidor gráfico, boot ou pacotes em uma máquina principal. Use uma VM descartável com snapshot testado e uma conta de usuário comum.

**Kit beta opcional:** execute `bash scripts/vm_homologation.sh` no checkout como usuário comum. O script recusa root, exige confirmação explícita de VM descartável, mantém os testes Go offline, não chama sudo nem instala pacotes, registra cada verificação em `homologation-results/` (ignorada pelo Git) e retorna erro se alguma checagem falhar. É um auxiliar de evidências, não uma declaração de que o checklist manual foi aprovado.

## 1. Preparar uma VM Arch limpa

- [ ] Instalar Arch Linux upstream atualizado em VM descartável com snapshots.
- [ ] Registrar versão do Arch, arquitetura, modo de vídeo da VM, pacotes iniciais, serviços ativos e rede.
- [ ] Confirmar usuário comum com sudo e conexão estável.
- [ ] Criar snapshot de base e verificar se é possível restaurá-lo.
- [ ] Clonar o commit exato do DarfinOS em teste.

## 2. Checagens somente leitura

```bash
bash DarfinOSInstallScript.sh --preflight
python3 DarfinOSInstallScript-TUI.py --doctor
python3 DarfinOSInstallScript-TUI.py --check-modules
python3 DarfinOSInstallScript-TUI.py --plan --preset minimal
python3 DarfinOSInstallScript-TUI.py --local --dry-run
```

- [ ] Diagnósticos terminam sem sudo ou alterações no sistema.
- [ ] O plano Minimal exclui componentes opcionais de alto impacto.
- [ ] Estados dos módulos distinguem completo, parcial, ausente e desconhecido.

## 3. Preset Minimal

- [ ] Revisar a transação exata do pacman antes de confirmar.
- [ ] Aplicar o preset Minimal interativamente, somente dentro da VM.
- [ ] Inspecionar logs, pacotes instalados, serviços e prompts de confirmação.
- [ ] Repetir a mesma seleção e verificar se etapas completas usam `STEP_ALREADY`.
- [ ] Testar `--reinstall` e confirmar que o pacman continua respeitando `--needed`.
- [ ] Exercitar uma falha controlada e não destrutiva e revisar as mensagens de recuperação.

## 4. Sessões gráficas opcionais

Restaure o snapshot de base antes de cada experimento de alto impacto.

- [ ] Instalar XLibre/SonicDE a partir de um TTY, somente após revisar a transação.
- [ ] Inicializar, entrar, sair da sessão e reiniciar a VM.
- [ ] Conferir geometria da tela, rede, áudio, inicialização da sessão e troca de TTY.
- [ ] Instalar i3 como sessão separada e verificar se SonicDE continua selecionável.
- [ ] Testar assets do Retro/Xfce sem sobrescrever temas ou configurações existentes do usuário.
- [ ] Restaurar o snapshot de base e confirmar que a VM original inicializa.

Esses testes não certificam todas as GPUs, monitores, notebooks ou configurações de desktop. Testes físicos em 720p, suspensão, brilho, notificações, bandeja e GTK/Qt/Flatpak ficam na [trilha beta de homologação](BETA-HOMOLOGACAO.md).

## 5. Formato das evidências

Para qualquer resultado que mereça ser registrado, informe:

- SHA exato do commit e data.
- Imagem/versão upstream do Arch e software de virtualização.
- Recursos da VM e geometria de vídeo.
- Comandos e preset selecionado.
- Log completo sem segredos ou caminhos pessoais.
- Resultado: aprovado, falhou, bloqueado ou não testado.
- Resultado da restauração do snapshot.

Não marque um teste como aprovado com base apenas em plano, smoke test de contêiner ou build de pacote. Não envie chaves privadas de assinatura, credenciais ou dados pessoais.

[Homologação beta](BETA-HOMOLOGACAO.md) · [Testes automatizados](TESTES.md) · [Política de lançamento](LANCAMENTO.md)
