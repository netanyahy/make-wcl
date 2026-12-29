// SPDX-License-Identifier: BSD-2-Clause
// Copyright (c) 2026 zhenya (White Cat Linux)

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
)

func applyRootPath(root, abs string) string {
	rel := strings.TrimPrefix(abs, "/")
	if root == "" || root == "/" {
		return "/" + rel
	}
	return filepath.Join(root, rel)
}

func parseWCLList(val string) []string {
	if strings.TrimSpace(val) == "" {
		return nil
	}
	raw := strings.Fields(strings.ReplaceAll(val, ",", " "))
	var out []string
	seen := make(map[string]bool, len(raw))
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func cosmicLauncher(wm string) string {
	switch strings.ToLower(strings.TrimSpace(wm)) {
	case "cosmic":
		return "wcl-start-cosmic"
	case "wcl-cosmic":
		return "wcl-start-wclcosmic"
	}
	return ""
}

func checkCosmic(root, launcher string) error {
	for _, name := range []string{launcher, "wcl-start-cosmic", "start-cosmic", "cosmic-session", "cosmic-comp", "cosmic-panel"} {
		file := applyRootPath(root, "/usr/bin/"+name)
		if st, err := os.Stat(file); err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0111 == 0 {
			return fmt.Errorf("missing COSMIC executable %s", file)
		}
	}
	return nil
}

func wmPackagesAndExec(wm string) ([]string, string) {
	// Native Wayland sessions must never be launched by xinit.
	if cosmicLauncher(wm) != "" {
		return []string{strings.ToLower(strings.TrimSpace(wm))}, ""
	}
	switch strings.ToLower(strings.TrimSpace(wm)) {
	case "dwm", "my-dwm":
		execBlock := "# Prefer a newer personal build until the next system install.\n" +
			"if [ -x \"$HOME/my-dwm/dwm\" ] && [ \"$HOME/my-dwm/dwm\" -nt /usr/local/bin/dwm ]; then\n" +
			"  exec \"$HOME/my-dwm/dwm\"\n" +
			"fi\n" +
			"exec /usr/local/bin/dwm\n"
		return []string{"my-dwm", "xorg-server", "xinit", "xrandr", "xsetroot", "setxkbmap", "xset"}, execBlock
	case "fluxbox":
		return []string{"fluxbox", "xorg-server", "xinit", "xrandr", "setxkbmap", "xset"}, "exec startfluxbox\n"
	case "xfce", "xfce4", "wcl-xfce":
		return []string{"wcl-xfce"}, "exec startxfce4\n"
	case "plasma", "kde", "wcl-kde":
		return []string{"wcl-kde"}, "exec dbus-run-session /usr/bin/startplasma-x11\n"
	case "gnome", "wcl-gnome":
		return []string{"wcl-gnome"}, "exec wcl-start-gnome\n"
	case "windowmaker", "wmaker":
		return []string{"windowmaker", "xorg-server", "xinit"}, "exec wmaker\n"
	case "blackbox":
		return []string{"blackbox", "xorg-server", "xinit"}, "exec blackbox\n"
	case "fvwm":
		return []string{"fvwm", "xorg-server", "xinit"}, "exec fvwm\n"
	case "none", "minimal", "":
		return nil, ""
	default:
		// Generic fallback for any custom WM package name
		name := strings.TrimSpace(wm)
		return []string{name, "xorg-server", "xinit"}, "exec " + name + "\n"
	}
}

var pkgBinaryProbes = map[string][]string{
	"my-dwm":           {"/usr/local/bin/dwm", "/usr/bin/dwm"},
	"fluxbox":          {"/usr/bin/fluxbox", "/usr/bin/startfluxbox"},
	"xfce4-session":    {"/usr/bin/xfce4-session"},
	"xfwm4":            {"/usr/bin/xfwm4"},
	"xfdesktop":        {"/usr/bin/xfdesktop"},
	"plasma-workspace": {"/usr/bin/startplasma-x11"},
	"kwin":             {"/usr/bin/kwin_x11"},
	"windowmaker":      {"/usr/bin/wmaker"},
	"blackbox":         {"/usr/bin/blackbox"},
	"fvwm":             {"/usr/bin/fvwm"},
	"picom":            {"/usr/bin/picom"},
	"xorg-server":      {"/usr/bin/Xorg", "/usr/libexec/Xorg"},
	"xinit":            {"/usr/bin/startx", "/usr/bin/xinit"},
	"xrandr":           {"/usr/bin/xrandr"},
	"xsetroot":         {"/usr/bin/xsetroot"},
	"setxkbmap":        {"/usr/bin/setxkbmap"},
	"xset":             {"/usr/bin/xset"},
	"pipewire":         {"/usr/bin/pipewire"},
	"wireplumber":      {"/usr/bin/wireplumber"},
	"pulseaudio":       {"/usr/bin/pulseaudio"},
	"alsa-utils":       {"/usr/bin/alsamixer"},
	"onvim":            {"/usr/bin/onvim"},
	"neovim":           {"/usr/bin/nvim"},
	"vim":              {"/usr/bin/vim"},
	"wezterm":          {"/usr/bin/wezterm"},
	"kitty":            {"/usr/bin/kitty"},
	"alacritty":        {"/usr/bin/alacritty"},
	"xterm":            {"/usr/bin/xterm"},
}

func desiredPackagesFromWCL(sec map[string]map[string]string) []string {
	var want []string
	seen := make(map[string]bool)
	add := func(items ...string) {
		for _, it := range items {
			it = strings.TrimSpace(it)
			if it != "" && !seen[it] {
				seen[it] = true
				want = append(want, it)
			}
		}
	}

	sys := sec["system"]
	desk := sec["desktop"]

	if wm := strings.TrimSpace(desk["wm"]); wm != "" {
		pkgs, _ := wmPackagesAndExec(wm)
		add(pkgs...)
	}
	if comp := strings.ToLower(strings.TrimSpace(desk["compositor"])); comp == "picom" && cosmicLauncher(desk["wm"]) == "" {
		add("picom")
	}
	switch strings.ToLower(strings.TrimSpace(desk["audio"])) {
	case "pipewire":
		add("pipewire", "wireplumber")
	case "pulseaudio":
		add("pulseaudio")
	case "alsa":
		add("alsa-utils")
	}
	switch strings.ToLower(strings.TrimSpace(desk["gpu_driver"])) {
	case "amd", "amdgpu":
		add("mesa", "xf86-video-amdgpu", "libva", "libvdpau")
	case "intel":
		add("mesa", "xf86-video-intel", "libva")
	case "nouveau":
		add("mesa", "xf86-video-nouveau")
	case "vesa":
		add("xf86-video-vesa")
	case "nvidia":
		add("libvdpau")
	}
	switch strings.ToLower(strings.TrimSpace(sys["su"])) {
	case "sudo":
		add("sudo")
	case "doas":
		add("doas")
	case "both":
		add("sudo", "doas")
	}
	switch strings.ToLower(strings.TrimSpace(sys["editor"])) {
	case "onvim":
		add("onvim")
	case "neovim", "nvim":
		add("neovim")
	case "vim":
		add("vim")
	}
	switch strings.ToLower(strings.TrimSpace(desk["terminal"])) {
	case "wezterm", "kitty", "alacritty", "xterm":
		add(strings.ToLower(strings.TrimSpace(desk["terminal"])))
	}
	for _, meta := range parseWCLList(sys["metapackages"]) {
		switch meta {
		case "audio-bt":
			add("pipewire", "wireplumber", "pavucontrol", "bluetui", "bluez")
		case "dev-tools":
			add("git", "cmake", "htop", "btop", "fastfetch", "tmux", "vim", "nano")
		case "wifi-date":
			add("wcl-wifi", "wcl-time")
		case "net-media":
			add("mozilla-firefox", "mpv", "openssh", "rsync", "nmap")
		}
	}
	add(parseWCLList(sys["packages"])...)
	return want
}

func loadWCLRepoSet(root string) map[string]bool {
	out := make(map[string]bool)
	data, err := os.ReadFile(applyRootPath(root, "/var/lib/fertege/index.json"))
	if err != nil {
		return out
	}
	var idx struct {
		Packages []struct {
			Name string `json:"name"`
		} `json:"packages"`
	}
	if json.Unmarshal(data, &idx) == nil {
		for _, p := range idx.Packages {
			if p.Name != "" {
				out[p.Name] = true
			}
		}
	}
	return out
}

func loadWCLInstalledSet(root string) map[string]bool {
	out := make(map[string]bool)
	entries, err := os.ReadDir(applyRootPath(root, "/var/lib/fertege/installed"))
	if err != nil {
		return out
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			out[strings.TrimSuffix(e.Name(), ".json")] = true
		}
	}
	return out
}

func isPkgPresentOnRoot(root, name string, installed map[string]bool) bool {
	if installed[name] {
		return true
	}
	for _, probe := range pkgBinaryProbes[name] {
		if _, err := os.Stat(applyRootPath(root, probe)); err == nil {
			return true
		}
	}
	return false
}

func renderXinitrcFromWCL(sec map[string]map[string]string) string {
	desk := sec["desktop"]
	wm := strings.TrimSpace(desk["wm"])
	_, execBlock := wmPackagesAndExec(wm)
	if execBlock == "" {
		return ""
	}
	xkbLayout := strings.TrimSpace(desk["xkb_layout"])
	if xkbLayout == "" {
		xkbLayout = "us,ru"
	}
	xkbOpts := strings.TrimSpace(desk["xkb_options"])
	if xkbOpts == "" {
		xkbOpts = "grp:alt_shift_toggle"
	}
	dispMode := strings.TrimSpace(desk["display_mode"])
	refreshRate := strings.TrimSpace(desk["refresh_rate"])
	keyRepeat := strings.TrimSpace(desk["key_repeat"])
	if keyRepeat == "" {
		keyRepeat = "300 50"
	}
	wallpaper := strings.TrimSpace(desk["wallpaper"])
	if wallpaper == "" {
		wallpaper = "/usr/share/backgrounds/default.png"
	}
	dpms := strings.ToLower(strings.TrimSpace(desk["dpms"]))
	compositor := strings.ToLower(strings.TrimSpace(desk["compositor"]))
	audio := strings.ToLower(strings.TrimSpace(desk["audio"]))

	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	b.WriteString("# Generated by make-wcl apply from /etc/wcl.conf\n")
	b.WriteString("if [ -z \"$XDG_RUNTIME_DIR\" ]; then\n")
	b.WriteString("  export XDG_RUNTIME_DIR=\"/tmp/xdg-runtime-$(id -u)\"\n")
	b.WriteString("  mkdir -p \"$XDG_RUNTIME_DIR\"\n")
	b.WriteString("  chmod 700 \"$XDG_RUNTIME_DIR\"\n")
	b.WriteString("fi\n")
	b.WriteString("if [ -z \"$DBUS_SESSION_BUS_ADDRESS\" ] && command -v dbus-launch >/dev/null 2>&1; then\n")
	b.WriteString("  eval \"$(dbus-launch --sh-syntax --exit-with-session)\"\n")
	b.WriteString("fi\n")
	b.WriteString("[ -f \"$HOME/.Xresources\" ] && xrdb -merge \"$HOME/.Xresources\"\n")

	if (dispMode != "" && dispMode != "auto") || (refreshRate != "" && refreshRate != "auto") {
		b.WriteString("OUT=$(xrandr --query 2>/dev/null | awk '/ connected/{print $1; exit}')\n")
		if dispMode != "" && dispMode != "auto" {
			b.WriteString(fmt.Sprintf("MODE=%q\n", dispMode))
		} else {
			b.WriteString("MODE=$(xrandr --query 2>/dev/null | awk -v o=\"$OUT\" '$1==o{f=1;next} f && /^   /{print $1; exit}')\n")
		}
		if refreshRate != "" && refreshRate != "auto" {
			b.WriteString(fmt.Sprintf("[ -n \"$OUT\" ] && [ -n \"$MODE\" ] && xrandr --output \"$OUT\" --mode \"$MODE\" --rate %s 2>/dev/null || true\n", refreshRate))
		} else {
			b.WriteString("[ -n \"$OUT\" ] && [ -n \"$MODE\" ] && xrandr --output \"$OUT\" --mode \"$MODE\" 2>/dev/null || true\n")
		}
	}

	switch audio {
	case "pipewire":
		b.WriteString("if [ -x /usr/bin/pipewire ]; then\n")
		b.WriteString("  pipewire &\n")
		b.WriteString("  sleep 0.6\n")
		b.WriteString("  [ -x /usr/bin/pipewire-pulse ] && pipewire-pulse &\n")
		b.WriteString("  [ -x /usr/bin/wireplumber ] && wireplumber &\n")
		b.WriteString("fi\n")
	case "pulseaudio":
		b.WriteString("[ -x /usr/bin/pulseaudio ] && pulseaudio --start 2>/dev/null &\n")
	}

	b.WriteString(fmt.Sprintf("setxkbmap -layout %s -option %s 2>/dev/null || true\n", xkbLayout, xkbOpts))
	if dpms == "false" || dpms == "0" || dpms == "no" || dpms == "off" {
		b.WriteString("# Keep X11 display awake\n")
		b.WriteString("xset s off\n")
		b.WriteString("xset s noblank\n")
		b.WriteString("xset -dpms 2>/dev/null || true\n")
	} else if dpms == "true" || dpms == "1" || dpms == "yes" || dpms == "on" {
		b.WriteString("xset +dpms 2>/dev/null || true\n")
	}
	b.WriteString(fmt.Sprintf("xset r rate %s 2>/dev/null || true\n", keyRepeat))
	b.WriteString("xsetroot -cursor_name left_ptr 2>/dev/null || true\n")
	b.WriteString(fmt.Sprintf("if [ -f %q ]; then\n", wallpaper))
	b.WriteString(fmt.Sprintf("  command -v wmsetbg >/dev/null 2>&1 && wmsetbg -s %q 2>/dev/null || \\\n", wallpaper))
	b.WriteString(fmt.Sprintf("  (command -v display >/dev/null 2>&1 && display -window root %q 2>/dev/null) || true\n", wallpaper))
	b.WriteString("fi\n")
	if compositor == "picom" {
		b.WriteString("[ -x /usr/bin/picom ] && picom -b --config \"${HOME}/.config/picom/picom.conf\" 2>/dev/null &\n")
	}
	b.WriteString("if [ -f \"$HOME/.local/lib/adwaita-steam-watch/watch.py\" ]; then\n")
	b.WriteString("  /usr/bin/python3 \"$HOME/.local/lib/adwaita-steam-watch/watch.py\" &\n")
	b.WriteString("fi\n")
	b.WriteString("[ -f \"$HOME/.xinitrc.local\" ] && . \"$HOME/.xinitrc.local\"\n")
	b.WriteString(execBlock)
	return b.String()
}

func syncXauthorityHostname(newHost string) {
	xauthBin, err := exec.LookPath("xauth")
	if err != nil {
		return
	}
	var files []string
	if sudoUser := os.Getenv("SUDO_USER"); sudoUser != "" {
		if u, err := user.Lookup(sudoUser); err == nil && u.HomeDir != "" {
			files = append(files, filepath.Join(u.HomeDir, ".Xauthority"))
		}
	}
	files = append(files, "/root/.Xauthority")
	for _, f := range files {
		if _, err := os.Stat(f); err != nil {
			continue
		}
		out, err := exec.Command(xauthBin, "-f", f, "list").Output()
		if err != nil {
			continue
		}
		for _, ln := range strings.Split(string(out), "\n") {
			fields := strings.Fields(ln)
			if len(fields) == 3 && strings.Contains(fields[0], "/unix:") {
				idx := strings.Index(fields[0], "/unix:")
				disp := fields[0][idx:]
				_ = exec.Command(xauthBin, "-f", f, "add", newHost+disp, fields[1], fields[2]).Run()
			}
		}
	}
}

func updateHostsFile(hostsPath, newHost string, dryRun bool) {
	b, err := os.ReadFile(hostsPath)
	if err != nil {
		content := fmt.Sprintf("127.0.0.1\tlocalhost.localdomain localhost %s\n::1\t\tlocalhost ip6-localhost ip6-loopback %s\n", newHost, newHost)
		if dryRun {
			fmt.Printf("[dry-run] Create %s (hostname=%s)\n", hostsPath, newHost)
			return
		}
		_ = os.MkdirAll(filepath.Dir(hostsPath), 0755)
		_ = os.WriteFile(hostsPath, []byte(content), 0644)
		fmt.Printf("[ok] Created %s\n", hostsPath)
		return
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	changed := false
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "127.0.0.1") || strings.HasPrefix(trim, "::1") {
			has := false
			for _, f := range strings.Fields(trim) {
				if f == newHost {
					has = true
					break
				}
			}
			if !has {
				lines[i] = strings.TrimRight(line, " \t") + " " + newHost
				changed = true
			}
		}
	}
	if changed {
		if dryRun {
			fmt.Printf("[dry-run] Add %q to localhost entries in %s\n", newHost, hostsPath)
		} else {
			_ = os.WriteFile(hostsPath, []byte(strings.Join(lines, "\n")+"\n"), 0644)
			fmt.Printf("[ok] Updated %s with hostname %q\n", hostsPath, newHost)
		}
	}
}

func writeFileIfChanged(path, content string, mode os.FileMode, dryRun bool, label string) bool {
	if prev, err := os.ReadFile(path); err == nil && string(prev) == content {
		return false
	}
	if dryRun {
		fmt.Printf("[dry-run] Write %s (%s)\n", path, label)
		return true
	}
	_ = os.MkdirAll(filepath.Dir(path), 0755)
	_ = os.WriteFile(path, []byte(content), mode)
	fmt.Printf("[ok] Updated %s (%s)\n", path, label)
	return true
}

func applyZram(enabled bool, size string, dryRun bool) {
	if size == "" {
		size = "4G"
	}
	swaps, _ := os.ReadFile("/proc/swaps")
	active := strings.Contains(string(swaps), "/dev/zram0")
	if enabled {
		if active {
			fmt.Println("[=] ZRAM /dev/zram0 already active")
			return
		}
		if dryRun {
			fmt.Printf("[dry-run] Enable ZRAM swap (/dev/zram0, size=%s)\n", size)
			return
		}
		_ = exec.Command("modprobe", "zram").Run()
		if err := runStep(fmt.Sprintf("echo 1 > /sys/block/zram0/reset 2>/dev/null || true; echo %q > /sys/block/zram0/disksize && mkswap /dev/zram0 >/dev/null && swapon -p 100 /dev/zram0", size)); err != nil {
			fmt.Fprintf(os.Stderr, "[warn] Failed to enable ZRAM (%s): %v\n", size, err)
		} else {
			fmt.Printf("[ok] Enabled ZRAM swap (/dev/zram0, %s)\n", size)
		}
		return
	}
	if active {
		if dryRun {
			fmt.Println("[dry-run] Disable ZRAM swap (/dev/zram0)")
			return
		}
		if err := exec.Command("swapoff", "/dev/zram0").Run(); err == nil {
			_ = os.WriteFile("/sys/block/zram0/reset", []byte("1\n"), 0644)
			fmt.Println("[ok] Disabled ZRAM swap (/dev/zram0)")
		}
	}
}

func applyPrivilegeEscalation(root, suMode string, dryRun bool) {
	mode := strings.ToLower(strings.TrimSpace(suMode))
	if mode == "" || mode == "none" {
		return
	}
	if mode != "sudo" && mode != "doas" && mode != "both" {
		fmt.Printf("[warn] Unknown [system] su=%q (expected: sudo, doas, both, none)\n", suMode)
		return
	}
	if mode == "sudo" || mode == "both" {
		sudoersPath := applyRootPath(root, "/etc/sudoers.d/00-sudo")
		sudoersContent := "Defaults secure_path=\"/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\"\n%wheel ALL=(ALL) ALL\n"
		cur, err := os.ReadFile(sudoersPath)
		if err != nil || string(cur) != sudoersContent {
			if dryRun {
				fmt.Printf("[dry-run] Write %s (su=%s)\n", sudoersPath, mode)
			} else {
				_ = os.MkdirAll(filepath.Dir(sudoersPath), 0750)
				tmp := sudoersPath + ".wcl-tmp"
				if err := os.WriteFile(tmp, []byte(sudoersContent), 0440); err == nil {
					valid := true
					if root == "/" {
						if _, lookErr := exec.LookPath("visudo"); lookErr == nil {
							if err := exec.Command("visudo", "-cf", tmp).Run(); err != nil {
								valid = false
								fmt.Printf("[warn] visudo validation failed for %s: %v\n", sudoersPath, err)
							}
						}
					}
					if valid {
						_ = os.Chmod(tmp, 0440)
						if err := os.Rename(tmp, sudoersPath); err == nil {
							fmt.Printf("[ok] Configured sudo (%s)\n", sudoersPath)
						} else {
							_ = os.Remove(tmp)
						}
					} else {
						_ = os.Remove(tmp)
					}
				}
			}
		}
	}
	if mode == "doas" || mode == "both" {
		doasConf := applyRootPath(root, "/etc/doas.conf")
		if fi, err := os.Stat(doasConf); err != nil || fi.Size() == 0 {
			doasContent := "# Generated by make-wcl apply from /etc/wcl.conf\npermit persist :wheel\n"
			if writeFileIfChanged(doasConf, doasContent, 0400, dryRun, "su="+mode) && !dryRun && root == "/" {
				_ = os.Chown(doasConf, 0, 0)
				_ = os.Chmod(doasConf, 0400)
			}
		}
		// WCL doas binary is compiled with --prefix=/usr and reads /usr/etc/doas.conf
		usrDoasConf := applyRootPath(root, "/usr/etc/doas.conf")
		if curTarget, err := os.Readlink(usrDoasConf); err != nil || curTarget != "/etc/doas.conf" {
			if dryRun {
				fmt.Printf("[dry-run] Link %s -> /etc/doas.conf\n", usrDoasConf)
			} else {
				_ = os.MkdirAll(filepath.Dir(usrDoasConf), 0755)
				_ = os.Remove(usrDoasConf)
				if err := os.Symlink("/etc/doas.conf", usrDoasConf); err == nil {
					fmt.Printf("[ok] Linked %s -> /etc/doas.conf\n", usrDoasConf)
				}
			}
		}
		doasPam := applyRootPath(root, "/etc/pam.d/doas")
		pamContent := "#%PAM-1.0\nauth      include system-auth\naccount   include system-auth\npassword  include system-auth\nsession   required pam_env.so\nsession   include system-auth\n"
		writeFileIfChanged(doasPam, pamContent, 0644, dryRun, "doas PAM")
		if !dryRun && root == "/" {
			doasBin := "/usr/bin/doas"
			if fi, err := os.Lstat(doasBin); err == nil && fi.Mode().IsRegular() {
				_ = os.Chown(doasBin, 0, 0)
				_ = os.Chmod(doasBin, os.ModeSetuid|0755)
			}
		}
	}
}

func detectBootloaderMode(root, configured string) string {
	mode := strings.ToLower(strings.TrimSpace(configured))
	if mode == "" || mode == "auto" {
		if fileExists(applyRootPath(root, "/boot/efi/loader/entries")) {
			return "systemd-boot"
		}
		if fileExists(applyRootPath(root, "/boot/grub/grub.cfg")) {
			return "grub"
		}
		if _, err := exec.LookPath("grub-mkconfig"); err == nil {
			return "grub"
		}
		return "none"
	}
	return mode
}

func cmdOutTrim(name string, args ...string) string {
	b, err := exec.Command(name, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func copyFileSimple(src, dst string, mode os.FileMode) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	return os.WriteFile(dst, b, mode)
}

func applyKernelAndBootloader(root string, kern map[string]string, dryRun bool) error {
	ver := strings.TrimSpace(kern["version"])
	if ver == "" || strings.EqualFold(ver, "auto") || strings.EqualFold(ver, "none") {
		return nil
	}
	if !validRelease.MatchString(ver) {
		return fmt.Errorf("invalid [kernel] version %q", ver)
	}
	vmlinuz := applyRootPath(root, "/boot/vmlinuz-"+ver)
	modDir := applyRootPath(root, "/lib/modules/"+ver)
	modDirAlt := applyRootPath(root, "/usr/lib/modules/"+ver)
	hasKernel := fileExists(vmlinuz) && (fileExists(modDir) || fileExists(modDirAlt))
	pkgName := "wcl-kernel"
	if strings.Contains(strings.ToLower(ver), "cachyos") {
		pkgName = "wcl-kernel-cachyos"
	} else if strings.Contains(strings.ToLower(ver), "vanilla") {
		pkgName = "wcl-kernel-vanilla"
	}
	if !hasKernel {
		if dryRun {
			fmt.Printf("[dry-run] Install %s for %s (fertege -a -y %s)\n", pkgName, ver, pkgName)
		} else {
			fmt.Printf("[kernel] %s not found locally; installing %s via fertege...\n", ver, pkgName)
			pkgArgs := []string{}
			if root != "/" {
				pkgArgs = append(pkgArgs, "--root", root)
			}
			pkgArgs = append(pkgArgs, "-a", "-y", pkgName)
			cmd := exec.Command("fertege", pkgArgs...)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("failed to install wcl-kernel: %w", err)
			}
			if !fileExists(vmlinuz) {
				return fmt.Errorf("kernel %s still missing at %s after installing wcl-kernel", ver, vmlinuz)
			}
		}
	} else {
		fmt.Printf("[=] Kernel %s already present (%s)\n", ver, vmlinuz)
	}

	if root != "/" {
		return nil
	}
	rootDev := cmdOutTrim("findmnt", "-n", "-o", "SOURCE", "/")
	rootFS := strings.ToLower(strings.TrimSpace(kern["rootfs"]))
	if rootFS == "" {
		rootFS = strings.ToLower(cmdOutTrim("findmnt", "-n", "-o", "FSTYPE", "/"))
	}
	if rootFS == "" {
		rootFS = "xfs"
	}
	partUUID := ""
	if rootDev != "" {
		partUUID = cmdOutTrim("blkid", "-s", "PARTUUID", "-o", "value", rootDev)
	}
	rootArg := rootDev
	if partUUID != "" {
		rootArg = "PARTUUID=" + partUUID
	}
	initrdPath := "/boot/initrd-" + ver + ".img"
	if !fileExists(initrdPath) {
		if dryRun {
			fmt.Printf("[dry-run] Generate %s via mkinitrd (fs=%s, root=%s)\n", initrdPath, rootFS, rootDev)
		} else if _, err := exec.LookPath("mkinitrd"); err == nil {
			fmt.Printf("[kernel] Generating %s (fs=%s, root=%s)...\n", initrdPath, rootFS, rootDev)
			treeDir := "/tmp/wcl-initrd-tree"
			_ = os.RemoveAll(treeDir)
			cmd := exec.Command("mkinitrd", "-c", "-k", ver, "-m", rootFS, "-f", rootFS, "-r", rootDev, "-s", treeDir, "-o", initrdPath)
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			err := cmd.Run()
			_ = os.RemoveAll(treeDir)
			if err != nil {
				return fmt.Errorf("mkinitrd failed: %w", err)
			}
			fmt.Printf("[ok] Generated %s\n", initrdPath)
		} else {
			fmt.Println("[warn] mkinitrd not found; skipping initrd generation")
		}
	} else {
		fmt.Printf("[=] Initrd already present (%s)\n", initrdPath)
	}

	bl := detectBootloaderMode(root, kern["bootloader"])
	cmdlineExtra := strings.TrimSpace(kern["cmdline_extra"])
	switch bl {
	case "systemd-boot", "systemd":
		efiWcl := "/boot/efi/wcl"
		entryPath := "/boot/efi/loader/entries/wcl.conf"
		loaderConf := "/boot/efi/loader/loader.conf"
		opts := "root=" + rootArg + " ro rootwait"
		if cmdlineExtra != "" {
			opts += " " + cmdlineExtra
		}
		entryContent := fmt.Sprintf("title White Cat Linux (%s)\nlinux /wcl/vmlinuz-%s\ninitrd /wcl/initrd-%s.img\noptions %s\n", ver, ver, ver, opts)
		if dryRun {
			fmt.Printf("[dry-run] Copy vmlinuz-%s and initrd-%s.img to %s\n", ver, ver, efiWcl)
			fmt.Printf("[dry-run] Write %s (kernel=%s)\n", entryPath, ver)
		} else {
			if err := copyFileSimple(vmlinuz, filepath.Join(efiWcl, "vmlinuz-"+ver), 0644); err != nil {
				return fmt.Errorf("copy vmlinuz to EFI: %w", err)
			}
			if fileExists(initrdPath) {
				if err := copyFileSimple(initrdPath, filepath.Join(efiWcl, "initrd-"+ver+".img"), 0644); err != nil {
					return fmt.Errorf("copy initrd to EFI: %w", err)
				}
			}
			writeFileIfChanged(entryPath, entryContent, 0644, false, "systemd-boot kernel="+ver)
			if !fileExists(loaderConf) {
				writeFileIfChanged(loaderConf, "default wcl.conf\ntimeout menu-force\n", 0644, false, "systemd-boot loader.conf")
			}
		}
	case "grub":
		if dryRun {
			fmt.Printf("[dry-run] Run grub-mkconfig -o /boot/grub/grub.cfg (kernel=%s)\n", ver)
		} else if _, err := exec.LookPath("grub-mkconfig"); err == nil {
			if err := brandGRUB(root); err != nil {
				return err
			}
			cmd := exec.Command("grub-mkconfig", "-o", "/boot/grub/grub.cfg")
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("grub-mkconfig failed: %w", err)
			}
			fmt.Println("[ok] Updated /boot/grub/grub.cfg")
		} else {
			fmt.Println("[warn] grub-mkconfig not found; skipping GRUB update")
		}
	case "none":
		// Explicitly skipped
	default:
		fmt.Printf("[warn] Unknown [kernel] bootloader=%q (expected: auto, systemd-boot, grub, none)\n", bl)
	}
	return nil
}

func cmdApply(args []string) error {
	root := "/"
	cfgFile := ""
	dryRun := false
	noPkg := false
	autoYes := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--dry-run" || a == "-n":
			dryRun = true
		case a == "--no-pkg":
			noPkg = true
		case a == "-y" || a == "--yes":
			autoYes = true
		case a == "--root" && i+1 < len(args):
			root = filepath.Clean(args[i+1])
			i++
		case strings.HasPrefix(a, "--root="):
			root = filepath.Clean(strings.TrimPrefix(a, "--root="))
		case (a == "--config" || a == "-c") && i+1 < len(args):
			cfgFile = args[i+1]
			i++
		case strings.HasPrefix(a, "--config="):
			cfgFile = strings.TrimPrefix(a, "--config=")
		}
	}
	if cfgFile == "" {
		cfgFile = applyRootPath(root, wclConfPath)
	}
	if !dryRun && root == "/" && os.Geteuid() != 0 {
		return fmt.Errorf("root privileges required (run: sudo make-wcl apply)")
	}
	sec, err := parseWCLConf(cfgFile)
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", cfgFile, err)
	}

	fmt.Printf("Applying %s (root=%s", cfgFile, root)
	if dryRun {
		fmt.Print(", dry-run")
	}
	fmt.Println(")...")

	sys := sec["system"]
	netw := sec["network"]
	desk := sec["desktop"]
	kern := sec["kernel"]

	// 1. Hostname & /etc/hosts
	if hn := strings.TrimSpace(sys["hostname"]); hn != "" {
		changed := writeFileIfChanged(applyRootPath(root, "/etc/hostname"), hn+"\n", 0644, dryRun, "hostname="+hn)
		_ = writeFileIfChanged(applyRootPath(root, "/etc/HOSTNAME"), hn+"\n", 0644, dryRun, "HOSTNAME="+hn)
		_ = writeFileIfChanged(applyRootPath(root, "/etc/sysconfig/network"), "HOSTNAME="+hn+"\n", 0644, dryRun, "sysconfig/network")
		updateHostsFile(applyRootPath(root, "/etc/hosts"), hn, dryRun)
		if !dryRun && root == "/" {
			curOut, _ := exec.Command("hostname").Output()
			if strings.TrimSpace(string(curOut)) != hn {
				if err := exec.Command("hostname", hn).Run(); err == nil {
					syncXauthorityHostname(hn)
					fmt.Printf("[ok] Live hostname set to %q (Xauthority updated)\n", hn)
				}
			} else if !changed {
				fmt.Printf("[=] Hostname already %q\n", hn)
			}
		}
	}

	// 2. Timezone
	if tz := strings.TrimSpace(sys["timezone"]); tz != "" {
		target := "/usr/share/zoneinfo/" + tz
		ziHost := target
		if _, err := os.Stat(applyRootPath(root, target)); err == nil {
			ziHost = applyRootPath(root, target)
		}
		if _, err := os.Stat(ziHost); err == nil {
			lt := applyRootPath(root, "/etc/localtime")
			curTarget, _ := os.Readlink(lt)
			if curTarget != target {
				if dryRun {
					fmt.Printf("[dry-run] Link %s -> %s\n", lt, target)
				} else {
					_ = os.MkdirAll(filepath.Dir(lt), 0755)
					_ = os.Remove(lt)
					if err := os.Symlink(target, lt); err == nil {
						fmt.Printf("[ok] Timezone set to %s\n", tz)
					}
				}
			} else {
				fmt.Printf("[=] Timezone already %s\n", tz)
			}
		} else {
			fmt.Printf("[warn] Timezone %q not found in /usr/share/zoneinfo\n", tz)
		}
	}

	// 3. Locale, Editor, TTY keymap, User Shell
	loc := strings.TrimSpace(sys["locale"])
	ed := strings.TrimSpace(sys["editor"])
	if loc != "" || ed != "" {
		var envLines []string
		envLines = append(envLines, "# Generated by make-wcl apply from /etc/wcl.conf")
		if loc != "" {
			envLines = append(envLines, fmt.Sprintf("export LANG=%q", loc))
		}
		if ed != "" {
			edBin := ed
			if edBin == "neovim" {
				edBin = "nvim"
			}
			envLines = append(envLines, fmt.Sprintf("export EDITOR=%q", edBin))
			envLines = append(envLines, fmt.Sprintf("export VISUAL=%q", edBin))
		}
		writeFileIfChanged(applyRootPath(root, "/etc/profile.d/wcl-env.sh"), strings.Join(envLines, "\n")+"\n", 0644, dryRun, "LANG="+loc+", EDITOR="+ed)
	}
	if km := strings.TrimSpace(sys["tty_keymap"]); km != "" {
		writeFileIfChanged(applyRootPath(root, "/etc/vconsole.conf"), "KEYMAP="+km+"\n", 0644, dryRun, "tty_keymap="+km)
	}
	if sh := strings.TrimSpace(sys["shell"]); sh != "" && root == "/" {
		if sudoUser := os.Getenv("SUDO_USER"); sudoUser != "" {
			if _, err := os.Stat(sh); err == nil {
				if out, err := exec.Command("getent", "passwd", sudoUser).Output(); err == nil {
					parts := strings.Split(strings.TrimSpace(string(out)), ":")
					if len(parts) >= 7 && parts[6] != sh {
						if dryRun {
							fmt.Printf("[dry-run] Set login shell for %s -> %s\n", sudoUser, sh)
						} else if err := exec.Command("usermod", "-s", sh, sudoUser).Run(); err == nil {
							fmt.Printf("[ok] Login shell for %s set to %s\n", sudoUser, sh)
						}
					}
				}
			}
		}
	}

	// 4. DNS (/etc/resolv.conf.head so dhcpcd preserves it)
	if dnsList := parseWCLList(netw["dns"]); len(dnsList) > 0 {
		var dnsLines []string
		dnsLines = append(dnsLines, "# Generated by make-wcl apply from /etc/wcl.conf")
		for _, ip := range dnsList {
			dnsLines = append(dnsLines, "nameserver "+ip)
		}
		writeFileIfChanged(applyRootPath(root, "/etc/resolv.conf.head"), strings.Join(dnsLines, "\n")+"\n", 0644, dryRun, "dns="+strings.Join(dnsList, ","))
	}

	// 5. X11 Keyboard + ensure /etc/X11/xkb symlink exists for setxkbmap
	xkbLayout := strings.TrimSpace(desk["xkb_layout"])
	xkbOpts := strings.TrimSpace(desk["xkb_options"])
	if xkbLayout != "" {
		kbLines := []string{
			"# Generated by make-wcl apply from /etc/wcl.conf",
			`Section "InputClass"`,
			`    Identifier "system-keyboard"`,
			`    MatchIsKeyboard "on"`,
			fmt.Sprintf(`    Option "XkbLayout" "%s"`, xkbLayout),
		}
		if xkbOpts != "" {
			kbLines = append(kbLines, fmt.Sprintf(`    Option "XkbOptions" "%s"`, xkbOpts))
		}
		kbLines = append(kbLines, "EndSection")
		writeFileIfChanged(applyRootPath(root, "/etc/X11/xorg.conf.d/00-keyboard.conf"), strings.Join(kbLines, "\n")+"\n", 0644, dryRun, "xkb="+xkbLayout)
		if !dryRun && root == "/" {
			if _, err := os.Lstat("/etc/X11/xkb"); os.IsNotExist(err) {
				if _, err2 := os.Stat("/usr/share/X11/xkb"); err2 == nil {
					_ = os.Symlink("/usr/share/X11/xkb", "/etc/X11/xkb")
				}
			}
		}
	}

	// 6. Kernel sysctl (swappiness & ipv6) + ZRAM
	var scLines []string
	if sw := strings.TrimSpace(kern["swappiness"]); sw != "" {
		if _, err := strconv.Atoi(sw); err == nil {
			scLines = append(scLines, "vm.swappiness = "+sw)
		}
	}
	switch strings.ToLower(strings.TrimSpace(netw["ipv6"])) {
	case "false", "0", "no", "off":
		scLines = append(scLines, "net.ipv6.conf.all.disable_ipv6 = 1", "net.ipv6.conf.default.disable_ipv6 = 1")
	case "true", "1", "yes", "on":
		scLines = append(scLines, "net.ipv6.conf.all.disable_ipv6 = 0", "net.ipv6.conf.default.disable_ipv6 = 0")
	}
	if len(scLines) > 0 {
		scPath := applyRootPath(root, "/etc/sysctl.d/99-wcl.conf")
		scChanged := writeFileIfChanged(scPath, "# Generated by make-wcl apply from /etc/wcl.conf\n"+strings.Join(scLines, "\n")+"\n", 0644, dryRun, "sysctl")
		if !dryRun && root == "/" && scChanged {
			_ = exec.Command("sysctl", "-q", "-p", scPath).Run()
		}
	}
	if root == "/" {
		switch strings.ToLower(strings.TrimSpace(kern["zram"])) {
		case "true", "1", "yes", "on":
			applyZram(true, strings.TrimSpace(kern["zram_size"]), dryRun)
		case "false", "0", "no", "off":
			applyZram(false, strings.TrimSpace(kern["zram_size"]), dryRun)
		}
	}

	// 7. Install missing packages (WM/DE, compositor, audio, GPU, editor, terminal, metapackages, packages)
	if !noPkg {
		want := desiredPackagesFromWCL(sec)
		repo := loadWCLRepoSet(root)
		inst := loadWCLInstalledSet(root)
		var missing, unknown []string
		for _, p := range want {
			if isPkgPresentOnRoot(root, p, inst) {
				continue
			}
			if len(repo) > 0 && !repo[p] {
				unknown = append(unknown, p)
				continue
			}
			missing = append(missing, p)
		}
		for _, p := range unknown {
			if cosmicLauncher(p) != "" {
				return fmt.Errorf("%s unavailable in index, run fertege sync", p)
			}
		}
		if len(unknown) > 0 {
			fmt.Printf("[warn] Not in fertege index (skipped): %s\n", strings.Join(unknown, ", "))
		}
		if len(missing) > 0 {
			pkgArgs := []string{}
			if root != "/" {
				pkgArgs = append(pkgArgs, "--root", root)
			}
			pkgArgs = append(pkgArgs, "-a")
			if autoYes {
				pkgArgs = append(pkgArgs, "-y")
			}
			pkgArgs = append(pkgArgs, missing...)
			if dryRun {
				fmt.Printf("[dry-run] Install missing packages: fertege %s\n", strings.Join(pkgArgs, " "))
			} else {
				fmt.Printf("[pkg] Installing missing packages: %s\n", strings.Join(missing, ", "))
				cmd := exec.Command("fertege", pkgArgs...)
				cmd.Stdin = os.Stdin
				cmd.Stdout = os.Stdout
				cmd.Stderr = os.Stderr
				if err := cmd.Run(); err != nil {
					return fmt.Errorf("fertege install failed: %w", err)
				}
				if root == "/" {
					_ = exec.Command("glib-compile-schemas", "/usr/share/glib-2.0/schemas").Run()
				}
			}
		} else {
			fmt.Printf("[=] All configured packages already present (%s)\n", strings.Join(want, ", "))
		}
	}

	if launcher := cosmicLauncher(desk["wm"]); launcher != "" {
		if !dryRun && !noPkg {
			if err := checkCosmic(root, launcher); err != nil {
				return err
			}
		}
		fmt.Printf("[info] Wayland: run %s from a TTY or select the session at login.\n", launcher)
	}
	// 7b. Configure privilege escalation (sudo / doas / both)
	if suMode := strings.TrimSpace(sys["su"]); suMode != "" {
		applyPrivilegeEscalation(root, suMode, dryRun)
	}

	// 7c. Install configured kernel version, generate initrd, and update systemd-boot / GRUB
	if err := applyKernelAndBootloader(root, kern, dryRun); err != nil {
		return err
	}

	// 8. Generate and install .xinitrc (switches WM/DE, compositor, refresh_rate, xkb, audio, wallpaper, dpms)
	if xinitrc := renderXinitrcFromWCL(sec); xinitrc != "" {
		wm := strings.TrimSpace(desk["wm"])
		writeFileIfChanged(applyRootPath(root, "/etc/X11/xinit/xinitrc"), xinitrc, 0755, dryRun, "wm="+wm)
		writeFileIfChanged(applyRootPath(root, "/etc/skel/.xinitrc"), xinitrc, 0755, dryRun, "wm="+wm)
		writeFileIfChanged(applyRootPath(root, "/root/.xinitrc"), xinitrc, 0755, dryRun, "wm="+wm)

		if root == "/" {
			if sudoUser := os.Getenv("SUDO_USER"); sudoUser != "" && sudoUser != "root" {
				if u, err := user.Lookup(sudoUser); err == nil && u.HomeDir != "" {
					userXinit := filepath.Join(u.HomeDir, ".xinitrc")
					bakPath := userXinit + ".wcl-bak"
					if !dryRun {
						if prev, err := os.ReadFile(userXinit); err == nil {
							if _, bakErr := os.Stat(bakPath); os.IsNotExist(bakErr) {
								_ = os.WriteFile(bakPath, prev, 0755)
							}
						}
					}
					if writeFileIfChanged(userXinit, xinitrc, 0755, dryRun, "user "+sudoUser+" wm="+wm) && !dryRun {
						uid, _ := strconv.Atoi(u.Uid)
						gid, _ := strconv.Atoi(u.Gid)
						_ = os.Chown(userXinit, uid, gid)
						_ = os.Chown(bakPath, uid, gid)
					}
				}
			}
		}

		// Live X11 tweaks (keyboard, key repeat, dpms) if X server is currently running
		if !dryRun && root == "/" && (os.Getenv("DISPLAY") != "" || fileExists("/tmp/.X11-unix/X0")) {
			disp := os.Getenv("DISPLAY")
			if disp == "" {
				disp = ":0"
			}
			env := append(os.Environ(), "DISPLAY="+disp)
			if sudoUser := os.Getenv("SUDO_USER"); sudoUser != "" {
				if u, err := user.Lookup(sudoUser); err == nil {
					xauth := filepath.Join(u.HomeDir, ".Xauthority")
					if fileExists(xauth) {
						env = append(env, "XAUTHORITY="+xauth)
					}
				}
			}
			if xkbLayout != "" {
				c := exec.Command("setxkbmap", "-layout", xkbLayout, "-option", "", "-option", xkbOpts)
				c.Env = env
				_ = c.Run()
			}
			if kr := strings.Fields(desk["key_repeat"]); len(kr) == 2 {
				c := exec.Command("xset", "r", "rate", kr[0], kr[1])
				c.Env = env
				_ = c.Run()
			}
		}
		fmt.Printf("[info] X11 session configured for wm=%s (restart X / startx to switch WM).\n", wm)
	}

	fmt.Println("Apply complete.")
	return nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func cmdEdit(args []string) error {
	path := wclConfPath
	for i := 0; i < len(args); i++ {
		if (args[i] == "--config" || args[i] == "-c") && i+1 < len(args) {
			path = args[i+1]
			i++
		}
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		cfg, _ := loadConfig()
		if err := writeWCLConfTo(path, cfg); err != nil {
			return err
		}
	}
	if err := openWCLConfInEditor(path); err != nil {
		return err
	}
	ans := readLine("Apply changes from "+path+" to this system now? [y/N]", "n")
	if strings.EqualFold(ans, "y") || strings.EqualFold(ans, "yes") {
		return cmdApply([]string{"--config", path})
	}
	return nil
}
