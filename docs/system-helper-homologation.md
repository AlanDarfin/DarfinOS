# Homologação do helper de sistema — Arch e CachyOS

Somente em VMs descartáveis com snapshot. Este pacote NÃO executa transações;
o objetivo é validar a fronteira de autorização e revisão, não aprovar commit.
Não instale a regra de autorização automática do CI no notebook.

## Preparação
- Registrar SHA da commit da prévia integrada, distribuição, kernel,
  versão de pacman/libalpm, polkit e agente gráfico. Usar checkout limpo.
- Instalar pré-requisitos normais de compilação (Go, base-devel, polkit) usando
  o gerenciador da distribuição; não fazer atualização parcial.
- Como usuário comum, executar:
  ```bash
  out=$(mktemp -d)
  bash scripts/build-system-helper.sh "$out"
  (cd go-app && go build -mod=readonly -o ../darfinos .)
  sudo pacman -U "$out"/darfinos-system-helper-preview-*.pkg.tar.zst
  ./darfinos packages readiness
  ```
  Verificar propriedade com pacman -Qo e permissões root:755/644.
- Antes e depois dos testes de leitura, comparar hashes dos arquivos locais e
  sync usando o DBPath efetivo de pacman-conf, sem remover db.lck.
- Usar sessão desktop ativa e um agente Polkit real. Nunca passar senha à CLI.

## Matriz (repetir nas duas VMs)

| Caso | Esperado |
|---|---|
| Capacidades, aprovar | ExecutionEnabled=false, UID correto |
| Capacidades, negar | autorização recusada |
| Agente ausente | não usar agente interno; falhar sem senha |
| Revisão sem autorização | recusada, nenhuma alteração |
| Revisão aprovada | verified-preview, ExecutionEnabled=false |
| Capacidade aprovada e revisão negada | autorização separada |
| Esc durante autenticação/revisão TUI | cancelar, retornar sem commit |
| Token inválido ou prévia obsoleta | recusada |
| Alteração de inventário durante revisão | recusada ou nova prévia exigida |
| Base ocupada por transação legítima | falha segura, lock externo intacto |
| Duas revisões simultâneas | nenhuma mutação; não prometer exclusão mútua |
| Instalação com dependências e atualização integral | somente prévia; nenhuma instalação |
| Remoção | somente prévia; nenhuma remoção |
| Protocolo com commit ou argumentos extras | recusado |
| Remover pacote helper | arquivos da política e executável removidos |

Exemplo CLI, após ler toda a prévia:

```bash
./darfinos packages authorize-capabilities
./darfinos packages plan upgrade > /tmp/darfinos-preview.json
cat /tmp/darfinos-preview.json
# Só depois de revisar:
token=$(python -c 'import json;print(json.load(open("/tmp/darfinos-preview.json"))["Token"])')
./darfinos packages review-authorized "$token" upgrade
```

No Bubble Tea: Pacotes nativos, U, leia até o final (End), H, aprove ou negue.
O Enter/A não pode iniciar commit. Nenhum resultado é autorização para mutação.

## Evidência e portão de lançamento
Salvar SHA, saída de readiness, resultados dos casos, códigos de saída e hashes
antes/depois (não publicar senhas, chaves, caminhos privados ou configuração).
O mantenedor relatou homologação bem-sucedida em 04/12/2026 e autorizou
release regular 0.1.0. Os logs independentes das VMs não foram fornecidos.
A release regular inclui operações de pacotes somente em prévia; não libera o commit. Homologação de operações reais,
incluindo assinaturas, provedores, lock, cancelamento e recuperação, requer
um backend produtivo separado e teste de mutação em snapshot descartável.
