//go:build podman

package podman

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brickpop/foreman/internal/runner"
)

// The layout agents run in: their sandbox mounted, and each worktree folder
// in it a mount of its own. Inside, the agent writes in its worktree but
// can neither rename the folder nor remove it, so it can't put a symlink in
// its place: Foreman's git, on the host, would follow that symlink anywhere.
func TestAWorktreeMountCantBeSwapped(t *testing.T) {
	r := engine(t)
	image, err := testBuilder(t, r, "").Ensure(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	// Under the home folder: on macOS, the podman machine shares it.
	home, _ := os.UserHomeDir()
	base, err := os.MkdirTemp(home, ".foreman-mount-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	sandbox := filepath.Join(base, "worktrees", "ledger", "mara")
	worktree := filepath.Join(sandbox, "api")
	if err := os.MkdirAll(worktree, 0o755); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf(`cd %s
echo hi > api/file && echo write-ok
mv api moved 2>/dev/null && echo RENAMED || echo rename-refused
rm -rf api 2>/dev/null; [ -d api ] && echo still-there || echo GONE
echo END`, sandbox)
	p := start(t, r, runner.Spec{
		Image: image, Command: sh(script), Dir: sandbox, Env: []string{"HOME=/tmp"},
		Mounts: []runner.Mount{{Source: sandbox, Target: sandbox}, {Source: worktree, Target: worktree}},
	})
	out := collect(p)
	out.waitFor(t, "END")
	out.mu.Lock()
	got := out.buf.String()
	out.mu.Unlock()
	for _, want := range []string{"write-ok", "rename-refused", "still-there"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	if info, err := os.Lstat(worktree); err != nil || !info.IsDir() {
		t.Errorf("the worktree folder on the host: %v", err)
	}
}
