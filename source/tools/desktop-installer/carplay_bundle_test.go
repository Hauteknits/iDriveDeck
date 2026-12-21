package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCarPlayDeckBundleMenus(t *testing.T) {
	base, err := readCarPlayPayload(carPlayBase)
	if err != nil {
		t.Fatal(err)
	}
	original := base["plugin/CarPlayMenu-hud.xml"]
	types := []struct {
		name    string
		archive []byte
		wanted  string
	}{
		{"standard", nil, "HUD effects"},
		{"map", carPlayMapBundle, "Cluster map"},
		{"extended", extendedBundle, "action=\"200\""},
		{"entrynav", carPlayEntryBundle, "Display layout"},
	}
	for _, tc := range types {
		t.Run(tc.name, func(t *testing.T) {
			menu := original
			texts := base["plugin/CarPlayMenu_ALL_Texts.zip"]
			if tc.archive != nil {
				z, err := zip.NewReader(bytes.NewReader(tc.archive), int64(len(tc.archive)))
				if err != nil {
					t.Fatal(err)
				}
				for _, f := range z.File {
					if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, "_Texts.zip") {
						r, err := f.Open()
						if err != nil {
							t.Fatal(err)
						}
						data, err := io.ReadAll(r)
						r.Close()
						if err != nil {
							t.Fatal(err)
						}
						if strings.HasSuffix(f.Name, ".xml") {
							menu = data
						} else {
							texts = data
						}
					}
				}
			}
			if tc.name != "entrynav" {
				menu = carPlayMenuControls(menu)
				texts, err = carPlayMenuTitle(texts)
				if err != nil {
					t.Fatal(err)
				}
				if carPlayRemovedButtons.Match(menu) || !bytes.Contains(menu, []byte(`<button action="9"`)) {
					t.Fatal("unexpected restart or car selection control")
				}
			}
			var doc any
			if err := xml.Unmarshal(menu, &doc); err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(menu, []byte(tc.wanted)) || !bytes.Contains(menu, []byte("CarPlayDeck")) || bytes.Contains(menu, []byte("text=\"About\"")) {
				t.Fatal("unexpected menu")
			}
			z, err := zip.NewReader(bytes.NewReader(texts), int64(len(texts)))
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range z.File {
				r, err := f.Open()
				if err != nil {
					t.Fatal(err)
				}
				data, err := io.ReadAll(r)
				r.Close()
				if err != nil {
					t.Fatal(err)
				}
				if strings.HasSuffix(f.Name, ".txt") && string(carPlayTitle.Find(data)) != "1=CarPlayDeck" {
					t.Fatal(f.Name)
				}
				if tc.name != "entrynav" && strings.HasSuffix(f.Name, ".txt") &&
					string(carPlayRestartTitle.Find(data)) != "6=Restart iDrive" {
					t.Fatal("unexpected restart label", f.Name)
				}

			}
		})
	}
}

func TestCarPlayDeckOnOffRestart(t *testing.T) {
	files, err := readCarPlayPayload(carPlayBase)
	if err != nil {
		t.Fatal(err)
	}
	menu := string(files["plugin/restart.sh"])
	if !strings.Contains(menu, "OnOffDSICommander") || !strings.Contains(menu, "appreset") ||
		strings.Contains(menu, "libcpreboot.so") || strings.Contains(menu, "slay") {
		t.Fatal("CarPlayDeck menu restart does not use OnOff appreset exclusively")
	}
	installer := string(files[carPlayScript])
	_, reset, found := strings.Cut(installer, "restart_unit() {")
	reset, _, ended := strings.Cut(reset, "\n}\n")
	if !found || !ended || !strings.Contains(reset, "restart_idrive") || strings.Contains(reset, "libcpreboot.so") {
		t.Fatal("CarPlayDeck installer restart does not use OnOff appreset exclusively")
	}
}

func TestCarPlayDeckBootRecovery(t *testing.T) {
	files, err := readCarPlayPayload(carPlayBase)
	if err != nil {
		t.Fatal(err)
	}
	script := string(files["plugin/boot.sh"])
	// Only exercise the startup guard. Actual path-manager links are not
	// created in this host fixture.
	guard, _, ok := strings.Cut(script, "# relink <file")
	if !ok {
		t.Fatal("missing boot guard")
	}
	folder := t.TempDir()
	data := filepath.Join(folder, "settings")
	plugin := filepath.Join(folder, "plugin")
	bin := filepath.Join(folder, "bin")
	for _, p := range []string{data, plugin, bin} {
		if err := os.MkdirAll(p, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"CarPlayMenu.manifest", "hud_only"} {
		if err := os.WriteFile(filepath.Join(plugin, p), []byte("1"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "pidin"), []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		cmd := exec.Command("/bin/sh", "-c", guard)
		cmd.Env = append(os.Environ(), "CPM_DIR="+data, "CPM_PLUGIN_DIR="+plugin, "CPM_LOG="+filepath.Join(folder, "boot.log"), "PATH="+bin+":"+os.Getenv("PATH"))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("boot %d: %s %v", i, out, err)
		}
	}
	if _, err := os.Stat(filepath.Join(plugin, "CarPlayMenu.manifest")); !os.IsNotExist(err) {
		t.Fatal("repeated boot did not disable menu", err)
	}
	for _, p := range []string{filepath.Join(data, "safe_mode"), filepath.Join(plugin, "CarPlayMenu.manifest.disabled")} {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(data, "boot_pending")); !os.IsNotExist(err) {
		t.Fatal("boot pending marker retained", err)
	}
	installer := string(files[carPlayScript])
	if strings.Contains(installer, `echo 1 > "$BACKUP/staged-settings/hud_guidance"`) ||
		!strings.Contains(installer, `[ ! -f "$R/carplaymenu/safe_mode" ]`) {
		t.Fatal("CarPlay hook still starts before explicit activation")
	}
}
