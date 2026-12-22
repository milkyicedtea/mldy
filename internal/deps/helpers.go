package deps

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	rt "runtime"
	"strings"
)

// out is where install/update output and guides are written. The GUI service
// points this at a streaming writer; CLI usage keeps os.Stdout.
var out io.Writer = os.Stdout

var sudoPassword string

func SetSudoPassword(pw string) {
	sudoPassword = pw
}

func NeedsSudo() bool {
	return rt.GOOS == "linux" && os.Geteuid() != 0
}

func sudoPrefix() []string {
	if !NeedsSudo() {
		return nil
	}
	if sudoPassword != "" {
		return []string{"sudo", "-S", "-k", "-p", ""}
	}
	return []string{"sudo"}
}

// SetOutput redirects all informational output from the deps package.
func SetOutput(w io.Writer) {
	if w == nil {
		out = io.Discard
		return
	}
	out = w
}

func Output() io.Writer { return out }

func printf(format string, args ...any) {
	fmt.Fprintf(out, format, args...)
}

// tailBuffer keeps the last bytes of a command's output for error reporting
// while still streaming everything to out.
type tailBuffer struct {
	buf []byte
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.buf = append(b.buf, p...)
	const max = 4096
	if len(b.buf) > max {
		b.buf = b.buf[len(b.buf)-max:]
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	return strings.TrimSpace(string(b.buf))
}

func run(cmd string, args ...string) error {
	c := exec.Command(cmd, args...)
	HideConsole(c)
	if cmd == "sudo" && sudoPassword != "" {
		c.Stdin = strings.NewReader(sudoPassword + "\n")
	}
	tail := &tailBuffer{}
	w := io.MultiWriter(out, tail)
	c.Stdout = w
	c.Stderr = w
	if err := c.Run(); err != nil {
		if msg := tail.String(); msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	return nil
}
