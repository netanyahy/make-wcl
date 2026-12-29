package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCosmicProfiles(t *testing.T) {
	for wm, cmd := range map[string]string{"cosmic": "wcl-start-cosmic", "wcl-cosmic": "wcl-start-wclcosmic"} {
		cfg := Config{Desktop: wm}
		path := filepath.Join(t.TempDir(), "wcl.conf")
		if err := writeWCLConfTo(path, cfg); err != nil {
			t.Fatal(err)
		}
		var dst Config
		if err := applyWCLConfToConfig(path, &dst); err != nil || dst.Desktop != wm {
			t.Fatal(err, dst.Desktop)
		}
		sec, err := parseWCLConf(path)
		if err != nil {
			t.Fatal(err)
		}
		sec["desktop"]["compositor"] = "picom"
		list := " " + strings.Join(desiredPackagesFromWCL(sec), " ") + " "
		if !strings.Contains(list, " "+wm+" ") || strings.Contains(list, " picom ") || renderXinitrcFromWCL(sec) != "" || cosmicLauncher(wm) != cmd {
			t.Fatal(wm, list)
		}
	}
}
