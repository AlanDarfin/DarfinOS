package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

type serviceDefinition struct {
	id, title, packageName, systemdUnit, openRCName string
}

var darfinOSServices = []serviceDefinition{
	{"bluetoothd", "Bluetooth", "bluez", "bluetooth.service", "bluetooth"},
	{"cupsd", "Impressão (CUPS)", "cups", "cups.service", "cupsd"},
	{"gdm", "GNOME Display Manager", "gdm", "gdm.service", "gdm"},
	{"lightdm", "LightDM", "lightdm", "lightdm.service", "lightdm"},
	{"networkmanager", "NetworkManager", "networkmanager", "NetworkManager.service", "NetworkManager"},
	{"nginx", "Nginx", "nginx", "nginx.service", "nginx"},
	{"sddm", "SDDM", "sddm", "sddm.service", "sddm"},
	{"sshd", "OpenSSH", "openssh", "sshd.service", "sshd"},
}

type serviceInspector func(context.Context, suite.Platform, serviceDefinition) string

func inspectService(ctx context.Context, p suite.Platform, item serviceDefinition) string {
	var name string
	var args []string
	switch strings.ToLower(p.Init) {
	case "systemd":
		name, args = "systemctl", []string{"show", item.systemdUnit, "--property=LoadState,ActiveState,UnitFileState", "--no-pager"}
	case "openrc", "openrc-init":
		name, args = "rc-service", []string{item.openRCName, "status"}
	default:
		return "Estado não consultado: init sem adaptador nativo"
	}
	if _, err := exec.LookPath(name); err != nil {
		return "Estado não consultado: " + name + " ausente"
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	value := strings.TrimSpace(string(out))
	// OpenRC returns a non-zero exit status for a stopped service; its status
	// text is still authoritative and must not be reported as a query failure.
	if strings.Contains(strings.ToLower(value), "stopped") {
		return "Inativo"
	}
	if strings.Contains(value, "LoadState=not-found") {
		return "Unidade ausente"
	}
	if err != nil {
		message := value
		if len(message) > 180 {
			message = truncateUTF8(message, 180)
		}
		if message == "" {
			message = err.Error()
		}
		return "Consulta indisponível: " + message
	}
	if strings.Contains(value, "ActiveState=active") || strings.Contains(strings.ToLower(value), "started") {
		return "Ativo"
	}
	if strings.Contains(value, "ActiveState=inactive") || strings.Contains(strings.ToLower(value), "stopped") {
		return "Inativo"
	}
	if value == "" {
		return "Estado não informado"
	}
	if len(value) > 180 {
		value = truncateUTF8(value, 180)
	}
	return value
}

func buildServiceCatalog(ctx context.Context, p suite.Platform, inspect serviceInspector) moduleCatalog {
	c := moduleCatalog{Schema: 1, Distribution: p.ID, Note: "Inventário nativo somente leitura. Nenhum serviço é iniciado, parado ou habilitado."}
	supported := p.OfficialArchHost()
	for _, item := range darfinOSServices {
		blocked := ""
		if !supported {
			blocked = "Inventário estável disponível somente no Arch Linux upstream; outras distribuições permanecem em trilhas beta separadas."
		}
		state := "Estado não consultado"
		if blocked == "" {
			state = inspect(ctx, p, item)
		}
		c.Steps = append(c.Steps, moduleStep{
			ID: item.id, Title: item.title, Group: p.Init,
			Description: fmt.Sprintf("Pacote: %s · Estado: %s", item.packageName, state),
			Packages: []string{item.packageName}, Blocked: blocked, Status: "unknown",
		})
	}
	return c
}

func nativeServicesCatalog() catalogMsg {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	p := suite.Detect(ctx)
	return catalogMsg{catalog: buildServiceCatalog(ctx, p, inspectService)}
}

func nativeServicePlan(ids []string) planMsg {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	return buildNativeServicePlan(ctx, suite.Detect(ctx), ids, inspectService)
}

func buildNativeServicePlan(ctx context.Context, p suite.Platform, ids []string, inspect serviceInspector) planMsg {
	if len(ids) != 1 {
		return planMsg{err: fmt.Errorf("selecione exatamente um serviço para revisar")}
	}
	var item *serviceDefinition
	for i := range darfinOSServices {
		if darfinOSServices[i].id == ids[0] {
			item = &darfinOSServices[i]
			break
		}
	}
	if item == nil {
		return planMsg{err: fmt.Errorf("serviço fora do catálogo nativo")}
	}
	row := moduleStep{ID: item.id, Title: item.title, Status: "unknown", Packages: []string{item.packageName}}
	if !p.OfficialArchHost() {
		row.Blocked = "Inventário estável disponível somente no Arch Linux upstream; outras distribuições permanecem em trilhas beta separadas."
		row.Description = "Pacote: " + item.packageName + " · Estado: não consultado"
	} else {
		state := inspect(ctx, p, *item)
		row.Description = fmt.Sprintf("Pacote: %s · Estado: %s", item.packageName, state)
	}
	commands := []string{}
	if p.OfficialArchHost() {
		switch strings.ToLower(p.Init) {
		case "systemd":
			commands = []string{"systemctl start " + item.systemdUnit, "systemctl stop " + item.systemdUnit}
		case "openrc":
			commands = []string{"rc-service " + item.openRCName + " start", "rc-service " + item.openRCName + " stop"}
		}
	}
	denied := "Execução de serviços ainda não foi migrada para o executor Go; nenhum comando será executado."
	if row.Blocked != "" {
		denied = row.Blocked
	}
	plan := modulePlan{
		Schema: 1, Distribution: p.ID, Requested: []string{item.id}, Steps: []string{item.id},
		Commands: commands, Denied: denied,
		Warnings: map[string]string{item.id: row.Description},
		Packages: map[string][]string{item.id: []string{item.packageName}},
		Note: "Plano nativo somente leitura. Start/stop aparecem como referência; não há execução nem autorização.",
	}
	payload, err := json.Marshal(plan)
	if err != nil {
		return planMsg{err: err}
	}
	sum := sha256.Sum256(payload)
	plan.Token = hex.EncodeToString(sum[:])
	return planMsg{plan: plan}
}


// servicesCommand exposes the existing service inventory and planner as a native
// Go CLI. Both operations are deliberately read-only.
func servicesCommand(ctx context.Context, args []string, p suite.Platform, inspect serviceInspector) (any, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("uso: darfinos services list | plan SERVIÇO")
	}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return nil, fmt.Errorf("uso: darfinos services list")
		}
		return buildServiceCatalog(ctx, p, inspect), nil
	case "plan":
		if len(args) != 2 {
			return nil, fmt.Errorf("uso: darfinos services plan SERVIÇO")
		}
		result := buildNativeServicePlan(ctx, p, []string{args[1]}, inspect)
		if result.err != nil {
			return nil, result.err
		}
		return result.plan, nil
	default:
		return nil, fmt.Errorf("uso: darfinos services list | plan SERVIÇO")
	}
}

func servicesCLI(args []string) int {
	if len(args) == 1 && (args[0] == "help" || args[0] == "--help") {
		fmt.Println("darfinos services list | darfinos services plan SERVIÇO\n\nInventário e planos somente leitura; nenhuma ação sobre serviços é executada.")
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	value, err := servicesCommand(ctx, args, suite.Detect(ctx), inspectService)
	if err != nil {
		fmt.Fprintln(os.Stderr, safeText(err.Error()))
		return 2
	}
	if err := json.NewEncoder(os.Stdout).Encode(value); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
