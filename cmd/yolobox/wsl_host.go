package main

import (
	"os"
	"os/exec"
	goruntime "runtime"
	"strings"
)

const defaultWindowsRundll32 = "/mnt/c/Windows/System32/rundll32.exe"

// wslInteropAvailable reports whether this process can start Windows
// programs. A WSL kernel alone is not enough: a container on a WSL2 kernel
// sees "microsoft" in /proc/version but has no interop.
var wslInteropAvailable = func() bool {
	if goruntime.GOOS != "linux" {
		return false
	}
	if os.Getenv("WSL_INTEROP") != "" {
		return true
	}
	for _, path := range []string{"/proc/sys/fs/binfmt_misc/WSLInterop", "/proc/sys/fs/binfmt_misc/WSLInterop-late"} {
		if _, err := os.Stat(path); err == nil {
			return true
		}
	}
	return false
}

// findWindowsExe locates a Windows program from WSL: on PATH (when the distro
// appends the Windows PATH), then at its default location under /mnt/c.
func findWindowsExe(name, fallback string) string {
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	if _, err := os.Stat(fallback); err == nil {
		return fallback
	}
	return ""
}

// isWindowsDockerStub reports whether a docker found on PATH is the script
// Docker Desktop keeps on the Windows PATH. WSL distros inherit that PATH, but
// in a distro without Docker Desktop integration the script only prints an
// error. With integration, docker is installed inside the distro instead.
func isWindowsDockerStub(path string) bool {
	return strings.HasPrefix(path, "/mnt/") && wslInteropAvailable()
}
