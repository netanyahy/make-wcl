package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestResumeParts(t *testing.T) {
	c := defaultConfig()
	c.Disk = "/dev/sda"
	r, e, s := resumeParts(c, true)
	if r != "/dev/sda2" || e != "/dev/sda1" || s != "" {
		t.Fatal(r, e, s)
	}
	c.Disk = "/dev/nvme0n1"
	c.SwapSize = "2G"
	r, e, s = resumeParts(c, true)
	if r != "/dev/nvme0n1p3" || e != "/dev/nvme0n1p1" || s != "/dev/nvme0n1p2" {
		t.Fatal(r, e, s)
	}
	r, e, s = resumeParts(c, false)
	if r != "/dev/nvme0n1p2" || e != "" || s != "/dev/nvme0n1p1" {
		t.Fatal(r, e, s)
	}
	if requireMount(t.TempDir(), "/dev/sda", "ext4") == nil {
		t.Fatal("unmounted target accepted")
	}
}
func TestVerifySelected(t *testing.T) {
	d := t.TempDir()
	name := "wcl-kernel-vanilla"
	data := []byte("kernel")
	hash := fmt.Sprintf("%x", sha256.Sum256(data))
	rec := kernelPackage{Name: name, Filename: name + "-7.4-x86_64-1.txz", SHA256: hash}
	put := func(path string, b []byte) {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0644); err != nil {
			t.Fatal(err)
		}
	}
	j, _ := json.Marshal(rec)
	put(filepath.Join(d, "var/lib/fertege/installed", name+".json"), j)
	path := filepath.Join(d, "var/cache/fertege", rec.Filename)
	put(filepath.Join(filepath.Dir(path), "wcl-kernel-devel-123.txz"), data)
	if _, err := verifiedArchive(d, name, hash); err == nil {
		t.Fatal("missing archive accepted")
	}
	put(path, data)
	if p, err := verifiedArchive(d, name, hash); err != nil || p != path {
		t.Fatal(p, err)
	}
	put(path, []byte("corrupt"))
	if _, err := verifiedArchive(d, name, hash); err == nil {
		t.Fatal("corrupt archive accepted")
	}
}
func TestRepositoryKernel(t *testing.T) {
	if os.Getenv("TEST_WCL_REPO") != "yes" {
		t.Skip()
	}
	for _, name := range []string{"wcl-kernel-vanilla", "wcl-kernel", "wcl-kernel-cachyos"} {
		t.Run(name, func(t *testing.T) {
			stage, target := t.TempDir(), t.TempDir()
			if err := fetchManager(stage); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(filepath.Join(stage, "var/lib/fertege/index.json"))
			if err != nil {
				t.Fatal(err)
			}
			list, err := kernels(b)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range list {
				if p.Name != name {
					continue
				}
				c := defaultConfig()
				c.KernelPkg = name
				c.KernelSHA = p.SHA256
				c.KernelVersion = p.Version
				if err := stageKernel(stage, c); err != nil {
					t.Fatal(err)
				}
				if err := deployManager(stage, target); err != nil {
					t.Fatal(err)
				}
				if err := deployWCLConf(target, c); err != nil {
					t.Fatal(err)
				}
				release, err := installStagedKernel(c, stage, target)
				if err != nil {
					t.Fatal(err)
				}
				t.Log(release)
				return
			}
			t.Fatal("missing kernel")
		})
	}
}
