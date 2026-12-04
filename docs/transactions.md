# Etapa 3 — contrato transacional (não liberado)
Base PR #36 f36d2c8: Go 47410554470, Python 47410554408, binários 47410554412, smoke 47410554402, preset 47410554486, preview 47410554549 aprovados. Nenhuma VM homologada.

## Contrato
Preview somente leitura → autenticação nativa futura → prepare com lock libalpm → lista final de adições/remoções/provedores → revisão token vinculada à sessão e expiração → commit sem cancelamento → verificação → histórico. Uma sessão ativa por Runner; lock global real é responsabilidade do worker/libalpm, não do mutex. Token não é credencial. Cancelamento/expiração libera a sessão antes de commit. Após commit iniciado, não cancelar/encerrar processo; erro de commit ou verificação é estado incerto, sem rollback automático. Eventos tipados e progresso numérico; texto arbitrário do worker não entra no log.

## Privilégios
Escolha proposta: polkit/pkexec com agente nativo existente e helper compilado, instalado pelo administrador em /usr/lib/darfinos/transaction-worker, root:root, diretórios sem escrita por usuário. Nunca elevar código do snapshot HOME, Python, shell ou executável indicado pela UI. Preflight apenas inspeciona caminhos fixos; não autentica. Sem política instalada, sem autorização persistente. O futuro worker precisa revalidar ID e versão, configuração completa (incluindo opções, assinaturas, mirrors, hooks, IgnorePkg, cache, arquitetura), identidade do solicitante, revisão final e lock próprio. Preparação e commit devem usar a mesma sessão libalpm. Se agente gráfico não existe, bloquear até homologar um agente textual nativo sem captura de senha. Não implementar prompt sudo próprio. Não liberar a instalação do helper por autoatualizador de usuário.

## Laboratório
tests/native-alpm/prepare_probe.c compila e usa alpm_trans_init, alpm_remove_pkg, alpm_trans_prepare, alpm_trans_get_add/remove e alpm_trans_release, em cópia temporária da base local e como usuário comum. Não tem chamada de commit, não registra repositórios, não roda scripts nem instala helper. Testa lista exata e lock real, inclusive lock preexistente; compara hashes do host descartável e do laboratório. Não confundir com uma transação de host, integração do worker ou validação em VM.

## Estado
Coordenador, testes falsos e journal persistente implementados. DiskJournal registra apenas ID, estado permitido, versão e horário em XDG_STATE_HOME/darfinos/transactions; eventos imutáveis 0600, diretório privado, escrita atômica e fsync. Ainda não há histórico de transação real, porque o worker não está conectado. Falha ao liberar sessão bloqueia novas transações no Runner; cancelamento concorrente retorna ocupado sem interromper commit. Worker real de produção, autenticação, revisão UI de sessão preparada, transporte IPC, preparação de install/upgrade completa e validação em VM seguem bloqueados. CLI/UI continuam em modo prévia. O laboratório não integra o aplicativo nem é distribuído como executável. Não mesclar/publicar.

Referências: https://man.archlinux.org/man/libalpm_trans.3.en e https://polkit.pages.freedesktop.org/polkit/pkexec.1.html
