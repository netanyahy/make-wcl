package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderAndDeployWCLConf(t *testing.T) {
	cfg := defaultConfig()
	cfg.Hostname = "catbox"
	cfg.Video = "amd"
	cfg.Desktop = "my-dwm"
	cfg.RefreshRate = "180"
	cfg.Metapackages = "audio-bt dev-tools"
	cfg.RootFS = "btrfs"
	cfg.Bootloader = "systemd-boot"
	cfg.SwapSize = "8G"

	out := renderWCLConf(cfg)
	for _, want := range []string{
		"hostname = catbox",
		"gpu_driver = amdgpu",
		"wm = dwm",
		"compositor = picom",
		"refresh_rate = 180",
		"audio = pipewire",
		"rootfs = btrfs",
		"bootloader = systemd-boot",
		"amdgpu.modeset=1",
		"mirrors = https://pkg.ptzcats.ru, https://pkg.wclinux.site, https://pkg.wclinux.top",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("rendered /etc/wcl.conf missing %q:\n%s", want, out)
		}
	}

	// Auto mode deploys rendered config
	root := t.TempDir()
	cfg.WCLConfMode = "auto"
	if err := deployWCLConf(root, cfg); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "etc/wcl.conf"))
	if err != nil || !strings.Contains(string(b), "hostname = catbox") {
		t.Fatalf("auto deploy failed: %v", err)
	}

	// Custom mode copies user's vim-edited wcl.conf verbatim
	prevPath := wclConfPath
	defer func() { wclConfPath = prevPath }()
	customSrc := filepath.Join(t.TempDir(), "wcl.conf")
	customBody := `[pkg]
mirrors = http://10.0.0.9

[system]
hostname = custom-host
timezone = UTC
locale = en_US.UTF-8
editor = onvim
metapackages = audio-bt, net-media

[network]
ipv6 = false

[desktop]
wm = fluxbox
refresh_rate = 144
gpu_driver = nouveau
xkb_layout = us,de
xkb_options = grp:caps_toggle

[kernel]
rootfs = xfs
bootloader = systemd-boot
swappiness = 15
`
	if err := os.WriteFile(customSrc, []byte(customBody), 0644); err != nil {
		t.Fatal(err)
	}
	wclConfPath = customSrc
	cfg.WCLConfMode = "custom"
	root2 := t.TempDir()
	if err := deployWCLConf(root2, cfg); err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(filepath.Join(root2, "etc/wcl.conf"))
	if err != nil || string(b2) != customBody {
		t.Fatalf("custom deploy failed: err=%v got=%q", err, string(b2))
	}

	// Two-way sync: editing /etc/wcl.conf updates make-wcl Config
	cfgSynced := defaultConfig()
	if err := applyWCLConfToConfig(customSrc, &cfgSynced); err != nil {
		t.Fatal(err)
	}
	if cfgSynced.Hostname != "custom-host" || cfgSynced.Desktop != "fluxbox" || cfgSynced.Video != "nouveau" ||
		cfgSynced.RefreshRate != "144" || cfgSynced.RootFS != "xfs" || cfgSynced.Bootloader != "systemd-boot" ||
		cfgSynced.Metapackages != "audio-bt  net-media" && cfgSynced.Metapackages != "audio-bt net-media" {
		t.Fatalf("two-way sync mismatch: %+v", cfgSynced)
	}

	// System apply writes wcl-env.sh, 00-keyboard.conf, 99-wcl.conf, and localtime
	sec, err := parseWCLConf(customSrc)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(filepath.Join(root2, "usr/share/zoneinfo"), 0755)
	_ = os.WriteFile(filepath.Join(root2, "usr/share/zoneinfo/UTC"), []byte("tz"), 0644)
	applySystemWCLSettings(root2, sec)

	envBytes, err := os.ReadFile(filepath.Join(root2, "etc/profile.d/wcl-env.sh"))
	if err != nil || !strings.Contains(string(envBytes), `LANG="en_US.UTF-8"`) || !strings.Contains(string(envBytes), `EDITOR="onvim"`) {
		t.Fatalf("wcl-env.sh mismatch: %v %q", err, string(envBytes))
	}
	kbBytes, err := os.ReadFile(filepath.Join(root2, "etc/X11/xorg.conf.d/00-keyboard.conf"))
	if err != nil || !strings.Contains(string(kbBytes), `"us,de"`) || !strings.Contains(string(kbBytes), `"grp:caps_toggle"`) {
		t.Fatalf("00-keyboard.conf mismatch: %v %q", err, string(kbBytes))
	}
	scBytes, err := os.ReadFile(filepath.Join(root2, "etc/sysctl.d/99-wcl.conf"))
	if err != nil || !strings.Contains(string(scBytes), "vm.swappiness = 15") || !strings.Contains(string(scBytes), "disable_ipv6 = 1") {
		t.Fatalf("99-wcl.conf mismatch: %v %q", err, string(scBytes))
	}
	ltTarget, err := os.Readlink(filepath.Join(root2, "etc/localtime"))
	if err != nil || ltTarget != "/usr/share/zoneinfo/UTC" {
		t.Fatalf("localtime symlink mismatch: %v %q", err, ltTarget)
	}
}

func TestCmdApplyLiveSwitchWMAndSystem(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "etc"), 0755)
	_ = os.MkdirAll(filepath.Join(root, "usr/share/zoneinfo/Europe"), 0755)
	_ = os.WriteFile(filepath.Join(root, "usr/share/zoneinfo/Europe/Moscow"), []byte("tz"), 0644)

	confPath := filepath.Join(root, "etc/wcl.conf")
	body := `[system]
hostname = mycat
timezone = Europe/Moscow
locale = ru_RU.UTF-8
tty_keymap = ru
editor = onvim
packages = btop, yazi

[network]
dns = 1.1.1.1, 8.8.8.8
ipv6 = false

[desktop]
wm = fluxbox
compositor = none
xkb_layout = us,ru
xkb_options = grp:alt_shift_toggle
display_mode = 2560x1440
refresh_rate = 180
dpms = false
key_repeat = 250 40
wallpaper = /usr/share/backgrounds/default.png
audio = pipewire
gpu_driver = nvidia

[kernel]
swappiness = 10
`
	if err := os.WriteFile(confPath, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}

	// Verify desired packages include fluxbox, pipewire, onvim, btop, yazi
	sec, err := parseWCLConf(confPath)
	if err != nil {
		t.Fatal(err)
	}
	wantPkgs := desiredPackagesFromWCL(sec)
	joined := " " + strings.Join(wantPkgs, " ") + " "
	for _, p := range []string{"fluxbox", "pipewire", "wireplumber", "onvim", "btop", "yazi"} {
		if !strings.Contains(joined, " "+p+" ") {
			t.Fatalf("missing expected package %q in %v", p, wantPkgs)
		}
	}

	// Run cmdApply in isolated root (--no-pkg avoids network in unit test)
	if err := cmdApply([]string{"--root", root, "--no-pkg"}); err != nil {
		t.Fatal(err)
	}

	checkContains := func(rel string, substrs ...string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}
		txt := string(b)
		for _, s := range substrs {
			if !strings.Contains(txt, s) {
				t.Fatalf("%s missing %q:\n%s", rel, s, txt)
			}
		}
	}

	checkContains("etc/hostname", "mycat")
	checkContains("etc/hosts", "127.0.0.1", "mycat")
	checkContains("etc/profile.d/wcl-env.sh", `LANG="ru_RU.UTF-8"`, `EDITOR="onvim"`)
	checkContains("etc/vconsole.conf", "KEYMAP=ru")
	checkContains("etc/resolv.conf.head", "nameserver 1.1.1.1", "nameserver 8.8.8.8")
	checkContains("etc/X11/xorg.conf.d/00-keyboard.conf", `"us,ru"`, `"grp:alt_shift_toggle"`)
	checkContains("etc/sysctl.d/99-wcl.conf", "vm.swappiness = 10", "disable_ipv6 = 1")
	checkContains("etc/skel/.xinitrc", "exec startfluxbox", `MODE="2560x1440"`, "--rate 180", "xset -dpms", "xset r rate 250 40", "pipewire &")
	if b, _ := os.ReadFile(filepath.Join(root, "etc/skel/.xinitrc")); strings.Contains(string(b), "picom -b") {
		t.Fatal("compositor=none should not start picom")
	}

	// Switch back to dwm + picom and verify .xinitrc switches cleanly
	bodyDwm := strings.Replace(strings.Replace(body, "wm = fluxbox", "wm = dwm", 1), "compositor = none", "compositor = picom", 1)
	if err := os.WriteFile(confPath, []byte(bodyDwm), 0644); err != nil {
		t.Fatal(err)
	}
	if err := cmdApply([]string{"--root", root, "--no-pkg"}); err != nil {
		t.Fatal(err)
	}
	checkContains("etc/skel/.xinitrc", "exec /usr/local/bin/dwm", "picom -b")
}
