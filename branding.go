package main

import (
	"os"
	"path/filepath"
	"strings"
)

func brandGRUB(root string) error {
	dir := filepath.Join(root, "etc/default/grub.d")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "99-wcl.cfg"), []byte("GRUB_DISTRIBUTOR='White Cat Linux'\n"), 0644); err != nil {
		return err
	}
	// Only change the stock label expression. Leave custom generators untouched.
	path := filepath.Join(root, "etc/grub.d/10_linux")
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	orig := "\n  OS=\"$" + "{GRUB_DISTRIBUTOR} GNU/Linux\"\n"
	updated := strings.Replace(string(data), orig, "\n  OS=\"White Cat Linux\"\n", 1)
	if updated == string(data) {
		return nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".wcl-XXXXXX")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(updated)
	if err == nil {
		err = tmp.Chmod(fi.Mode().Perm())
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
