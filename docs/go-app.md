# DarfinOS App — preview

Frontend Bubble Tea e Lip Gloss, sem Qt ou servidor gráfico. A interface usa Gruvbox e delega os processos aos módulos Python/Bash existentes. Não substitui ainda o instalador clássico.

## Testar a partir deste checkout

Requer Go 1.24+, Python 3, Git, Bash e ferramentas básicas do sistema.

```sh
cd go-app
go mod tidy
go build -o ../darfinos .
cd ..
./darfinos
```

Instalação persistente, por usuário, a partir de um commit revisado:
```sh
bash scripts/install-go-app.sh
darfinos
```
O instalador não usa sudo, mantém snapshots por commit e troca o link do executável após a compilação. No Termux usa PREFIX/bin; no Linux, ~/.local/bin por padrão. Não execute como root.

## CLI
```sh
darfinos doctor
darfinos suite desktop list
darfinos indie list
darfinos control status --json
darfinos legacy
```

## Etapas
- Preview: navegação, páginas de consulta, execução dos menus legados, instalação local persistente.
- Migrar seleção de módulos, catálogo, planos, confirmação e progresso para componentes Go.
- Empacotar releases por arquitetura (Linux e Termux), fixar go.sum e verificar builds.
- Implementar verificação de atualização com metadados autenticados, rollback, modo offline e canais. Não baixar nem executar automaticamente a branch main.
- Adicionar atalho de desktop opcional e autocompletar.
- Testar terminais pequenos, Artix, CachyOS, Omarchy e Termux reais.

Até que o atualizador autenticado exista, nenhuma atualização automática é executada. A interface original e o bootstrap atual continuam intactos.
