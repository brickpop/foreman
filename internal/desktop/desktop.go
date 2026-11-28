// Package desktop opens a folder on the desktop of the machine Foreman runs
// on, which is the CEO's (Foreman listens on 127.0.0.1 only): in the file
// manager (Finder on macOS, the one xdg-open picks on Linux), or in a
// terminal (wiki/product/features/sessions.md#agent-tabs).
package desktop

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

var (
	// ErrUnavailable: this machine has no desktop to open a folder on.
	ErrUnavailable = errors.New("no desktop to open folders on")
	// ErrNoTerminal: this machine has no terminal to open a folder in.
	ErrNoTerminal = errors.New("no terminal to open folders in")
	// ErrNotAFolder: the path isn't one Foreman opens (see Open).
	ErrNotAFolder = errors.New("not a folder")
)

// pathMark is where a terminal command takes the folder.
const pathMark = "{path}"

// macTerminal is the terminal command on macOS.
var macTerminal = []string{"open", "-a", "Terminal", pathMark}

// linuxTerminals are the terminals Foreman tries on Linux, the first one on
// the PATH wins: the system's default first (Debian's alternative), then
// the common ones. Each takes the folder as its working-directory option,
// and nothing that runs a command (no -e, -x, --command, --hold). Every one
// also starts in the folder, with PWD set to it (start), which is all
// x-terminal-emulator (whichever terminal it names) and xterm go by.
var linuxTerminals = [][]string{
	{"x-terminal-emulator"},
	{"gnome-terminal", "--working-directory=" + pathMark},
	{"konsole", "--workdir", pathMark},
	{"xfce4-terminal", "--working-directory=" + pathMark},
	{"kitty", "--directory", pathMark},
	{"alacritty", "--working-directory", pathMark},
	{"wezterm", "start", "--cwd", pathMark},
	{"foot", "--working-directory=" + pathMark},
	{"tilix", "--working-directory=" + pathMark},
	{"terminator", "--working-directory=" + pathMark},
	{"xterm"},
}

// Opener opens folders with the desktop's programs; its zero value has none.
type Opener struct {
	program  string   // the file manager's opener, its full path; "" without a desktop
	terminal []string // the terminal command, its program a full path; nil without one
}

// Detect finds this machine's programs, on macOS and on Linux with a display
// only (none over SSH, in a container or a headless service). The file
// manager: open on macOS, xdg-open on Linux. The terminal: Terminal on
// macOS, the first of linuxTerminals on Linux. A program that is, or links
// to, a file inside one of the folders in avoid (Foreman's, where agents
// write) is skipped: the CEO's PATH may name one of them.
func Detect(avoid ...string) Opener {
	return detect(runtime.GOOS, os.Getenv, outside(exec.LookPath, avoid))
}

// outside wraps lookPath to find no program inside the folders in avoid.
func outside(lookPath func(string) (string, error), avoid []string) func(string) (string, error) {
	return func(name string) (string, error) {
		program, err := lookPath(name)
		if err != nil {
			return "", err
		}
		real, err := filepath.EvalSymlinks(program)
		if err != nil {
			return "", err
		}
		for _, folder := range avoid {
			if f, err := filepath.EvalSymlinks(folder); err == nil {
				folder = f
			}
			if rel, err := filepath.Rel(folder, real); err == nil && filepath.IsLocal(rel) {
				return "", fmt.Errorf("%s is inside %s, where agents write", program, folder)
			}
		}
		return program, nil
	}
}

func detect(goos string, getenv func(string) string, lookPath func(string) (string, error)) Opener {
	var opener string
	var terminals [][]string
	switch goos {
	case "darwin":
		opener, terminals = "open", [][]string{macTerminal}
	case "linux":
		if getenv("DISPLAY") == "" && getenv("WAYLAND_DISPLAY") == "" {
			return Opener{}
		}
		opener, terminals = "xdg-open", linuxTerminals
	default:
		return Opener{}
	}
	var o Opener
	if program, err := lookPath(opener); err == nil {
		o.program = program
	}
	for _, t := range terminals {
		if program, err := lookPath(t[0]); err == nil {
			o.terminal = append([]string{program}, t[1:]...)
			break
		}
	}
	return o
}

// CanOpen says whether this machine can open folders in a file manager.
func (o Opener) CanOpen() bool { return o.program != "" }

// CanTerminal says whether this machine can open folders in a terminal.
func (o Opener) CanTerminal() bool { return o.terminal != nil }

// bundles are the folder extensions macOS's open runs as a program (or
// hands to one that installs or runs it) rather than showing the folder:
// an agent could name a folder Evil.app. Any other dotted name, a repo
// named my.site, opens as a folder.
var bundles = []string{".app", ".appex", ".action", ".bundle", ".framework", ".kext", ".mdimporter",
	".mpkg", ".pkg", ".plugin", ".prefpane", ".qlgenerator", ".saver", ".workflow", ".xpc"}

// Open opens dir in the desktop's file manager. Only a real folder (see
// realFolder), never a bundle (see bundles).
func (o Opener) Open(dir string) error {
	if !o.CanOpen() {
		return ErrUnavailable
	}
	// macOS's folders ignore case: Evil.APP is a bundle too.
	if slices.Contains(bundles, strings.ToLower(filepath.Ext(dir))) {
		return fmt.Errorf("%w: %s", ErrNotAFolder, dir)
	}
	if err := realFolder(dir); err != nil {
		return err
	}
	return start(dir, o.program, dir)
}

// Terminal opens a terminal at dir, only a real folder (see realFolder). The
// command names the program, so even a bundle is never launched as an app.
func (o Opener) Terminal(dir string) error {
	if !o.CanTerminal() {
		return ErrNoTerminal
	}
	if err := realFolder(dir); err != nil {
		return err
	}
	return start(dir, o.terminalArgs(dir)...)
}

// terminalArgs is the terminal's whole command line for dir: the program
// found at start, its fixed options, and dir in place of {path}. Nothing
// else from a request reaches it.
func (o Opener) terminalArgs(dir string) []string {
	args := make([]string, len(o.terminal))
	for i, a := range o.terminal {
		args[i] = strings.ReplaceAll(a, pathMark, dir)
	}
	return args
}

// realFolder accepts an absolute path to a folder that is not a symlink (an
// agent could point one anywhere). Absolute, it starts with / and can't be
// taken for an option. A folder, never a file: macOS's open -a Terminal
// runs a .command or .sh file it is given.
func realFolder(dir string) error {
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("%w: %s", ErrNotAFolder, dir)
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return fmt.Errorf("%w: %s", ErrNotAFolder, dir)
	}
	return nil
}

// start runs a program with its arguments, no shell (exec, never sh -c), in dir, and returns
// once it has started, never waiting for its window: xdg-open may stay until
// the file manager closes.
func start(dir string, args ...string) error {
	cmd := exec.Command(args[0], args[1:]...)
	// In the folder, and PWD saying so: a shell takes PWD for its folder
	// when it names the one it starts in.
	cmd.Dir = dir
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "PWD=") }), "PWD="+dir)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("opening %s: %w", dir, err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
