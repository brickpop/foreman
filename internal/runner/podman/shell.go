package podman

import (
	"errors"
	"fmt"
	"strings"
)

// ErrUnquotable: a part of the shell command can't be quoted safely in every
// shell (see quote).
var ErrUnquotable = errors.New("podman: can't quote that safely")

// shellUser is imageUser by uid and gid, so podman exec looks no name up in
// the container's /etc/passwd (podman edits it, the agent may too).
const shellUser = "1000:1000"

// shell is what the copied command runs in the container, the one place to
// change it. By absolute path: the container's PATH puts folders the agent
// writes (npm-global, go/bin, .bun/bin) before /usr/bin, so a bare "bash"
// could be one the agent planted; /usr/bin and /bin are the image's,
// root-owned. Nothing the agent wrote in its home is read: HOME names a
// folder that doesn't exist, so no dotfile is found there (~/.inputrc could
// bind a key to type a command, ~/.terminfo send the terminal escape
// sequences, ~/.gitconfig run a command; no history is read or written),
// and bash reads no rc file or profile either. env -u drops the agent's team-tool
// link, so nothing typed there calls team tools as the agent by accident;
// it is not a boundary (the shell can still read the agent's environment
// from /proc).
var shell = []string{"/usr/bin/env", "-u", "FOREMAN_AGENT_TOKEN", "-u", "FOREMAN_AGENT_URL",
	"HOME=/nonexistent", "/bin/bash", "--norc", "--noprofile"}

// ShellCommand is the command the CEO pastes into their own terminal for a
// shell in a running agent's container, in dir (the same path in the
// container as on the host), as the agent's user. name is the process name
// its runner.Spec started with: the container is named from it as Start
// names it (containerName). Foreman never runs it. With
// FOREMAN_PODMAN_SOCKET set it names that socket, so the CEO's podman reaches
// the same service Foreman uses. Every part is single-quoted when it needs to
// be; a part holding a quote, a backslash, a newline or a control character
// is refused (ErrUnquotable) rather than escaped.
func ShellCommand(name, dir string) (string, error) {
	args := []string{"podman"}
	if s := socketOverride(); s != "" {
		args = append(args, "--url", "unix://"+s)
	}
	args = append(args, "exec", "-it", "--user", shellUser, "-w", dir, containerName(name))
	args = append(args, shell...)
	quoted := make([]string, len(args))
	for i, a := range args {
		q, err := quote(a)
		if err != nil {
			return "", err
		}
		quoted[i] = q
	}
	return strings.Join(quoted, " "), nil
}

// quote is s for a shell: as it is when every byte is plainly safe, else in
// single quotes. A quote, a backslash or a control character (a newline
// included) is refused: single quotes can't hold a quote, and fish reads a
// backslash inside them, so refusing is the one rule that holds in every
// shell.
func quote(s string) (string, error) {
	if s == "" {
		return "''", nil
	}
	plain := true
	for _, r := range s {
		switch {
		case r == '\'' || r == '\\' || r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0):
			return "", fmt.Errorf("%w: %q", ErrUnquotable, s)
		case !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:=", r)):
			plain = false
		}
	}
	if plain {
		return s, nil
	}
	return "'" + s + "'", nil
}
