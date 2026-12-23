package main

import (
	"os"
	"path/filepath"
	"testing"
)

func setWSLInterop(t *testing.T, available bool) {
	t.Helper()
	saved := wslInteropAvailable
	wslInteropAvailable = func() bool { return available }
	t.Cleanup(func() { wslInteropAvailable = saved })
}

func TestIsWindowsDockerStub(t *testing.T) {
	stub := "/mnt/c/Program Files/Docker/Docker/resources/bin/docker"
	setWSLInterop(t, true)
	if !isWindowsDockerStub(stub) {
		t.Error("docker on the Windows PATH should be skipped inside WSL")
	}
	if isWindowsDockerStub("/usr/bin/docker") {
		t.Error("docker installed in the distro must be used")
	}
	setWSLInterop(t, false)
	if isWindowsDockerStub(stub) {
		t.Error("/mnt has no special meaning outside WSL")
	}
}

func TestFindWindowsExe(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	exe := filepath.Join(dir, "tool.exe")
	fallback := filepath.Join(t.TempDir(), "tool.exe")
	if got := findWindowsExe("tool.exe", fallback); got != "" {
		t.Errorf("found %q, want nothing", got)
	}
	for _, path := range []string{fallback, exe} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := findWindowsExe("tool.exe", fallback); got != path {
			t.Errorf("found %q, want %q", got, path)
		}
	}
}
