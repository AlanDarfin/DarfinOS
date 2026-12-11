package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

func trimReport(v any) string {
	s := humanValue(v)
	if len(s) > 1200 {
		return truncateUTF8(s, 1200) + "…"
	}
	return s
}

func humanValue(v any) string {
	switch x := v.(type) {
	case nil:
		return "Indisponível"
	case bool:
		if x {
			return "Sim"
		}
		return "Não"
	case string:
		if strings.TrimSpace(x) == "" {
			return "Indisponível"
		}
		switch x {
		case "INCOMPLETE":
			return "Incompleta (execução anterior)"
		case "RUNNING":
			return "Em andamento"
		case "DONE", "SUCCESS", "COMPLETE":
			return "Concluída"
		case "FAILED", "FAIL":
			return "Falhou"
		case "termux":
			return "Termux (Android)"
		case "unknown":
			return "Não confirmado"
		case "unavailable":
			return "Não disponível"
		case "available":
			return "Disponível"
		}
		return strings.TrimSpace(x)
	case float64:
		return fmt.Sprintf("%g", x)
	default:
		return fmt.Sprint(v)
	}
}
func field(m map[string]any, k string) any { return m[k] }
func object(v any) map[string]any          { m, _ := v.(map[string]any); return m }
func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
func reportList(v any) string {
	a, ok := v.([]any)
	if !ok {
		return humanValue(v)
	}
	if len(a) == 0 {
		return "Nenhum"
	}
	out := []string{}
	for _, item := range a {
		out = append(out, humanValue(item))
	}
	return strings.Join(out, ", ")
}
func formatReport(r route, raw string) string {
	var data map[string]any
	if json.Unmarshal([]byte(raw), &data) != nil || data == nil {
		return strings.TrimSpace(raw)
	}
	var b strings.Builder
	line := func(label string, value any) { fmt.Fprintf(&b, "%s: %s\n", label, humanValue(value)) }
	section := func(label string) {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintln(&b, label)
	}
	note := func() {
		if s, ok := data["note"].(string); ok && s != "" {
			fmt.Fprintf(&b, "\n%s\n", s)
		}
	}
	if len(r.args) == 0 {
		return "Relatório indisponível. Consulte o comando CLI."
	}
	switch r.args[0] {
	case "doctor":
		env := object(data["environment"])
		checks := object(data["checks"])
		section("SISTEMA")
		line("Distribuição", env["distribution"])
		line("Arquitetura", env["arch"])
		line("Inicialização", env["init"])
		line("Ambiente isolado", env["guest"])
		line("Kernel", checks["kernel"])
		if disk, ok := checks["disk"].(string); ok {
			section("ARMAZENAMENTO")
			if !diskSummary(&b, disk) {
				fmt.Fprintln(&b, strings.TrimSpace(disk))
			}
		}
		if memory, ok := checks["memory"].(string); ok {
			section("MEMÓRIA")
			if !memorySummary(&b, memory) {
				fmt.Fprintln(&b, strings.TrimSpace(memory))
			}
		}
		if boot, ok := checks["boot"].(string); ok && boot != "" {
			section("DISPOSITIVOS")
			fmt.Fprintln(&b, strings.TrimSpace(boot))
		}
	case "status":
		section("ESTADO LOCAL")
		dist := data["distribution"]
		if dist == nil {
			if data["platform"] == "Android" {
				dist = "termux"
			} else {
				dist = data["platform"]
			}
		}
		line("Sistema", dist)
		line("Acesso root", data["root"])
		line("Gerenciador", data["package_manager"])
		line("Pacotes instalados", data["packages_installed"])
		if v := data["filesystem"]; v != nil {
			line("Sistema de arquivos", v)
		}
		if v := data["free_home_gib"]; v != nil {
			line("Espaço livre", humanValue(v)+" GiB")
		} else {
			line("Espaço livre", nil)
		}
		section("INSTALAÇÕES E PERFIS")
		last := object(data["last_run"])
		if last == nil {
			fmt.Fprintln(&b, "Nenhuma execução registrada.")
		} else {
			line("Última execução", last["state"])
			line("Data", last["started_at"])
		}
		line("Perfis", reportList(data["profiles"]))
		section("FERRAMENTAS")
		tools := object(data["tools"])
		for _, k := range keys(tools) {
			if dist == "termux" && (k == "pacman" || k == "sudo" || k == "flatpak" || k == "topgrade" || k == "arch-update") {
				continue
			}
			line(k, tools[k])
		}
	case "settings":
		section("CONFIGURAÇÃO LOCAL")
		values := object(data["settings"])
		for _, k := range keys(values) {
			fmt.Fprintln(&b, k+":")
			fmt.Fprintln(&b, trimReport(values[k]))
		}
		section("GUIAS")
		line("Tópicos", reportList(data["guided"]))
	case "mobile-features":
		section("RECURSOS DO TERMUX")
		features := object(data["features"])
		for _, k := range keys(features) {
			item := object(features[k])
			line(strings.ReplaceAll(k, "_", " "), item["status"])
			if cmd, ok := item["command"].(string); ok {
				fmt.Fprintln(&b, "  "+cmd)
			}
		}
	case "usage":
		section("AUDITORIA DE USO (SOMENTE LEITURA)")
		counts := object(data["counts"])
		for _, k := range keys(counts) {
			line(strings.ReplaceAll(k, "_", " "), counts[k])
		}
		section("ÓRFÃOS")
		line("Pacotes", reportList(data["orphan_dependencies"]))
		section("CANDIDATOS SEM EVIDÊNCIA")
		names := []any{}
		if rows, ok := data["unused_candidates"].([]any); ok {
			for _, row := range rows {
				if m := object(row); m != nil {
					names = append(names, m["package"])
				}
			}
		}
		line("Pacotes", reportList(names))
		line("AUR/foreign", reportList(data["foreign_aur"]))
		line("Flatpak", reportList(data["flatpak_apps"]))
		line("Sugestões", reportList(data["suggestions"]))
	case "maintenance":
		section("MANUTENÇÃO")
		tools := object(data["tools"])
		for _, k := range keys(tools) {
			line(k, tools[k])
		}
		line("Arquivos para revisar", reportList(object(data["config_review"])["pending"]))
		line("Inicialização automática", reportList(data["arch_update_autostart_entries"]))
		line("Timer de atualização", object(data["user_timers"])["arch_update_detected"])
	default:
		section("RELATÓRIO")
		for _, k := range keys(data) {
			line(strings.ReplaceAll(k, "_", " "), reportList(data[k]))
		}
	}
	note()
	return strings.TrimSpace(b.String())
}
func diskSummary(b *strings.Builder, raw string) bool {
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	if len(lines) < 2 || !strings.HasPrefix(strings.TrimSpace(lines[0]), "Filesystem") {
		return false
	}
	fields := strings.Fields(lines[len(lines)-1])
	if len(fields) < 6 {
		return false
	}
	fmt.Fprintf(b, "Total: %s\nUsado: %s (%s)\nLivre: %s\nMontagem: %s\n", fields[1], fields[2], fields[4], fields[3], strings.Join(fields[5:], " "))
	return true
}
func memorySummary(b *strings.Builder, raw string) bool {
	found := false
	for _, row := range strings.Split(raw, "\n") {
		f := strings.Fields(row)
		if len(f) < 4 {
			continue
		}
		if f[0] == "Mem:" {
			fmt.Fprintf(b, "RAM total: %s\nEm uso: %s\n", f[1], f[2])
			if len(f) >= 7 {
				fmt.Fprintf(b, "Disponível: %s\n", f[6])
			} else {
				fmt.Fprintf(b, "Livre: %s\n", f[3])
			}
			found = true
		}
		if f[0] == "Swap:" {
			fmt.Fprintf(b, "Swap: %s / %s em uso\n", f[1], f[2])
			found = true
		}
	}
	return found
}
