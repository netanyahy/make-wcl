package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Only the disposable staging root keeps downloads. Never alter the Live
// system or installed system's cache policy.
func retainDownloads(stage string) error {
	path := filepath.Join(stage, "etc/wcl.conf")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.WriteString("\n[pkg]\nkeep_cache = true\ncache_max_mb = 0\nverify_sha256 = true\nauto_sync = false\n")
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func (cfg Config) kernelName() string {
	if cfg.KernelPkg == "" {
		return "wcl-kernel"
	}
	return cfg.KernelPkg
}

func verifiedArchive(stage, name, expected string) (string, error) {
	if !validRelease.MatchString(name) {
		return "", fmt.Errorf("invalid package name %q", name)
	}
	var rec kernelPackage
	data, err := os.ReadFile(filepath.Join(stage, "var/lib/fertege/installed", name+".json"))
	if err != nil {
		return "", err
	}
	if err = json.Unmarshal(data, &rec); err != nil {
		return "", err
	}
	if rec.Name != name || rec.Filename != filepath.Base(rec.Filename) || !strings.HasPrefix(rec.Filename, name+"-") || !strings.HasSuffix(rec.Filename, ".txz") || len(rec.SHA256) != 64 || (expected != "" && rec.SHA256 != expected) {
		return "", fmt.Errorf("unexpected package record for %s", name)
	}
	path := filepath.Join(stage, "var/cache/fertege", rec.Filename)
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("staged archive for %s unavailable: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("not a regular archive: %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != rec.SHA256 {
		return "", fmt.Errorf("SHA256 mismatch for %s", path)
	}
	return path, nil
}

func resumeParts(c Config, efi bool) (root, esp, swap string) {
	if c.PartMode != "auto" {
		return c.RootPart, c.EfiPart, c.SwapPart
	}
	base := c.Disk
	if strings.Contains(base, "nvme") || strings.Contains(base, "mmcblk") {
		base += "p"
	}
	n := 1
	if efi {
		esp = base + "1"
		n++
	}
	if c.SwapSize != "" && c.SwapSize != "0" {
		swap = fmt.Sprint(base, n)
		n++
	}
	return fmt.Sprint(base, n), esp, swap
}

func requireMount(path, dev, fs string) error {
	if !strings.HasPrefix(dev, "/dev/") {
		return fmt.Errorf("invalid device for %s", path)
	}
	out, err := exec.Command("findmnt", "-rn", "-M", path, "-o", "SOURCE,FSTYPE,OPTIONS").Output()
	fields := strings.Fields(string(out))
	if err != nil || len(fields) != 3 || fields[1] != fs || !strings.Contains(","+fields[2]+",", ",rw,") {
		return fmt.Errorf("expected %s mounted read-write at %s (%s)", dev, path, fs)
	}
	src, _, _ := strings.Cut(fields[0], "[")
	a, e := os.Stat(src)
	b, e2 := os.Stat(dev)
	if e != nil || e2 != nil || b.Mode()&os.ModeDevice == 0 || b.Mode()&os.ModeCharDevice != 0 || !os.SameFile(a, b) {
		return fmt.Errorf("%s mounted from %s, expected %s", path, src, dev)
	}
	return nil
}

func checkResume(c Config, efi bool) error {
	if c.KernelMode != "wcl" || len(c.KernelSHA) != 64 || c.KernelVersion == "" {
		return fmt.Errorf("resume requires a saved repository kernel selection")
	}
	root, esp, swap := resumeParts(c, efi)
	if err := requireMount("/mnt", root, c.RootFS); err != nil {
		return err
	}
	if efi {
		if err := requireMount("/mnt/boot/efi", esp, "vfat"); err != nil {
			return err
		}
	}
	if swap != "" {
		out, err := exec.Command("blkid", "-s", "TYPE", "-o", "value", swap).Output()
		if err != nil || strings.TrimSpace(string(out)) != "swap" {
			return fmt.Errorf("expected swap on %s", swap)
		}
	}
	label, err := exec.Command("blkid", "-s", "LABEL", "-o", "value", root).Output()
	if err != nil || strings.TrimSpace(string(label)) != "WCL_ROOT" {
		return fmt.Errorf("expected WCL_ROOT on %s", root)
	}
	data, err := os.ReadFile("/mnt/etc/fstab")
	if err != nil || strings.Contains(string(data), "# White Cat Linux /etc/fstab") {
		return fmt.Errorf("target missing or already configured; resume only works after step 3 and before step 5")
	}
	for _, p := range []string{"etc/wcl.conf", "etc/inittab", "usr/bin/bash", "var/lib/fertege/installed/grub.json", "var/lib/fertege/index.json"} {
		if _, err := os.Stat(filepath.Join("/mnt", p)); err != nil {
			return fmt.Errorf("incomplete step 3: %w", err)
		}
	}
	return checkManager("/mnt")
}
