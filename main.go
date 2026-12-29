// SPDX-License-Identifier: BSD-2-Clause
// Copyright (c) 2026 zhenya (White Cat Linux)

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	confPath   = "/etc/make-wcl.conf"
	squashPath = "/wcl-iso/wcl/rootfs.squashfs"
	version    = "1.10.0"
)

var wclConfPath = "/etc/wcl.conf"

type Config struct {
	MirrorOrder      string // ordered IDs, empty until confirmed
	PartMode         string // auto | manual
	Disk             string // e.g. /dev/nvme0n1
	RootPart         string // manual mode
	EfiPart          string // manual mode
	SwapPart         string // manual mode
	SwapSize         string // e.g. 0, 4G, 8G
	RootFS           string // ext4 | xfs | btrfs
	KernelMode       string // wcl | custom | live
	KernelPkg        string
	KernelVersion    string
	KernelSHA        string
	CustomVmlinuz    string
	CustomModules    string
	Hostname         string
	RootPass         string
	Username         string
	UserPass         string
	Video            string
	Desktop          string // minimal | my-dwm | fluxbox | xfce | kde | gnome | cosmic | wcl-cosmic
	RefreshRate      string // auto | 60 | 75 | 120 | 144 | 165 | 180 | 240
	Metapackages     string // space-separated: audio-bt dev-tools net-media wifi-date
	Bootloader       string // grub | systemd-boot
	WCLConfMode      string // auto | custom
	InstalledRelease string // set only after verifying the installed image
}

func defaultConfig() Config {
	return Config{
		PartMode:     "auto",
		Disk:         "",
		SwapSize:     "0",
		RootFS:       "ext4",
		KernelMode:   "wcl",
		Hostname:     "wcl",
		Video:        "bundled",
		Desktop:      "my-dwm",
		RefreshRate:  "auto",
		Metapackages: "audio-bt",
		Bootloader:   "grub",
		WCLConfMode:  "auto",
	}
}

func isUEFI() bool {
	_, err := os.Stat("/sys/firmware/efi")
	return err == nil
}

func loadConfig() (Config, error) {
	cfg := defaultConfig()
	b, err := os.ReadFile(confPath)
	if err != nil {
		return cfg, err
	}
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		ln := strings.TrimSpace(sc.Text())
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		kv := strings.SplitN(ln, "=", 2)
		if len(kv) != 2 {
			continue
		}
		k, v := strings.TrimSpace(kv[0]), strings.TrimSpace(kv[1])
		switch k {
		case "MIRROR_ORDER":
			cfg.MirrorOrder = v
		case "PART_MODE":
			cfg.PartMode = v
		case "DISK":
			cfg.Disk = v
		case "ROOT_PART":
			cfg.RootPart = v
		case "EFI_PART":
			cfg.EfiPart = v
		case "SWAP_PART":
			cfg.SwapPart = v
		case "SWAP_SIZE":
			cfg.SwapSize = v
		case "ROOT_FS":
			cfg.RootFS = v
		case "KERNEL_PKG":
			cfg.KernelPkg = v
		case "KERNEL_VERSION":
			cfg.KernelVersion = v
		case "KERNEL_SHA256":
			cfg.KernelSHA = v
		case "KERNEL_MODE":
			cfg.KernelMode = v
		case "CUSTOM_VMLINUZ":
			cfg.CustomVmlinuz = v
		case "CUSTOM_MODULES":
			cfg.CustomModules = v
		case "HOSTNAME":
			cfg.Hostname = v
		case "ROOT_PASS":
			cfg.RootPass = v
		case "USERNAME":
			cfg.Username = v
		case "USER_PASS":
			cfg.UserPass = v
		case "VIDEO_DRIVER":
			cfg.Video = v
		case "DESKTOP":
			cfg.Desktop = v
		case "REFRESH_RATE":
			cfg.RefreshRate = v
		case "METAPACKAGES":
			cfg.Metapackages = v
		case "BOOTLOADER":
			cfg.Bootloader = v
		case "WCL_CONF_MODE":
			if v == "custom" || v == "auto" {
				cfg.WCLConfMode = v
			}
		}
	}
	return cfg, nil
}

func saveConfig(cfg Config) error {
	lines := []string{
		"# White Cat Linux (WCL) Installer Configuration",
		"MIRROR_ORDER=" + cfg.MirrorOrder,
		"PART_MODE=" + cfg.PartMode,
		"DISK=" + cfg.Disk,
		"ROOT_PART=" + cfg.RootPart,
		"EFI_PART=" + cfg.EfiPart,
		"SWAP_PART=" + cfg.SwapPart,
		"SWAP_SIZE=" + cfg.SwapSize,
		"ROOT_FS=" + cfg.RootFS,
		"KERNEL_MODE=" + cfg.KernelMode,
		"KERNEL_PKG=" + cfg.KernelPkg,
		"KERNEL_VERSION=" + cfg.KernelVersion,
		"KERNEL_SHA256=" + cfg.KernelSHA,
		"CUSTOM_VMLINUZ=" + cfg.CustomVmlinuz,
		"CUSTOM_MODULES=" + cfg.CustomModules,
		"HOSTNAME=" + cfg.Hostname,
		"ROOT_PASS=" + cfg.RootPass,
		"USERNAME=" + cfg.Username,
		"USER_PASS=" + cfg.UserPass,
		"VIDEO_DRIVER=" + cfg.Video,
		"DESKTOP=" + cfg.Desktop,
		"REFRESH_RATE=" + cfg.RefreshRate,
		"METAPACKAGES=" + cfg.Metapackages,
		"BOOTLOADER=" + cfg.Bootloader,
		"WCL_CONF_MODE=" + cfg.WCLConfMode,
	}
	return os.WriteFile(confPath, []byte(strings.Join(lines, "\n")+"\n"), 0600)
}

func hasDialog() bool {
	_, err := exec.LookPath("dialog")
	return err == nil
}

// runDialog runs `dialog` and returns stdout/stderr choice and exit code
func runDialog(args ...string) (string, int) {
	cmd := exec.Command("dialog", append([]string{"--stdout"}, args...)...)
	cmd.Stdin = os.Stdin
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return strings.TrimSpace(string(out)), exitErr.ExitCode()
		}
		return "", 1
	}
	return strings.TrimSpace(string(out)), 0
}

func listDisks() [][2]string {
	out, err := exec.Command("lsblk", "-dn", "-o", "NAME,SIZE,MODEL").Output()
	if err != nil {
		return nil
	}
	var res [][2]string
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 || strings.HasPrefix(fields[0], "loop") || strings.HasPrefix(fields[0], "sr") {
			continue
		}
		dev := "/dev/" + fields[0]
		desc := strings.Join(fields[1:], " ")
		if desc == "" {
			desc = "Disk"
		}
		res = append(res, [2]string{dev, desc})
	}
	return res
}

func readLine(prompt, def string) string {
	if def != "" {
		fmt.Printf("%s [%s]: ", prompt, def)
	} else {
		fmt.Printf("%s: ", prompt)
	}
	r := bufio.NewReader(os.Stdin)
	s, _ := r.ReadString('\n')
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	return s
}

func menuDialog(cfg *Config) error {
	for {
		diskInfo := cfg.Disk
		if cfg.PartMode == "manual" {
			diskInfo = "manual:" + cfg.RootPart
		} else if diskInfo == "" {
			diskInfo = "<not selected>"
		}
		bootLabel := "GRUB"
		if cfg.Bootloader == "systemd-boot" {
			bootLabel = "systemd-boot (UEFI)"
		}
		kernLabel := cfg.kernelLabel()

		metaLabel := cfg.Metapackages
		if strings.TrimSpace(metaLabel) == "" {
			metaLabel = "none"
		}
		wclConfLabel := "auto-generate"
		if cfg.WCLConfMode == "custom" {
			wclConfLabel = "custom (vim)"
		}
		choice, code := runDialog(
			"--backtitle", "White Cat Linux (WCL) — fertege",
			"--title", "make-wcl — System Configuration (fertege)",
			"--menu", "Use arrow keys to navigate, Enter to configure, Save & Exit when ready:",
			"22", "76", "12",
			"1", "Disk & Swap        ["+diskInfo+" | swap="+cfg.SwapSize+"]",
			"2", "Root Filesystem    ["+cfg.RootFS+"]",
			"M", "Mirrors            ["+cfg.mirrorLabel()+"]",
			"3", "Kernel             ["+kernLabel+"]",
			"4", "Hostname & Users   ["+cfg.Hostname+" | user="+cfg.Username+"]",
			"5", "Desktop / WM       ["+cfg.Desktop+" | "+cfg.RefreshRate+"Hz]",
			"6", "Metapackages       ["+metaLabel+"]",
			"7", "Bootloader         ["+bootLabel+"]",
			"8", "Graphics driver    ["+cfg.Video+"]",
			"9", "Global /etc/wcl.conf ["+wclConfLabel+"]",
			"S", "Save configuration and exit",
			"Q", "Quit without saving",
		)
		if code != 0 || choice == "Q" {
			fmt.Println("Configuration cancelled.")
			return nil
		}
		switch choice {
		case "1":
			pm, c := runDialog("--title", "Partitioning Mode", "--menu", "Choose partitioning mode:", "12", "60", "2",
				"auto", "Auto-partition whole disk (WIPES DISK)",
				"manual", "Use existing partitions (fdisk/cfdisk)")
			if c == 0 {
				cfg.PartMode = pm
				if pm == "auto" {
					disks := listDisks()
					var args []string
					args = append(args, "--title", "Target Disk", "--menu", "Select disk to install WCL onto:", "15", "66", "6")
					for _, d := range disks {
						args = append(args, d[0], d[1])
					}
					if len(disks) == 0 {
						args = append(args, "/dev/sda", "Default SATA/SCSI", "/dev/nvme0n1", "Default NVMe")
					}
					dChoice, dc := runDialog(args...)
					if dc == 0 {
						cfg.Disk = dChoice
					}
					sw, sc := runDialog("--title", "Swap Size", "--inputbox", "Enter swap size (e.g. 0, 4G, 8G):", "10", "50", cfg.SwapSize)
					if sc == 0 && sw != "" {
						cfg.SwapSize = sw
					}
				} else {
					rp, c1 := runDialog("--title", "Root Partition", "--inputbox", "Root partition (e.g. /dev/nvme0n1p2):", "10", "55", cfg.RootPart)
					if c1 == 0 {
						cfg.RootPart = rp
					}
					if isUEFI() {
						ep, c2 := runDialog("--title", "EFI Partition", "--inputbox", "EFI partition (e.g. /dev/nvme0n1p1):", "10", "55", cfg.EfiPart)
						if c2 == 0 {
							cfg.EfiPart = ep
						}
					}
					sp, c3 := runDialog("--title", "Swap Partition", "--inputbox", "Swap partition (optional, leave empty for none):", "10", "55", cfg.SwapPart)
					if c3 == 0 {
						cfg.SwapPart = sp
					}
				}
			}
		case "2":
			fs, c := runDialog("--title", "Root Filesystem", "--menu", "Select root filesystem:", "12", "62", "3",
				"ext4", "Standard Linux ext4 (native, fast boot)",
				"xfs", "SGI XFS (auto initramfs)",
				"btrfs", "Btrfs (auto initramfs)")
			if c == 0 {
				cfg.RootFS = fs
			}
		case "M":
			mirrorMenu(cfg, true)
		case "3":
			if !ensureMirrors(cfg, true) {
				continue
			}
			if err := kernelMenu(cfg, true); err != nil {
				runDialog("--msgbox", err.Error(), "10", "64")
			}

		case "4":
			hn, c1 := runDialog("--title", "Hostname", "--inputbox", "Enter hostname:", "10", "50", cfg.Hostname)
			if c1 == 0 && hn != "" {
				cfg.Hostname = hn
			}
			rp, c2 := runDialog("--title", "Root Password", "--inputbox", "Root password (leave empty for passwordless):", "10", "55", cfg.RootPass)
			if c2 == 0 {
				cfg.RootPass = rp
			}
			un, c3 := runDialog("--title", "Normal User", "--inputbox", "Create normal user (leave empty to skip):", "10", "55", cfg.Username)
			if c3 == 0 {
				cfg.Username = un
				if un != "" {
					up, c4 := runDialog("--title", "User Password", "--inputbox", "Password for "+un+":", "10", "55", cfg.UserPass)
					if c4 == 0 {
						cfg.UserPass = up
					}
				}
			}
		case "5":
			de, c := runDialog("--title", "Desktop / Window Manager", "--menu", "Select desktop environment / window manager:", "18", "76", "8",
				"my-dwm", "White Cat Linux dwm + st + picom + wcl-shot + wallpaper",
				"xfce", "XFCE 4.20 desktop environment (wcl-xfce)",
				"kde", "KDE Plasma 6 desktop environment (wcl-kde)",
				"gnome", "GNOME 51 desktop environment - Wayland (wcl-gnome)",
				"cosmic", "COSMIC - Wayland",
				"wcl-cosmic", "COSMIC - WCL Glass + Papirus Dark (Wayland)",
				"fluxbox", "Lightweight Fluxbox window manager",
				"minimal", "Minimal TTY only (no X11)")
			if c == 0 {
				cfg.Desktop = de
				if de != "minimal" && cosmicLauncher(de) == "" {
					hz, hc := runDialog("--title", "Monitor Refresh Rate (Hz)", "--menu", "Select monitor refresh rate for Xorg:", "16", "56", "8",
						"auto", "Auto (Xorg default)",
						"60", "60 Hz",
						"75", "75 Hz",
						"120", "120 Hz",
						"144", "144 Hz",
						"165", "165 Hz",
						"180", "180 Hz",
						"240", "240 Hz")
					if hc == 0 && hz != "" {
						cfg.RefreshRate = hz
					}
				}
			}
		case "6":
			hasMeta := func(m string) string {
				for _, f := range strings.Fields(cfg.Metapackages) {
					if f == m {
						return "on"
					}
				}
				return "off"
			}
			sel, mc := runDialog(
				"--title", "Metapackages (fertege)",
				"--checklist", "Space to toggle, Enter to confirm:",
				"15", "76", "4",
				"audio-bt", "PipeWire + WirePlumber + pavucontrol + bluetui + BlueZ (AAC/SBC-XQ)", hasMeta("audio-bt"),
				"dev-tools", "git + cmake + htop + btop + fastfetch + tmux + vim + nano", hasMeta("dev-tools"),
				"wifi-date", "Wi-Fi + Date (wcl-wifi + wcl-time)", hasMeta("wifi-date"),
				"net-media", "mozilla-firefox + mpv + openssh + rsync + nmap", hasMeta("net-media"),
			)
			if mc == 0 {
				cfg.Metapackages = strings.ReplaceAll(sel, "\"", "")
			}
		case "7":
			bl, c := runDialog("--title", "Bootloader", "--menu", "Select bootloader:", "12", "62", "2",
				"grub", "GRUB 2 (UEFI & Legacy BIOS)",
				"systemd-boot", "systemd-boot (UEFI only, clean ESP loader)")
			if c == 0 {
				if bl == "systemd-boot" && !isUEFI() {
					runDialog("--msgbox", "systemd-boot requires UEFI mode. Keeping GRUB.", "8", "50")
				} else {
					cfg.Bootloader = bl
				}
			}
		case "8":
			if err := videoMenu(cfg, true); err != nil {
				return err
			}
		case "9":
			if err := wclConfMenu(cfg, true); err != nil {
				runDialog("--msgbox", err.Error(), "10", "64")
			}
		case "S":
			if !ensureMirrors(cfg, true) {
				continue
			}
			if err := cfg.checkVideo(); err != nil {
				runDialog("--msgbox", err.Error(), "9", "65")
				continue
			}
			if cfg.KernelMode == "wcl" && cfg.KernelSHA == "" {
				runDialog("--msgbox", "Choose a kernel first.", "8", "54")
				continue
			}
			if err := saveConfig(*cfg); err != nil {
				return err
			}
			fmt.Printf("Configuration saved to %s.\nRun 'make-wcl install' to start installation.\n", confPath)
			return nil
		}
	}
}

func menuPlain(cfg *Config) error {
	fmt.Println("=== make-wcl (White Cat Linux Configurator) ===")
	cfg.PartMode = readLine("Partition mode (auto/manual)", cfg.PartMode)
	if cfg.PartMode == "auto" {
		for _, d := range listDisks() {
			fmt.Printf("  %s (%s)\n", d[0], d[1])
		}
		cfg.Disk = readLine("Target disk (e.g. /dev/nvme0n1)", cfg.Disk)
		cfg.SwapSize = readLine("Swap size (e.g. 0, 4G)", cfg.SwapSize)
	} else {
		cfg.RootPart = readLine("Root partition", cfg.RootPart)
		if isUEFI() {
			cfg.EfiPart = readLine("EFI partition", cfg.EfiPart)
		}
		cfg.SwapPart = readLine("Swap partition (optional)", cfg.SwapPart)
	}
	cfg.RootFS = readLine("Root filesystem (ext4/xfs/btrfs)", cfg.RootFS)
	if !mirrorMenu(cfg, false) {
		return nil
	}
	if err := kernelMenu(cfg, false); err != nil {
		return err
	}

	cfg.Hostname = readLine("Hostname", cfg.Hostname)
	cfg.RootPass = readLine("Root password (empty=none)", cfg.RootPass)
	cfg.Username = readLine("Extra username (optional)", cfg.Username)
	if cfg.Username != "" {
		cfg.UserPass = readLine("Password for "+cfg.Username, cfg.UserPass)
	}
	if err := videoMenu(cfg, false); err != nil {
		return err
	}
	cfg.Desktop = readLine("Desktop (my-dwm/xfce/kde/gnome/cosmic/wcl-cosmic/fluxbox/minimal)", cfg.Desktop)
	if cfg.Desktop == "my-dwm" || cfg.Desktop == "fluxbox" {
		cfg.RefreshRate = readLine("Monitor refresh rate Hz (auto/60/75/120/144/165/180/240)", cfg.RefreshRate)
	}
	cfg.Metapackages = readLine("Metapackages (space-separated: audio-bt dev-tools net-media wifi-date)", cfg.Metapackages)
	cfg.Bootloader = readLine("Bootloader (grub/systemd-boot)", cfg.Bootloader)
	if err := wclConfMenu(cfg, false); err != nil {
		return err
	}
	if err := saveConfig(*cfg); err != nil {
		return err
	}
	fmt.Printf("Saved %s. Run 'make-wcl install' to proceed.\n", confPath)
	return nil
}

func runStep(cmdStr string) error {
	cmd := exec.Command("sh", "-c", cmdStr)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	return cmd.Run()
}

// Download and verify the manager before modifying the target disk.
// A fresh root prevents a Live ISO cache from masking a failed download.
func fetchManager(stage string) error {
	for _, args := range [][]string{{"sync"}, {"-a", "-y", "fertege"}} {
		cmd := exec.Command("fertege", append([]string{"--root", stage}, args...)...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("fertege %s: %w", args[0], err)
		}
	}
	if err := checkManager(stage); err != nil {
		return err
	}
	return retainDownloads(stage)
}

func checkManager(root string) error {
	var rec struct {
		Name, Version, SHA256 string
		Files                 []string
	}
	data, err := os.ReadFile(filepath.Join(root, "var/lib/fertege/installed/fertege.json"))
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, &rec); err != nil {
		return err
	}
	if rec.Name != "fertege" || len(rec.SHA256) != 64 || len(rec.Files) != 1 || rec.Files[0] != "/usr/bin/fertege" {
		return fmt.Errorf("invalid fertege installation record")
	}
	bin := filepath.Join(root, "usr/bin/fertege")
	out, err := exec.Command(bin, "--version").Output()
	if err != nil {
		return fmt.Errorf("cannot run installed fertege: %w", err)
	}
	v, _, ok := strings.Cut(rec.Version, "-")
	if !ok || strings.TrimSpace(string(out)) != "fertege "+v {
		return fmt.Errorf("fertege version mismatch: %q vs %s", out, rec.Version)
	}
	return nil
}

// Transfer the exact files and package metadata produced by fertege.
// No second network request is needed after partitioning.
func deployManager(stage, root string) error {
	for _, rel := range []string{"usr/bin/fertege", "var/lib/fertege/index.json", "var/lib/fertege/installed/fertege.json"} {
		src, dst := filepath.Join(stage, rel), filepath.Join(root, rel)
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		dir := filepath.Dir(dst)
		if err = os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		tmp, err := os.CreateTemp(dir, ".make-wcl-*")
		if err != nil {
			return err
		}
		defer os.Remove(tmp.Name())
		mode := os.FileMode(0644)
		if rel == "usr/bin/fertege" {
			mode = 0755
		}
		_, err = tmp.Write(data)
		if err == nil {
			err = tmp.Chmod(mode)
		}
		if closeErr := tmp.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
		if err = os.Rename(tmp.Name(), dst); err != nil {
			return err
		}
	}
	if err := checkManager(root); err != nil {
		return err
	}
	return nil
}

type kernelPackage struct {
	Name, Version, Filename, SHA256, Arch, Category string
	Size                                            int64
}

func (cfg Config) kernelLabel() string {
	switch cfg.KernelMode {
	case "custom":
		return "custom (" + cfg.CustomVmlinuz + ")"
	case "live":
		return "Live ISO"
	}
	if cfg.KernelVersion == "" {
		return "Choose from mirrors"
	}
	pkg := cfg.KernelPkg
	if pkg == "" {
		pkg = "wcl-kernel"
	}
	return pkg + " " + cfg.KernelVersion
}

func kernels(data []byte) ([]kernelPackage, error) {
	var idx struct{ Packages []kernelPackage }
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, err
	}
	var list []kernelPackage
	for _, p := range idx.Packages {
		// fertege reserves /boot and /lib/modules for packages named wcl-kernel.
		if (p.Name == "wcl-kernel" || (strings.HasPrefix(p.Name, "wcl-kernel-") && p.Name != "wcl-kernel-devel")) && p.Category == "wcl" && p.Arch == "x86_64" && len(p.SHA256) == 64 && filepath.Base(p.Filename) == p.Filename && strings.HasSuffix(p.Filename, ".txz") {
			list = append(list, p)
		}
	}
	return list, nil
}

func chooseKernel(cfg *Config, data []byte, dialog bool) error {
	options, err := kernels(data)
	if err != nil {
		return err
	}
	title := "Kernels from selected mirrors"
	if len(options) == 0 {
		title = "No repository kernels available"
	}
	for {
		args := []string{"--title", "Kernel Selection", "--menu", title, "17", "74", "10"}
		for i, p := range options {
			args = append(args, strconv.Itoa(i+1), fmt.Sprintf("%s %s (%.1f MiB)", p.Name, p.Version, float64(p.Size)/(1024*1024)))
		}
		args = append(args, "refresh", "Reload repository index", "live", "Use the Live ISO kernel", "custom", "Custom local kernel")
		var selected string
		if dialog {
			choice, code := runDialog(args...)
			if code != 0 {
				return nil
			}
			selected = choice
		} else {
			fmt.Println(title)
			for i := 7; i < len(args); i += 2 {
				fmt.Println(args[i], args[i+1])
			}
			selected = readLine("Choose kernel", "")
		}
		switch selected {
		case "refresh":
			return kernelMenu(cfg, dialog)
		case "live":
			cfg.KernelMode = "live"
		case "custom":
			var image, modules string
			if dialog {
				var code int
				image, code = runDialog("--inputbox", "Path to vmlinuz:", "10", "65", cfg.CustomVmlinuz)
				if code != 0 || image == "" {
					return nil
				}
				modules, code = runDialog("--inputbox", "Path to /lib/modules/<release> (optional):", "10", "65", cfg.CustomModules)
				if code != 0 {
					return nil
				}
			} else {
				image = readLine("Path to vmlinuz", cfg.CustomVmlinuz)
				modules = readLine("Path to modules dir", cfg.CustomModules)
				if image == "" {
					continue
				}
			}
			cfg.KernelMode, cfg.CustomVmlinuz, cfg.CustomModules = "custom", image, modules
		default:
			n, e := strconv.Atoi(selected)
			if e != nil || n < 1 || n > len(options) {
				if selected == "" {
					return fmt.Errorf("kernel selection required")
				}
				continue
			}
			p := options[n-1]
			cfg.KernelMode, cfg.KernelPkg, cfg.KernelVersion, cfg.KernelSHA = "wcl", p.Name, p.Version, p.SHA256
			return nil
		}
		cfg.KernelVersion, cfg.KernelSHA = "", ""
		return nil
	}
}

func kernelMenu(cfg *Config, dialog bool) error {
	dir, err := os.MkdirTemp("", "wcl-kernels-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := stageMirrors(dir, *cfg); err != nil {
		return err
	}
	cmd := exec.Command("fertege", "--root", dir, "sync")
	cmd.Env = append(os.Environ(), "WCL_PKG_REPO="+cfg.mirrorURLs(), "WCL_PKG_FALLBACK_IP=")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return chooseKernel(cfg, []byte("{}"), dialog)
	}
	data, err := os.ReadFile(filepath.Join(dir, "var/lib/fertege/index.json"))
	if err != nil {
		return err
	}
	return chooseKernel(cfg, data, dialog)
}

// Verify the exact selected archive in a temporary root before formatting.
// Keep all non-kernel entries intact, including their dependency information.
func stageKernel(stage string, cfg Config) error {
	name := cfg.kernelName()
	if !validRelease.MatchString(name) || name == "wcl-kernel-devel" || (name != "wcl-kernel" && !strings.HasPrefix(name, "wcl-kernel-")) || len(cfg.KernelSHA) != 64 {
		return fmt.Errorf("invalid kernel selection")
	}

	path := filepath.Join(stage, "var/lib/fertege/index.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var idx struct {
		Repo      string            `json:"repo"`
		Source    string            `json:"source"`
		UpdatedAt string            `json:"updated_at"`
		Count     int               `json:"count"`
		Packages  []json.RawMessage `json:"packages"`
	}
	if err = json.Unmarshal(data, &idx); err != nil {
		return err
	}
	var chosen kernelPackage
	kept := idx.Packages[:0]
	for _, raw := range idx.Packages {
		var p kernelPackage
		if err = json.Unmarshal(raw, &p); err != nil {
			return err
		}
		pkgName := cfg.KernelPkg
		if pkgName == "" {
			pkgName = "wcl-kernel"
		}
		if p.Name == pkgName {
			if p.SHA256 != cfg.KernelSHA || p.Version != cfg.KernelVersion || p.Arch != "x86_64" || p.Category != "wcl" {
				continue
			}
			if filepath.Base(p.Filename) != p.Filename || !strings.HasSuffix(p.Filename, ".txz") {
				return fmt.Errorf("invalid kernel archive name")
			}
			chosen = p
		}
		kept = append(kept, raw)
	}
	if chosen.Name == "" {
		return fmt.Errorf("selected kernel %s unavailable or changed; reopen Kernel in make-wcl", cfg.KernelVersion)
	}
	idx.Packages, idx.Count = kept, len(kept)
	filtered, err := json.Marshal(idx)
	if err != nil {
		return err
	}
	if err = os.WriteFile(path, filtered, 0644); err != nil {
		return err
	}
	pkgName := cfg.KernelPkg
	if pkgName == "" {
		pkgName = "wcl-kernel"
	}
	cmd := exec.Command("fertege", "--root", stage, "-a", "-y", pkgName)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err = cmd.Run(); err != nil {
		return fmt.Errorf("download selected kernel: %w", err)
	}
	if _, err = kernelReleasePkg(stage, pkgName, cfg.KernelSHA); err != nil {
		return err
	}
	_, err = verifiedArchive(stage, pkgName, cfg.KernelSHA)
	return err
}

func kernelRelease(root, expected string) (string, error) {
	return kernelReleasePkg(root, "wcl-kernel", expected)
}

func kernelReleasePkg(root, pkgName, expected string) (string, error) {
	if pkgName == "" {
		pkgName = "wcl-kernel"
	}
	var rec struct {
		Files  []string
		SHA256 string
	}
	data, err := os.ReadFile(filepath.Join(root, "var/lib/fertege/installed/"+pkgName+".json"))
	if err != nil {
		return "", err
	}
	if err = json.Unmarshal(data, &rec); err != nil {
		return "", err
	}
	if expected != "" && rec.SHA256 != expected {
		return "", fmt.Errorf("kernel checksum differs from selection")
	}
	for _, file := range rec.Files {
		if !strings.HasPrefix(file, "/boot/vmlinuz-") {
			continue
		}
		release := strings.TrimPrefix(file, "/boot/vmlinuz-")
		if !validRelease.MatchString(release) {
			return "", fmt.Errorf("invalid kernel release %q", release)
		}
		if _, err = os.Stat(filepath.Join(root, file)); err != nil {
			return "", err
		}
		if _, err = os.Stat(filepath.Join(root, "usr/lib/modules", release)); err != nil {
			if _, err = os.Stat(filepath.Join(root, "lib/modules", release)); err != nil {
				return "", err
			}
		}
		return release, nil
	}
	return "", fmt.Errorf("missing versioned vmlinuz in wcl-kernel")
}

var validRelease = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._+-]*$")

func installKernel(cfg Config, stage string) (string, error) {
	if cfg.KernelMode == "custom" {
		rel := strings.TrimPrefix(filepath.Base(cfg.CustomVmlinuz), "vmlinuz-")
		if cfg.CustomModules != "" {
			rel = filepath.Base(cfg.CustomModules)
		}
		if !validRelease.MatchString(rel) {
			return "", fmt.Errorf("invalid custom kernel name")
		}
		if err := exec.Command("cp", "--", cfg.CustomVmlinuz, "/mnt/boot/vmlinuz-"+rel).Run(); err != nil {
			return "", err
		}
		if cfg.CustomModules != "" {
			if err := exec.Command("cp", "-a", "--", cfg.CustomModules, "/mnt/lib/modules/").Run(); err != nil {
				return "", err
			}
		}
		return rel, nil
	}
	if cfg.KernelMode == "live" {
		return kernelRelease("/mnt", "")
	}
	return installStagedKernel(cfg, stage, "/mnt")
}

func installStagedKernel(cfg Config, stage, root string) (string, error) {
	name := cfg.kernelName()
	archive, err := verifiedArchive(stage, name, cfg.KernelSHA)
	if err != nil {
		return "", err
	}
	cache := filepath.Join(root, "var/cache/fertege")
	if err = os.MkdirAll(cache, 0755); err != nil {
		return "", err
	}
	if err = exec.Command("cp", "--", archive, cache).Run(); err != nil {
		return "", err
	}
	cmd := exec.Command(filepath.Join(root, "usr/bin/fertege"), "--root", root, "-a", "-y", name)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err = cmd.Run(); err != nil {
		return "", err
	}
	return kernelReleasePkg(root, name, cfg.KernelSHA)
}

// The open modules must match both the WCL kernel and the NVIDIA user-space
// libraries and GSP firmware shipped in the base system.
func supportsNVIDIA(pciDir, database string) (bool, error) {
	devices, err := os.ReadDir(pciDir)
	if err != nil {
		return false, err
	}
	ids := make(map[string]bool)
	for _, device := range devices {
		attr := func(name string) string {
			value, _ := os.ReadFile(filepath.Join(pciDir, device.Name(), name))
			return strings.ToLower(strings.TrimSpace(string(value)))
		}
		if attr("vendor") == "0x10de" && strings.HasPrefix(attr("class"), "0x03") {
			ids[attr("device")] = true
		}
	}
	if len(ids) == 0 {
		return false, nil
	}
	data, err := os.ReadFile(database)
	if err != nil {
		return false, err
	}
	var catalog struct {
		Chips []struct {
			DevID        string
			LegacyBranch string
			Features     []string
		}
	}
	if err = json.Unmarshal(data, &catalog); err != nil {
		return false, err
	}
	for _, chip := range catalog.Chips {
		if !ids[strings.ToLower(chip.DevID)] || chip.LegacyBranch != "" {
			continue
		}
		for _, feature := range chip.Features {
			if feature == "kernelopen" {
				return true, nil
			}
		}
	}
	return false, nil
}

func installNVIDIA(root, kernel string) error {
	cmdPkg := exec.Command(filepath.Join(root, "usr/bin/fertege"), "--root", root, "-a", "-y", "wcl-kernel-devel")
	cmdPkg.Stdout, cmdPkg.Stderr = os.Stdout, os.Stderr
	if err := cmdPkg.Run(); err != nil {
		return err
	}
	work, err := os.MkdirTemp(root, ".wcl-nvidia-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	cmd := exec.Command("bash", "-euo", "pipefail", "-c", nvidiaBuild, "make-wcl", root, kernel)
	cmd.Dir = work
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

const nvidiaBuild = `
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
root=$1
kernel=$2
kit="$root/usr/share/wcl/kbuild/$kernel.tar.xz"
version=620.73.04

modules="$root/usr/lib/modules/$kernel/kernel/drivers/video"
url="https://download.nvidia.com/XFree86/Linux-x86_64/$version/NVIDIA-Linux-x86_64-$version.run"
echo "Checking WCL kernel and build files..."
echo "$(cat "$root/usr/share/wcl/kbuild/$kernel.sha256")  $root/boot/vmlinuz-$kernel" | sha256sum -c -
test -s "$kit"
test -f "$root/usr/lib/libGLX_nvidia.so.$version"
echo "Downloading $url"
curl --fail --location --proto '=https' --retry 3 --connect-timeout 20 --speed-limit 1024 --speed-time 90 --progress-bar --output driver.run "$url"
echo 'b5f2e2d5da8435b32539304015b89bf7eb22fe0aec8cd6905b7a6e8a9f9b8f1b  driver.run' | sha256sum -c -
mkdir headers
tar -xJf "$kit" -C headers
test "$(cat headers/include/config/kernel.release)" = "$kernel"
sh driver.run --extract-only --target driver
echo "Building NVIDIA $version for $kernel..."
jobs=$(nproc)
if ((jobs > 6)); then jobs=6; fi
make -C driver/kernel-open -j"$jobs" SYSSRC="$PWD/headers" SYSOUT="$PWD/headers" KERNEL_UNAME="$kernel" modules
files=(nvidia nvidia-modeset nvidia-drm nvidia-uvm nvidia-peermem)
mkdir backup
mkdir -p "$modules"
for name in "${files[@]}"; do
 file="driver/kernel-open/$name.ko"
 test "$(modinfo -F version "$file")" = "$version"
 [[ $(modinfo -F vermagic "$file") == "$kernel "* ]]
 if test -f "$modules/$name.ko"; then cp -p "$modules/$name.ko" backup/; fi
done
rollback() {
 for name in "${files[@]}"; do
  if test -f "backup/$name.ko"; then cp -p "backup/$name.ko" "$modules/$name.ko"; else rm -f "$modules/$name.ko"; fi
 done
 depmod -b "$root" "$kernel"
}
trap rollback EXIT
for name in "${files[@]}"; do
 install -m 0644 "driver/kernel-open/$name.ko" "$modules/$name.ko"
done
depmod -b "$root" "$kernel"
trap - EXIT
echo "Installed NVIDIA $version for $kernel."
`

const nouveauArchive = "/wcl-iso/wcl/zz-nouveau.tar.xz"

func (cfg Config) videoArgs() string {
	switch cfg.Video {
	case "nouveau":
		return "module_blacklist=nvidia,nvidia_modeset,nvidia_drm,nvidia_uvm,nvidia_peermem nouveau.modeset=1"
	case "amd":
		return "module_blacklist=nvidia,nvidia_modeset,nvidia_drm,nvidia_uvm,nvidia_peermem amdgpu.modeset=1"
	default:
		return "module_blacklist=nouveau nvidia-drm.modeset=1 nvidia-drm.fbdev=1"
	}
}

func videoMenu(cfg *Config, dialog bool) error {
	args := []string{"--title", "Graphics driver", "--default-item", cfg.Video, "--menu", "Choose a driver for the installed system:", "15", "75", "4",
		"bundled", "Keep drivers from Live ISO (no driver download)",
		"nvidia", "NVIDIA .run from download.nvidia.com (build modules)",
		"amd", "AMD Radeon - download AMDGPU + firmware from WCL",
		"nouveau", "Nouveau - open NVIDIA driver from ISO (offline)"}
	if dialog {
		choice, code := runDialog(args...)
		if code == 0 {
			cfg.Video = choice
		}
		return nil
	}
	for i := 9; i < len(args); i += 2 {
		fmt.Println(args[i], args[i+1])
	}
	cfg.Video = readLine("Graphics driver", cfg.Video)
	return cfg.checkVideo()
}

func (cfg Config) checkVideo() error {
	switch cfg.Video {
	case "bundled", "nouveau":
		return nil
	case "amd", "nvidia":
		if cfg.KernelMode == "custom" {
			return fmt.Errorf("use a WCL kernel for downloaded GPU modules")
		}
		return nil
	default:
		return fmt.Errorf("unknown graphics driver %q", cfg.Video)
	}
}

func stageVideo(cfg Config, stage string, online bool) error {
	if err := cfg.checkVideo(); err != nil {
		return err
	}
	if cfg.Video == "bundled" {
		return nil
	}
	root := "/"
	if cfg.KernelMode == "wcl" {
		root = stage
	}
	if cfg.Video == "nouveau" {
		if err := exec.Command("xz", "-t", nouveauArchive).Run(); err != nil {
			return fmt.Errorf("Nouveau firmware unavailable on ISO: %w", err)
		}
		if cfg.KernelMode == "custom" {
			if cfg.CustomModules == "" {
				return fmt.Errorf("supply the modules directory for Nouveau")
			}
			files, _ := filepath.Glob(filepath.Join(cfg.CustomModules, "kernel/drivers/gpu/drm/nouveau/nouveau.ko*"))
			if len(files) == 0 {
				return fmt.Errorf("custom kernel lacks Nouveau module")
			}
			return nil
		}
		k, err := kernelReleasePkg(root, cfg.kernelName(), cfg.KernelSHA)
		if err != nil {
			return err
		}
		for _, dir := range []string{"usr/lib", "lib"} {
			files, _ := filepath.Glob(filepath.Join(root, dir, "modules", k, "kernel/drivers/gpu/drm/nouveau/nouveau.ko*"))
			if len(files) > 0 {
				return nil
			}
		}
		return fmt.Errorf("kernel %s lacks Nouveau module", k)
	}
	if !online {
		return fmt.Errorf("%s requires network access", cfg.Video)
	}
	k, err := kernelReleasePkg(root, cfg.kernelName(), cfg.KernelSHA)
	if err != nil {
		return err
	}
	if cfg.Video == "nvidia" {
		ok, e := supportsNVIDIA("/sys/bus/pci/devices", "/usr/share/doc/NVIDIA_GLX-1.0/supported-gpus/supported-gpus.json")
		if e != nil {
			return e
		}
		if !ok {
			return fmt.Errorf("no supported NVIDIA GPU detected; choose Nouveau or bundled")
		}
		return nil
	}
	cmd := exec.Command("fertege", "--root", stage, "-a", "-y", "wcl-amdgpu")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err = cmd.Run(); err != nil {
		return err
	}
	dir := filepath.Join(stage, "usr/share/wcl/amdgpu", k)
	expected, err := os.ReadFile(filepath.Join(dir, "vmlinuz.sha256"))
	if err != nil {
		return fmt.Errorf("no AMDGPU build for %s", k)
	}
	actual, err := exec.Command("sha256sum", filepath.Join(root, "boot/vmlinuz-"+k)).Output()
	if err != nil || len(strings.TrimSpace(string(expected))) != 64 || !strings.HasPrefix(string(actual), strings.TrimSpace(string(expected))+" ") {
		return fmt.Errorf("AMDGPU build does not match %s", k)
	}
	for _, name := range []string{"amdgpu", "amdxcp", "drm_panel_backlight_quirks"} {
		if _, err = os.Stat(filepath.Join(dir, name+".ko")); err != nil {
			return err
		}
	}
	_, err = verifiedArchive(stage, "wcl-amdgpu", "")
	return err
}

func configureVideo(cfg Config, stage, root, k string) error {
	switch cfg.Video {
	case "bundled":
		return nil
	case "nvidia":
		if err := installNVIDIA(root, k); err != nil {
			fmt.Fprintf(os.Stderr, "WARNING: NVIDIA build failed (%v). Check the bundled modules before using X11.\n", err)
		}
		return nil
	case "amd":
		archive, err := verifiedArchive(stage, "wcl-amdgpu", "")
		if err != nil {
			return err
		}
		cache := filepath.Join(root, "var/cache/fertege")
		if err := os.MkdirAll(cache, 0755); err != nil {
			return err
		}
		if err := exec.Command("cp", "--", archive, cache).Run(); err != nil {
			return err
		}
		cmd := exec.Command(filepath.Join(root, "usr/bin/fertege"), "--root", root, "-a", "-y", "wcl-amdgpu")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
		dst := filepath.Join(root, "usr/lib/modules", k, "updates/wcl")
		if err := os.MkdirAll(dst, 0755); err != nil {
			return err
		}
		for _, name := range []string{"amdgpu", "amdxcp", "drm_panel_backlight_quirks"} {
			if err := exec.Command("install", "-m", "644", filepath.Join(root, "usr/share/wcl/amdgpu", k, name+".ko"), dst).Run(); err != nil {
				return err
			}
		}
	case "nouveau":
		if err := exec.Command("tar", "-xJf", nouveauArchive, "-C", root).Run(); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown graphics driver")
	}
	for _, p := range []string{"etc/modprobe.d/nvidia.conf", "etc/X11/xorg.conf.d/10-nvidia.conf"} {
		if err := os.Remove(filepath.Join(root, p)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	conf := "blacklist nvidia\nblacklist nvidia_modeset\nblacklist nvidia_uvm\nblacklist nvidia_drm\nblacklist nvidia_peermem\n"
	if cfg.Video == "nouveau" {
		conf += "options nouveau modeset=1\n"
	}
	if err := os.WriteFile(filepath.Join(root, "etc/modprobe.d/wcl-video.conf"), []byte(conf), 0644); err != nil {
		return err
	}
	return exec.Command("depmod", "-b", root, k).Run()
}

func (cfg Config) wclGPUDriver() string {
	switch cfg.Video {
	case "amd":
		return "amdgpu"
	case "nouveau":
		return "nouveau"
	case "nvidia":
		return "nvidia"
	case "bundled", "":
		return "bundled"
	default:
		return cfg.Video
	}
}

func (cfg Config) wclWM() (wm, compositor string) {
	switch cfg.Desktop {
	case "my-dwm", "dwm":
		return "dwm", "picom"
	case "fluxbox":
		return "fluxbox", "none"
	case "minimal":
		return "none", "none"
	default:
		if cfg.Desktop == "" {
			return "none", "none"
		}
		return cfg.Desktop, "none"
	}
}

func renderWCLConf(cfg Config) string {
	hostname := strings.TrimSpace(cfg.Hostname)
	if hostname == "" {
		hostname = "wcl"
	}
	wm, compositor := cfg.wclWM()
	gpuDriver := cfg.wclGPUDriver()
	refreshRate := strings.TrimSpace(cfg.RefreshRate)
	if refreshRate == "" {
		refreshRate = "auto"
	}
	audio := "alsa"
	editor := "vim"
	for _, m := range strings.Fields(cfg.Metapackages) {
		if m == "audio-bt" {
			audio = "pipewire"
		}
		if m == "dev-tools" {
			editor = "vim"
		}
	}
	swapEnabled := cfg.SwapSize != "" && cfg.SwapSize != "0"
	swappiness := "10"
	if !swapEnabled {
		swappiness = "1"
	}

	return fmt.Sprintf(`# ==============================================================================
# White Cat Linux (WCL) - Global System & Package Manager Configuration
# Path: /etc/wcl.conf
# Generated by: make-wcl %s
# ==============================================================================

[pkg]
# Repository mirrors in priority order (URLs or IPs, comma-separated).
%sproxy =
connect_timeout = 5
timeout = 120
retries = 2
parallel_downloads = 4
verify_sha256 = true
auto_sync = false
sync_ttl = 3600
keep_cache = false
cache_max_mb = 500
custom_repo =
auto_confirm = false
clean_orphans = false
ignore_pkg =
hold_pkg = fertege, wcl-kernel
protected_paths = /etc/wcl.conf
no_extract =
run_doinst = true
run_ldconfig = true
color = auto
progress_style = bar
log_file = /var/log/fertege.log
hooks_dir = /etc/fertege.d/hooks


[system]
hostname = %s
branch = stable
timezone = Europe/Moscow
locale = ru_RU.UTF-8
tty_keymap = ru
editor = %s
shell = /bin/bash
su = sudo
ntp = true
ntp_servers = pool.ntp.org
metapackages = %s
packages =


[network]
dns = 1.1.1.1, 8.8.8.8
ipv6 = false
wifi_backend = wpa_supplicant


[desktop]
# wm: dwm, xfce, kde, gnome, cosmic, wcl-cosmic, fluxbox, none
wm = %s
compositor = %s
xkb_layout = us,ru
xkb_options = grp:alt_shift_toggle
refresh_rate = %s
dpms = false
key_repeat = 300 50
wallpaper = /usr/share/backgrounds/default.png
audio = %s
gpu_driver = %s


[kernel]
version = %s
rootfs = %s
bootloader = %s
cmdline_extra = %s
swappiness = %s
zram = false
zram_size = 8G


[build]
repo_host = 192.168.5.45
repo_dir = /opt/wcl-repo
jobs = auto
cflags = -O2 -march=native -pipe
auto_index = true
`,
		version,
		mirrorSettings(cfg),
		hostname, editor, strings.TrimSpace(cfg.Metapackages),
		wm, compositor, refreshRate, audio, gpuDriver,
		cfg.InstalledRelease, cfg.RootFS, cfg.Bootloader, cfg.videoArgs(), swappiness,
	)
}

func writeWCLConfTo(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(renderWCLConf(cfg)), 0644)
}

func parseWCLConf(path string) (map[string]map[string]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	res := make(map[string]map[string]string)
	sec := ""
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.Contains(line, "]") {
			sec = strings.ToLower(strings.TrimSpace(line[1:strings.IndexByte(line, ']')]))
			if res[sec] == nil {
				res[sec] = make(map[string]string)
			}
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(line[:eq]))
		v := strings.TrimSpace(line[eq+1:])
		if idx := strings.Index(v, " #"); idx >= 0 {
			v = strings.TrimSpace(v[:idx])
		}
		if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
			v = v[1 : len(v)-1]
		}
		target := sec
		if target == "" {
			target = "pkg"
		}
		if res[target] == nil {
			res[target] = make(map[string]string)
		}
		res[target][k] = v
	}
	return res, nil
}

// applyWCLConfToConfig syncs edits made in /etc/wcl.conf back into make-wcl Config
// so both the menu and 'make-wcl install' honor the exact settings in /etc/wcl.conf.
func applyWCLConfToConfig(path string, cfg *Config) error {
	sec, err := parseWCLConf(path)
	if err != nil {
		return err
	}
	if sys := sec["system"]; sys != nil {
		if v := strings.TrimSpace(sys["hostname"]); v != "" {
			cfg.Hostname = v
		}
		if v, ok := sys["metapackages"]; ok {
			cfg.Metapackages = strings.Join(strings.Fields(strings.ReplaceAll(v, ",", " ")), " ")
		}
	}
	if desk := sec["desktop"]; desk != nil {
		if v := strings.ToLower(strings.TrimSpace(desk["wm"])); v != "" {
			switch v {
			case "dwm", "my-dwm":
				cfg.Desktop = "my-dwm"
			case "xfce", "xfce4", "wcl-xfce":
				cfg.Desktop = "xfce"
			case "kde", "plasma", "wcl-kde":
				cfg.Desktop = "kde"
			case "cosmic", "wcl-cosmic":
				cfg.Desktop = v
			case "gnome", "wcl-gnome":
				cfg.Desktop = "gnome"
			case "fluxbox":
				cfg.Desktop = "fluxbox"
			case "none", "minimal":
				cfg.Desktop = "minimal"
			}
		}
		if v := strings.TrimSpace(desk["refresh_rate"]); v != "" {
			cfg.RefreshRate = v
		}
		if v := strings.ToLower(strings.TrimSpace(desk["gpu_driver"])); v != "" {
			switch v {
			case "nvidia":
				cfg.Video = "nvidia"
			case "bundled":
				cfg.Video = "bundled"
			case "amd", "amdgpu":
				cfg.Video = "amd"
			case "nouveau":
				cfg.Video = "nouveau"
			}
		}
	}
	if kern := sec["kernel"]; kern != nil {
		if v := strings.ToLower(strings.TrimSpace(kern["rootfs"])); v == "ext4" || v == "xfs" || v == "btrfs" {
			cfg.RootFS = v
		}
		if v := strings.ToLower(strings.TrimSpace(kern["bootloader"])); v == "grub" || v == "systemd-boot" {
			cfg.Bootloader = v
		}
	}
	return nil
}

// applySystemWCLSettings writes timezone, locale/editor env, X11 keyboard, and sysctl
// from /etc/wcl.conf into the target root.
func applySystemWCLSettings(root string, sec map[string]map[string]string) {
	if sec == nil {
		return
	}
	sys := sec["system"]
	desk := sec["desktop"]
	netw := sec["network"]
	kern := sec["kernel"]

	if tz := strings.TrimSpace(sys["timezone"]); tz != "" {
		target := "/usr/share/zoneinfo/" + tz
		if _, err := os.Stat(filepath.Join(root, target)); err == nil {
			lt := filepath.Join(root, "etc/localtime")
			_ = os.Remove(lt)
			_ = os.Symlink(target, lt)
		}
	}

	loc := strings.TrimSpace(sys["locale"])
	ed := strings.TrimSpace(sys["editor"])
	if loc != "" || ed != "" {
		var envLines []string
		envLines = append(envLines, "# Generated by make-wcl from /etc/wcl.conf")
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
		envPath := filepath.Join(root, "etc/profile.d/wcl-env.sh")
		_ = os.MkdirAll(filepath.Dir(envPath), 0755)
		_ = os.WriteFile(envPath, []byte(strings.Join(envLines, "\n")+"\n"), 0644)
	}

	if xkbLayout := strings.TrimSpace(desk["xkb_layout"]); xkbLayout != "" {
		xkbOpts := strings.TrimSpace(desk["xkb_options"])
		kbLines := []string{
			"# Generated by make-wcl from /etc/wcl.conf",
			`Section "InputClass"`,
			`    Identifier "system-keyboard"`,
			`    MatchIsKeyboard "on"`,
			fmt.Sprintf(`    Option "XkbLayout" "%s"`, xkbLayout),
		}
		if xkbOpts != "" {
			kbLines = append(kbLines, fmt.Sprintf(`    Option "XkbOptions" "%s"`, xkbOpts))
		}
		kbLines = append(kbLines, "EndSection")
		kbPath := filepath.Join(root, "etc/X11/xorg.conf.d/00-keyboard.conf")
		_ = os.MkdirAll(filepath.Dir(kbPath), 0755)
		_ = os.WriteFile(kbPath, []byte(strings.Join(kbLines, "\n")+"\n"), 0644)
	}

	var sysctlLines []string
	if sw := strings.TrimSpace(kern["swappiness"]); sw != "" {
		if _, err := strconv.Atoi(sw); err == nil {
			sysctlLines = append(sysctlLines, "vm.swappiness = "+sw)
		}
	}
	switch strings.ToLower(strings.TrimSpace(netw["ipv6"])) {
	case "false", "0", "no", "off":
		sysctlLines = append(sysctlLines, "net.ipv6.conf.all.disable_ipv6 = 1", "net.ipv6.conf.default.disable_ipv6 = 1")
	case "true", "1", "yes", "on":
		sysctlLines = append(sysctlLines, "net.ipv6.conf.all.disable_ipv6 = 0", "net.ipv6.conf.default.disable_ipv6 = 0")
	}
	if len(sysctlLines) > 0 {
		scPath := filepath.Join(root, "etc/sysctl.d/99-wcl.conf")
		_ = os.MkdirAll(filepath.Dir(scPath), 0755)
		_ = os.WriteFile(scPath, []byte("# Generated by make-wcl from /etc/wcl.conf\n"+strings.Join(sysctlLines, "\n")+"\n"), 0644)
	}
}

func deployWCLConf(root string, cfg Config) error {
	dst := filepath.Join(root, "etc/wcl.conf")
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	if cfg.WCLConfMode == "custom" {
		if data, err := os.ReadFile(wclConfPath); err == nil && len(data) > 0 {
			return os.WriteFile(dst, []byte(mergeMirrors(string(data), cfg)), 0644)
		}
	}
	return os.WriteFile(dst, []byte(renderWCLConf(cfg)), 0644)
}

func openWCLConfInEditor(path string) error {
	var editor string
	for _, cand := range []string{"vim", "onvim", "nvim", "nano", "vi"} {
		if p, err := exec.LookPath(cand); err == nil {
			editor = p
			break
		}
	}
	if editor == "" {
		return fmt.Errorf("no editor found (vim/onvim/nano/vi)")
	}
	cmd := exec.Command(editor, path)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func wclConfMenu(cfg *Config, dialog bool) error {
	defaultItem := "auto"
	if cfg.WCLConfMode == "custom" {
		defaultItem = "vim"
	}
	if dialog {
		choice, code := runDialog(
			"--title", "Global /etc/wcl.conf",
			"--default-item", defaultItem,
			"--menu", "Choose how to prepare /etc/wcl.conf for the installed system:",
			"14", "76", "3",
			"auto", "Auto-generate /etc/wcl.conf from selected make-wcl settings",
			"vim", "Open and edit /etc/wcl.conf in vim (manual)",
			"regen_vim", "Regenerate from current settings, then open in vim",
		)
		if code != 0 {
			return nil
		}
		switch choice {
		case "auto":
			cfg.WCLConfMode = "auto"
			if err := writeWCLConfTo(wclConfPath, *cfg); err != nil {
				return fmt.Errorf("cannot write %s: %w", wclConfPath, err)
			}
			runDialog("--msgbox", "Auto-generated "+wclConfPath+" from current settings.\nDuring 'make-wcl install' it will also be updated with your final choices.", "9", "66")
		case "vim":
			if _, err := os.Stat(wclConfPath); os.IsNotExist(err) {
				if err := writeWCLConfTo(wclConfPath, *cfg); err != nil {
					return fmt.Errorf("cannot create %s: %w", wclConfPath, err)
				}
			}
			if err := openWCLConfInEditor(wclConfPath); err != nil {
				return err
			}
			cfg.WCLConfMode = "custom"
			_ = applyWCLConfToConfig(wclConfPath, cfg)
		case "regen_vim":
			if err := writeWCLConfTo(wclConfPath, *cfg); err != nil {
				return fmt.Errorf("cannot write %s: %w", wclConfPath, err)
			}
			if err := openWCLConfInEditor(wclConfPath); err != nil {
				return err
			}
			cfg.WCLConfMode = "custom"
			_ = applyWCLConfToConfig(wclConfPath, cfg)
		}
		return nil
	}

	fmt.Println("Global /etc/wcl.conf mode:")
	fmt.Println("  auto      - Auto-generate /etc/wcl.conf from selected make-wcl settings")
	fmt.Println("  vim       - Open /etc/wcl.conf in vim (edit manually)")
	fmt.Println("  regen_vim - Regenerate /etc/wcl.conf from settings, then edit in vim")
	choice := readLine("wcl.conf mode (auto/vim/regen_vim)", defaultItem)
	switch choice {
	case "vim":
		if _, err := os.Stat(wclConfPath); os.IsNotExist(err) {
			if err := writeWCLConfTo(wclConfPath, *cfg); err != nil {
				return err
			}
		}
		if err := openWCLConfInEditor(wclConfPath); err != nil {
			return err
		}
		cfg.WCLConfMode = "custom"
		_ = applyWCLConfToConfig(wclConfPath, cfg)
	case "regen_vim":
		if err := writeWCLConfTo(wclConfPath, *cfg); err != nil {
			return err
		}
		if err := openWCLConfInEditor(wclConfPath); err != nil {
			return err
		}
		cfg.WCLConfMode = "custom"
		_ = applyWCLConfToConfig(wclConfPath, cfg)
	default:
		cfg.WCLConfMode = "auto"
		if err := writeWCLConfTo(wclConfPath, *cfg); err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not preview %s: %v\n", wclConfPath, err)
		}
	}
	return nil
}

func cmdInstall(resume bool) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("root privileges required (run as root)")
	}
	cfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("config not found (%s); run 'make-wcl' first", confPath)
	}
	if cfg.WCLConfMode == "custom" {
		_ = applyWCLConfToConfig(wclConfPath, &cfg)
	}
	if _, err := os.Stat(squashPath); err != nil {
		return fmt.Errorf("%s not found; boot from WCL Live ISO", squashPath)
	}
	if !validOrder(cfg.MirrorOrder) {
		if !mirrorMenu(&cfg, hasDialog()) {
			return fmt.Errorf("mirror selection cancelled")
		}
		if err := saveConfig(cfg); err != nil {
			return err
		}
	}
	// Scope overrides to this installer process, including commands run via sh.
	if err := os.Setenv("WCL_PKG_REPO", cfg.mirrorURLs()); err != nil {
		return err
	}
	if err := os.Unsetenv("WCL_PKG_FALLBACK_IP"); err != nil {
		return err
	}
	uefi := isUEFI()
	pRoot, pEfi, pSwap, disk := cfg.RootPart, cfg.EfiPart, cfg.SwapPart, cfg.Disk
	if resume {
		if err := checkResume(cfg, uefi); err != nil {
			return err
		}
		pRoot, pEfi, pSwap = resumeParts(cfg, uefi)
		if cfg.PartMode != "auto" {
			disk = ""
		}
	}
	if cfg.KernelMode == "wcl" && cfg.KernelSHA == "" {
		if err := kernelMenu(&cfg, hasDialog()); err != nil {
			return err
		}
		if cfg.KernelMode == "wcl" && cfg.KernelSHA == "" {
			return fmt.Errorf("kernel selection required")
		}
		if err = saveConfig(cfg); err != nil {
			return err
		}
	}
	if err := cfg.checkVideo(); err != nil {
		return err
	}
	fmt.Println("=== make-wcl install summary ===")
	fmt.Println("  Mirrors    :", cfg.mirrorURLs())
	fmt.Println("  Graphics   :", cfg.Video)
	fmt.Printf("  Mode/Disk  : %s (%s %s)\n", cfg.PartMode, cfg.Disk, pRoot)
	fmt.Printf("  Filesystem : %s (swap=%s)\n", cfg.RootFS, cfg.SwapSize)
	fmt.Printf("  Kernel     : %s\n", cfg.kernelLabel())
	fmt.Printf("  Hostname   : %s (user=%s)\n", cfg.Hostname, cfg.Username)
	fmt.Printf("  Desktop    : %s (refresh=%s)\n", cfg.Desktop, cfg.RefreshRate)
	fmt.Printf("  Metapkgs   : %s\n", cfg.Metapackages)
	fmt.Printf("  Bootloader : %s\n", cfg.Bootloader)
	fmt.Printf("  WCL conf   : %s (%s)\n", cfg.WCLConfMode, wclConfPath)
	prompt := "Type YES to start installation"
	if resume {
		fmt.Printf("Resuming at step 4 on %s (EFI %s). No partitioning or formatting.\n", pRoot, pEfi)
		prompt = "Type YES to resume installation"
	} else if cfg.PartMode == "auto" {
		fmt.Printf("\nWARNING: All data on %s will be erased!\n", cfg.Disk)
	}
	ans := readLine(prompt, "NO")
	if ans != "YES" {
		fmt.Println("Aborted.")
		return nil
	}

	// [1/7] Verify actual repository access, including the configured LAN fallback.
	fmt.Println("\n[1/7] Downloading fertege from the repository...")
	stage, err := os.MkdirTemp("", "make-fertege-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := stageMirrors(stage, cfg); err != nil {
		return err
	}
	fetchErr := fetchManager(stage)
	if fetchErr != nil {
		_ = runStep(`for i in $(ls /sys/class/net 2>/dev/null); do case "$i" in lo|dummy*|ifb*|tun*|tap*) continue;; esac; ip link set "$i" up 2>/dev/null || true; dhcpcd -1 -t 6 "$i" >/dev/null 2>&1 || true; done`)
		fetchErr = fetchManager(stage)
	}
	if fetchErr != nil {
		if _, e := exec.LookPath("connect_wifi.sh"); e == nil && strings.EqualFold(readLine("Repository unreachable. Run connect_wifi.sh? [y/N]", "n"), "y") {
			_ = runStep("connect_wifi.sh")
			fetchErr = fetchManager(stage)
		}
	}
	netOK := fetchErr == nil
	if cfg.KernelMode == "wcl" {
		if fetchErr != nil {
			return fmt.Errorf("cannot fetch selected kernel: %w", fetchErr)
		}
		if err := stageKernel(stage, cfg); err != nil {
			return fmt.Errorf("before partitioning: %w", err)
		}
	}
	if !netOK {
		fmt.Fprintf(os.Stderr, "Cannot download fertege: %v\n", fetchErr)
		if !strings.EqualFold(readLine("Continue offline with the Live ISO copy, skipping online packages? [y/N]", "n"), "y") {
			return fmt.Errorf("stopped before partitioning: %w", fetchErr)
		}
	}
	if err := stageVideo(cfg, stage, netOK); err != nil {
		return fmt.Errorf("graphics before partitioning: %w", err)
	}
	if resume {
		if err := checkResume(cfg, uefi); err != nil {
			return err
		}
		fmt.Println("Verified existing installation. Skipping partitioning, formatting and base extraction.")
		if err := deployManager(stage, "/mnt"); err != nil {
			return err
		}
	} else {
		// [2/7] Partitioning & formatting
		fmt.Println("\n[2/7] Partitioning and formatting...")
		_ = runStep("umount -R /mnt 2>/dev/null || true")

		if cfg.PartMode == "auto" {
			sep := ""
			if strings.Contains(disk, "nvme") || strings.Contains(disk, "mmcblk") {
				sep = "p"
			}
			if uefi {
				if cfg.SwapSize != "0" && cfg.SwapSize != "" {
					if err := runStep(fmt.Sprintf("printf 'label: gpt\nsize=512M, type=C12A7328-F81F-11D2-BA4B-00A0C93EC93B\nsize=%s, type=0657FD6D-A4AB-43C4-84E5-0933C84B4F4F\ntype=0FC63DAF-8483-4772-8E79-3D69D8477DE4\n' | sfdisk %q", cfg.SwapSize, disk)); err != nil {
						return err
					}
					pEfi, pSwap, pRoot = disk+sep+"1", disk+sep+"2", disk+sep+"3"
				} else {
					if err := runStep(fmt.Sprintf("printf 'label: gpt\nsize=512M, type=C12A7328-F81F-11D2-BA4B-00A0C93EC93B\ntype=0FC63DAF-8483-4772-8E79-3D69D8477DE4\n' | sfdisk %q", disk)); err != nil {
						return err
					}
					pEfi, pRoot = disk+sep+"1", disk+sep+"2"
				}
				if err := runStep(fmt.Sprintf("sleep 1 && mkfs.vfat -F32 -n WCL_EFI %q", pEfi)); err != nil {
					return err
				}
			} else {
				if cfg.SwapSize != "0" && cfg.SwapSize != "" {
					if err := runStep(fmt.Sprintf("printf 'label: dos\nsize=%s, type=82\ntype=83, bootable\n' | sfdisk %q", cfg.SwapSize, disk)); err != nil {
						return err
					}
					pSwap, pRoot = disk+sep+"1", disk+sep+"2"
				} else {
					if err := runStep(fmt.Sprintf("printf 'label: dos\ntype=83, bootable\n' | sfdisk %q", disk)); err != nil {
						return err
					}
					pRoot = disk + sep + "1"
				}
				_ = runStep("sleep 1")
			}
		}
		if pSwap != "" {
			if err := runStep(fmt.Sprintf("mkswap -L WCL_SWAP %q", pSwap)); err != nil {
				return err
			}
		}
		switch cfg.RootFS {
		case "xfs":
			if err := runStep(fmt.Sprintf("mkfs.xfs -f -L WCL_ROOT %q", pRoot)); err != nil {
				return err
			}
		case "btrfs":
			if err := runStep(fmt.Sprintf("mkfs.btrfs -f -L WCL_ROOT %q", pRoot)); err != nil {
				return err
			}
		default:
			if err := runStep(fmt.Sprintf("mkfs.ext4 -F -L WCL_ROOT %q", pRoot)); err != nil {
				return err
			}
		}
		if err := runStep(fmt.Sprintf("mount %q /mnt", pRoot)); err != nil {
			return err
		}
		if uefi && pEfi != "" {
			if err := runStep(fmt.Sprintf("mkdir -p /mnt/boot/efi && mount %q /mnt/boot/efi", pEfi)); err != nil {
				return err
			}
		}

		// [3/7] Extract base & install from selected mirrors
		fmt.Println("\n[3/7] Extracting base system and syncing packages from selected mirrors...")
		if err := runStep(fmt.Sprintf("unsquashfs -f -d /mnt %q && (rmdir /mnt/wcl-iso 2>/dev/null || true)", squashPath)); err != nil {
			return err
		}
		// Strip Nix, broken Nix symlinks, and legacy scripts completely from installed system
		_ = runStep(`rm -rf /mnt/nix /mnt/etc/nix /mnt/etc/profile.d/nix.sh /mnt/usr/local/bin/ni /mnt/usr/local/bin/wcl-de /mnt/usr/local/bin/wct-de /mnt/usr/local/bin/wcl-install /mnt/usr/local/bin/fertege /mnt/root/.nix-* 2>/dev/null || true
find /mnt/usr/local/bin -maxdepth 1 -type l -lname '/nix/*' -delete 2>/dev/null || true`)
		_ = runStep("[ -f /etc/resolv.conf ] && cp -L /etc/resolv.conf /mnt/etc/resolv.conf 2>/dev/null || true")
		if netOK {
			fmt.Println("Installing downloaded fertege in the target system...")
			if err := deployManager(stage, "/mnt"); err != nil {
				return fmt.Errorf("install fertege: %w", err)
			}
			if err := deployWCLConf("/mnt", cfg); err != nil {
				return fmt.Errorf("write /mnt/etc/wcl.conf: %w", err)
			}
			if err := runStep(`SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt /mnt/usr/bin/fertege --root /mnt -a -y glibc gcc gcc-g++ binutils make bash coreutils util-linux e2fsprogs iproute2 dhcpcd iw wpa_supplicant dosfstools efibootmgr squashfs-tools mkinitrd cpio dbus elogind sudo curl openssl ca-certificates xz tar gzip zstd zlib grep sed gawk findutils diffutils shadow procps-ng kbd less nano vim grub eudev kmod`); err != nil {
				return fmt.Errorf("installation step failed: %w", err)
			}
		}

	}
	if resume || !netOK {
		if err := deployWCLConf("/mnt", cfg); err != nil {
			return err
		}
	}
	// [4/7] Kernel
	fmt.Println("\n[4/7] Installing kernel...")
	kernel, err := installKernel(cfg, stage)
	if err != nil {
		return fmt.Errorf("kernel installation failed: %w. Keep /mnt mounted and use make-wcl resume after fixing the error", err)
	}
	fmt.Println("Installed kernel", kernel)
	if cfg.WCLConfMode != "custom" {
		cfg.InstalledRelease = kernel
	}
	if err := configureVideo(cfg, stage, "/mnt", kernel); err != nil {
		return fmt.Errorf("graphics: %w", err)
	}
	if err := os.RemoveAll(stage); err != nil {
		return err
	}
	hasInitrd := false
	if (cfg.RootFS == "xfs" || cfg.RootFS == "btrfs") && cfg.KernelMode != "custom" {
		fmt.Printf("Generating initrd for %s root...\n", cfg.RootFS)
		if err := runStep(fmt.Sprintf(`set -e
 mkdir -p /lib/modules/%[1]s
 mount --bind /mnt/lib/modules/%[1]s /lib/modules/%[1]s
 trap 'umount /lib/modules/%[1]s' EXIT
 /sbin/mkinitrd -c -k %[1]s -m %[2]s -f %[2]s -r %[3]q -s /tmp/wcl-initrd-tree -o /mnt/boot/initrd-%[1]s.img
 test -s /mnt/boot/initrd-%[1]s.img`, kernel, cfg.RootFS, pRoot)); err != nil {
			return fmt.Errorf("mkinitrd: %w", err)
		}
		hasInitrd = true
	}

	// [5/7] fstab, hostname, services, users
	fmt.Println("\n[5/7] Configuring fstab, hostname, services, and users...")
	_ = runStep("sed -i 's|agetty -a root --noclear tty1|agetty --noclear tty1|' /mnt/etc/inittab")
	// Generate /mnt/etc/fstab natively via blkid (no external genfstab dependency)
	var fstabLines []string
	fstabLines = append(fstabLines, "# White Cat Linux /etc/fstab")
	if out, err := exec.Command("blkid", "-s", "UUID", "-o", "value", pRoot).Output(); err == nil && strings.TrimSpace(string(out)) != "" {
		fstabLines = append(fstabLines, fmt.Sprintf("UUID=%s\t/\t%s\tdefaults,relatime\t0 1", strings.TrimSpace(string(out)), cfg.RootFS))
	} else {
		fstabLines = append(fstabLines, fmt.Sprintf("%s\t/\t%s\tdefaults,relatime\t0 1", pRoot, cfg.RootFS))
	}
	if uefi && pEfi != "" {
		if out, err := exec.Command("blkid", "-s", "UUID", "-o", "value", pEfi).Output(); err == nil && strings.TrimSpace(string(out)) != "" {
			fstabLines = append(fstabLines, fmt.Sprintf("UUID=%s\t/boot/efi\tvfat\tdefaults,umask=0077\t0 2", strings.TrimSpace(string(out))))
		} else {
			fstabLines = append(fstabLines, fmt.Sprintf("%s\t/boot/efi\tvfat\tdefaults,umask=0077\t0 2", pEfi))
		}
	}
	if pSwap != "" {
		if out, err := exec.Command("blkid", "-s", "UUID", "-o", "value", pSwap).Output(); err == nil && strings.TrimSpace(string(out)) != "" {
			fstabLines = append(fstabLines, fmt.Sprintf("UUID=%s\tnone\tswap\tdefaults\t0 0", strings.TrimSpace(string(out))))
		} else {
			fstabLines = append(fstabLines, fmt.Sprintf("%s\tnone\tswap\tdefaults\t0 0", pSwap))
		}
	}
	fstabLines = append(fstabLines,
		"proc              /proc        proc     nosuid,noexec,nodev   0 0",
		"sysfs             /sys         sysfs    nosuid,noexec,nodev   0 0",
		"devpts            /dev/pts     devpts   gid=5,mode=620        0 0",
		"tmpfs             /run         tmpfs    defaults              0 0",
		"devtmpfs          /dev         devtmpfs mode=0755,nosuid      0 0",
		"tmpfs             /dev/shm     tmpfs    nosuid,nodev          0 0",
		"cgroup2           /sys/fs/cgroup cgroup2 nosuid,noexec,nodev  0 0",
	)
	if err := os.WriteFile("/mnt/etc/fstab", []byte(strings.Join(fstabLines, "\n")+"\n"), 0644); err != nil {
		return fmt.Errorf("installation step failed: %w", err)
	}

	// Global hostname, os-release, issue, and /etc/hosts
	_ = os.WriteFile("/mnt/etc/hostname", []byte(cfg.Hostname+"\n"), 0644)
	_ = os.WriteFile("/mnt/etc/HOSTNAME", []byte(cfg.Hostname+"\n"), 0644)
	_ = os.MkdirAll("/mnt/etc/sysconfig", 0755)
	_ = os.WriteFile("/mnt/etc/sysconfig/network", []byte("HOSTNAME="+cfg.Hostname+"\n"), 0644)
	hostsContent := fmt.Sprintf("127.0.0.1\tlocalhost.localdomain localhost %s\n::1\t\tlocalhost ip6-localhost ip6-loopback %s\n", cfg.Hostname, cfg.Hostname)
	_ = os.WriteFile("/mnt/etc/hosts", []byte(hostsContent), 0644)
	_ = os.WriteFile("/mnt/etc/issue", []byte("White Cat Linux ("+kernel+") \\n \\l\n\n"), 0644)
	_ = os.WriteFile("/mnt/etc/motd", []byte("Welcome to White Cat Linux ("+kernel+")\n"), 0644)
	osRelease := "NAME=\"White Cat Linux\"\nVERSION=\"" + kernel + "\"\nID=wcl\nID_LIKE=lfs\nPRETTY_NAME=\"White Cat Linux (" + kernel + ")\"\nVERSION_ID=\"" + strings.Split(kernel, "-")[0] + "\"\nHOME_URL=\"https://wcl.ptzcats.ru/\"\n"
	_ = os.WriteFile("/mnt/etc/os-release", []byte(osRelease), 0644)
	if err := deployWCLConf("/mnt", cfg); err != nil {
		return fmt.Errorf("write /mnt/etc/wcl.conf: %w", err)
	}
	wclSec, _ := parseWCLConf("/mnt/etc/wcl.conf")
	applySystemWCLSettings("/mnt", wclSec)

	// Remove hardcoded static ifconfig and enable auto-DHCP + dbus + elogind in SysVinit rc3.d
	_ = runStep("rm -f /mnt/etc/sysconfig/ifconfig.* 2>/dev/null || true")
	_ = os.MkdirAll("/mnt/etc/rc.d/init.d", 0755)
	_ = os.MkdirAll("/mnt/etc/rc.d/rc3.d", 0755)
	dbusInit := "#!/bin/sh\ncase \"$1\" in\n  start) [ -x /etc/rc.d/rc.messagebus ] && /etc/rc.d/rc.messagebus start || { mkdir -p /run/dbus; /usr/bin/dbus-uuidgen --ensure; /usr/bin/dbus-daemon --system; } ;;\n  stop)  [ -x /etc/rc.d/rc.messagebus ] && /etc/rc.d/rc.messagebus stop || killall dbus-daemon 2>/dev/null || true ;;\nesac\n"
	elogindInit := "#!/bin/sh\ncase \"$1\" in\n  start) [ -x /etc/rc.d/rc.elogind ] && /etc/rc.d/rc.elogind start ;;\n  stop)  [ -x /etc/rc.d/rc.elogind ] && /etc/rc.d/rc.elogind stop ;;\nesac\n"
	dhcpcdInit := "#!/bin/sh\ncase \"$1\" in\n  start) /sbin/dhcpcd -b 2>/dev/null || /usr/sbin/dhcpcd -b 2>/dev/null || true ;;\n  stop)  /sbin/dhcpcd -x 2>/dev/null || /usr/sbin/dhcpcd -x 2>/dev/null || true ;;\nesac\n"
	_ = os.WriteFile("/mnt/etc/rc.d/init.d/dbus", []byte(dbusInit), 0755)
	_ = os.WriteFile("/mnt/etc/rc.d/init.d/elogind", []byte(elogindInit), 0755)
	_ = os.WriteFile("/mnt/etc/rc.d/init.d/dhcpcd", []byte(dhcpcdInit), 0755)
	_ = os.Remove("/mnt/etc/rc.d/rc3.d/S15dbus")
	_ = os.Symlink("../init.d/dbus", "/mnt/etc/rc.d/rc3.d/S15dbus")
	_ = os.Remove("/mnt/etc/rc.d/rc3.d/S16elogind")
	_ = os.Symlink("../init.d/elogind", "/mnt/etc/rc.d/rc3.d/S16elogind")
	_ = os.Remove("/mnt/etc/rc.d/rc3.d/S25dhcpcd")
	_ = os.Symlink("../init.d/dhcpcd", "/mnt/etc/rc.d/rc3.d/S25dhcpcd")

	// Clean /etc/sudoers (no hardcoded usernames; enable %wheel) and fix /etc/pam.d/sudo + malformed /etc/group lines
	sudoers := "Defaults!/usr/sbin/visudo env_keep += \"SUDO_EDITOR EDITOR VISUAL\"\nDefaults secure_path=\"/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\"\nroot ALL=(ALL:ALL) ALL\n%wheel ALL=(ALL:ALL) ALL\n@includedir /etc/sudoers.d\n"
	_ = os.WriteFile("/mnt/etc/sudoers", []byte(sudoers), 0440)
	_ = os.MkdirAll("/mnt/etc/pam.d", 0755)
	pamSudo := "#%PAM-1.0\nauth      include system-auth\naccount   include system-auth\npassword  include system-auth\nsession   required pam_env.so\nsession   include system-auth\n"
	_ = os.WriteFile("/mnt/etc/pam.d/sudo", []byte(pamSudo), 0644)
	_ = runStep(`grep -q pam_elogind /mnt/etc/pam.d/login 2>/dev/null || printf "\n-session  optional  pam_elogind.so\n" >> /mnt/etc/pam.d/login`)
	_ = runStep(`sed -i -E 's/^([^:]+:[^:]+:[0-9]+),/\1:/; s/^([^:]+:[^:]+:[0-9]+)$/\1:/' /mnt/etc/group 2>/dev/null || true`)

	// Bind virtual filesystems BEFORE user/password setup so chroot tools (useradd/chpasswd/grub) work reliably
	if err := runStep("mount --bind /dev /mnt/dev && (mount --bind /dev/pts /mnt/dev/pts 2>/dev/null || mount -t devpts devpts /mnt/dev/pts 2>/dev/null || true) && mount --bind /proc /mnt/proc && mount --bind /sys /mnt/sys"); err != nil {
		return fmt.Errorf("installation step failed: %w", err)
	}
	if uefi {
		_ = runStep("modprobe efivarfs 2>/dev/null || true; [ -d /sys/firmware/efi/efivars ] && mount --bind /sys/firmware/efi/efivars /mnt/sys/firmware/efi/efivars 2>/dev/null || true")
	}

	const chrootPath = "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	if cfg.RootPass == "" {
		_ = runStep("chroot /mnt env " + chrootPath + " passwd -d root >/dev/null 2>&1 || true")
	} else {
		if err := runStep(fmt.Sprintf("printf 'root:%s\n' | chroot /mnt env %s chpasswd", cfg.RootPass, chrootPath)); err != nil {
			fmt.Fprintf(os.Stderr, "warning: failed to set root password: %v\n", err)
		}
	}
	if cfg.Username != "" {
		fmt.Printf("Creating user %q...\n", cfg.Username)
		_ = runStep("chroot /mnt env " + chrootPath + " sh -c 'groupadd -f wheel; groupadd -f video; groupadd -f audio'")
		userCmd := fmt.Sprintf("chroot /mnt env %s sh -c 'id %q >/dev/null 2>&1 || useradd -m -G wheel,video,audio -s /bin/bash %q || useradd -m -s /bin/bash %q'", chrootPath, cfg.Username, cfg.Username, cfg.Username)
		if err := runStep(userCmd); err != nil {
			return fmt.Errorf("failed to create user %q: %w", cfg.Username, err)
		}
		_ = runStep(fmt.Sprintf("chroot /mnt env %s usermod -aG wheel %q 2>/dev/null || true", chrootPath, cfg.Username))
		if cfg.UserPass != "" {
			if err := runStep(fmt.Sprintf("printf '%s:%s\n' | chroot /mnt env %s chpasswd", cfg.Username, cfg.UserPass, chrootPath)); err != nil {
				return fmt.Errorf("failed to set password for %q: %w", cfg.Username, err)
			}
		} else {
			_ = runStep(fmt.Sprintf("chroot /mnt env %s passwd -d %q >/dev/null 2>&1 || true", chrootPath, cfg.Username))
		}
		_ = runStep(fmt.Sprintf("chroot /mnt env %s id %q", chrootPath, cfg.Username))
	}

	// [6/7] Bootloader
	fmt.Println("\n[6/7] Installing bootloader (" + cfg.Bootloader + ")...")
	partUUIDOut, _ := exec.Command("blkid", "-s", "PARTUUID", "-o", "value", pRoot).Output()
	uuidOut, _ := exec.Command("blkid", "-s", "UUID", "-o", "value", pRoot).Output()
	partUUID := strings.TrimSpace(string(partUUIDOut))
	rootUUID := strings.TrimSpace(string(uuidOut))
	rootArg := pRoot
	if partUUID != "" {
		rootArg = "PARTUUID=" + partUUID
	}
	if cfg.Bootloader == "systemd-boot" && uefi {
		_ = runStep("mkdir -p /mnt/boot/efi/EFI/systemd /mnt/boot/efi/EFI/BOOT /mnt/boot/efi/loader/entries /mnt/boot/efi/wcl")
		if err := exec.Command("cp", "/mnt/boot/vmlinuz-"+kernel, "/mnt/boot/efi/wcl/").Run(); err != nil {
			return err
		}
		initrdLine := ""
		if hasInitrd {
			if err := exec.Command("cp", "/mnt/boot/initrd-"+kernel+".img", "/mnt/boot/efi/wcl/").Run(); err != nil {
				return err
			}
			initrdLine = "initrd /wcl/initrd-" + kernel + ".img\n"
		}
		if err := os.WriteFile("/mnt/boot/efi/loader/loader.conf", []byte("default wcl.conf\ntimeout menu-force\n"), 0644); err != nil {
			return err
		}
		entry := fmt.Sprintf("title White Cat Linux ("+kernel+")\nlinux /wcl/vmlinuz-"+kernel+"\n%soptions root=%s ro rootwait %s\n", initrdLine, rootArg, cfg.videoArgs())
		if err := os.WriteFile("/mnt/boot/efi/loader/entries/wcl.conf", []byte(entry), 0644); err != nil {
			return err
		}
		if err := runStep(`[ -f /usr/lib/systemd/boot/efi/systemd-bootx64.efi ] && cp /usr/lib/systemd/boot/efi/systemd-bootx64.efi /mnt/boot/efi/EFI/systemd/systemd-bootx64.efi && cp /usr/lib/systemd/boot/efi/systemd-bootx64.efi /mnt/boot/efi/EFI/BOOT/BOOTX64.EFI`); err != nil {
			return fmt.Errorf("installation step failed: %w", err)
		}
		if pEfi != "" {
			efiDisk := strings.TrimRight(pEfi, "0123456789")
			efiDisk = strings.TrimSuffix(efiDisk, "p")
			efiPartNum := strings.TrimPrefix(pEfi, efiDisk)
			efiPartNum = strings.TrimPrefix(efiPartNum, "p")
			_ = runStep(fmt.Sprintf("efibootmgr --create --disk %q --part %s --label 'White Cat Linux' --loader '\\EFI\\systemd\\systemd-bootx64.efi' 2>/dev/null || true", efiDisk, efiPartNum))
		}
	} else {
		if err := brandGRUB("/mnt"); err != nil {
			return err
		}
		_ = os.MkdirAll("/mnt/boot/grub", 0755)
		grubInitrd := ""
		if hasInitrd {
			grubInitrd = "\n    initrd /boot/initrd-" + kernel + ".img"
		}
		grubCfg := fmt.Sprintf(`set default="0"
set timeout=-1
insmod part_gpt
insmod part_msdos
insmod ext2
insmod xfs
insmod btrfs
insmod fat
insmod gzio
insmod all_video

menuentry "White Cat Linux (%s)" {
    search --no-floppy --fs-uuid --set=root %s
    echo "Loading White Cat Linux (%s)..."
    linux /boot/vmlinuz-%s root=%s ro rootwait %s%s
}
`, kernel, rootUUID, kernel, kernel, rootArg, cfg.videoArgs(), grubInitrd)
		if err := os.WriteFile("/mnt/boot/grub/grub.cfg", []byte(grubCfg), 0644); err != nil {
			return fmt.Errorf("installation step failed: %w", err)
		}
		if uefi {
			grubDir := "/usr/lib64/grub/x86_64-efi"
			if _, err := os.Stat("/mnt" + grubDir); err != nil {
				grubDir = "/usr/lib/grub/x86_64-efi"
			}
			_ = runStep(fmt.Sprintf("chroot /mnt env PATH=/usr/local/bin:/usr/bin:/usr/sbin:/bin:/sbin grub-install --target=x86_64-efi --directory=%q --efi-directory=/boot/efi --boot-directory=/boot --bootloader-id=WCL --recheck || true", grubDir))
			if err := runStep(fmt.Sprintf("chroot /mnt env PATH=/usr/local/bin:/usr/bin:/usr/sbin:/bin:/sbin grub-install --target=x86_64-efi --directory=%q --efi-directory=/boot/efi --boot-directory=/boot --removable --no-nvram", grubDir)); err != nil {
				return fmt.Errorf("grub-install failed: %w", err)
			}
		} else {
			if disk == "" {
				if err := runStep(fmt.Sprintf("PK=$(lsblk -no pkname %q | head -n1); chroot /mnt env PATH=/usr/local/bin:/usr/bin:/usr/sbin:/bin:/sbin grub-install --target=i386-pc --boot-directory=/boot \"/dev/$PK\"", pRoot)); err != nil {
					return fmt.Errorf("grub-install failed: %w", err)
				}
			} else {
				if err := runStep(fmt.Sprintf("chroot /mnt env PATH=/usr/local/bin:/usr/bin:/usr/sbin:/bin:/sbin grub-install --target=i386-pc --boot-directory=/boot %q", disk)); err != nil {
					return fmt.Errorf("grub-install failed: %w", err)
				}
			}
		}
	}

	// [7/7] Desktop / WM & Metapackages (via fertege)
	fmt.Println("\n[7/7] Installing Desktop / WM (" + cfg.Desktop + ") & Metapackages (" + cfg.Metapackages + ")...")
	hasAudioBT := false
	var metaPkgs []string
	for _, m := range strings.Fields(cfg.Metapackages) {
		switch m {
		case "audio-bt":
			hasAudioBT = true
			metaPkgs = append(metaPkgs, "pipewire", "wireplumber", "pavucontrol", "bluetui", "bluez")
		case "dev-tools":
			metaPkgs = append(metaPkgs, "git", "cmake", "htop", "btop", "fastfetch", "tmux", "vim", "nano")
		case "wifi-date":
			if err := runStep("SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt /mnt/usr/bin/fertege --root /mnt -a -y wcl-wifi wcl-time"); err != nil {
				return fmt.Errorf("Wi-Fi + Date: %w", err)
			}
			for _, path := range []string{"usr/bin/wcl-wifi", "usr/bin/wcl-time", "usr/bin/nmtui", "usr/sbin/NetworkManager", "etc/rc.d/rc3.d/S30wcl-wifi"} {
				if fi, e := os.Stat("/mnt/" + path); e != nil || fi.Mode()&0111 == 0 {
					return fmt.Errorf("Wi-Fi + Date: missing %s", path)
				}
			}
			// NetworkManager owns DHCP on the new installation.
			if dest, e := os.Readlink("/mnt/etc/rc.d/rc3.d/S25dhcpcd"); e == nil && dest == "../init.d/dhcpcd" {
				if err := os.Remove("/mnt/etc/rc.d/rc3.d/S25dhcpcd"); err != nil {
					return err
				}
			}
		case "net-media":
			metaPkgs = append(metaPkgs, "mozilla-firefox", "mpv", "openssh", "rsync", "nmap")
		}
	}
	if extra := strings.TrimSpace(wclSec["system"]["packages"]); extra != "" {
		for _, tok := range strings.Fields(strings.ReplaceAll(extra, ",", " ")) {
			if tok != "" {
				metaPkgs = append(metaPkgs, tok)
			}
		}
	}
	if netOK && len(metaPkgs) > 0 {
		_ = runStep("SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt /mnt/usr/bin/fertege --root /mnt -a -y " + strings.Join(metaPkgs, " ") + " || true")
	}
	if hasAudioBT {
		// Configure BlueZ + WirePlumber for high-quality Bluetooth audio (AAC / SBC-XQ / auto-connect A2DP)
		_ = os.MkdirAll("/mnt/etc/bluetooth", 0755)
		btConf := "[General]\nControllerMode = dual\nFastConnectable = true\nExperimental = true\n\n[Policy]\nAutoEnable = true\nReconnectAttempts = 7\nReconnectIntervals = 1,2,4,8,16,32,64\n"
		_ = os.WriteFile("/mnt/etc/bluetooth/main.conf", []byte(btConf), 0644)

		_ = os.MkdirAll("/mnt/etc/wireplumber/wireplumber.conf.d", 0755)
		wpConf := `monitor.bluez.properties = {
  bluez5.enable-sbc-xq = true
  bluez5.enable-msbc = true
  bluez5.enable-hw-volume = true
  bluez5.codecs = [ aac sbc_xq sbc ]
  bluez5.roles = [ a2dp_sink a2dp_source hfp_hf hfp_ag ]
  bluez5.hfphsp-backend = "native"
}
monitor.bluez.rules = [
  {
    matches = [ { device.name = "~bluez_card.*" } ]
    actions = {
      update-props = {
        bluez5.auto-connect = [ a2dp_sink hfp_hf ]
        bluez5.hw-volume = [ a2dp_sink hfp_hf ]
      }
    }
  }
]
`
		_ = os.WriteFile("/mnt/etc/wireplumber/wireplumber.conf.d/51-bluez-a2dp.conf", []byte(wpConf), 0644)

		btInit := "#!/bin/sh\ncase \"$1\" in\n  start) [ -x /etc/rc.d/rc.bluetooth ] && /etc/rc.d/rc.bluetooth start || { /usr/libexec/bluetooth/bluetoothd --daemon 2>/dev/null || /usr/sbin/bluetoothd --daemon 2>/dev/null || true; } ;;\n  stop)  [ -x /etc/rc.d/rc.bluetooth ] && /etc/rc.d/rc.bluetooth stop || killall bluetoothd 2>/dev/null || true ;;\nesac\n"
		_ = os.WriteFile("/mnt/etc/rc.d/init.d/bluetooth", []byte(btInit), 0755)
		_ = os.Remove("/mnt/etc/rc.d/rc3.d/S17bluetooth")
		_ = os.Symlink("../init.d/bluetooth", "/mnt/etc/rc.d/rc3.d/S17bluetooth")
	}

	if launcher := cosmicLauncher(cfg.Desktop); launcher != "" {
		if cfg.Desktop != "cosmic" && cfg.Desktop != "wcl-cosmic" {
			return fmt.Errorf("invalid COSMIC profile %q", cfg.Desktop)
		}
		if !netOK {
			return fmt.Errorf("%s requires a network connection to install", cfg.Desktop)
		}
		if err := runStep("SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt /mnt/usr/bin/fertege --root /mnt -a -y " + cfg.Desktop); err != nil {
			return fmt.Errorf("install %s: %w", cfg.Desktop, err)
		}
		if err := checkCosmic("/mnt", launcher); err != nil {
			return err
		}
		fmt.Printf("Wayland: run %s from a TTY after login.\n", launcher)
	} else if cfg.Desktop != "minimal" {
		xkbLayout := strings.TrimSpace(wclSec["desktop"]["xkb_layout"])
		if xkbLayout == "" {
			xkbLayout = "us,ru"
		}
		xkbOpts := strings.TrimSpace(wclSec["desktop"]["xkb_options"])
		if xkbOpts == "" {
			xkbOpts = "grp:alt_shift_toggle"
		}
		keyRepeat := strings.TrimSpace(wclSec["desktop"]["key_repeat"])
		if keyRepeat == "" {
			keyRepeat = "300 50"
		}
		wallpaper := strings.TrimSpace(wclSec["desktop"]["wallpaper"])
		if wallpaper == "" {
			wallpaper = "/usr/share/backgrounds/default.png"
		}
		compositor := strings.ToLower(strings.TrimSpace(wclSec["desktop"]["compositor"]))
		dpmsBlock := ""
		if strings.ToLower(strings.TrimSpace(wclSec["desktop"]["dpms"])) == "false" {
			dpmsBlock = "xset s off\nxset s noblank\nxset -dpms 2>/dev/null || true\n"
		}
		rateBlock := ""
		if cfg.RefreshRate != "" && cfg.RefreshRate != "auto" {
			rateBlock = fmt.Sprintf("OUT=$(xrandr --query 2>/dev/null | awk '/ connected/{print $1; exit}')\nMODE=$(xrandr --query 2>/dev/null | awk -v o=\"$OUT\" '$1==o{f=1;next} f && /^   /{print $1; exit}')\n[ -n \"$OUT\" ] && [ -n \"$MODE\" ] && xrandr --output \"$OUT\" --mode \"$MODE\" --rate %s 2>/dev/null || true\n", cfg.RefreshRate)
		}
		sessionInitBlock := "if [ -z \"$XDG_RUNTIME_DIR\" ]; then\n" +
			"  export XDG_RUNTIME_DIR=\"/tmp/xdg-runtime-$(id -u)\"\n" +
			"  mkdir -p \"$XDG_RUNTIME_DIR\"\n" +
			"  chmod 700 \"$XDG_RUNTIME_DIR\"\n" +
			"fi\n" +
			"if [ -z \"$DBUS_SESSION_BUS_ADDRESS\" ] && command -v dbus-launch >/dev/null 2>&1; then\n" +
			"  eval \"$(dbus-launch --sh-syntax --exit-with-session)\"\n" +
			"fi\n"
		audioBlock := ""
		if hasAudioBT || strings.ToLower(strings.TrimSpace(wclSec["desktop"]["audio"])) == "pipewire" {
			audioBlock = "if [ -x /usr/bin/pipewire ]; then\n" +
				"  pipewire &\n" +
				"  sleep 0.6\n" +
				"  [ -x /usr/bin/pipewire-pulse ] && pipewire-pulse &\n" +
				"  [ -x /usr/bin/wireplumber ] && wireplumber &\n" +
				"fi\n"
		}
		picomBlock := ""
		if compositor != "none" {
			picomBlock = "[ -x /usr/bin/picom ] && picom -b --config \"${HOME}/.config/picom/picom.conf\" 2>/dev/null &\n"
		}
		var xinitrcContent string
		switch cfg.Desktop {
		case "my-dwm", "dwm":
			if netOK {
				_ = runStep("SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt /mnt/usr/bin/fertege --root /mnt -a -y my-dwm picom wcl-shot xorg-server xinit xterm xrandr xsetroot setxkbmap xset windowmaker || true")
			}
			xinitrcContent = "#!/bin/sh\n" +
				sessionInitBlock +
				"[ -f \"$HOME/.Xresources\" ] && xrdb -merge \"$HOME/.Xresources\"\n" +
				rateBlock +
				audioBlock +
				fmt.Sprintf("setxkbmap -layout %s -option %s 2>/dev/null || true\n", xkbLayout, xkbOpts) +
				dpmsBlock +
				fmt.Sprintf("xset r rate %s 2>/dev/null || true\n", keyRepeat) +
				"xsetroot -cursor_name left_ptr 2>/dev/null || true\n" +
				fmt.Sprintf("if [ -f %q ]; then\n", wallpaper) +
				fmt.Sprintf("  command -v wmsetbg >/dev/null 2>&1 && wmsetbg -s %q 2>/dev/null || \\\n", wallpaper) +
				fmt.Sprintf("  (command -v display >/dev/null 2>&1 && display -window root %q 2>/dev/null) || true\n", wallpaper) +
				"fi\n" +
				picomBlock +
				"exec /usr/local/bin/dwm\n"
		case "fluxbox":
			if netOK {
				_ = runStep("SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt /mnt/usr/bin/fertege --root /mnt -a -y fluxbox xorg-server xinit xterm xrandr xsetroot setxkbmap windowmaker || true")
			}
			xinitrcContent = "#!/bin/sh\n" +
				sessionInitBlock +
				rateBlock +
				audioBlock +
				fmt.Sprintf("setxkbmap -layout %s -option %s 2>/dev/null || true\n", xkbLayout, xkbOpts) +
				dpmsBlock +
				fmt.Sprintf("[ -f %q ] && command -v wmsetbg >/dev/null 2>&1 && wmsetbg -s %q 2>/dev/null || true\n", wallpaper, wallpaper) +
				"exec startfluxbox\n"
		case "xfce", "xfce4", "wcl-xfce":
			if netOK {
				_ = runStep("SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt /mnt/usr/bin/fertege --root /mnt -a -y wcl-xfce || true")
			}
			xinitrcContent = "#!/bin/sh\n" + sessionInitBlock + rateBlock + audioBlock +
				fmt.Sprintf("setxkbmap -layout %s -option %s 2>/dev/null || true\n", xkbLayout, xkbOpts) +
				dpmsBlock + "exec startxfce4\n"
		case "kde", "plasma", "wcl-kde":
			if netOK {
				_ = runStep("SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt /mnt/usr/bin/fertege --root /mnt -a -y wcl-kde || true")
			}
			xinitrcContent = "#!/bin/sh\n" + sessionInitBlock + rateBlock + audioBlock +
				fmt.Sprintf("setxkbmap -layout %s -option %s 2>/dev/null || true\n", xkbLayout, xkbOpts) +
				dpmsBlock + "exec startplasma-x11\n"
		case "gnome", "wcl-gnome":
			if netOK {
				_ = runStep("SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt /mnt/usr/bin/fertege --root /mnt -a -y wcl-gnome || true")
			}
			xinitrcContent = "#!/bin/sh\nexec wcl-start-gnome\n"
		}
		if xinitrcContent != "" {
			_ = os.WriteFile("/mnt/root/.xinitrc", []byte(xinitrcContent), 0755)
			_ = os.MkdirAll("/mnt/etc/skel", 0755)
			_ = os.WriteFile("/mnt/etc/skel/.xinitrc", []byte(xinitrcContent), 0755)
			_ = os.MkdirAll("/mnt/etc/X11/xinit", 0755)
			_ = os.Remove("/mnt/etc/X11/xinit/xinitrc")
			_ = os.WriteFile("/mnt/etc/X11/xinit/xinitrc", []byte(xinitrcContent), 0755)
			_ = runStep("cp -a /mnt/etc/skel/.config /mnt/root/ 2>/dev/null || true")
			if cfg.Username != "" {
				userHome := filepath.Join("/mnt/home", cfg.Username)
				_ = os.MkdirAll(userHome, 0755)
				_ = os.WriteFile(filepath.Join(userHome, ".xinitrc"), []byte(xinitrcContent), 0755)
				_ = runStep(fmt.Sprintf("cp -a /mnt/etc/skel/.config %q/ 2>/dev/null || true; chroot /mnt env %s chown -R %q:%q /home/%s", userHome, chrootPath, cfg.Username, cfg.Username, cfg.Username))
			}
		}
	}

	if err := runStep("sync && umount -R /mnt"); err != nil {
		return fmt.Errorf("could not unmount /mnt: %w", err)
	}
	fmt.Println("\nInstallation complete! You can reboot now.")
	return nil
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "install", "resume":
			if len(os.Args) != 2 {
				fmt.Fprintln(os.Stderr, "use make-wcl install or make-wcl resume")
				os.Exit(1)
			}
			if err := cmdInstall(os.Args[1] == "resume"); err != nil {
				fmt.Fprintf(os.Stderr, "error: %v\n", err)
				os.Exit(1)
			}
			return
		case "apply":
			if err := cmdApply(os.Args[2:]); err != nil {
				fmt.Fprintf(os.Stderr, "error: %v\n", err)
				os.Exit(1)
			}
			return
		case "edit":
			if err := cmdEdit(os.Args[2:]); err != nil {
				fmt.Fprintf(os.Stderr, "error: %v\n", err)
				os.Exit(1)
			}
			return
		case "--version":
			fmt.Println("make-wcl", version)
			return
		case "-h", "--help", "help":
			fmt.Printf(`make-wcl %s - White Cat Linux installer & system configurator (fertege)
Usage:
  make-wcl                              Open Live ISO configuration menu
  make-wcl install                      Run Live ISO installation (%s + %s)
  make-wcl resume                       Continue at kernel step on already mounted /mnt (no formatting)
  make-wcl edit                         Edit %s in vim and optionally apply
  make-wcl apply [--dry-run] [-y]       Apply %s to the running system
`, version, confPath, wclConfPath, wclConfPath, wclConfPath)
			return
		}
	}
	cfg, err := loadConfig()
	if err != nil {
		cfg = defaultConfig()
	}
	if hasDialog() {
		err = menuDialog(&cfg)
	} else {
		err = menuPlain(&cfg)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	_ = filepath.Clean(confPath)
}
