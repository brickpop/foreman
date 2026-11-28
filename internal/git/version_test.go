package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGit puts on PATH a git that only prints version.
func fakeGit(t *testing.T, version string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\necho '" + version + "'\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestCheckVersionRefusesAnOldGit(t *testing.T) {
	for _, v := range []string{"git version 2.39.5 (Apple Git-154)", "git version 2.43.0", "git version 1.99.0"} {
		fakeGit(t, v)
		err := CheckVersion(context.Background())
		if err == nil || !strings.Contains(err.Error(), "git 2.44 or later is needed") || !strings.Contains(err.Error(), "brew install git") {
			t.Errorf("%q: CheckVersion = %v, want a refusal saying how to upgrade", v, err)
		}
	}
}

// An output it can't read says so, rather than telling the reader to upgrade.
func TestCheckVersionSaysWhenItCantRead(t *testing.T) {
	fakeGit(t, "nonsense")
	if err := CheckVersion(context.Background()); err == nil || !strings.Contains(err.Error(), "an unreadable version (nonsense)") || strings.Contains(err.Error(), "upgrade") {
		t.Errorf("CheckVersion = %v, want it to say the version is unreadable", err)
	}
}

func TestCheckVersionTakesGit244AndLater(t *testing.T) {
	for _, v := range []string{"git version 2.44.0", "git version 2.47.3", "git version 2.44.0.windows.1", "git version 3.0.0"} {
		fakeGit(t, v)
		if err := CheckVersion(context.Background()); err != nil {
			t.Errorf("%q: CheckVersion = %v, want nil", v, err)
		}
	}
}

func TestCheckVersionRefusesNoGit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if err := CheckVersion(context.Background()); err == nil || !strings.Contains(err.Error(), "none was found") {
		t.Errorf("CheckVersion = %v, want a refusal", err)
	}
}
