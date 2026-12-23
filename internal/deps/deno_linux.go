//go:build linux

package deps

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// denoPackage describes how the installed deno binary is managed.
type denoPackage struct {
	owner   string
	sudo    bool
	blocker string
}

// DenoUpdateNeedsSudo reports whether upgrading deno will invoke the Linux
// package manager with sudo.
func DenoUpdateNeedsSudo() bool {
	return detectDenoPackage().sudo
}

func updateDeno() error {
	info := detectDenoPackage()
	if info.blocker != "" {
		return errors.New(info.blocker)
	}
	if info.owner == "" {
		return run("deno", "upgrade")
	}
	return upgradeDistroPackage(info.owner)
}

func detectDenoPackage() denoPackage {
	path, err := exec.LookPath("deno")
	if err != nil {
		return denoPackage{}
	}
	paths := denoQueryPaths(path)
	for _, p := range paths {
		if strings.HasPrefix(p, "/nix/store/") {
			return denoPackage{blocker: "deno is provided by Nix; update it through your Nix configuration"}
		}
	}
	id, idLike, err := detectLinuxDistro()
	if err != nil {
		return denoPackage{}
	}
	switch {
	case id == "nixos" || strings.Contains(idLike, "nixos"):
		return denoPackage{blocker: "deno is provided by Nix; update it through your Nix configuration"}
	case id == "arch" || strings.Contains(idLike, "arch"):
		owner := queryPackageOwner(paths, func(p string) (string, bool) {
			out, ok := probeOutput("pacman", "-Qqo", p)
			if !ok {
				return "", false
			}
			return firstLine(out), true
		})
		if owner == "" {
			return denoPackage{}
		}
		if _, ok := probeOutput("pacman", "-Si", owner); !ok {
			return denoPackage{
				owner:   owner,
				blocker: fmt.Sprintf("deno is provided by the non-repository package %q; update it with your AUR helper or manually", owner),
			}
		}
		return denoPackage{owner: owner, sudo: true}
	case id == "debian" || id == "ubuntu" || strings.Contains(idLike, "debian"):
		owner := queryPackageOwner(paths, dpkgOwner)
		return denoPackage{owner: owner, sudo: owner != ""}
	case id == "fedora" || strings.Contains(idLike, "rhel") ||
		strings.Contains(idLike, "fedora") || strings.Contains(idLike, "centos") ||
		id == "opensuse" || strings.Contains(idLike, "suse") || strings.Contains(idLike, "opensuse"):
		owner := queryPackageOwner(paths, rpmOwner)
		return denoPackage{owner: owner, sudo: owner != ""}
	case id == "alpine":
		owner := queryPackageOwner(paths, apkOwner)
		return denoPackage{owner: owner, sudo: owner != ""}
	default:
		return denoPackage{}
	}
}

func denoQueryPaths(path string) []string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	paths := []string{path}
	if resolved, err := filepath.EvalSymlinks(path); err == nil && resolved != path {
		paths = append(paths, resolved)
	}
	return paths
}

func queryPackageOwner(paths []string, query func(string) (string, bool)) string {
	for _, p := range paths {
		if owner, ok := query(p); ok && owner != "" {
			return owner
		}
	}
	return ""
}

func probeOutput(name string, args ...string) (string, bool) {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func dpkgOwner(path string) (string, bool) {
	out, ok := probeOutput("dpkg-query", "-S", path)
	if !ok {
		return "", false
	}
	line := firstLine(out)
	if i := strings.IndexByte(line, ':'); i > 0 {
		return strings.TrimSpace(line[:i]), true
	}
	return "", false
}

func rpmOwner(path string) (string, bool) {
	out, ok := probeOutput("rpm", "-qf", "--qf", "%{NAME}", path)
	if !ok {
		return "", false
	}
	owner := firstLine(out)
	if owner == "" || strings.Contains(owner, "not owned") {
		return "", false
	}
	return owner, true
}

func apkOwner(path string) (string, bool) {
	out, ok := probeOutput("apk", "info", "-W", path)
	if !ok {
		return "", false
	}
	pkg := firstLine(out)
	const marker = " is owned by "
	if i := strings.Index(pkg, marker); i >= 0 {
		pkg = pkg[i+len(marker):]
	}
	// Strip the trailing -<version>-r<rel> suffix.
	if i := strings.LastIndexByte(pkg, '-'); i > 0 {
		pkg = pkg[:i]
	}
	if i := strings.LastIndexByte(pkg, '-'); i > 0 {
		pkg = pkg[:i]
	}
	pkg = strings.TrimSpace(pkg)
	return pkg, pkg != ""
}
