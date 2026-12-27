package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestManagerBootstrap(t *testing.T) {
	if os.Getenv("WCL_TEST_REPOSITORY") != "1" {
		t.Skip("requires a disposable root and the live repository")
	}
	stage, target := t.TempDir(), t.TempDir()
	if err := fetchManager(stage); err != nil {
		t.Fatal(err)
	}
	if err := deployManager(stage, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(target, "var/lib/fertege/installed/fertege.json")); err != nil {
		t.Fatal(err)
	}
	if checkManager(target) == nil {
		t.Fatal("missing installation record accepted")
	}
}
