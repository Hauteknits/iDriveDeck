package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Recover the short SSH window during an NBT Evo restart loop. A single
// same-partition rename prevents HUD-Deck from loading at the next start.
func recoveryCommand(backup string) string {
	script := "set -e; live=" + root + "/Plugins/HUDDeck; save=" + backup +
		"; if test -e \"$live\"; then test -d \"$live\"; test ! -L \"$live\"; test ! -e \"$save\"; mv \"$live\" \"$save\"; fi; " +
		"test ! -e \"$live\"; test ! -L \"$live\"; if test -d \"$save\"; then echo MOVED; else echo ABSENT; fi"
	return "case \"$(uname -n)\" in hu-omap) /bin/sh -c '" + script +
		"' ;; hu-jacinto) on -f hu-omap /bin/sh -c '" + script + "' ;; *) exit 1 ;; esac"
}

func recoverHUD(in request) outcome {
	if in.EntryNav || in.Platform == "entry" || in.WiFi {
		return outcome{Message: "For recovery, use wired ENET on NBT Evo."}
	}
	heads := []string{"169.254.199.119", "169.254.199.99"}
	if head := strings.TrimSpace(in.Head); head != "" {
		if _, err := peerIP(head); err != nil {
			return outcome{Message: err.Error()}
		}
		heads = []string{head}
	}
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return outcome{Message: err.Error()}
	}
	backup := root + "/HUDDeck-recovery-" + hex.EncodeToString(nonce[:])
	deadline := time.Now().Add(100 * time.Second)
	for time.Now().Before(deadline) {
		for _, head := range heads {
			target := vehicleInput{Head: head, Local: in.Local, Fingerprint: in.Fingerprint}
			client, socket, observed, err := sshConnectTimeout(target, 750*time.Millisecond, 3*time.Second)
			if observed != "" && observed != in.Fingerprint {
				return outcome{State: "trust", Head: head, Local: in.Local, Fingerprint: observed,
					Gateway: in.Gateway}
			}
			if err != nil {
				continue
			}
			runner := remote{client: client, socket: socket, commandTimeout: 4 * time.Second}
			result, err := runner.run(recoveryCommand(backup), nil, 256)
			client.Close()
			if err == nil {
				switch strings.TrimSpace(string(result)) {
				case "MOVED":
					return outcome{State: "uninstalled", Message: "HUD-Deck moved to " + backup +
						". Let iDrive finish its next restart. Existing vehicle apps and factory CarPlay files were not changed."}
				case "ABSENT":
					return outcome{State: "uninstalled", Message: "HUD-Deck is absent from the active plugin directory. Let iDrive finish restarting."}
				}
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	return outcome{Message: fmt.Sprintf("Recovery did not verify through SSH. Re-enable temporary SSH during startup and retry. If the head is already stable, a prior attempt may have succeeded; backup candidate: %s", backup)}
}
