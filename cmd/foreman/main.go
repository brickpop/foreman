// Command foreman runs Foreman on this machine, from its home (~/.foreman):
// `foreman [flags]`. See wiki/product/models/home.md#starting-foreman.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/brickpop/foreman/agentbin"
	"github.com/brickpop/foreman/internal/access"
	"github.com/brickpop/foreman/internal/agentlink"
	"github.com/brickpop/foreman/internal/cos"
	"github.com/brickpop/foreman/internal/desktop"
	"github.com/brickpop/foreman/internal/events"
	"github.com/brickpop/foreman/internal/git"
	"github.com/brickpop/foreman/internal/harness"
	"github.com/brickpop/foreman/internal/harness/claudecode"
	"github.com/brickpop/foreman/internal/harness/codex"
	"github.com/brickpop/foreman/internal/harness/fake"
	"github.com/brickpop/foreman/internal/harness/pi"
	"github.com/brickpop/foreman/internal/home"
	"github.com/brickpop/foreman/internal/instances"
	"github.com/brickpop/foreman/internal/messaging"
	"github.com/brickpop/foreman/internal/profiles"
	"github.com/brickpop/foreman/internal/repos"
	"github.com/brickpop/foreman/internal/runner/podman"
	"github.com/brickpop/foreman/internal/server"
	"github.com/brickpop/foreman/internal/sessionlog"
	"github.com/brickpop/foreman/internal/setup"
	"github.com/brickpop/foreman/internal/store"
	"github.com/brickpop/foreman/internal/teamtools"
	"github.com/brickpop/foreman/internal/terminal"
	"github.com/brickpop/foreman/internal/userdata"
	"github.com/brickpop/foreman/internal/wiki"
	"github.com/brickpop/foreman/internal/workflow"
	"github.com/brickpop/foreman/ui"
)

// version is the release's tag (v1.4.2), stamped by `just release` with
// -ldflags "-X main.version=…"; any other build is dev.
var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "foreman:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("foreman", flag.ContinueOnError)
	noOpen := flags.Bool("no-open", false, "print the URL but don't open the browser")
	portFlag := flags.String("port", "", "port for the web UI (default: settings.toml's port, 8888 unless set)")
	newToken := flags.Bool("new-token", false, "replace the access token (logs every browser out)")
	uiDir := flags.String("ui-dir", "", "development: serve the web UI from this folder instead of the embedded build")
	fakeHarness := flags.String("fake-harness", "", "development: run agents and logins on this program (cmd/fakeharness) instead of Claude Code")
	homeFlag := flags.String("home", "", "Foreman's home on this machine (teams, settings, projects, logins, state), instead of ~/.foreman: for tests and development")
	showVersion := flags.Bool("version", false, "print Foreman's version and exit")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: foreman [flags]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *showVersion {
		fmt.Fprintln(stdout, "foreman", version)
		return nil
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("foreman takes no folder (%s): it runs from its home, ~/.foreman, and projects are added in its UI", flags.Arg(0))
	}
	// Before any git runs: an older git would let an agent's submodule run
	// a command on this machine.
	if err := git.CheckVersion(context.Background()); err != nil {
		return err
	}

	// Foreman's home, and the lock that keeps Foreman to one server per machine.
	var err error
	userDir := *homeFlag
	if userDir == "" {
		if userDir, err = userdata.Dir(); err != nil {
			return fmt.Errorf("finding Foreman's home: %w", err)
		}
	}
	// Absolute: its paths are mounted into containers and compared with repos'.
	if userDir, err = filepath.Abs(userDir); err != nil {
		return err
	}
	lock, err := userdata.TakeLock(userDir)
	var other *userdata.RunningError
	if errors.As(err, &other) {
		fmt.Fprintf(stdout, "Foreman is already running on this machine (one per machine)\nOpen: %s\n", other.URL)
		if !*noOpen && other.URL != "" {
			openBrowser(other.URL, stdout)
		}
		return nil
	}
	if err != nil {
		return err
	}
	defer lock.Release()

	h, err := home.Open(userDir)
	if err != nil {
		return err
	}
	token, err := h.AccessToken(*newToken)
	if err != nil {
		return fmt.Errorf("access token: %w", err)
	}
	ctx := context.Background()
	gitCLI := git.New()
	state, err := store.Open(ctx, h.Path("state.db"))
	if err != nil {
		return fmt.Errorf("state: %w", err)
	}
	defer state.Close()
	var manager *instances.Manager
	deployed := func(ctx context.Context, project string) bool {
		active, _ := manager.DeploymentsIn(ctx, store.DeploymentActive)
		return slices.ContainsFunc(active, func(d store.Deployment) bool { return d.ProjectID == project })
	}
	// teamsOn is the team deployed on each project.
	teamsOn := func(ctx context.Context) map[string]string {
		active, _ := manager.DeploymentsIn(ctx, store.DeploymentActive)
		on := map[string]string{}
		for _, d := range active {
			on[d.ProjectID] = d.TeamID
		}
		return on
	}
	// The folder browser opens where Foreman was started.
	start, _ := os.Getwd()
	if err := h.Load(ctx, home.Deps{Git: gitCLI, Projects: state.Projects(), Deployed: deployed, Start: start}); err != nil {
		return err
	}
	// Before any git runs in an agent's worktree: never on a git folder an
	// agent points at.
	git.Guard(git.Agents{Sandboxes: h.Sandboxes(), Repos: h.CodeRepos})
	// Before any agent starts: what came in is in place when they read it.
	fmt.Fprintln(stdout, "Syncing the HQs with their origins")
	h.Sync(ctx)
	// Read once the settings are loaded; a change of the port or the engine
	// takes effect on restart.
	port := portOf(*portFlag, h.Settings().Settings.Port)
	running := h.Settings().Settings.Engine
	// The fake harness is a host binary: a container can't run it.
	if *fakeHarness != "" && running != "direct" {
		return fmt.Errorf("this Foreman runs on %s, where --fake-harness can't run (it is a host program): drop --fake-harness to run Claude Code, or set engine = \"direct\" in settings.toml", running)
	}
	engineRunner, engineImages, pod := engine(running, filepath.Join(userDir, "images"), stdout)
	if pod != nil {
		defer pod.Close()
	}

	// Listen before printing the URL, so a busy port fails before the browser opens.
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		return err
	}
	// The agent port: the next one, on the host's loopback only, where
	// containers reach it through Podman's host alias (experiment C).
	agentPort, err := nextPort(port)
	if err != nil {
		return err
	}
	agentListener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", agentPort))
	if err != nil {
		return fmt.Errorf("the agent port: %w", err)
	}
	// The agents get the address without the token (FOREMAN_URL): the CEO's
	// browser has its cookie already, and the token stays out of their reach.
	address := "http://127.0.0.1:" + port
	url := address + "/?token=" + token
	if err := lock.Announce(url); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Foreman %s is running from %s\nOpen: %s\n", version, h.Root(), url)
	if !*noOpen {
		openBrowser(url, stdout)
	}

	// The composition root: the only place that picks concrete implementations.
	files := ui.UI()
	if *uiDir != "" {
		files = os.DirFS(*uiDir)
	}
	bus := events.New()
	wikis := wiki.New(h.WikiDir, gitCLI)
	followWikis, err := wikis.Watch(ctx, func() []string {
		var ids []string
		for _, p := range h.Projects() {
			ids = append(ids, p.ID)
		}
		return ids
	}, func(c wiki.Changed) { bus.Publish(events.Event{Type: "wiki.changed", Data: c}) })
	if err != nil {
		return fmt.Errorf("watching the wikis: %w", err)
	}
	// Each agent's logs stay under the log_cap_mb setting, as it is now.
	logs := sessionlog.Dir{Root: h.LogsDir(), Cap: func() int64 { return int64(h.Settings().Settings.LogCapMB) << 20 }}
	openLog := func(instance string) (terminal.Log, error) { return logs.Open(instance) }
	// How a container reaches this machine: the agent port, a model served
	// here. Agents on the Direct engine are on it.
	hostAlias := "host.containers.internal"
	if running == "direct" {
		hostAlias = ""
	}
	claude := claudecode.Adapter{GitConfig: homeGitConfig()}
	adapters := map[string]harness.Adapter{
		"claude-code": claude,
		"pi":          pi.Adapter{GitConfig: homeGitConfig(), HostAlias: hostAlias},
		"codex":       codex.Adapter{GitConfig: homeGitConfig()},
	}
	profileStore := profiles.In(userDir)
	// Always the real harnesses' logins, even on the fake harness, which has
	// none; then the default profile, which every project uses unless it
	// names another.
	if err := profileStore.Ensure("claude-code"); err != nil {
		return fmt.Errorf("the default profile: %w", err)
	}
	if *fakeHarness != "" {
		program, err := resolveProgram(*fakeHarness)
		if err != nil {
			return fmt.Errorf("fake harness: %w", err)
		}
		adapters["claude-code"] = fake.Adapter{Program: program}
		fmt.Fprintf(stdout, "Agents run on the fake harness (%s), not Claude Code\n", program)
	}
	secret, err := h.AgentSecret()
	if err != nil {
		return fmt.Errorf("agent link: %w", err)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return fmt.Errorf("foreman-agent: %w", err)
	}
	agentHost, err := writeAgent(filepath.Join(cache, "foreman"), agentbin.Binary(runtime.GOARCH), time.Now())
	if err != nil {
		return fmt.Errorf("foreman-agent: %w", err)
	}
	if agentHost == "" {
		fmt.Fprintf(stdout, "foreman-agent isn't built for %s (just agent): agents start without the team tools\n", runtime.GOARCH)
	}
	var link *agentlink.Link
	agent := instances.AgentLink{
		Host: agentHost, Path: "/opt/foreman/foreman-agent", URL: "http://" + hostAlias + ":" + agentPort,
		Token: func(id string) string { return link.Token(id) },
	}
	if running == "direct" {
		// A host process: no mount, no host alias.
		agent.Path, agent.URL = agentHost, "http://127.0.0.1:"+agentPort
	}
	// Messaging and Workflow hear every status change and stop from the
	// manager itself, never through the bus, which drops a subscriber that
	// falls behind. Workflow needs the manager (to stop a closed review's
	// team), and the manager tells Workflow of each fresh session: set below.
	var messenger *messaging.Messenger
	var flow *workflow.Workflow
	var checklist *setup.Setup
	publish := func(e events.Event) {
		bus.Publish(e)
		switch d := e.Data.(type) {
		case instances.StatusChange:
			messenger.StatusChanged(d.ID, d.Status)
		case store.Deployment:
			if e.Type == "deployment.stopped" {
				messenger.DeploymentStopped(d.ID)
				flow.DeploymentStopped(context.Background(), d.ID) // its agents' requests expire
			}
		}
	}
	login := profileLogins{store: profileStore, adapters: adapters, images: engineImages, terms: newSessions(engineRunner, openLog),
		project: h.Project}
	// A shell to copy into an agent's container: only where agents run in one.
	var containerShell func(name, dir string) (string, error)
	if running != "direct" {
		containerShell = podman.ShellCommand
	}
	manager = instances.New(instances.Deps{
		Home: h.Root(), Runner: engineRunner, Direct: running == "direct", ContainerShell: containerShell, Images: engineImages, Git: gitCLI, Config: h,
		Deployments: state.Deployments(), Instances: state.Instances(), Adapters: adapters, Profiles: profileStore,
		OpenLog: openLog, Publish: publish, Agent: agent, URL: address,
		Blocked: func() error { return checklist.Blocked() }, Requests: state.Requests(),
		Started: func(ctx context.Context, inst store.Instance, lead bool) {
			if flow != nil {
				flow.Resumed(ctx, inst, lead)
			}
		},
		Drafting: func(id string) bool { return messenger != nil && messenger.Drafting(id) },
		Notify: func(ctx context.Context, deployment, to, text string) error {
			if messenger == nil {
				return nil
			}
			return messenger.Notify(ctx, deployment, store.FromForeman, to, "", text)
		},
	})
	// An agent quiet mid-turn for the stuck_after_minutes setting gets a card;
	// idle agents make room for those waiting for a slot.
	go func() {
		tick := time.NewTicker(time.Minute)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-tick.C:
				manager.CheckStuck(ctx, now)
				manager.MakeRoom(ctx, now)
			}
		}
	}()
	// Watched from here on: a settings change may let queued agents start.
	if err := h.Watch(ctx, func(c home.Change) {
		bus.Publish(configEvent(c))
		switch c.Kind {
		case "projects":
			followWikis()
			manager.ProjectsChanged(ctx)
		case "project":
			manager.ProjectsChanged(ctx)
		case "settings":
			manager.LimitChanged()
		}
	}); err != nil {
		return fmt.Errorf("watching the home: %w", err)
	}
	// A project gone while Foreman was off stops its deployments too.
	manager.ProjectsChanged(ctx)
	// Messaging and Workflow need each other: a hand-off is a message, and its
	// delivery moves the hand-off's work item.
	messenger = messaging.New(messaging.Deps{
		Messages: state.Messages(), Topics: state.Topics(), Instances: state.Instances(), Deployments: state.Deployments(),
		Config: h, Sessions: manager, Publish: bus.Publish, Pause: 150 * time.Millisecond,
		Artifact: func(ctx context.Context, project, ref string) bool {
			return linkable(ctx, linkSources{title: wikis.Title, project: h.Project, hasBranch: gitCLI.HasBranch}, project, ref)
		},
		Delivered: func(ctx context.Context, msg store.Message) { flow.Delivered(ctx, msg) },
	})
	flow = workflow.New(workflow.Deps{Git: gitCLI, Config: h, Messages: messenger, Teams: manager,
		Actions: state.Actions(), Publish: bus.Publish, WorkItems: state.WorkItems(),
		MergeRequests: state.MergeRequests(), Wiki: wikis, Requests: state.Requests(),
		Reviews: state.Reviews(), ReviewComments: state.ReviewComments()})
	// A merge request merged outside Foreman (the CEO's own git, a forge) is
	// noticed within half a minute; backups past their time go hourly.
	go func() {
		tick, hourly := time.NewTicker(30*time.Second), time.NewTicker(time.Hour)
		defer tick.Stop()
		defer hourly.Stop()
		flow.PruneBackups(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				flow.Reconcile(ctx)
			case <-hourly.C:
				flow.PruneBackups(ctx)
			}
		}
	}()
	router := &teamtools.Router{Instances: state.Instances(), Deployments: state.Deployments(), Config: h,
		Blocks: []teamtools.Block{messenger, flow}}
	chief := &chiefOfStaff{
		home: h.Root(), dir: h.Path("cos"), teamsDir: h.TeamsDir(), teams: h.Teams,
		profiles: profileStore, adapters: adapters, images: engineImages, terms: login.terms, agent: agent,
		blocked: func() error { return checklist.Blocked() }, pause: 150 * time.Millisecond,
	}
	chief.CoS = cos.New(cos.Deps{Teams: h, Publish: bus.Publish, Tell: chief.tell,
		Deployed: func(ctx context.Context, team string) bool {
			active, _ := manager.DeploymentsIn(ctx, store.DeploymentActive)
			return slices.ContainsFunc(active, func(d store.Deployment) bool { return d.TeamID == team })
		},
	})
	live := func(id string) bool {
		if id == cos.Instance {
			return chief.Live()
		}
		return manager.Live(id)
	}
	link = agentlink.New(secret, live, agentCalls{team: router, cos: chief}, manager)
	agentServer := &http.Server{Handler: link.Handler()}
	go func() {
		if err := agentServer.Serve(agentListener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("the agent port stopped", "err", err)
		}
	}()
	// Foreman serves whether or not Podman is there: the setup watcher reaches
	// it, then restores the instances and delivers what waited.
	var podEngine setup.Engine
	if pod != nil {
		podEngine = pod
	}
	checklist = setup.New(setup.Deps{
		Engine: podEngine, Images: engineImages, Config: h, Publish: bus.Publish,
		Profiles: func() []profiles.Profile { return login.Used(h.Projects(), teamsOn(ctx)) },
		Ready: func(ctx context.Context) error {
			if err := manager.Restore(ctx); err != nil {
				return fmt.Errorf("restoring the instances: %w", err)
			}
			return nil
		},
		Connected: func(ctx context.Context) {
			if err := messenger.Sweep(ctx); err != nil {
				slog.Error("delivering what waited", "err", err)
			}
		},
	})
	// A clean exit (Ctrl-C, SIGTERM) stops the agents; a crash leaves them to
	// the next start's restore.
	quit, stopSignals := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	go checklist.Run(quit)
	// What waits on an event that didn't come (a failed wake or delivery) is
	// tried again every minute, once the checklist says agents can start.
	messenger.Blocked = checklist.Blocked
	go messenger.Run(ctx)
	// Topics quiet for 30 days go, at start and then hourly.
	go messenger.RunQuietDelete(ctx)
	views := agents{Manager: manager, logins: login.terms, typed: messenger.Typed}
	handler := server.New(server.Options{
		Guard:        access.NewTokenGuard(token, access.LocalHosts(port), port),
		Home:         h,
		Config:       h,
		Events:       bus,
		Agents:       views,
		Messages:     messenger,
		Topics:       messenger,
		Repos:        repos.Browser{Config: h, Git: gitCLI},
		Pipeline:     flow,
		Reviews:      flow,
		Requests:     flow,
		Harnesses:    login,
		Profiles:     login,
		Wiki:         wikis,
		Setup:        checklist,
		Maintenance:  maintenanceOf(running, engineRunner, engineImages, podman.Installed),
		Terminals:    views,
		ChiefOfStaff: chief,
		Desktop:      desktop.Detect(h.Folder(), userDir),
		UI:           files,
	})
	return serveUntil(quit, stopSignals, stdout, &http.Server{Handler: handler}, listener, func() {
		manager.Shutdown(context.Background())
		login.terms.stopAll()
		_ = agentServer.Close()
		// After the agents: their last commits go too.
		fmt.Fprintln(stdout, "Pushing the HQs to their origins")
		h.PushAll(context.Background())
	})
}

// serveUntil serves until quit, then stops serving and runs shutdown. A
// second signal during it ends Foreman at once (release puts the signals
// back to their default).
func serveUntil(quit context.Context, release func(), stdout io.Writer, srv *http.Server, l net.Listener, shutdown func()) error {
	served := make(chan error, 1)
	go func() { served <- srv.Serve(l) }()
	select {
	case err := <-served:
		return err
	case <-quit.Done():
	}
	release()
	fmt.Fprintln(stdout, "Stopping the agents (Ctrl-C again to leave them running)")
	_ = srv.Close()
	shutdown()
	return nil
}

// openBrowser is best effort: the URL is printed either way.
func openBrowser(url string, stdout io.Writer) {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	if err := exec.Command(name, url).Start(); err != nil {
		fmt.Fprintln(stdout, "(couldn't open a browser; use the URL above)")
	}
}

// resolveProgram makes a relative program path ("bin/x", "./x") absolute,
// against the folder foreman was started in: agents run in another working
// directory, where the relative path would point somewhere else. Bare names
// ("bash") are left for the PATH lookup.
func resolveProgram(program string) (string, error) {
	if !strings.ContainsRune(program, filepath.Separator) || filepath.IsAbs(program) {
		return program, nil
	}
	return filepath.Abs(program)
}

// nextPort is the port after port: the agent port, next to the UI's.
// portOf is the web UI's port: --port when given, else settings.toml's (its
// own default, 8888), so a machine's port survives a restart without flags.
func portOf(flag string, setting int) string {
	if flag != "" {
		return flag
	}
	return strconv.Itoa(setting)
}

func nextPort(port string) (string, error) {
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65534 {
		return "", fmt.Errorf("--port %q: not a port with a free one after it", port)
	}
	return strconv.Itoa(n + 1), nil
}

// configEvent turns a change on disk into the event the browser gets
// (wiki/product/architecture/api.md#events).
func configEvent(c home.Change) events.Event {
	if c.Kind == "projects" {
		return events.Event{Type: "projects.changed", Data: struct{}{}}
	}
	return events.Event{Type: "config.changed", Data: c}
}

// homeGitConfig is the CEO's ~/.gitconfig, mounted read-only into agents'
// containers when it exists.
func homeGitConfig() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".gitconfig")
}

// linkSources are where linkable looks a link up: the project's wiki
// entries, the project, and its repos' branches.
type linkSources struct {
	title     func(project, path string) (string, error)
	project   func(id string) (home.Project, error)
	hasBranch func(ctx context.Context, dir, branch string) bool
}

// linkable says whether ref is a link a post may carry in the project: an
// entry of its wiki, or a branch one of its repos has, its HQ included. A
// name ending in .md is a wiki entry's alone, never a branch's, so a post's
// link reads back as one or the other for sure.
func linkable(ctx context.Context, src linkSources, project, ref string) bool {
	if _, err := src.title(project, ref); err == nil {
		return true
	}
	p, err := src.project(project)
	if err != nil || strings.HasSuffix(ref, ".md") || !git.ValidBranch(ctx, ref) {
		return false
	}
	if p.Here && src.hasBranch(ctx, p.Path, ref) {
		return true
	}
	for _, r := range p.Repos {
		if r.Ready() && src.hasBranch(ctx, r.Path, ref) {
			return true
		}
	}
	return false
}
