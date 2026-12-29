// SPDX-License-Identifier: BSD-2-Clause
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// IDs are persisted in MIRROR_ORDER. The LAN server is opt-in and follows
// the same priority rules as the public servers, without an implicit retry.
const defaultOrder = "123"

var mirrors = map[byte]struct{ url, region string }{
	'1': {"https://pkg.ptzcats.ru", "RU"},
	'2': {"https://pkg.wclinux.site", "EN"},
	'3': {"https://pkg.wclinux.top", "RU"},
	'4': {"http://192.168.5.45", "LAN / HTTP"},
}

func validOrder(order string) bool {
	for _, id := range "123" {
		if strings.Count(order, string(id)) != 1 {
			return false
		}
	}
	return len(order) == 3 || len(order) == 4 && strings.Contains(order, "4")
}

func (cfg Config) mirrorURLs() string {
	order := cfg.MirrorOrder
	if !validOrder(order) {
		order = defaultOrder
	}
	var urls []string
	for i := range order {
		urls = append(urls, mirrors[order[i]].url)
	}
	return strings.Join(urls, ", ")
}

func (cfg Config) mirrorLabel() string {
	if !validOrder(cfg.MirrorOrder) {
		return "choose first"
	}
	return strings.SplitN(mirrors[cfg.MirrorOrder[0]].url, "://", 2)[1] + " first"
}

func mirrorSettings(cfg Config) string {
	return fmt.Sprintf("mirrors = %s\nfallback_ip =\nallow_insecure_http = %t\n", cfg.mirrorURLs(), strings.Contains(cfg.MirrorOrder, "4"))
}

// Drop old mirror aliases even in repeated [pkg] sections. Preserve unrelated
// settings, comments and other sections of a manually edited configuration.
func mergeMirrors(data string, cfg Config) string {
	if !validOrder(cfg.MirrorOrder) {
		return data
	}
	var out strings.Builder
	pkg, inserted := true, false
	for _, line := range strings.SplitAfter(data, "\n") {
		s := strings.TrimSpace(line)
		if strings.HasPrefix(s, "[") && strings.Contains(s, "]") {
			pkg = strings.EqualFold(strings.TrimSpace(s[1:strings.IndexByte(s, ']')]), "pkg")
			out.WriteString(line)
			if pkg && !inserted {
				if !strings.HasSuffix(line, "\n") {
					out.WriteByte('\n')
				}
				out.WriteString(mirrorSettings(cfg))
				inserted = true
			}
			continue
		}
		if key, _, ok := strings.Cut(s, "="); pkg && ok {
			switch strings.ToLower(strings.TrimSpace(key)) {
			case "mirrors", "mirror", "repo", "fallback_ip", "allow_insecure_http":
				continue
			}
		}
		out.WriteString(line)
	}
	if !inserted {
		out.WriteString("\n[pkg]\n" + mirrorSettings(cfg))
	}
	return out.String()
}

func stageMirrors(dir string, cfg Config) error {
	if !validOrder(cfg.MirrorOrder) {
		return fmt.Errorf("choose Mirrors first")
	}
	if err := os.MkdirAll(filepath.Join(dir, "etc"), 0755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "etc/wcl.conf"), []byte("[pkg]\n"+mirrorSettings(cfg)), 0600)
}

func moveMirror(order string, from, to int) string {
	id := order[from : from+1]
	rest := order[:from] + order[from+1:]
	return rest[:to] + id + rest[to:]
}

func mirrorMenu(cfg *Config, dialog bool) bool {
	order := cfg.MirrorOrder
	if !validOrder(order) {
		order = defaultOrder
	}
	for {
		rows := []string{}
		for i := range order {
			m := mirrors[order[i]]
			rows = append(rows, strconv.Itoa(i+1), fmt.Sprintf("%-22s %s", strings.SplitN(m.url, "://", 2)[1], m.region))
		}
		state := "OFF"
		if strings.Contains(order, "4") {
			state = "ON"
		}
		rows = append(rows, "L", "Direct IP 192.168.5.45 ["+state+"]", "S", "Use this order")
		prompt := "Select a mirror to move it. Priority 1 is tried first.\nDirect IP uses HTTP. Enable only on a trusted LAN."
		var choice string
		if dialog {
			args := []string{"--title", "Mirrors", "--cancel-label", "Back", "--menu", prompt, "16", "68", "6"}
			var code int
			choice, code = runDialog(append(args, rows...)...)
			if code != 0 {
				return false
			}
		} else {
			fmt.Println("=== Mirrors ===")
			fmt.Println(prompt)
			for i := 0; i < len(rows); i += 2 {
				fmt.Printf("  %s  %s\n", rows[i], rows[i+1])
			}
			choice = strings.ToUpper(readLine("Select a row, L, S or Q", "S"))
		}
		switch choice {
		case "Q":
			return false
		case "S":
			cfg.MirrorOrder = order
			return true
		case "L":
			if state == "ON" {
				order = strings.ReplaceAll(order, "4", "")
			} else {
				order += "4"
			}
			continue
		}
		from, err := strconv.Atoi(choice)
		if err != nil || from < 1 || from > len(order) {
			continue
		}
		prompt = "New priority for " + mirrors[order[from-1]].url
		var dest string
		if dialog {
			var code int
			args := []string{"--title", "Mirrors", "--default-item", choice, "--menu", prompt, "13", "66", "4"}
			dest, code = runDialog(append(args, rows[:2*len(order)]...)...)
			if code != 0 {
				continue
			}
		} else {
			dest = readLine(prompt, choice)
		}
		if to, err := strconv.Atoi(dest); err == nil && to >= 1 && to <= len(order) {
			order = moveMirror(order, from-1, to-1)
		}
	}
}

func ensureMirrors(cfg *Config, dialog bool) bool {
	return validOrder(cfg.MirrorOrder) || mirrorMenu(cfg, dialog)
}
