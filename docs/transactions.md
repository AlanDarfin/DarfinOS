# Etapa 3 — contrato transacional (não liberado)
Base PR #36 f36d2c8: Go 47410554470, Python 47410554408, binários 47410554412, smoke 47410554402, preset 47410554486, preview 47410554549 aprovados. Nenhuma VM homologada.

## Contrato
Preview somente leitura → autenticação nativa futura → prepare com lock libalpm → lista final de adições/remoções/provedores → revisão token vinculada à sessão e expiração → commit sem cancelamento → verificação → histórico. Uma sessão ativa por Runner; lock global real é responsabilidade do worker/libalpm, não do mutex. Token não é credencial. Cancelamento/expiração libera a sessão antes de commit. Após commit iniciado, não cancelar/encerrar processo; erro de commit ou verificação é estado incerto, sem rollback automático. Eventos tipados e progresso numérico; texto arbitrário do worker não entra no log.

## Privilégios
Escolha proposta: polkit/pkexec com agente nativo existente e helper compilado, instalado pelo administrador em /usr/lib/darfinos/transaction-worker, root:root, diretórios sem escrita por usuário. Nunca elevar código do snapshot HOME, Python, shell ou executável indicado pela UI. Preflight apenas inspeciona caminhos fixos; não autentica. Sem política instalada, sem autorização persistente. O futuro worker precisa revalidar ID e versão, configuração completa (incluindo opções, assinaturas, mirrors, hooks, IgnorePkg, cache, arquitetura), identidade do solicitante, revisão final e lock próprio. Preparação e commit devem usar a mesma sessão libalpm. Se agente gráfico não existe, bloquear até homologar um agente textual nativo sem captura de senha. Não implementar prompt sudo próprio. Não liberar a instalação do helper por autoatualizador de usuário.

### Rota sudo experimental (decisão posterior do mantenedor)

Fora do contrato acima, o mantenedor habilitou uma rota **experimental e opt-in** em `internal/privileged`: `DARFINOS_ALLOW_SUDO=1 darfinos packages sudo-plan|sudo-apply ...`. Ela **não** substitui o worker libalpm, não altera DF1–DF4 e não autoriza o helper de produção. Executa apenas argv fixo de `sudo pacman`, com prévia, confirmação digitada `EXECUTAR`, prazo de 15 min e senha deixada no prompt nativo do sudo (o Go nunca a lê). Regras, riscos e recuperação: [SEGURANCA.md](SEGURANCA.md#experimental-sudo-opt-in-not-the-default). Continua sem homologação em VM e sem rollback automático.

## Laboratório
tests/native-alpm/prepare_probe.c compila e usa alpm_trans_init, alpm_remove_pkg, alpm_trans_prepare, alpm_trans_get_add/remove e alpm_trans_release, em cópia temporária da base local e como usuário comum. Não tem chamada de commit, não registra repositórios, não roda scripts nem instala helper. Testa lista exata e lock real, inclusive lock preexistente; compara hashes do host descartável e do laboratório. Não confundir com uma transação de host, integração do worker ou validação em VM.

## Estado
Coordenador, testes falsos e journal persistente implementados. DiskJournal registra apenas ID, estado permitido, versão e horário em XDG_STATE_HOME/darfinos/transactions; eventos imutáveis 0600, diretório privado, escrita atômica e fsync. Ainda não há histórico de transação real, porque o worker não está conectado. Falha ao liberar sessão bloqueia novas transações no Runner; cancelamento concorrente retorna ocupado sem interromper commit. Worker real de produção, autenticação, revisão UI de sessão preparada, transporte IPC, preparação de install/upgrade completa e validação em VM seguem bloqueados. CLI/UI continuam em modo prévia. O laboratório não integra o aplicativo nem é distribuído como executável. Não mesclar/publicar.

Referências: https://man.archlinux.org/man/libalpm_trans.3.en e https://polkit.pages.freedesktop.org/polkit/pkexec.1.html

## Etapa 4 — transporte e commit em laboratório

PR #37 SHA 676bd7f4 teve todos os checks aprovados (laboratório 47412629834, Go 47412629708, Python 47412629725, empacotamento 47412629724, smoke 47412629647, preset 47412629587, prévia 47412629880). Novo transporte privado DF1 (linhas TSV limitadas a 4096 bytes, comandos fixos, nonce por sessão). O worker C de teste recusa root, usa exclusivamente um pacote sintético e uma raiz temporária privada, prepara remoção, mantém lock, aguarda COMMIT explícito, verifica e libera. EOF antes do commit cancela. Não é um helper de produção, não é instalado e não possui acesso a repositórios. O snapshot é ecoado como identificador de teste, não uma prova de inventário real. O coordenador Go exige revisão e registra estados em disco. CI verifica cancelamento, token incorreto, remoção real, liberação do lock e hashes intactos do host. Autenticação Polkit real, configuração completa da libalpm, proteção de IPC privilegiado e validação em VM continuam pendentes; nenhuma rota pública habilitada.

O transporte encerra a entrada por EOF para cancelar; o worker tem espera limitada por entrada fora do commit. Falhas ao liberar uma sessão mantêm o Runner bloqueado. O protocolo de laboratório não é autenticação: o nonce só correlaciona mensagens; não comprova autorização Polkit nem a integridade do inventário.

CI da revisão b634cffe: job 145330053472 passou TestRealWorkerLab e confirmou hashes do host intactos. O laboratório usa NOSCRIPTLET exclusivamente para pacote sintético, não como configuração produtiva. Cobertura adicional: EOF durante revisão, frames incompatíveis e nonce divergente; prazo absoluto por mensagem fora do commit. Nenhum teste de Polkit real foi realizado.

## Etapa 5 — segunda revisão e operações sintéticas

Base PR #38 d4dba05, todos os checks aprovados (worker 47415846657, Go 47415846666, Python 47415846596, binários 47415846591, smoke 47415846813, preset 47415846636, prévia 47415846669, preparação 47415846571). DF2 substitui DF1 no laboratório, com modo e versões antes/depois. Instalação e upgrade usam arquivos de pacote sintéticos gerados no CI; upgrade representa somente uma raiz com um pacote, não atualização integral do host. Não há repositório real nem alteração de políticas de assinatura do sistema. O painel Go recebe o plano tipado, prepara uma sessão através de Runner injetado, mostra alterações finais, exige A ao final da revisão, exibe eventos e bloqueia saída durante commit. Testes com runner falso; nenhuma injeção de worker no aplicativo publicado, nenhuma política Polkit instalada. A autenticação, configuração completa dos repositórios, resolução de dependências/provedores e VMs continuam pendentes. Referência: https://man.archlinux.org/man/libalpm_packages.3.en e https://man.archlinux.org/man/libalpm_trans.3.en.

## Etapa 6 — limite de privilégio e política efetiva

Base PR #39 4f833d22: todos os checks aprovados (worker 47418303158, Go 47418302749, Python 47418303150, binários 47418302737, smoke 47418302799, preset 47418302741, preview 47418303039, preparação 47418303062). O relatório de configuração consulta pacman-conf resolvido, preserva ordem das fontes e digest, oculta URLs/credenciais e sinaliza políticas de assinatura e diretivas não homologadas. Não transforma a configuração em handle libalpm produtivo. O probe compilado em cmd/privilege-probe é somente leitura, exige root via pkexec, argumentos fixos e ambiente limpo. A política experimental não é instalada pelo DarfinOS; sem autorização persistente, somente auth_admin na sessão ativa. O cliente fixo usa --disable-internal-agent e não captura senha. Ainda não há autorização para mutação. O teste de CI com autorização sintética e agente indisponível não equivale a autenticação humana em VM. Referências: https://man.archlinux.org/man/pacman-conf.8.en e https://polkit.pages.freedesktop.org/polkit/pkexec.1.html.

O CI dedicado instala temporariamente apenas o probe e a política experimental em contêiner descartável, testa recusa sem regra e autorização de um usuário sintético por regra restrita à ação de leitura. Compara a configuração e os hashes das bases antes/depois. A regra de teste não faz parte da distribuição. Ainda não testa diálogo real ou worker de escrita.

Laboratório adicional de resolução: DB sync sintético com dependência obrigatória e dois provedores virtuais. A primeira preparação registra a necessidade de escolha e descarta a sessão; a segunda seleciona explicitamente um provedor e exige a lista final exata. Nenhum commit/download. Política de assinatura de pacote obrigatória, assinatura de DB opcional apenas na fixture. Não é o resolvedor de produção.

## Etapa 7 — preparação libalpm com a configuração efetiva

Base PR #40, `11f09ae`. Em Arch descartável, o laboratório compila a saída de `pacman-conf` com includes e variáveis de mirror resolvidos. A libalpm recebe a arquitetura, os caminhos privados, as políticas de assinatura, as opções de pacotes e os repositórios na ordem e no `Usage` configurados. O compilador recusa diretivas fora do escopo, como `XferCommand`. A camada de laboratório aceita apenas mirrors `file://` dentro da fixture e executa como usuário comum, com lock na base privada.

A preparação retorna as adições e remoções finais ou as escolhas de provedores pendentes. Uma nova preparação verifica a escolha explícita contra os candidatos da libalpm. Os hashes da base privada são conferidos ao adquirir o lock e antes de liberá-lo. O teste usa repositórios sintéticos e verifica arquitetura, `Usage`, recusa de índice sem assinatura quando exigida, preservação de lock existente e hashes das bases privadas e do contêiner. A integração roda no CI com a tag Go `alpm_lab`.

O binário distribuído continua em modo de prévia. Download, commit, resolução com repositórios reais, autenticação humana e homologação em VM seguem pendentes.

## Etapa 8 — escolhas de provedor no contrato Go

Base PR #41 cb0d593f: Go, Python, quatro binários, preparação configurada libalpm, Polkit de leitura, worker, preview, preset e smoke aprovados. PR #40 teve falha gráfica anterior, não reproduzida em #41. O coordenador recebe uma resposta tipada de escolhas pendentes, sem sessão de commit, e retorna um desafio de uso único, com prazo, origem/versão exatas e snapshot da solicitação. Nova preparação valida todas as escolhas e a revisão final exige as versões selecionadas. O worker futuro precisa recomputar o snapshot, validar candidatos e liberar o lock antes da pergunta. Nenhuma autenticação/mutação produtiva foi habilitada.

A interface Bubble Tea oferece seleção individual de candidato com origem, versão, navegação por teclado, leitura até o final e confirmação explícita. A nova preparação retorna a revisão definitiva; o usuário ainda precisa confirmar o commit separadamente. Testes injetam worker falso. Nenhuma sessão de produção foi ligada ao resolvedor de laboratório.

Os tipos de candidato, requisito e seleção agora são comuns a packages e transactions. A função de laboratório prepareChoiceLab vincula as escolhas à política e aos hashes dos índices, exige snapshot anterior e verifica origem/versão na lista final de adições. A preparação real de laboratório continua liberando o lock antes de retornar; não cria uma Session de commit nem está conectada ao worker de produção. CI alpm_lab testa escolhas incorretas e snapshot divergente.

## Etapa 9 — IPC do resolvedor de preparação

Base #42 274098be: Go, Python, binários, Polkit, worker e preparação configurada aprovados; smoke X11 virtual falhou com NULL pointer access no teste de cursor. DF3 é protocolo separado, somente preparação, JSON delimitado por EOF e limitado a 1 MiB, versão/nonce/snapshot e alvo sintético validados. O subprocesso Go/libalpm só existe com alpm_lab e recusa root. Escolhas retornam sem lock, a nova preparação verifica a política e o snapshot; resultado final é ResolvedPreview, não Session, sem token, journal ou botão de commit. DF2 não aceita escolhas (não as ignora silenciosamente). A implementação não conecta o worker de produção ou Polkit de escrita. Sem merge/release.

O CI compila o subprocesso DF3 e executa o coordenador real como usuário comum, dentro da mesma fixture do resolvedor. Verifica pergunta, escolha, prévia final sem sessão/journal, rejeição de replay e snapshot incorreto, e hashes intactos. Testes de UI verificam que A não executa uma prévia liberada do lock.

## Etapa 10 — sessão mantida para revisão

Base PR #43 885bbf42, todos os checks aprovados (inclusive smoke 47427259663 e integração 47427259665). DF4 é protocolo de laboratório com sessão libalpm mantida sob lock até confirmação ou EOF. O worker recusa root, usa raiz privada e alvo sintético fixo, inclui atualização dos repositórios da fixture e valida snapshot, escolha de provedor e digest da revisão antes de commit. O reconhecimento final só sai após verificação e liberação do handle. O CI gera arquivos de pacote assinados e chave temporária de laboratório, sem alterar políticas/chaves do host, e testa cancelamento e commit das dependências e do provedor escolhido. A sessão não é conectada ao binário distribuído. Autenticação humana, helper de host, operações genéricas e VMs continuam pendentes. Não mesclar/publicar.

## Etapa 11 — diagnóstico DF4 isolado

Base #44 2e1b703a: [CI real](https://github.com/AlanDarfin/DarfinOS/actions/runs/47429315636/job/145378105690) executou TestHeldTransactionLab e TestHeldIPCRealLab sem skip. Nesta branch: diagnóstico estruturado etapa/código, stdout JSON, erros sanitizados, distinção de EOF pré-revisão e commit não comprovado; testes EOF, expiração e lock externo na fixture. CI desta revisão pendente; VM pendente; não publicado. X11 separado. Host somente prévia até homologação de helper compilado e Polkit real em Arch/CachyOS.

## Etapa 13 — fronteira do helper de sistema (somente capacidades)

Base #46 2ea87e1f; X11 #47 e Darsh #45 separados. Novo executável compilado cmd/transaction-worker, distinto de alpm_lab, pacote local experimental darfinos-system-helper-preview e ação Polkit org.darfinos.worker-capabilities. A autorização é explícita via darfinos packages authorize-capabilities, sem agente textual ou senha no app. A resposta DF-PROD-1 vincula UID e versão, não é autorização para commit. Nenhuma mutação implementada, mesmo como root; preflight sempre Enabled=false. O pacote não integra instalador nem release. CI testa instalação e remoção gerenciada pelo pacman exclusivamente em contêiner Arch, negação sem agente, autorização por regra sintética restrita, argumentos extras recusados e hashes da base inalterados durante a inspeção. Regra de CI nunca empacotada. Estado: implementado na branch; CI novo pendente; VM pendente; não publicado. Próximo portão: protocolo de sessão privilegiada e autorização própria para transações, dependências/assinaturas/upgrade integral e VMs Arch/CachyOS com agente humano aprovado/negado/ausente, concorrência, cancelamento e verificação. Não usar o binário de laboratório como helper.

## Etapa 14 — sessão de revalidação privilegiada

Base #48 fb74eb6. Protocolo DF-PROD-REVIEW-1: nonce aleatório, UID autenticado, modo/alvos, digest da prévia estruturada, snapshot da configuração e inventário, prazo e binding da sessão. Helper recalcula a prévia com as consultas fixas existentes, verifica a confirmação da mesma sessão e recalcula antes da resposta verified-preview. Nenhum commit ou lock retido; confirmação não é uma autorização reutilizável. Ação Polkit separada da consulta de capacidades, auth_admin sem cache, sem agente textual; CLI exige token da prévia local, TUI exige leitura até o final e H. Cancelamento seguro somente porque não há mutação. Pacote experimental 0.2.0. CI novo pendente, VM pendente, não publicado. Não equivale a homologar commit produtivo; esse exige backend libalpm de produção e política completa, revisão retida, assinaturas, dependências, lock, verificação, recuperação e auditoria em VMs. Consulte system-helper-homologation.md.

## Limite da etapa Darsh / workspace

Base DF4 #44 `2e1b703ad69277f8e608257359e4015624465164`: [job 145378105690](https://github.com/AlanDarfin/DarfinOS/actions/runs/47429315636/job/145378105690) executou TestHeldTransactionLab e TestHeldIPCRealLab (PASS, sem skip). Evidência histórica de CI, não homologação em VM. Nesta fatia somente workspace; sem alteração no protocolo, coordenador, worker ou X11. Diagnóstico tipado, EOF antes/depois do commit, lock próprio e estado incerto serão tratados em alteração independente. O helper produtivo compilado e gerenciado pelo sistema com Polkit real continua bloqueado até testes em VMs Arch/CachyOS; host somente prévia. Estado: DF4 implementado na branch e aprovado no CI histórico; VM pendente; não publicado.

## Integração da suíte · dezembro 2026

PRs #34–49 reunidos preservando os commits originais. CI integrado e da main exigido antes da publicação. Homologação física/VM ainda não comprovada. Helper experimental somente revalidação; nenhuma operação de commit no host. A release de desenvolvimento não implica canal estável.

## Homologação e release 0.1.0

Em 04/12/2026 o mantenedor informou que a homologação foi concluída com sucesso e autorizou release regular. Evidência reportada pelo mantenedor, sem logs independentes anexados. A publicação exige CI completo no SHA da main. O helper continua somente leitura; canal Ed25519 independente não provisionado. Não há backend produtivo de commit.
