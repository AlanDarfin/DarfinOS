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

// A portable profile describes declarative intent, not a local plan or
// authorization. It never contains machine identifiers, file contents,
// absolute paths, credentials, or locally detected package inventories.
type PortableProfile struct {
	Schema          int      `json:"schema"`
	Kind            string   `json:"kind"`
	Profile         string   `json:"profile"`
	Revision        int      `json:"revision"`
	Compatible      []string `json:"compatible"`
	PackageManagers []string `json:"package_managers"`
	InitSystems     []string `json:"init_systems"`
	Desktop         string   `json:"desktop"`
	Packages        []string `json:"required_packages"`
	Dependencies    []string `json:"dependencies"`
	Services        []string `json:"services"`
	Files           []string `json:"managed_files"`
	Preferences     []string `json:"preferences"`
	Actions         []string `json:"actions"`
}

// The legacy IDs describe intent only. Their steps and package sources are
// always resolved by the destination's existing catalog, never from JSON.
var legacyPortableIDs = []string{
	"termux", "cachyos", "omarchy", "minimal", "desktop", "i3",
	"retro", "workstation", "gaming", "safe", "full",
}

func PortableIDs() []string {
	return append([]string{ProfileID, StarshipProfileID, NotebookProfileID}, legacyPortableIDs...)
}

func Portable(id string) (PortableProfile, error) {
	base := PortableProfile{
		Schema: PortableSchema, Kind: "darfinos-profile", Profile: id,
		Revision: 1, PackageManagers: []string{}, InitSystems: []string{},
		Packages: []string{}, Dependencies: []string{}, Services: []string{},
		Files: []string{}, Preferences: []string{}, Actions: []string{},
	}

	switch id {
	case NotebookProfileID:
		base.Compatible = []string{"arch", "cachyos"}
		base.PackageManagers = []string{"pacman"}
		base.InitSystems = []string{"systemd"}
		base.Desktop = "i3"
		base.Packages = []string{"i3-wm", "polybar", "rofi", "dunst", "xterm", "python", "i3status-rust", "xdotool", "feh"}
		base.Dependencies = []string{"i3", "polybar", "polybar-msg", "rofi", "dunst", "xterm", "python3", "i3status-rs", "xdotool", "feh"}
		base.Files = notebookPaths()
		base.Preferences = []string{"desktop.layout.i3-notebook", "desktop.theme.darfinos-notebook"}
		base.Actions = []string{NotebookActionID}
	case StarshipProfileID:
		base.Compatible = []string{"arch", "cachyos"}
		base.PackageManagers = []string{"pacman"}
		base.InitSystems = []string{"systemd"}
		base.Packages = []string{"starship", "python"}
		base.Dependencies = []string{"starship", "python3"}
		base.Files = []string{".config/starship.toml"}
		base.Preferences = []string{"terminal.prompt.starship-gruvbox"}
		base.Actions = []string{StarshipActionID}
	case ProfileID:
		base.Compatible = []string{"arch", "cachyos"}
		base.PackageManagers = []string{"pacman"}
		base.InitSystems = []string{"systemd"}
		base.Desktop = "i3"
		base.Packages = []string{"i3-wm", "i3status", "dmenu"}
		base.Dependencies = []string{"i3", "i3status", "dmenu_run", "i3-sensible-terminal"}
		base.Files = []string{".config/i3/config"}
		base.Preferences = []string{"desktop.layout.i3-compact"}
		base.Actions = []string{ActionID}
	default:
		for _, candidate := range legacyPortableIDs {
			if id != candidate {
				continue
			}
			base.Compatible = []string{"arch", "cachyos", "omarchy", "artix"}
			switch id {
			case "termux":
				base.Compatible = []string{"termux"}
				base.PackageManagers = []string{"pkg"}
			case "cachyos", "omarchy":
				base.Compatible = []string{id}
				base.PackageManagers = []string{"pacman"}
				base.InitSystems = []string{"systemd"}
			case "safe":
				base.Compatible = append(base.Compatible, "termux")
			}
			base.Packages = []string{}
			base.Dependencies = []string{}
			base.Services = []string{}
			base.Files = []string{}
			base.Preferences = []string{}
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

func DecodePortable(b []byte) (PortableProfile, error) {
	var p PortableProfile
	if len(b) == 0 || len(b) > maxPortableSize {
		return p, fmt.Errorf("tamanho de perfil inválido")
	}

	// Reject duplicate keys and nulls, including duplicate known fields.
	// The schema is flat and every collection is an array of strings.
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
		if bytes.Equal(raw, []byte("null")) {
			return p, fmt.Errorf("campo nulo")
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
	required := []string{
		"schema", "kind", "profile", "revision", "compatible",
		"package_managers", "init_systems", "desktop", "required_packages",
		"dependencies", "services", "managed_files", "preferences", "actions",
	}
	if len(fields) != len(required) {
		return p, fmt.Errorf("campos obrigatórios ausentes ou extras")
	}
	for _, key := range required {
		if _, ok := fields[key]; !ok {
			return p, fmt.Errorf("campo obrigatório ausente: %s", key)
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
	// recalculated by the destination engine. Package lists are prerequisites,
	// never an instruction to install anything.
	if _, ok := Profile(p.Profile); !ok {
		return Plan{}, fmt.Errorf("perfil de catálogo: somente revisão; use review-profile")
	}
	return engine.Plan(ctx, p.Profile)
}
