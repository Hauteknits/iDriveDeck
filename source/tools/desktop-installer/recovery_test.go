package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecoveryDisablesOnlyHUDDeck(t *testing.T) {
	folder := t.TempDir()
	bin := filepath.Join(folder, "bin")
	plugins := filepath.Join(folder, "Plugins")
	for _, path := range []string{bin, filepath.Join(plugins, "HUDDeck"), filepath.Join(plugins, "ID6FullBoostDeck")} {
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "uname"), []byte("#!/bin/sh\necho hu-omap\n"), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(plugins, "HUDDeck", "HUDDeck.manifest")
	if err := os.WriteFile(manifest, []byte("original"), 0644); err != nil {
		t.Fatal(err)
	}
	backup := folder + "/HUDDeck-recovery-fixture"
	script := strings.ReplaceAll(recoveryCommand(root+"/HUDDeck-recovery-fixture"), root, folder)
	for i := 0; i < 2; i++ {
		cmd := exec.Command("/bin/sh", "-c", script)
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != "MOVED" {
			t.Fatalf("recovery: %s %v", out, err)
		}
	}
	if _, err := os.Stat(filepath.Join(plugins, "HUDDeck")); !os.IsNotExist(err) {
		t.Fatal("HUDDeck remains visible", err)
	}
	if _, err := os.Stat(filepath.Join(plugins, "ID6FullBoostDeck")); err != nil {
		t.Fatal("other menu changed", err)
	}
	data, err := os.ReadFile(filepath.Join(backup, "HUDDeck.manifest"))
	if err != nil || string(data) != "original" {
		t.Fatal("backup failed", err)
	}
}
