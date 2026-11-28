package desktop

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Only macOS's open, or xdg-open on a Linux with a display, can open a
// folder; anywhere else (a headless Linux, a container, a missing program,
// another OS) there is no opener, so the UI shows no Open button.
func TestDetect(t *testing.T) {
	found := func(name string) (string, error) { return "/usr/bin/" + name, nil }
	missing := func(string) (string, error) { return "", errors.New("not found") }
	env := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }
	for _, tc := range []struct {
		name, goos string
		env        map[string]string
		lookPath   func(string) (string, error)
		want       string
	}{
		{"macOS", "darwin", nil, found, "/usr/bin/open"},
		{"macOS without open", "darwin", nil, missing, ""},
		{"Linux on X11", "linux", map[string]string{"DISPLAY": ":0"}, found, "/usr/bin/xdg-open"},
		{"Linux on Wayland", "linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, found, "/usr/bin/xdg-open"},
		{"Linux without a display", "linux", nil, found, ""},
		{"Linux without xdg-open", "linux", map[string]string{"DISPLAY": ":0"}, missing, ""},
		{"Windows", "windows", map[string]string{"DISPLAY": ":0"}, found, ""},
	} {
		o := detect(tc.goos, env(tc.env), tc.lookPath)
		if o.program != tc.want || o.CanOpen() != (tc.want != "") {
			t.Errorf("%s: program %q, want %q", tc.name, o.program, tc.want)
		}
	}
}

// A program inside Foreman's folders, where agents write, is never taken,
// nor one that links into them, even first on the PATH: the next one is.
func TestDetectSkipsProgramsInForemansFolders(t *testing.T) {
	foreman := t.TempDir()
	system := t.TempDir()
	write := func(path string) {
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	planted := filepath.Join(foreman, "worktrees", "ledger", "tove")
	if err := os.MkdirAll(planted, 0o755); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(planted, "gnome-terminal"))
	write(filepath.Join(system, "konsole"))
	// A link outside, to a program inside.
	linked := t.TempDir()
	if err := os.Symlink(filepath.Join(planted, "gnome-terminal"), filepath.Join(linked, "gnome-terminal")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", linked+string(os.PathListSeparator)+planted+string(os.PathListSeparator)+system)
	display := func(k string) string { return map[string]string{"DISPLAY": ":0"}[k] }
	o := detect("linux", display, outside(exec.LookPath, []string{foreman}))
	if want := filepath.Join(system, "konsole"); len(o.terminal) == 0 || o.terminal[0] != want {
		t.Errorf("terminal %v, want %s", o.terminal, want)
	}
}

// The terminal: Terminal on macOS; on Linux with a display, the first of
// the known terminals on the PATH. Its whole command line is fixed: the
// program, its own working-directory option, and the folder, one absolute
// argument; nothing that runs a command. None found, or no display, or
// another system: no terminal, so the UI shows no Terminal button.
func TestTerminalCommandLines(t *testing.T) {
	only := func(names ...string) func(string) (string, error) {
		return func(name string) (string, error) {
			if slices.Contains(names, name) {
				return "/usr/bin/" + name, nil
			}
			return "", errors.New("not found")
		}
	}
	display := func(k string) string { return map[string]string{"WAYLAND_DISPLAY": "wayland-0"}[k] }
	none := func(string) string { return "" }
	const dir = "/home/ceo/foreman/worktrees/ledger/tove/my site"
	for _, tc := range []struct {
		name, goos string
		getenv     func(string) string
		lookPath   func(string) (string, error)
		want       []string
	}{
		{"macOS", "darwin", none, only("open"), []string{"/usr/bin/open", "-a", "Terminal", dir}},
		{"gnome-terminal", "linux", display, only("gnome-terminal"), []string{"/usr/bin/gnome-terminal", "--working-directory=" + dir}},
		{"konsole", "linux", display, only("konsole"), []string{"/usr/bin/konsole", "--workdir", dir}},
		{"xfce4-terminal", "linux", display, only("xfce4-terminal"), []string{"/usr/bin/xfce4-terminal", "--working-directory=" + dir}},
		{"kitty", "linux", display, only("kitty"), []string{"/usr/bin/kitty", "--directory", dir}},
		{"alacritty", "linux", display, only("alacritty"), []string{"/usr/bin/alacritty", "--working-directory", dir}},
		{"wezterm", "linux", display, only("wezterm"), []string{"/usr/bin/wezterm", "start", "--cwd", dir}},
		{"foot", "linux", display, only("foot"), []string{"/usr/bin/foot", "--working-directory=" + dir}},
		{"tilix", "linux", display, only("tilix"), []string{"/usr/bin/tilix", "--working-directory=" + dir}},
		{"terminator", "linux", display, only("terminator"), []string{"/usr/bin/terminator", "--working-directory=" + dir}},
		{"xterm", "linux", display, only("xterm"), []string{"/usr/bin/xterm"}},
		{"in the list's order", "linux", display, only("xterm", "kitty", "konsole"), []string{"/usr/bin/konsole", "--workdir", dir}},
		// The system's default, first; it starts in the folder, as xterm.
		{"x-terminal-emulator first", "linux", display, only("xdg-open", "x-terminal-emulator", "gnome-terminal"), []string{"/usr/bin/x-terminal-emulator"}},
		{"none found", "linux", display, only("xdg-open"), nil},
		{"no display", "linux", none, only("gnome-terminal"), nil},
		{"Windows", "windows", display, only("wt"), nil},
	} {
		o := detect(tc.goos, tc.getenv, tc.lookPath)
		var got []string
		if o.CanTerminal() {
			got = o.terminalArgs(dir)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: command line %q, want %q", tc.name, got, tc.want)
		}
	}
}

// No terminal on the list is given an option that runs a command, and each
// takes the folder in place of {path} or, x-terminal-emulator and xterm,
// starts in it.
func TestNoTerminalRunsACommand(t *testing.T) {
	runs := []string{"-e", "-x", "--command", "--hold", "-c", "--", "--exec", "-cmd", "--execute"}
	for _, t0 := range append([][]string{macTerminal}, linuxTerminals...) {
		for _, a := range t0[1:] {
			flag, _, _ := strings.Cut(a, "=")
			if slices.Contains(runs, flag) {
				t.Errorf("%s gets %q", t0[0], a)
			}
		}
		if !slices.ContainsFunc(t0, func(a string) bool { return strings.Contains(a, pathMark) }) && t0[0] != "xterm" && t0[0] != "x-terminal-emulator" {
			t.Errorf("%s isn't given the folder", t0[0])
		}
	}
}

// recorder is a program that writes the arguments it got to a file, one per
// line.
func recorder(t *testing.T) (program, got string) {
	t.Helper()
	dir := t.TempDir()
	got = filepath.Join(dir, "args")
	program = filepath.Join(dir, "program")
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done > '" + got + "'\n"
	if err := os.WriteFile(program, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return program, got
}

// fakeOpener is an opener whose programs record the arguments they got: the
// file manager's opener alone, the terminal with "--cwd={path}" then "--fixed".
func fakeOpener(t *testing.T) (Opener, string) {
	t.Helper()
	program, got := recorder(t)
	return Opener{program: program, terminal: []string{program, "--cwd={path}", "--fixed"}}, got
}

// waitFor waits for the recorded arguments and checks them.
func waitFor(t *testing.T, got string, want ...string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		data, err := os.ReadFile(got)
		if err == nil && strings.HasSuffix(string(data), "\n") {
			if string(data) != strings.Join(want, "\n")+"\n" {
				t.Errorf("the program got %q, want %q", data, want)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the program never ran")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The folder reaches the program as its one argument, untouched by any
// shell, spaces and quotes included.
func TestOpenAFolder(t *testing.T) {
	o, got := fakeOpener(t)
	dir := filepath.Join(t.TempDir(), "my files; 'rm -rf'")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := o.Open(dir); err != nil {
		t.Fatal(err)
	}
	waitFor(t, got, dir)
}

// A folder with a dot in its name, a repo named my.site, opens in the file
// manager: only bundles are refused.
func TestOpenADottedFolder(t *testing.T) {
	o, got := fakeOpener(t)
	dir := filepath.Join(t.TempDir(), "my.site")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := o.Open(dir); err != nil {
		t.Fatal(err)
	}
	waitFor(t, got, dir)
}

// The terminal gets the folder in place of {path}, inside its one argument,
// untouched by any shell, and an extension is fine (a repo named my.site).
func TestTerminalAtAFolder(t *testing.T) {
	o, got := fakeOpener(t)
	dir := filepath.Join(t.TempDir(), "my.site; $(touch pwned) 'x'")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := o.Terminal(dir); err != nil {
		t.Fatal(err)
	}
	waitFor(t, got, "--cwd="+dir, "--fixed")
}

// A terminal that takes no folder option (x-terminal-emulator, xterm) opens
// where it starts: every program starts in the folder, and PWD names it,
// whatever PWD Foreman itself has.
func TestTerminalStartsInTheFolder(t *testing.T) {
	dir := t.TempDir()
	got := filepath.Join(dir, "cwd")
	program := filepath.Join(dir, "term")
	t.Setenv("PWD", "/somewhere/else")
	if err := os.WriteFile(program, []byte("#!/bin/sh\nprintf '%s\\n' \"$PWD\" \"$(pwd -P)\" > '"+got+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), "worktree")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := (Opener{terminal: []string{program}}).Terminal(folder); err != nil {
		t.Fatal(err)
	}
	real, _ := filepath.EvalSymlinks(folder)
	waitFor(t, got, folder, real)
}

// Anything but a real folder is refused before any program runs: a relative
// path, a file, a missing folder, a symlink (to a folder or not), a folder
// that is a bundle for the file manager (macOS would launch x.app), and
// every path without a desktop or a terminal.
func TestRefuses(t *testing.T) {
	o, got := fakeOpener(t)
	root := t.TempDir()
	file := filepath.Join(root, "notes.txt")
	folder := filepath.Join(root, "real")
	link := filepath.Join(root, "link")
	bundle := filepath.Join(root, "Evil.app")
	upper := filepath.Join(root, "Evil.APP")
	installer := filepath.Join(root, "Setup.pkg")
	for _, d := range []string{folder, bundle, upper, installer} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// macOS's open -a Terminal runs a .command or .sh file it is given.
	script, shell := filepath.Join(root, "run.command"), filepath.Join(root, "run.sh")
	for _, s := range []string{script, shell} {
		if err := os.WriteFile(s, []byte("#!/bin/sh\ntouch pwned\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(folder, link); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"real", "", file, filepath.Join(root, "missing"), link, bundle, upper, installer} {
		if err := o.Open(dir); !errors.Is(err, ErrNotAFolder) {
			t.Errorf("%q: %v, want ErrNotAFolder", dir, err)
		}
	}
	if err := (Opener{}).Open(folder); !errors.Is(err, ErrUnavailable) {
		t.Errorf("no desktop: %v, want ErrUnavailable", err)
	}
	for _, dir := range []string{"real", "", file, script, shell, filepath.Join(root, "missing"), link} {
		if err := o.Terminal(dir); !errors.Is(err, ErrNotAFolder) {
			t.Errorf("terminal at %q: %v, want ErrNotAFolder", dir, err)
		}
	}
	if err := (Opener{program: "/usr/bin/open"}).Terminal(folder); !errors.Is(err, ErrNoTerminal) {
		t.Errorf("no terminal: %v, want ErrNoTerminal", err)
	}
	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(got); !os.IsNotExist(err) {
		t.Errorf("the program ran for a refused path")
	}
}
