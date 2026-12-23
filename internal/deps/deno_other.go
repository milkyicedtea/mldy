//go:build !linux

package deps

// DenoUpdateNeedsSudo reports whether upgrading deno will invoke a package
// manager with sudo.
func DenoUpdateNeedsSudo() bool {
	return false
}

func updateDeno() error {
	return run("deno", "upgrade")
}
