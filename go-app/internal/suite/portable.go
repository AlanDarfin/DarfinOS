package suite

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
)

const PortableSchema = 2
const maxPortableSize = 16 * 1024

// PortableTarget contains declarative prerequisites for exactly one distro.
// Every field is data resolved against the destination's local catalog.
type PortableTarget struct {
	Distribution    string   `json:"distribution"`
	PackageManager  string   `json:"package_manager"`
	InitSystems     []string `json:"init_systems"`
	RequiredPackages []string `json:"required_packages"`
	Dependencies    []string `json:"dependencies"`
	Services        []string `json:"services"`
}

// A portable profile describes intent, not a local plan or authorization.
// It never contains machine identifiers, file contents, absolute paths,
// credentials, shell commands, or locally detected package inventories.
type PortableProfile struct {
	Schema      int                `json:"schema"`
	Kind        string             `json:"kind"`
	Profile     string             `json:"profile"`
	Revision    int                `json:"revision"`
	Compatible  []string           `json:"compatible"`
	Targets     []PortableTarget   `json:"targets"`
	Desktop     string             `json:"desktop"`
	Files       []string           `json:"managed_files"`
	Preferences []string           `json:"preferences"`
	Actions     []string           `json:"actions"`
}

// The legacy IDs describe intent only. Their steps and package sources are
// always resolved by the destination's existing catalog, never from JSON.
var legacyPortableIDs = []string{
	"termux", "cachyos", "omarchy", "minimal", "desktop", "i3",
	"retro", "workstation", "gaming", "safe", "full",
}

func PortableIDs() []string {
	return append([]string{ProfileID, StarshipProfileID, NotebookProfileID, WorkstationProfileID}, legacyPortableIDs...)
}

func portableTarget(distro, manager string, init, packages, dependencies []string) PortableTarget {
	return PortableTarget{
		Distribution: distro, PackageManager: manager,
		InitSystems: init, RequiredPackages: packages,
		Dependencies: dependencies, Services: []string{},
	}
}

func archTargets(packages, dependencies []string) []PortableTarget {
	return []PortableTarget{
		portableTarget("arch", "pacman", []string{"systemd"}, packages, dependencies),
		portableTarget("cachyos", "pacman", []string{"systemd"}, packages, dependencies),
	}
}

func Portable(id string) (PortableProfile, error) {
	base := PortableProfile{
		Schema: PortableSchema, Kind: "darfinos-profile", Profile: id,
		Revision: 1, Compatible: []string{}, Targets: []PortableTarget{},
		Files: []string{}, Preferences: []string{}, Actions: []string{},
	}

	switch id {
	case NotebookProfileID:
		base.Compatible = []string{"arch", "cachyos"}
		base.Targets = archTargets(
			[]string{"i3-wm", "polybar", "rofi", "dunst", "xterm", "python", "i3status-rust", "xdotool", "feh"},
			[]string{"i3", "polybar", "polybar-msg", "rofi", "dunst", "xterm", "python3", "i3status-rs", "xdotool", "feh"},
		)
		base.Desktop = "i3"
		base.Files = notebookPaths()
		base.Preferences = []string{"desktop.layout.i3-notebook", "desktop.theme.darfinos-notebook"}
		base.Actions = []string{NotebookActionID}
	case StarshipProfileID:
		base.Compatible = []string{"arch", "cachyos"}
		base.Targets = archTargets([]string{"starship", "python"}, []string{"starship", "python3"})
		base.Files = []string{".config/starship.toml"}
		base.Preferences = []string{"terminal.prompt.starship-gruvbox"}
		base.Actions = []string{StarshipActionID}
	case ProfileID:
		base.Compatible = []string{"arch", "cachyos"}
		base.Targets = archTargets([]string{"i3-wm", "i3status", "dmenu"}, []string{"i3", "i3status", "dmenu_run", "i3-sensible-terminal"})
		base.Desktop = "i3"
		base.Files = []string{".config/i3/config"}
		base.Preferences = []string{"desktop.layout.i3-compact"}
		base.Actions = []string{ActionID}
	case WorkstationProfileID:
		base.Compatible = []string{"arch", "cachyos"}
		base.Targets = archTargets([]string{"windowmaker"}, []string{"wmaker"})
		base.Desktop = "windowmaker"
		base.Files = []string{"GNUstep/Library/WindowMaker/Styles/DarfinOS-1995.style"}
		base.Preferences = []string{"desktop.theme.windowmaker-1995"}
		base.Actions = []string{WorkstationActionID}
	default:
		for _, candidate := range legacyPortableIDs {
			if id != candidate {
				continue
			}
			switch id {
			case "termux":
				base.Compatible = []string{"termux"}
				base.Targets = []PortableTarget{
					portableTarget("termux", "pkg", []string{}, []string{}, []string{}),
				}
			case "cachyos", "omarchy":
				base.Compatible = []string{id}
				base.Targets = []PortableTarget{
					portableTarget(id, "pacman", []string{"systemd"}, []string{}, []string{}),
				}
			default:
				base.Compatible = []string{"arch", "cachyos", "omarchy", "artix"}
				base.Targets = []PortableTarget{
					portableTarget("arch", "pacman", []string{"systemd"}, []string{}, []string{}),
					portableTarget("cachyos", "pacman", []string{"systemd"}, []string{}, []string{}),
					portableTarget("omarchy", "pacman", []string{"systemd"}, []string{}, []string{}),
					portableTarget("artix", "pacman", []string{"openrc", "runit", "s6", "dinit"}, []string{}, []string{}),
				}
				if id == "safe" {
					base.Compatible = append(base.Compatible, "termux")
					base.Targets = append(base.Targets,
						portableTarget("termux", "pkg", []string{}, []string{}, []string{}))
				}
			}
			base.Actions = []string{"catalog.preset." + id}
			return base, nil
		}
		return PortableProfile{}, fmt.Errorf("perfil portátil não suportado")
	}
	return base, nil
}

func ValidatePortable(p PortableProfile) error {
	expected, err := Portable(p.Profile)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(p, expected) {
		return fmt.Errorf("perfil divergente ou versão incompatível; exporte novamente")
	}
	return nil
}

func EncodePortable(p PortableProfile) ([]byte, error) {
	if err := ValidatePortable(p); err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// validateJSONValue recursively rejects duplicate object keys and nulls in
// nested structures. encoding/json otherwise accepts duplicate keys, with the
// last value silently winning.
func validateJSONValue(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	var walk func() error
	walk = func() error {
		token, err := d.Token()
		if err != nil {
			return err
		}
		if token == nil {
			return fmt.Errorf("campo nulo")
		}
		delim, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				keyToken, err := d.Token()
				if err != nil {
					return err
				}
				key, ok := keyToken.(string)
				if !ok {
					return fmt.Errorf("chave inválida")
				}
				if seen[key] {
					return fmt.Errorf("chave duplicada: %s", key)
				}
				seen[key] = true
				if err := walk(); err != nil {
					return err
				}
			}
			end, err := d.Token()
			if err != nil || end != json.Delim('}') {
				return fmt.Errorf("objeto JSON incompleto")
			}
		case '[':
			for d.More() {
				if err := walk(); err != nil {
					return err
				}
			}
			end, err := d.Token()
			if err != nil || end != json.Delim(']') {
				return fmt.Errorf("array JSON incompleto")
			}
		default:
			return fmt.Errorf("delimitador JSON inválido")
		}
		return nil
	}
	if err := walk(); err != nil {
		return err
	}
	var trailing any
	if d.Decode(&trailing) != io.EOF {
		return fmt.Errorf("dados após valor JSON")
	}
	return nil
}

func DecodePortable(b []byte) (PortableProfile, error) {
	var p PortableProfile
	if len(b) == 0 || len(b) > maxPortableSize {
		return p, fmt.Errorf("tamanho de perfil inválido")
	}

	// Reject duplicate keys and nulls, including duplicate known fields.
	// The schema is flat except for a fixed array of typed distro targets.
	d := json.NewDecoder(bytes.NewReader(b))
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return p, fmt.Errorf("perfil JSON inválido")
	}
	fields := map[string]json.RawMessage{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return p, err
		}
		name, ok := key.(string)
		if !ok {
			return p, fmt.Errorf("chave inválida")
		}
		if _, exists := fields[name]; exists {
			return p, fmt.Errorf("chave duplicada: %s", name)
		}
		var raw json.RawMessage
		if err = d.Decode(&raw); err != nil {
			return p, err
		}
		if err = validateJSONValue(raw); err != nil {
			return p, err
		}
		fields[name] = raw
	}
	end, err := d.Token()
	if err != nil || end != json.Delim('}') {
		return p, fmt.Errorf("objeto JSON incompleto")
	}
	var trailing any
	if d.Decode(&trailing) != io.EOF {
		return p, fmt.Errorf("dados após perfil")
	}

	d = json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err = d.Decode(&p); err != nil {
		return p, err
	}
	required := []string{"schema", "kind", "profile", "revision", "compatible", "targets", "desktop", "managed_files", "preferences", "actions"}
	if len(fields) != len(required) {
		return p, fmt.Errorf("campos obrigatórios ausentes ou extras")
	}
	for _, key := range required {
		if _, ok := fields[key]; !ok {
			return p, fmt.Errorf("campo obrigatório ausente: %s", key)
		}
	}
	for i, target := range p.Targets {
		if target.InitSystems == nil || target.RequiredPackages == nil || target.Dependencies == nil || target.Services == nil {
			return p, fmt.Errorf("target %d contém coleção nula", i)
		}
	}
	return p, ValidatePortable(p)
}

func ReadPortable(path string) (PortableProfile, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return PortableProfile{}, err
	}
	fd, err := openDirectory(filepath.Dir(abs), false)
	if err != nil {
		return PortableProfile{}, err
	}
	defer closeFD(fd)
	x, err := syscall.Openat(fd, filepath.Base(abs), syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return PortableProfile{}, err
	}
	f := os.NewFile(uintptr(x), abs)
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return PortableProfile{}, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxPortableSize {
		return PortableProfile{}, fmt.Errorf("perfil não regular ou acima do limite")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxPortableSize+1))
	if err != nil {
		return PortableProfile{}, err
	}
	return DecodePortable(b)
}

// Export uses exclusive creation in an existing directory. Never overwrite.
func WritePortable(path string, p PortableProfile) error {
	b, err := EncodePortable(p)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	fd, err := openDirectory(filepath.Dir(abs), false)
	if err != nil {
		return err
	}
	defer closeFD(fd)
	name := filepath.Base(abs)
	x, err := syscall.Openat(fd, name, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0600)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(x), abs)
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("exportação incompleta: %w", err)
	}
	return syscall.Fsync(fd)
}

func ReviewPortable(ctx context.Context, engine Engine, p PortableProfile) (Plan, error) {
	if err := ValidatePortable(p); err != nil {
		return Plan{}, err
	}
	// Applicability, file fingerprints, template, validation and token are
	// recalculated by the destination engine. Target package lists are
	// prerequisites, never instructions to install anything.
	if _, ok := Profile(p.Profile); !ok {
		return Plan{}, fmt.Errorf("perfil de catálogo: somente revisão; use review-profile")
	}
	return engine.Plan(ctx, p.Profile)
}
