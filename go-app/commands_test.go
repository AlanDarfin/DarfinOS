package main

import "testing"

func TestParseUpgradeArgs(t *testing.T) {
	cases := []struct {
		name string
		args []string
		apply bool
		help bool
		wantErr bool
	}{
		{name: "default preview"},
		{name: "check", args: []string{"--check"}},
		{name: "plan", args: []string{"--plan"}},
		{name: "apply", args: []string{"--apply"}, apply: true},
		{name: "help", args: []string{"--help"}, help: true},
		{name: "reject arbitrary pacman flags", args: []string{"--noconfirm"}, wantErr: true},
		{name: "reject extra args", args: []string{"--apply", "pacman -Syu"}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			apply, help, err := parseUpgradeArgs(tc.args)
			if (err != nil) != tc.wantErr || apply != tc.apply || help != tc.help {
				t.Fatalf("parseUpgradeArgs(%v) = (%v, %v, %v)", tc.args, apply, help, err)
			}
		})
	}
}

func TestNormalizeUpdateArgs(t *testing.T) {
	cases := []struct {
		args []string
		want string
		wantErr bool
	}{
		{want: "install"},
		{args: []string{"--check"}, want: "check"},
		{args: []string{"check"}, want: "check"},
		{args: []string{"rollback"}, want: "rollback"},
		{args: []string{"bootstrap", "--preview"}, want: "bootstrap"},
		{args: []string{"unknown"}, wantErr: true},
		{args: []string{"check", "--preview"}, wantErr: true},
		{args: []string{"bootstrap"}, wantErr: true},
		{args: []string{"bootstrap", "--unexpected"}, wantErr: true},
	}
	for _, tc := range cases {
		got, err := normalizeUpdateArgs(tc.args)
		if (err != nil) != tc.wantErr {
			t.Fatalf("normalizeUpdateArgs(%v) err=%v", tc.args, err)
		}
		if err == nil && (len(got) == 0 || got[0] != tc.want) {
			t.Fatalf("normalizeUpdateArgs(%v) = %v, want action %q", tc.args, got, tc.want)
		}
	}
}
