package harness

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/brickpop/foreman/internal/fsroot"
)

// Conversations are a harness's saved conversations in an instance's config
// dir, which outlives deployments: a start that continues picks up only one
// made since the last fresh start, never one from before it.
type Conversations struct {
	Dir  string // the instance's config dir
	Glob string // the conversation files, relative to Dir
}

// freshStart lists, in the config dir, the conversations there at the last
// fresh start.
const freshStart = "foreman-fresh-start"

// FreshStart is the file a fresh start writes: the conversations already
// there, which are never continued.
func (c Conversations) FreshStart() File {
	return File{Path: filepath.Join(c.Dir, freshStart), Data: []byte(strings.Join(c.list(), "\n")), Mode: 0o600}
}

// Continues reports whether there is a conversation since the last fresh
// start to continue: one that wasn't there at its fresh start. A harness asked to
// continue without one may fail (Claude Code) or pick up an older one (Pi).
func (c Conversations) Continues() bool {
	root, err := os.OpenRoot(filepath.Dir(c.Dir))
	if err != nil {
		return false
	}
	defer root.Close()
	before, _ := fsroot.Read(root, filepath.Join(filepath.Base(c.Dir), freshStart), maxFreshStart)
	old := strings.Split(string(before), "\n")
	for _, f := range c.in(root) {
		if !slices.Contains(old, f) {
			return true
		}
	}
	return false
}

// maxFreshStart is the most of foreman-fresh-start Foreman reads.
const maxFreshStart = 1 << 20

func (c Conversations) list() []string {
	root, err := os.OpenRoot(filepath.Dir(c.Dir))
	if err != nil {
		return nil
	}
	defer root.Close()
	return c.in(root)
}

// in lists the conversations, relative to the config dir. The agent writes
// the instance's harness folder, which holds the config dir, so both are
// read inside it (root): a config dir or a folder in it that the agent made
// a symlink out names no host file.
func (c Conversations) in(root *os.Root) []string {
	base := filepath.Base(c.Dir)
	found, _ := fsroot.Glob(root, filepath.ToSlash(filepath.Join(base, c.Glob)))
	for i, f := range found {
		found[i], _ = filepath.Rel(base, filepath.FromSlash(f))
	}
	return found
}
