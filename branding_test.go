package main

import (
	"os"
	"strings"
	"testing"
)

func TestBrand(t *testing.T) {
	r := t.TempDir()
	os.MkdirAll(r+"/etc/grub.d", 0755)
	p := r + "/etc/grub.d/10_linux"
	os.WriteFile(p, []byte("#!/bin/sh\n  OS=\"$"+"{GRUB_DISTRIBUTOR} GNU/Linux\"\n"), 0755)
	for i := 0; i < 2; i++ {
		if e := brandGRUB(r); e != nil {
			t.Fatal(e)
		}
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "OS=\"White Cat Linux\"") {
		t.Fatal(string(b))
	}
	d, _ := os.ReadFile(r + "/etc/default/grub.d/99-wcl.cfg")
	if !strings.Contains(string(d), "White Cat Linux") {
		t.Fatal(string(d))
	}
	pkgs := strings.Join(desiredPackagesFromWCL(map[string]map[string]string{"system": {"metapackages": "wifi-date"}}), " ")
	if !strings.Contains(pkgs, "wcl-time") || !strings.Contains(pkgs, "wcl-wifi") {
		t.Fatal(pkgs)
	}
}
