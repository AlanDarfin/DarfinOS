package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

// recommendedFacts is the read-only input of the recommendations catalog.
// File reads and commands are injected so offline tests never touch the host.
type recommendedFacts struct {
	Dist       string
	Init       string
	Arch       string
	Guest      bool
	Local      map[string]bool
	Remotes    string
	RemotesOK  bool
	Zram       bool
	Zswap      string
	RAMKiB     string
	Swappiness string
	Disks      []string
	Battery    bool
	SchedExt   string
	Multilib   string
}

// readRecommendedFacts collects local, read-only signals.
func readRecommendedFacts(p suite.Platform, read func(string) string, look func(string) (string, error), run func(string, ...string) (string, error), local map[string]bool) recommendedFacts {
	f := recommendedFacts{Dist: p.ID, Init: p.Init, Arch: p.Arch, Guest: p.Guest || p.Mobile, Local: local}
	if f.Local == nil {
		f.Local = map[string]bool{}
	}
	if !f.Guest && (f.Dist == "arch" || f.Dist == "cachyos" || f.Dist == "omarchy" || f.Dist == "artix") {
		if _, err := look("flatpak"); err == nil {
			if out, err := run("flatpak", "remotes", "--columns=name"); err == nil {
				f.Remotes, f.RemotesOK = out, true
			}
		}
	}
	if strings.Contains(read("/proc/swaps"), "/dev/zram") {
		f.Zram = true
	}
	f.Zswap = firstValue(read("/sys/module/zswap/parameters/enabled"))
	for _, line := range strings.Split(read("/proc/meminfo"), "\n") {
		if fields := strings.Fields(line); len(fields) > 1 && strings.HasPrefix(fields[0], "MemTotal:") {
			f.RAMKiB = fields[1]
			break
		}
	}
	f.Swappiness = firstValue(read("/proc/sys/vm/swappiness"))
	f.SchedExt = firstValue(read("/sys/kernel/sched_ext/state"))
	disks, _ := filepath.Glob("/sys/block/*")
	for _, dir := range disks {
		name := filepath.Base(dir)
		if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") || strings.HasPrefix(name, "zram") || strings.HasPrefix(name, "dm-") || strings.HasPrefix(name, "sr") {
			continue
		}
		if sched := firstValue(read(filepath.Join(dir, "queue/scheduler"))); sched != "" {
			f.Disks = append(f.Disks, name+": "+sched)
		}
	}
	sort.Strings(f.Disks)
	power, _ := filepath.Glob("/sys/class/power_supply/*")
	for _, dir := range power {
		if firstValue(read(filepath.Join(dir, "type"))) == "Battery" {
			f.Battery = true
			break
		}
	}
	if f.Dist == "arch" || f.Dist == "cachyos" || f.Dist == "omarchy" {
		if _, err := look("pacman-conf"); err == nil {
			if out, err := run("pacman-conf", "--repo-list"); err == nil {
				f.Multilib = out
			}
		}
	}
	return f
}

func firstValue(raw string) string { return strings.TrimSpace(strings.Split(raw, "\n")[0]) }

type recommendedEntry struct {
	id, title, description, group string
	packages                      []string
	blocked, warning, status      string
}

func (e recommendedEntry) step() moduleStep {
	desc := e.description + "\nDetectado: " + e.status
	return moduleStep{ID: e.id, Title: e.title, Description: desc, Group: e.group,
		Packages: e.packages, Blocked: e.blocked, Warning: e.warning, Status: e.status}
}

// buildRecommendedCatalog converts the facts into the same moduleCatalog shape
// used by the existing module browser.
func buildRecommendedCatalog(f recommendedFacts) moduleCatalog {
	c := moduleCatalog{Schema: 1, Distribution: f.Dist, Note: "Recomendações somente leitura; nada é instalado ou ativado automaticamente."}
	add := func(e recommendedEntry) {
		if e.status == "" {
			switch {
			case len(e.packages) == 0:
				e.status = "unknown"
			case allInstalled(e.packages, f.Local):
				e.status = "installed"
			case anyInstalled(e.packages, f.Local):
				e.status = "partial"
			default:
				e.status = "not_detected"
			}
		}
		c.Steps = append(c.Steps, e.step())
	}
	if f.Guest || f.Dist == "unsupported" {
		add(recommendedEntry{id: "host-policy", title: "Ambiente isolado", description: "PRoot ou sistema não homologado: não alterar o host.", group: "Segurança", blocked: "Somente diagnóstico.", status: "blocked"})
		return c
	}
	if f.Dist == "termux" {
		add(recommendedEntry{id: "mobile-base", title: "Ferramentas básicas Termux", description: "Busca, processos e rede; sem alterar Android.", group: "Terminal", packages: []string{"termux-tools", "procps", "curl", "git", "ripgrep"}})
		add(recommendedEntry{id: "mobile-storage", title: "Armazenamento", description: "Inspecione armazenamento sem conceder permissões automaticamente.", group: "Terminal", packages: []string{"ncdu"}})
		add(recommendedEntry{id: "mobile-host", title: "Memória e energia Android", description: "O kernel e os serviços pertencem ao Android.", group: "Desempenho", blocked: "Não aplicável no Termux.", status: "blocked"})
		return c
	}
	if f.Dist != "arch" && f.Dist != "cachyos" && f.Dist != "omarchy" && f.Dist != "artix" {
		return c
	}
	flathub := f.RemotesOK && strings.Contains(f.Remotes, "flathub")
	flathubStatus := "not_detected"
	if !f.RemotesOK {
		flathubStatus = "unknown"
	} else if flathub {
		flathubStatus = "installed"
	}
	add(recommendedEntry{id: "flathub", title: "Flatpak + Flathub", description: "Instala Flatpak se ausente e adiciona Flathub ao usuário.", group: "Aplicativos", packages: []string{"flatpak"}, blocked: emptyStringWhen("Não foi possível verificar remotes; revise manualmente.", f.RemotesOK), status: flathubStatus, warning: "Não substitui remotes existentes."})
	add(recommendedEntry{id: "maintenance", title: "Ferramentas de manutenção", description: "paccache, checkupdates e utilitários do pacman; nenhum timer ativado.", group: "Manutenção", packages: []string{"pacman-contrib"}})
	add(recommendedEntry{id: "disk-health", title: "Saúde do armazenamento", description: "Ferramentas SMART e NVMe; não modifica discos.", group: "Manutenção", packages: []string{"smartmontools", "nvme-cli"}})
	firewall := ""
	if f.Local["firewalld"] || f.Local["ufw"] {
		firewall = "Firewall existente detectado; preserve a política atual."
	}
	add(recommendedEntry{id: "firewall-tools", title: "Ferramenta de firewall", description: "Instala UFW sem habilitar ou mudar regras.", group: "Segurança", packages: []string{"ufw"}, blocked: firewall})
	if f.Init == "systemd" && f.Dist == "arch" && !f.Zram && !strings.EqualFold(f.Zswap, "y") && !strings.EqualFold(f.Zswap, "1") && !f.Local["zram-generator"] && !f.Local["systemd-swap"] && !f.Local["zramd"] {
		add(recommendedEntry{id: "zram-tools", title: "Preparar ZRAM", description: "Instala apenas o gerador; configure tamanho, zswap e hibernação separadamente.", group: "Memória", packages: []string{"zram-generator"}})
	}
	add(recommendedEntry{id: "memory-audit", title: "Memória e swap", description: fmt.Sprintf("RAM KiB: %s; ZRAM: %v; Zswap: %s; swappiness: %s. Preservar swap e hibernação.", f.RAMKiB, f.Zram, orUnknown(f.Zswap), orUnknown(f.Swappiness)), group: "Memória", blocked: "Diagnóstico; nenhum sysctl automático.", status: emptyStringWhen("unknown", f.Zram)})
	add(recommendedEntry{id: "io-audit", title: "Scheduler de armazenamento", description: strings.Join(f.Disks, "; "), group: "Desempenho", blocked: "Diagnóstico; medir antes de alterar BFQ, mq-deadline ou none.", status: "unknown"})
	battery := "Bateria não detectada. "
	if f.Battery {
		battery = "Notebook/bateria. "
	}
	add(recommendedEntry{id: "energy-audit", title: "Energia e escalonador", description: battery + "Sched-ext: " + orUnknown(f.SchedExt) + ". Preserve TLP, PPD, tuned ou ananicy existentes; performance sob demanda.", group: "Desempenho", blocked: "Não trocar serviços ou governador automaticamente.", status: "unknown"})
	if (f.Dist == "arch" || f.Dist == "cachyos" || f.Dist == "omarchy") && f.Arch == "x86_64" {
		enabled := strings.Contains(f.Multilib, "multilib")
		blocked := "Já habilitado ou configuração não homologada; preservar configuração."
		if !enabled && f.Dist == "arch" && f.Multilib != "" {
			blocked = ""
		}
		add(recommendedEntry{id: "multilib", title: "Multilib (Steam/Wine)", description: "Repositório 32 bits opcional; backup, validação e atualização completa; selecione separadamente.", group: "Aplicativos", blocked: blocked, warning: "Exige uma segunda confirmação MULTILIB e pacman -Syu."})
	}
	if f.Dist == "cachyos" || f.Dist == "omarchy" || f.Dist == "artix" {
		add(recommendedEntry{id: "native-policy", title: "Preservar política da distribuição", description: "Não importar repositórios, kernels, mirrors ou serviços de outras distribuições.", group: "Segurança", blocked: "Política nativa preservada.", status: "installed"})
	}
	for _, e := range []recommendedEntry{
		{id: "writing-tools", title: "Escrita no terminal", description: "Leitura Markdown, busca no acervo e comparação de revisões.", group: "Perfis opcionais", packages: []string{"glow", "ripgrep", "git"}},
		{id: "dev-workspace", title: "Workspace de desenvolvimento", description: "Git, busca e sessões de terminal persistentes.", group: "Perfis opcionais", packages: []string{"git", "ripgrep", "tmux"}},
		{id: "gaming-tools", title: "Diagnóstico para jogos", description: "GameMode e inspeção Vulkan; sem troca de driver ou modo de energia.", group: "Perfis opcionais", packages: []string{"gamemode", "vulkan-tools"}},
	} {
		add(e)
	}
	if f.Battery {
		add(recommendedEntry{id: "laptop-tools", title: "Diagnóstico de notebook", description: "Consulta bateria e armazenamento sem alterar o gerenciador de energia.", group: "Perfis opcionais", packages: []string{"upower", "smartmontools"}})
	}
	return c
}

func allInstalled(pkgs []string, local map[string]bool) bool {
	for _, p := range pkgs {
		if !local[p] {
			return false
		}
	}
	return len(pkgs) > 0
}
func anyInstalled(pkgs []string, local map[string]bool) bool {
	for _, p := range pkgs {
		if local[p] {
			return true
		}
	}
	return false
}
func emptyStringWhen(value string, ok bool) string {
	if ok {
		return ""
	}
	return value
}
func orUnknown(value string) string {
	if strings.TrimSpace(value) == "" {
		return "não detectado"
	}
	return value
}

// buildRecommendedPlan is always read-only: it returns a static plan with a
// token derived from the exact selection and resolved catalog.
func buildRecommendedPlan(f recommendedFacts, ids []string) (modulePlan, error) {
	if len(ids) == 0 {
		return modulePlan{}, fmt.Errorf("seleção vazia")
	}
	if len(ids) != len(uniqueStrings(ids)) {
		return modulePlan{}, fmt.Errorf("seleção duplicada")
	}
	c := buildRecommendedCatalog(f)
	byID := map[string]moduleStep{}
	for _, s := range c.Steps {
		byID[s.ID] = s
	}
	steps := []string{}
	packages := map[string][]string{}
	for _, id := range ids {
		s, ok := byID[id]
		if !ok || s.Blocked != "" {
			return modulePlan{}, fmt.Errorf("recomendação indisponível: %s", id)
		}
		steps = append(steps, s.ID)
		packages[s.ID] = s.Packages
	}
	sort.Strings(steps)
	raw, err := json.Marshal([]any{f.Dist, steps})
	if err != nil {
		return modulePlan{}, err
	}
	sum := sha256.Sum256(raw)
	return modulePlan{Schema: 1, Distribution: f.Dist, Token: hex.EncodeToString(sum[:]),
		Requested: ids, Steps: steps, Packages: packages,
		Denied:   "Recomendações somente leitura; nenhuma execução disponível.",
		Warnings: map[string]string{},
		Note:     "Recomendações são somente leitura: nenhum pacote é instalado, serviço ativado ou sysctl alterado."}, nil
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range values {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// hostRecommendedFacts uses real readers; callers wire fake ones in tests.
func hostRecommendedFacts() recommendedFacts {
	p := suite.Detect(context.Background())
	read := func(path string) string {
		raw, err := os.ReadFile(path)
		if err != nil {
			return ""
		}
		return string(raw)
	}
	run := func(name string, args ...string) (string, error) {
		out, err := exec.Command(name, args...).CombinedOutput()
		return string(out), err
	}
	return readRecommendedFacts(p, read, exec.LookPath, run, nil)
}
