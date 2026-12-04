package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

type workspaceTool struct {
	name string
	file bool
}

var workspaceTools = map[string]workspaceTool{
	"gitui": {"gitui", false}, "lnav": {"lnav", true}, "jless": {"jless", true},
}

func workspaceToolCommand(args []string) (*exec.Cmd, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("use gitui, lnav ARQUIVO ou jless ARQUIVO")
	}
	tool, ok := workspaceTools[args[0]]
	if !ok || tool.file && len(args) != 2 || !tool.file && len(args) != 1 {
		return nil, fmt.Errorf("ferramenta ou argumentos não permitidos")
	}
	var argv []string
	if tool.file {
		file, e := filepath.Abs(args[1])
		if e != nil {
			return nil, e
		}
		st, e := os.Lstat(file)
		if e != nil || !st.Mode().IsRegular() {
			return nil, fmt.Errorf("selecione um arquivo regular local; links são recusados")
		}
		// Absolute path cannot be interpreted as an option.
		argv = []string{file}
	}
	exe, e := exec.LookPath(tool.name)
	if e != nil || !filepath.IsAbs(exe) {
		return nil, fmt.Errorf("%s não encontrado; consulte Ferramentas do workspace", tool.name)
	}
	return exec.Command(exe, argv...), nil
}

func runWorkspaceTool(args []string) int {
	cmd, e := workspaceToolCommand(args)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		return 2
	}
	if !darshTTY(os.Stdin) || !darshTTY(os.Stdout) {
		fmt.Fprintln(os.Stderr, "Ferramenta exige terminal interativo.")
		return 2
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if e = cmd.Run(); e != nil {
		if x, ok := e.(*exec.ExitError); ok && x.ExitCode() >= 0 {
			return x.ExitCode()
		}
		fmt.Fprintln(os.Stderr, e)
		return 1
	}
	return 0
}

func suggestWorkspace(args []string) int {
	suggestions := map[string]string{
		"logs":    "darfinos workspace tool lnav ARQUIVO",
		"json":    "darfinos workspace tool jless ARQUIVO",
		"git":     "darfinos workspace git",
		"disco":   "darfinos control maintenance --json",
		"energia": "darfinos performance status",
	}
	if len(args) == 1 && suggestions[args[0]] != "" {
		fmt.Println(suggestions[args[0]])
		fmt.Println("Referência local; nada foi executado.")
		return 0
	}
	fmt.Fprintln(os.Stderr, "Tópicos: logs, json, git, disco, energia.")
	return 2
}
