# Recuperação do protótipo Mobile 0.1.0-alpha

A análise do arquivo completo identificou uma TUI experimental que só lançava o shell; drawer, recents, dock, gestos e notificações eram descrições, não uma GUI funcional. Os perfis de energia e modo gravavam JSON, sem alterar desempenho. O módulo PRoot instalava o motor, não uma distro Arch. Reaproveitamos os conceitos, não os scripts diretamente: o instalador antigo inicializa estado antes de dry-run/preflight, o uninstall --all elimina backups, e a exportação antiga copia diretórios inteiros sem excluir segredos aninhados. Não importar essas operações.

## Primeira integração

- Mobile Home responsiva, com teclado e cliques em terminais que reportam mouse; lista somente aplicativos encontrados, recarrega por R e inicia comandos fixos sem shell.
- Detecção de recursos em três estados: binário ausente = indisponível; binário presente sem verificação = desconhecido; resposta JSON válida em consulta explícita = disponível. Sem consultas a clipboard, Wi-Fi, notificações ou bateria ao desenhar a Home. Termux:API precisa de app compatível/permissão.
- Sete modos como combinações reais dos perfis existentes (minimal, terminal, mobile, developer, tablet, desktop, hybrid), com prévia e confirmação. Não são modos de energia nem shells gráficos.
- Reutiliza o instalador da Suite, sem fork e sem alteração do Android.

```bash
python3 darfinos_suite.py mobile-home
python3 darfinos_suite.py mobile-features
python3 darfinos_suite.py mobile-device battery
python3 darfinos_suite.py mobile-mode developer
python3 darfinos_suite.py mobile-mode developer --apply
```

Menu Suite no Termux: opção 6. Os testes cobrem launcher allowlist, disponibilidade, hit testing e planejamento. Ainda requer validação física no Android.

## Próximas fases

1. Instalação opt-in e diagnóstico Termux:X11; sessão Xfce/i3 dentro do Arch PRoot, com compartilhamento controlado de /tmp, sem iniciar init ou compositor global; testar Android real.
2. Mobile Home: favoritos locais, histórico de lançamentos apenas do próprio launcher, controles Android reais sob demanda, acessibilidade e layouts por largura. Não prometer integração de notificações recebidas, gestos do Android ou janelas recentes do sistema.
3. Recuperação/desinstalação por inventário de arquivos gerenciados; backup imutável e preview, sem remover pacotes ou rootfs automaticamente.
4. Exportação/importação de configurações allowlist estrita, sem arquivos de credenciais ou diretórios recursivos; reaproveitar mecanismo desktop.
5. Perfis de consumo verificáveis (tarefas de usuário, wakelock explícito, diagnóstico térmico); sem simular ganhos, alterar governors ou contornar Android.
6. Avaliar adaptadores separados para Linux Mobile nativo (postmarketOS/apk, Mobian/apt), mantendo Arch Suite como núcleo Arch e preservando sessões Phosh/Plasma Mobile/Sxmo. Não homologados nesta fase.
