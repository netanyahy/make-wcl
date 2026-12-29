// SPDX-License-Identifier: BSD-2-Clause
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMirrorOrder(t *testing.T) {
	for _, bad := range []string{"", "112", "134", "1235", "12344", "123\n"} {
		if validOrder(bad) {
			t.Errorf("accepted %q", bad)
		}
	}
	if moveMirror("1234", 3, 0) != "4123" || moveMirror("123", 0, 2) != "231" {
		t.Fatal("priority move failed")
	}
}

func TestMirrorConfig(t *testing.T) {
	for _, tc := range []struct{ order, want string }{
		{"312", "https://pkg.wclinux.top, https://pkg.ptzcats.ru, https://pkg.wclinux.site"},
		{"4213", "http://192.168.5.45, https://pkg.wclinux.site, https://pkg.ptzcats.ru, https://pkg.wclinux.top"},
	} {
		cfg := defaultConfig()
		cfg.MirrorOrder = tc.order
		stage, root := t.TempDir(), t.TempDir()
		if err := stageMirrors(stage, cfg); err != nil {
			t.Fatal(err)
		}
		if err := retainDownloads(stage); err != nil {
			t.Fatal(err)
		}
		if err := deployWCLConf(root, cfg); err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{stage, root} {
			sec, err := parseWCLConf(filepath.Join(dir, "etc/wcl.conf"))
			if err != nil {
				t.Fatal(err)
			}
			p := sec["pkg"]
			fb, ok := p["fallback_ip"]
			if !ok || fb != "" || p["mirrors"] != tc.want || (p["allow_insecure_http"] == "true") != strings.Contains(tc.order, "4") {
				t.Fatalf("%s: %v", dir, p)
			}
		}
	}
}

func TestCustomMirrors(t *testing.T) {
	cfg := Config{MirrorOrder: "231", WCLConfMode: "custom"}
	old := wclConfPath
	defer func() { wclConfPath = old }()
	wclConfPath = filepath.Join(t.TempDir(), "custom")
	input := "repo = old\n[pkg]\nmirror = old\nfallback_ip = 192.168.5.45\ncolor = never\n[pkg]\nallow_insecure_http = true\n[desktop]\nwm = cosmic\n"
	if err := os.WriteFile(wclConfPath, []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := deployWCLConf(root, cfg); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "etc/wcl.conf"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	if strings.Contains(got, "old") || strings.Contains(got, "192.168.") || !strings.Contains(got, "color = never") || !strings.Contains(got, "wm = cosmic") || strings.Count(got, mirrorSettings(cfg)) != 1 || mergeMirrors(got, cfg) != got {
		t.Fatal(got)
	}
}
