package git

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// minMajor and minMinor are the oldest git Foreman runs on: 2.44, the first
// to honour GIT_NO_LAZY_FETCH (command), without which a submodule an agent
// made a partial clone could run a command of its choosing on the host.
const minMajor, minMinor = 2, 44

// CheckVersion refuses a git older than 2.44, with how to upgrade it.
// Foreman calls it at start, before any git runs.
func CheckVersion(ctx context.Context) error {
	out, err := exec.CommandContext(ctx, "git", "--version").Output()
	if err != nil {
		return fmt.Errorf("git 2.44 or later is needed, and none was found (%v): install it (on a Mac, brew install git; on Linux, your package manager)", err)
	}
	// "git version 2.39.5 (Apple Git-154)", "git version 2.44.0.windows.1"
	version, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(string(out)), "git version "), " ")
	parts := strings.SplitN(version, ".", 3)
	var major, minor int
	var errMajor, errMinor error
	if len(parts) >= 2 {
		major, errMajor = strconv.Atoi(parts[0])
		minor, errMinor = strconv.Atoi(parts[1])
	}
	if len(parts) < 2 || errMajor != nil || errMinor != nil {
		return fmt.Errorf("git 2.44 or later is needed, and git --version gave an unreadable version (%s)", strings.TrimSpace(string(out)))
	}
	if major > minMajor || major == minMajor && minor >= minMinor {
		return nil
	}
	return fmt.Errorf("git 2.44 or later is needed, and this machine has %s: upgrade it (on a Mac, brew install git and open a new terminal; on Linux, your package manager)", version)
}
