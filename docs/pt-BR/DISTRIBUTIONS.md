# Compatibilidade entre distribuições · BETA

**O DarfinOS 1.0 tem suporte oficial somente ao Arch Linux original.** Esta página registra o trabalho experimental de compatibilidade fora do contrato de suporte do núcleo.

- **CachyOS:** integração beta. Preservar kernel, mirrors, repositórios e atualizador nativos. Sem garantia de release.
- **Omarchy:** integração beta. Preservar Hyprland/Wayland, repositórios e atualizador nativo. Sem garantia de release.
- **Outros derivados Arch:** detecção em melhor esforço e diagnósticos somente leitura.
- **Artix e init sem systemd:** apenas pesquisa; OpenRC, runit, s6 e dinit não são suportados pelo núcleo 1.0.
- **Termux/Android:** backend beta separado, orientado a terminal, não é alvo de distribuição Arch.

Detecção em tempo de execução ou presença de um preset no código não significa suporte. Operações incompatíveis devem continuar bloqueadas ou exigir revisão explícita; nunca substituir silenciosamente gerenciador de pacotes, kernel, repositórios, init ou desktop nativos da plataforma.

Consulte [Homologação beta](BETA-HOMOLOGACAO.md) para a trilha separada de testes e [Validação Arch](VALIDACAO_VM.md) para o checklist manual do núcleo.
