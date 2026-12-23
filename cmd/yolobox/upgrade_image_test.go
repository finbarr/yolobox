package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Windows wrapper relies on this mode: replacing the binary here would
// undo what its installer just did.
func TestUpgradeImageOnlyPullsImageAndKeepsBinary(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	script := "#!/bin/sh\necho \"$@\" >> '" + log + "'\n"
	if err := os.WriteFile(filepath.Join(dir, "podman"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	// Any release lookup would fail on this proxy.
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv(upgradeImageOnlyEnv, "1")
	if err := upgradeYolobox(nil); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "pull") || !strings.Contains(string(got), defaultConfig().Image) {
		t.Errorf("runtime was called with %q, want an image pull", got)
	}
}
