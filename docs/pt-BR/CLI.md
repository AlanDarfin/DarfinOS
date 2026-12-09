# Referência de comandos do DarfinOS

O aplicativo Go + Bubble Tea oferece uma interface orientada a comandos. Execute `darfinos` sem argumentos para abrir o dashboard ou use um subcomando diretamente.

## Comandos principais

| Comando | Função |
| --- | --- |
| `darfinos install` | Abre o instalador Go/Bubble Tea e a interface de presets. |
| `darfinos doctor` | Executa o diagnóstico de pré-instalação existente. |
| `darfinos status` | Mostra o relatório de status do Control Center. |
| `darfinos maintenance` | Relatório nativo Go de manutenção e snapshots, somente leitura. |
| `darfinos usage` | Relatório nativo de uso e descoberta, somente leitura. |
| `darfinos snapshot` | Detecta ferramentas de snapshot e configuração da raiz, somente leitura. |
| `darfinos update` | Atualiza o aplicativo DarfinOS pelo atualizador autenticado. |
| `darfinos upgrade` | Gera a prévia de uma atualização completa dos pacotes do Arch. |

## Update do app vs. upgrade do sistema

Os comandos têm funções diferentes de propósito.

### Atualizar o próprio DarfinOS

```bash
darfinos update check
darfinos update
darfinos update rollback
```

- `update check` procura uma atualização autenticada sem instalá-la.
- `update` instala a atualização autenticada e reinicia o app gerenciado quando possível.
- `update rollback` retorna ao snapshot anterior retido.
- `update pause` / `update resume` controlam as verificações automáticas na inicialização.
- A adesão inicial ao canal de prévia é explícita: `darfinos update bootstrap --preview`.

O atualizador verifica manifesto/proveniência e integridade do arquivo. Ele não chama pacman e não atualiza pacotes do sistema. A chave estável Ed25519 é uma capacidade separada da publicação; um candidato sem assinatura estável não deve ser tratado como atualização estável.

### Atualizar os pacotes do Arch

```bash
# Prévia somente leitura (padrão)
darfinos upgrade
darfinos upgrade --check

# Execução experimental explícita
DARFINOS_ALLOW_SUDO=1 darfinos upgrade --apply
```

O padrão é uma prévia somente leitura. A aplicação exige o opt-in experimental de sudo já existente, mostra a operação exata e os riscos e pede a confirmação digitada `EXECUTAR`. Não usa `--noconfirm`, não suprime prompts do pacman e não oferece rollback automático. Use somente no Arch Linux upstream x86_64, após revisar o plano e garantir uma rota de recuperação. O comando não substitui a revisão manual de arquivos .pacnew ou outras tarefas pós-upgrade.

## Outros grupos de comandos

```bash
# Catálogo nativo de pacotes e planos somente leitura
darfinos packages readiness
darfinos packages search firefox
darfinos packages plan upgrade
darfinos packages plan install extra/firefox

# Perfis nativos e personalização transacional de arquivos
darfinos native list
darfinos native platform
darfinos native portable-list
darfinos native portable-plan i3-compacto
darfinos native history

# Perfis de desempenho
darfinos performance list
darfinos performance plan gaming

# Workspace e Darsh
darfinos workspace list
darfinos workspace search "anotações do projeto"
darfinos darsh status

# Autocompletar do shell
darfinos completion bash
darfinos completion fish
darfinos completion zsh
```

A interface e os subsistemas Go nativos são o caminho preferencial. Algumas ações de instalação, integração e recuperação ainda usam o backend Python/Bash existente. Elas são expostas pela mesma CLI, mas não são anunciadas falsamente como totalmente portadas.

## Modelo de segurança

- Execute o app como usuário normal, nunca com `sudo darfinos`.
- Os planos de pacotes são somente leitura, exceto quando o executor privilegiado experimental é habilitado explicitamente.
- `darfinos upgrade` gera uma prévia por padrão; somente `--apply` tenta uma transação no sistema.
- `darfinos update` afeta somente o app; `darfinos upgrade` afeta somente os pacotes do Arch.
- Outras distribuições e Termux continuam como integrações beta, fora do alvo oficial Arch 1.0.
