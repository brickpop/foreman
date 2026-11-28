package podman

import (
	"os"
	"strings"
	"testing"
)

// The image puts /usr/local/share/npm-global/bin, which the agent's user
// owns, first on PATH (images/Containerfile). podman exec looks the command
// up on that PATH, so a bare env or bash runs whatever the agent put there,
// rc files and all. The copied command must name them by absolute path.
func TestTheShellCommandNamesItsProgramsByPath(t *testing.T) {
	image, err := os.ReadFile("../../../images/Containerfile")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(image), "PATH=/usr/local/share/npm-global/bin:") {
		t.Skip("the image no longer puts an agent-writable folder first on PATH")
	}
	command, err := ShellCommand("3fa2c1-tove@ledger", "/home/u/foreman/worktrees/ledger/tove/api")
	if err != nil {
		t.Fatal(err)
	}
	words := strings.Fields(command)
	for i, w := range words {
		if (w == "env" || w == "bash") && (i == 0 || words[i-1] != "-u") {
			t.Errorf("%s runs as %q, found on the agent's PATH: %s", w, w, command)
		}
	}
}
