package plugins

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/xraph/forge/cli"
	"github.com/xraph/forge/cmd/forge/config"
	"github.com/xraph/forge/errors"
)

// DevPlugin handles development commands.
type DevPlugin struct {
	config *config.ForgeConfig
}

// NewDevPlugin creates a new development plugin.
func NewDevPlugin(cfg *config.ForgeConfig) cli.Plugin {
	return &DevPlugin{config: cfg}
}

func (p *DevPlugin) Name() string           { return "dev" }
func (p *DevPlugin) Version() string        { return "1.0.0" }
func (p *DevPlugin) Description() string    { return "Development tools" }
func (p *DevPlugin) Dependencies() []string { return nil }
func (p *DevPlugin) Initialize() error      { return nil }

func (p *DevPlugin) Commands() []cli.Command {
	// Create main dev command with subcommands
	devCmd := cli.NewCommand(
		"dev",
		"Development server and tools",
		p.runDev,
		cli.WithFlag(cli.NewStringFlag("app", "a", "App to run", "")),
		cli.WithFlag(cli.NewBoolFlag("watch", "w", "Watch for changes", true)),
		cli.WithFlag(cli.NewIntFlag("port", "p", "Port number", 0)),
		cli.WithFlag(cli.NewBoolFlag("docker", "d", "Run inside Docker container", false)),
		cli.WithFlag(cli.NewStringFlag("network", "", "Docker network (with --docker)", "")),
		cli.WithFlag(cli.NewStringFlag("publish-address", "", "Host address to publish the app port on (with --docker; default 127.0.0.1, use 0.0.0.0 for every interface)", "")),
		cli.WithFlag(cli.NewBoolFlag("observability", "O", "Start the local Grafana stack and send this app's telemetry to it", false)),
	)

	// Add subcommands
	mustAddSubcommand(devCmd, cli.NewCommand(
		"list",
		"List available apps",
		p.listApps,
		cli.WithAliases("ls"),
	))

	mustAddSubcommand(devCmd, cli.NewCommand(
		"build",
		"Build app for development",
		p.buildDev,
		cli.WithFlag(cli.NewStringFlag("app", "a", "App to build", "")),
	))

	return []cli.Command{devCmd}
}

func (p *DevPlugin) runDev(ctx cli.CommandContext) error {
	if p.config == nil {
		ctx.Error(errors.New("no .forge.yaml found in current directory or any parent"))
		ctx.Println("")
		ctx.Info("This doesn't appear to be a Forge project.")
		ctx.Info("To initialize a new project, run:")
		ctx.Println("  forge init")

		return errors.New("not a forge project")
	}

	appName := ctx.String("app")
	watch := ctx.Bool("watch")
	port := ctx.Int("port")

	// If no app specified, show selector
	if appName == "" {
		apps, err := p.discoverApps()
		if err != nil {
			return err
		}

		if len(apps) == 0 {
			ctx.Warning("No apps found. Create one with: forge generate app")

			return nil
		}

		if len(apps) == 1 {
			appName = apps[0].Name
		} else {
			appNames := make([]string, len(apps))
			for i, app := range apps {
				appNames[i] = app.Name
			}

			appName, err = ctx.Select("Select app to run:", appNames)
			if err != nil {
				return err
			}
		}
	}

	// Find the app
	app, err := p.findApp(appName)
	if err != nil {
		return err
	}

	// Set port: use --port flag if provided, otherwise use app config, otherwise let app decide
	if port > 0 {
		// Explicit flag takes precedence
		os.Setenv("PORT", strconv.Itoa(port))
	} else if app.AppConfig != nil && app.AppConfig.Dev.GetPort() > 0 {
		// Use port from app's .forge.yaml
		appPort := app.AppConfig.Dev.GetPort()
		os.Setenv("PORT", strconv.Itoa(appPort))
		ctx.Info(fmt.Sprintf("Using port %d from app configuration", appPort))
	}

	// Observability: start the local stack if needed and point the app at it.
	var (
		obsEnv     map[string]string
		obsNetwork string
	)

	if ctx.Bool("observability") {
		env, network, cleanup, err := p.startObservability(ctx, app, ctx.Bool("docker"))
		if err != nil {
			return err
		}
		defer cleanup()

		obsEnv, obsNetwork = env, network
	}

	// Docker mode: build and run inside a Docker container with live reload.
	if ctx.Bool("docker") {
		network := ctx.String("network")
		if obsNetwork != "" {
			network = obsNetwork
		}

		extraEnv := maps.Clone(obsEnv)
		if dev := appEnv(app); len(dev) > 0 {
			if extraEnv == nil {
				extraEnv = make(map[string]string, len(dev))
			}

			maps.Copy(extraEnv, dev)
		}

		return p.runWithDocker(ctx, app, watch, port, network, extraEnv)
	}

	// The app inherits this process's environment. startObservability only
	// returns variables that aren't set yet; dev.env goes on top of both.
	for k, v := range obsEnv {
		_ = os.Setenv(k, v)
	}

	for k, v := range appEnv(app) {
		if err := os.Setenv(k, v); err != nil {
			return fmt.Errorf("set %s from app dev.env: %w", k, err)
		}
	}

	if watch {
		return p.runWithWatch(ctx, app)
	}

	ctx.Info(fmt.Sprintf("Starting %s...", appName))

	return p.runApp(ctx, app)
}

func (p *DevPlugin) listApps(ctx cli.CommandContext) error {
	if p.config == nil {
		ctx.Error(errors.New("no .forge.yaml found in current directory or any parent"))
		ctx.Println("")
		ctx.Info("This doesn't appear to be a Forge project.")
		ctx.Info("To initialize a new project, run:")
		ctx.Println("  forge init")

		return errors.New("not a forge project")
	}

	apps, err := p.discoverApps()
	if err != nil {
		return err
	}

	if len(apps) == 0 {
		ctx.Warning("No apps found")
		ctx.Println("")
		ctx.Info("To create an app, run:")
		ctx.Println("  forge generate app --name=my-app")

		return nil
	}

	table := ctx.Table()
	table.SetHeader([]string{"Name", "Type", "Location", "Status"})

	for _, app := range apps {
		table.AppendRow([]string{
			app.Name,
			app.Type,
			app.Path,
			cli.Green("✓ Ready"),
		})
	}

	table.Render()

	return nil
}

func (p *DevPlugin) buildDev(ctx cli.CommandContext) error {
	if p.config == nil {
		ctx.Error(errors.New("no .forge.yaml found in current directory or any parent"))
		ctx.Println("")
		ctx.Info("This doesn't appear to be a Forge project.")
		ctx.Info("To initialize a new project, run:")
		ctx.Println("  forge init")

		return errors.New("not a forge project")
	}

	appName := ctx.String("app")
	if appName == "" {
		return errors.New("--app flag is required")
	}

	app, err := p.findApp(appName)
	if err != nil {
		return err
	}

	spinner := ctx.Spinner(fmt.Sprintf("Building %s...", appName))

	//nolint:gosec // G204: app name and path come from the project's own layout, matched against --app.
	cmd := exec.CommandContext(ctx.Context(), "go", "build", "-o", filepath.Join("bin", appName), app.Path)
	cmd.Dir = p.config.RootDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		spinner.Stop(cli.Red("✗ Build failed"))

		return err
	}

	spinner.Stop(cli.Green(fmt.Sprintf("✓ Built %s successfully", appName)))

	return nil
}

// AppInfo represents a discoverable app.
type AppInfo struct {
	Name      string
	Path      string
	Type      string
	AppConfig *config.AppConfig // App-level .forge.yaml configuration
}

func (p *DevPlugin) discoverApps() ([]AppInfo, error) {
	var apps []AppInfo

	if p.config.IsSingleModule() {
		return p.discoverSingleModuleApps()
	}

	// For multi-module, scan apps directory
	appsDir := filepath.Join(p.config.RootDir, "apps")

	entries, err := os.ReadDir(appsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return apps, nil
		}

		return nil, err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			// Look for cmd/server/main.go or cmd/*/main.go
			appDir := filepath.Join(appsDir, entry.Name())
			cmdDir := filepath.Join(appDir, "cmd")

			if _, err := os.Stat(cmdDir); err == nil {
				appInfo := AppInfo{
					Name: entry.Name(),
					Path: cmdDir,
					Type: "app",
				}

				// Try to load app-level .forge.yaml from apps/{appname}/
				if appConfig, err := config.LoadAppConfig(appDir); err == nil {
					appInfo.AppConfig = appConfig
				}

				apps = append(apps, appInfo)
			}
		}
	}

	return apps, nil
}

// discoverSingleModuleApps finds every cmd/<name> with a main.go, then every
// apps/<name>/.forge.yaml that sets app.main. The second kind lets several
// apps share one main package without a cmd/ folder each.
func (p *DevPlugin) discoverSingleModuleApps() ([]AppInfo, error) {
	structure := p.config.Project.GetStructure()
	cmdDir := filepath.Join(p.config.RootDir, structure.Cmd)
	appsDir := filepath.Join(p.config.RootDir, structure.Apps)

	entries, err := os.ReadDir(cmdDir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}

	var apps []AppInfo

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		if _, err := os.Stat(filepath.Join(cmdDir, entry.Name(), "main.go")); err != nil {
			continue
		}

		appInfo := AppInfo{
			Name: entry.Name(),
			Path: filepath.Join(cmdDir, entry.Name()),
			Type: "app",
		}

		// Try to load app-level .forge.yaml from apps/{appname}/
		if appConfig, err := config.LoadAppConfig(filepath.Join(appsDir, entry.Name())); err == nil {
			appInfo.AppConfig = appConfig
			if appConfig.App.Main != "" {
				appInfo.Path = filepath.Join(p.config.RootDir, appConfig.App.Main)
			}
		}

		apps = append(apps, appInfo)
	}

	mainApps, err := p.discoverMainApps(appsDir, apps)
	if err != nil {
		return nil, err
	}

	return append(apps, mainApps...), nil
}

// discoverMainApps finds apps that exist only as apps/<name>/.forge.yaml
// with app.main set. Apps already in found are skipped.
func (p *DevPlugin) discoverMainApps(appsDir string, found []AppInfo) ([]AppInfo, error) {
	entries, err := os.ReadDir(appsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}

		return nil, err
	}

	seen := make(map[string]bool, len(found))
	for _, app := range found {
		seen[app.Name] = true
	}

	var apps []AppInfo

	for _, entry := range entries {
		if !entry.IsDir() || seen[entry.Name()] {
			continue
		}

		appConfig, err := config.LoadAppConfig(filepath.Join(appsDir, entry.Name()))
		if err != nil || appConfig.App.Main == "" {
			continue
		}

		mainDir := filepath.Join(p.config.RootDir, appConfig.App.Main)
		if _, err := p.findMainFile(mainDir); err != nil {
			// A typo in app.main should fail loudly rather than hide the app.
			return nil, fmt.Errorf("app %s: app.main %q: %w", entry.Name(), appConfig.App.Main, err)
		}

		apps = append(apps, AppInfo{
			Name:      entry.Name(),
			Path:      mainDir,
			Type:      "app",
			AppConfig: appConfig,
		})
	}

	return apps, nil
}

// appEnv returns the app's dev.env, or nil.
func appEnv(app *AppInfo) map[string]string {
	if app.AppConfig == nil {
		return nil
	}

	return app.AppConfig.Dev.Env
}

func (p *DevPlugin) findApp(name string) (*AppInfo, error) {
	apps, err := p.discoverApps()
	if err != nil {
		return nil, err
	}

	for _, app := range apps {
		if app.Name == name {
			return &app, nil
		}
	}

	return nil, fmt.Errorf("app not found: %s", name)
}

func (p *DevPlugin) runApp(ctx cli.CommandContext, app *AppInfo) error {
	// Let the child handle Ctrl-C and exit while this process waits for it,
	// so deferred cleanup in runDev still runs. Notify, unlike Ignore, isn't
	// inherited by the child.
	sig := make(chan os.Signal, 1)

	signal.Notify(sig, terminationSignals...)
	defer signal.Stop(sig)

	// Find the main.go file, then run its whole package.
	mainPath, err := p.findMainFile(app.Path)
	if err != nil {
		return err
	}

	mainPkg := mainPackage(mainPath)

	cmd := exec.CommandContext(ctx.Context(), "go", "run", "-tags", "forge_debug", mainPkg)
	cmd.Dir = p.config.RootDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	cmd.Env = append(os.Environ(),
		"FORGE_DEV=true",
		"FORGE_DEBUG_PORT="+resolveDebugPort(os.Getenv("PORT")),
		"FORGE_DEBUG_WORKSPACE="+p.config.RootDir,
	)

	return cmd.Run()
}

func (p *DevPlugin) runWithWatch(ctx cli.CommandContext, app *AppInfo) error {
	watcher, err := newAppWatcher(p.config, app)
	if err != nil {
		return fmt.Errorf("failed to create watcher: %w", err)
	}
	defer watcher.Close()

	// Setup signal handling (platform-specific signals)
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, terminationSignals...)

	// Setup watcher context
	watchCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var wg sync.WaitGroup

	// Start the app initially
	if err := watcher.Start(ctx); err != nil {
		return fmt.Errorf("failed to start app: %w", err)
	}

	// Watch for file changes.
	wg.Go(func() {
		watcher.Watch(watchCtx, ctx)
	})

	// Wait for interrupt signal
	<-sigChan
	ctx.Println("")
	ctx.Info("Shutting down gracefully...")

	cancel()
	watcher.Stop()
	wg.Wait()

	// Wait for the process to fully terminate before exiting
	// This ensures ports are released and no zombie processes remain
	watcher.WaitForTermination(3 * time.Second)
	ctx.Success("Shutdown complete")

	return nil
}

func (p *DevPlugin) runWithDocker(ctx cli.CommandContext, app *AppInfo, watch bool, port int, network string, extraEnv map[string]string) error {
	// Check Docker is available.
	if err := checkDockerAvailable(ctx.Context()); err != nil {
		return err
	}

	// Find the main file.
	mainFile, err := p.findMainFile(app.Path)
	if err != nil {
		return err
	}

	// Resolve Docker config (project-level + app-level + CLI flag overrides).
	dockerCfg := p.resolveDockerConfig(app, network)

	// The flag overrides config, like --network does above.
	if addr := ctx.String("publish-address"); addr != "" {
		dockerCfg.PublishAddress = addr
	}

	// Extra env never replaces a key the docker config sets. The map is
	// cloned first because resolveDockerConfig shares the project's.
	if len(extraEnv) > 0 {
		env := maps.Clone(dockerCfg.Env)
		if env == nil {
			env = map[string]string{}
		}

		for k, v := range extraEnv {
			if _, ok := env[k]; !ok {
				env[k] = v
			}
		}

		dockerCfg.Env = env
	}

	// Create Docker watcher.
	dw, err := newDockerAppWatcher(p.config, app, dockerCfg, mainFile, port)
	if err != nil {
		return fmt.Errorf("failed to create docker watcher: %w", err)
	}
	defer dw.Close()

	// Setup signal handling (platform-specific signals).
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, terminationSignals...)

	// Build and start the container.
	if err := dw.Start(ctx); err != nil {
		return fmt.Errorf("failed to start docker container: %w", err)
	}

	if !watch {
		// Without watch mode, just wait for signal.
		<-sigChan
		ctx.Println("")
		ctx.Info("Shutting down...")
		dw.Stop(ctx)
		ctx.Success("Shutdown complete")

		return nil
	}

	// Setup watcher context.
	watchCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var wg sync.WaitGroup

	// Watch for file changes.
	wg.Go(func() {
		dw.Watch(watchCtx, ctx)
	})

	// Wait for interrupt signal.
	<-sigChan
	ctx.Println("")
	ctx.Info("Shutting down gracefully...")

	cancel()
	dw.Stop(ctx)
	wg.Wait()

	ctx.Success("Shutdown complete")

	return nil
}

// resolveDockerConfig merges project-level, app-level, and CLI flag Docker config.
func (p *DevPlugin) resolveDockerConfig(app *AppInfo, networkFlag string) *config.DockerDevConfig {
	// Start with project-level config.
	merged := p.config.Dev.Docker

	// Override with app-level config if available.
	if app.AppConfig != nil && app.AppConfig.Dev.Docker != nil {
		appDocker := app.AppConfig.Dev.Docker

		if appDocker.Image != "" {
			merged.Image = appDocker.Image
		}

		if appDocker.Dockerfile != "" {
			merged.Dockerfile = appDocker.Dockerfile
		}

		if appDocker.Network != "" {
			merged.Network = appDocker.Network
		}

		if appDocker.Platform != "" {
			merged.Platform = appDocker.Platform
		}

		if appDocker.PublishAddress != "" {
			merged.PublishAddress = appDocker.PublishAddress
		}

		// Merge maps (app overrides project).
		if len(appDocker.Env) > 0 {
			if merged.Env == nil {
				merged.Env = make(map[string]string)
			}

			maps.Copy(merged.Env, appDocker.Env)
		}

		if len(appDocker.Volumes) > 0 {
			if merged.Volumes == nil {
				merged.Volumes = make(map[string]string)
			}

			maps.Copy(merged.Volumes, appDocker.Volumes)
		}

		if len(appDocker.BuildArgs) > 0 {
			if merged.BuildArgs == nil {
				merged.BuildArgs = make(map[string]string)
			}

			maps.Copy(merged.BuildArgs, appDocker.BuildArgs)
		}
	}

	// CLI flag overrides everything.
	if networkFlag != "" {
		merged.Network = networkFlag
	}

	return &merged
}

// checkDockerAvailable verifies that Docker is installed and the daemon is running.
func checkDockerAvailable(ctx context.Context) error {
	// Check if docker binary exists.
	if _, err := exec.LookPath("docker"); err != nil {
		return errors.New("docker not found in PATH. Install Docker: https://docs.docker.com/get-docker/")
	}

	// Check if daemon is running.
	cmd := exec.CommandContext(ctx, "docker", "info")
	cmd.Stdout = nil
	cmd.Stderr = nil

	if err := cmd.Run(); err != nil {
		return errors.New("docker daemon is not running. Start Docker and try again")
	}

	return nil
}

// mainPackage is the package to build for mainFile: its directory, never the
// file alone. Handing go a single file compiles only that file, so a main
// package split across main.go and siblings fails with "undefined" for
// everything the other files declare.
func mainPackage(mainFile string) string {
	dir := filepath.Dir(mainFile)
	if filepath.IsAbs(dir) || dir == "." || dir == ".." ||
		strings.HasPrefix(dir, "."+string(filepath.Separator)) ||
		strings.HasPrefix(dir, ".."+string(filepath.Separator)) {
		return dir
	}

	// A relative path without a leading ./ reads as an import path to go.
	return "." + string(filepath.Separator) + dir
}

func (p *DevPlugin) findMainFile(dir string) (string, error) {
	// Check for main.go directly
	mainPath := filepath.Join(dir, "main.go")
	if _, err := os.Stat(mainPath); err == nil {
		return mainPath, nil
	}

	// Check for server/main.go or other subdirs
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			subMainPath := filepath.Join(dir, entry.Name(), "main.go")
			if _, err := os.Stat(subMainPath); err == nil {
				return subMainPath, nil
			}
		}
	}

	// Look for any .go file with main function
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
			filePath := filepath.Join(dir, entry.Name())

			content, err := os.ReadFile(filePath)
			if err != nil {
				continue
			}

			if strings.Contains(string(content), "func main()") {
				return filePath, nil
			}
		}
	}

	return "", fmt.Errorf("no main.go found in %s", dir)
}

// appWatcher manages file watching and process lifecycle for hot reload.
type appWatcher struct {
	watcher   *fsnotify.Watcher
	config    *config.ForgeConfig
	app       *AppInfo
	cmd       *exec.Cmd
	mu        sync.Mutex
	debouncer *debouncer
	mainFile  string

	// build compiles the app to out. Nil means goBuild; tests put a stand-in
	// here so a restart can be exercised without compiling a program.
	build func(ctx context.Context, out string) error
}

// newAppWatcher creates a new app watcher.
func newAppWatcher(cfg *config.ForgeConfig, app *AppInfo) (*appWatcher, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("failed to create fsnotify watcher: %w", err)
	}

	// Use delay from config if available, otherwise default to 300ms
	delay := 300 * time.Millisecond
	if cfg.Dev.HotReload.Enabled && cfg.Dev.HotReload.Delay > 0 {
		delay = cfg.Dev.HotReload.Delay
	}

	aw := &appWatcher{
		watcher:   watcher,
		config:    cfg,
		app:       app,
		debouncer: newDebouncer(delay),
	}

	// Find main file
	mainFile, err := aw.findMainFile(app.Path)
	if err != nil {
		watcher.Close()

		return nil, err
	}

	aw.mainFile = mainFile

	// Setup watch directories using shared helper.
	if err := setupWatchersForConfig(watcher, cfg, app.Path); err != nil {
		watcher.Close()

		return nil, err
	}

	return aw, nil
}

// NOTE: setupWatchers, addWatchRecursive, shouldSkipDir, and expandWatchPattern
// have been extracted to dev_shared.go as package-level functions shared with
// dockerAppWatcher.

// buildApp compiles the user's main package and returns two paths: where the
// new binary was written and the stable per-app path in the project's
// .forge/dev directory that the app runs from. The stable path stays
// predictable (helpful for debuggers and codesigning) and old artifacts don't
// accumulate in the OS temp dir.
//
// The binary is written beside the stable path, not over it, so the app that
// is running keeps serving for the whole build, and a build that fails leaves
// it untouched. Start moves the new binary into place once the old app is
// stopped.
func (aw *appWatcher) buildApp(ctx context.Context) (built, binPath string, err error) {
	buildDir := filepath.Join(aw.config.RootDir, ".forge", "dev")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		return "", "", fmt.Errorf("create build dir: %w", err)
	}

	binName := aw.app.Name
	if binName == "" {
		binName = "app"
	}

	if runtime.GOOS == "windows" {
		binName += ".exe"
	}

	binPath = filepath.Join(buildDir, binName)
	built = filepath.Join(buildDir, ".next-"+binName)

	build := aw.build
	if build == nil {
		build = aw.goBuild
	}

	if err := build(ctx, built); err != nil {
		_ = os.Remove(built)

		return "", "", err
	}

	return built, binPath, nil
}

// goBuild runs `go build` for the app's main package, writing the binary to out.
func (aw *appWatcher) goBuild(ctx context.Context, out string) error {
	cmd := exec.CommandContext(ctx, "go", "build", "-tags", "forge_debug", "-o", out, mainPackage(aw.mainFile))
	cmd.Dir = aw.config.RootDir
	cmd.Stdout = os.Stdout

	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go build: %w", err)
	}

	return nil
}

// Start starts the application process.
func (aw *appWatcher) Start(ctx cli.CommandContext) error {
	aw.mu.Lock()
	defer aw.mu.Unlock()

	ctx.Info(fmt.Sprintf("Building %s...", aw.app.Name))

	// Build the binary first, then exec it directly. We deliberately avoid
	// `go run` here: it spawns the compiled binary as a grandchild, and on
	// abrupt shutdown (kill -9 of forge dev, parent shell exit) those
	// grandchildren get reparented to PID 1 and survive with their dispatch
	// loops still hammering the database. Building once and exec'ing the
	// binary directly means there's exactly one process to track and
	// killProcessGroup reliably reaches it.
	//
	// The build runs while the current app is still serving. Stopping it first
	// meant every reload took the app down for the whole build, which for a
	// large binary is a minute or more, and a build that failed left nothing
	// running at all until the next change compiled.
	built, binPath, err := aw.buildApp(ctx.Context())
	if err != nil {
		if aw.cmd != nil {
			ctx.Warning(fmt.Sprintf("Build failed; %s keeps running the previous build", aw.app.Name))
		}

		return fmt.Errorf("build failed: %w", err)
	}

	// Stop the current app now that its replacement is ready.
	if aw.cmd != nil && aw.cmd.Process != nil {
		aw.killProcess()

		// Wait for process to fully terminate and release resources
		// This is crucial for port release and resource cleanup
		waitForProcessTermination(aw.cmd, 2*time.Second)

		// Additional wait for port release (TCP TIME_WAIT state)
		time.Sleep(200 * time.Millisecond)
	}

	// Check if port is available (if PORT env var is set)
	if portStr := os.Getenv("PORT"); portStr != "" {
		if !isPortAvailable(ctx.Context(), portStr) {
			ctx.Warning(fmt.Sprintf("Port %s is still in use, waiting for release...", portStr))

			if err := waitForPort(ctx.Context(), portStr, 5*time.Second); err != nil {
				return fmt.Errorf("port %s is not available: %w", portStr, err)
			}
		}
	}

	// A rename, not a copy over the old file: the old binary may still be
	// mapped by a process on its way out, and macOS can kill a process whose
	// executable is rewritten in place.
	if err := os.Rename(built, binPath); err != nil {
		return fmt.Errorf("move new build into place: %w", err)
	}

	ctx.Success(fmt.Sprintf("Starting %s...", aw.app.Name))

	// The app outlives any one command context: killProcessGroup stops it
	// gracefully on reload and shutdown, and a context cancel would SIGKILL
	// it before it could drain.
	cmd := exec.CommandContext(context.WithoutCancel(ctx.Context()), binPath)
	cmd.Dir = aw.config.RootDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	// Set environment variables for better process control.
	// FORGE_DEBUG_PORT activates the debug server (app port + 1000).
	cmd.Env = append(os.Environ(),
		"FORGE_DEV=true",
		"FORGE_HOT_RELOAD=true",
		"FORGE_DEBUG_PORT="+resolveDebugPort(os.Getenv("PORT")),
		"FORGE_DEBUG_WORKSPACE="+aw.config.RootDir,
	)

	// Set process group to allow killing child processes (platform-specific)
	setupProcessGroup(cmd)

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start process: %w", err)
	}

	aw.cmd = cmd

	// Monitor process in background
	go func() {
		if err := cmd.Wait(); err != nil {
			// Only log if it's not a killed process
			if !strings.Contains(err.Error(), "killed") &&
				!strings.Contains(err.Error(), "signal: killed") &&
				!strings.Contains(err.Error(), "terminated") {
				ctx.Error(fmt.Errorf("process exited: %w", err))
			}
		}
	}()

	// Give the process a moment to start and bind to ports
	time.Sleep(100 * time.Millisecond)

	return nil
}

// Stop stops the application process.
func (aw *appWatcher) Stop() {
	aw.mu.Lock()
	defer aw.mu.Unlock()

	aw.killProcess()
}

// WaitForTermination waits for the process to fully terminate.
func (aw *appWatcher) WaitForTermination(timeout time.Duration) {
	aw.mu.Lock()
	cmd := aw.cmd
	aw.mu.Unlock()

	if cmd == nil || cmd.Process == nil {
		return
	}

	// Wait for the process to exit
	waitForProcessTermination(cmd, timeout)
}

// killProcess kills the running process and its children.
func (aw *appWatcher) killProcess() {
	if aw.cmd == nil || aw.cmd.Process == nil {
		return
	}

	// Kill the process group (platform-specific implementation)
	killProcessGroup(aw.cmd)

	aw.cmd = nil
}

// Watch watches for file changes and triggers restarts.
func (aw *appWatcher) Watch(ctx context.Context, cliCtx cli.CommandContext) {
	cliCtx.Success("Watching for changes... (Ctrl+C to stop)")
	cliCtx.Println("")

	for {
		select {
		case <-ctx.Done():
			return

		case event, ok := <-aw.watcher.Events:
			if !ok {
				return
			}

			// Only process write and create events for .go files.
			if !shouldReloadEvent(event, aw.config, aw.config.RootDir) {
				continue
			}

			// Debounce rapid file changes
			aw.debouncer.Debounce(func() {
				cliCtx.Println("")
				cliCtx.Warning("Detected change in " + filepath.Base(event.Name))

				if err := aw.Start(cliCtx); err != nil {
					cliCtx.Error(fmt.Errorf("restart failed: %w", err))
				}
			})

		case err, ok := <-aw.watcher.Errors:
			if !ok {
				return
			}

			cliCtx.Error(fmt.Errorf("watcher error: %w", err))
		}
	}
}

// NOTE: shouldReload and matchGlobPattern have been extracted to dev_shared.go
// as shouldReloadEvent and matchGlobPattern (package-level functions).

// Close closes the watcher.
func (aw *appWatcher) Close() error {
	aw.Stop()

	return aw.watcher.Close()
}

// findMainFile finds the main.go file for the app.
func (aw *appWatcher) findMainFile(dir string) (string, error) {
	// Check for main.go directly
	mainPath := filepath.Join(dir, "main.go")
	if _, err := os.Stat(mainPath); err == nil {
		return mainPath, nil
	}

	// Check for server/main.go or other subdirs
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			subMainPath := filepath.Join(dir, entry.Name(), "main.go")
			if _, err := os.Stat(subMainPath); err == nil {
				return subMainPath, nil
			}
		}
	}

	// Look for any .go file with main function
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
			filePath := filepath.Join(dir, entry.Name())

			content, err := os.ReadFile(filePath)
			if err != nil {
				continue
			}

			if strings.Contains(string(content), "func main()") {
				return filePath, nil
			}
		}
	}

	return "", fmt.Errorf("no main.go found in %s", dir)
}

// debouncer prevents rapid successive calls.
type debouncer struct {
	mu    sync.Mutex
	timer *time.Timer
	delay time.Duration
}

// newDebouncer creates a new debouncer with the specified delay.
func newDebouncer(delay time.Duration) *debouncer {
	return &debouncer{delay: delay}
}

// Debounce debounces function calls.
func (d *debouncer) Debounce(fn func()) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.timer != nil {
		d.timer.Stop()
	}

	d.timer = time.AfterFunc(d.delay, fn)
}

// Stop cancels a pending debounced call.
//
// Used on shutdown: without it a change observed in the last few hundred
// milliseconds still fires its callback after the watcher has been told to
// stop, printing into a session that has already said goodbye.
func (d *debouncer) Stop() {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
}

// waitForProcessTermination waits for a process to fully terminate.
func waitForProcessTermination(cmd *exec.Cmd, timeout time.Duration) {
	if cmd == nil || cmd.Process == nil {
		return
	}

	done := make(chan struct{})

	go func() {
		// Start's monitor goroutine usually reaps the process first, so this
		// Wait often returns "no child processes". Either way the process is
		// gone, which is all this function needs to know.
		_, _ = cmd.Process.Wait()

		close(done)
	}()

	select {
	case <-done:
		// Process terminated successfully
	case <-time.After(timeout):
		// Timeout - force kill. If this fails the process most likely exited
		// in the gap, and there is no stronger signal left to send.
		_ = cmd.Process.Kill()
	}
}

// isPortAvailable checks if a port is available for binding.
func isPortAvailable(ctx context.Context, port string) bool {
	// Try to bind to the port using lsof
	// This is more reliable than trying to bind since we want to detect
	// ports in TIME_WAIT state as well. The port comes from $PORT, so it goes
	// to lsof as a single argument rather than through a shell.
	//nolint:gosec // G204: fixed binary, and port is one argv entry that no shell interprets.
	cmd := exec.CommandContext(ctx, "lsof", "-i", ":"+port, "-sTCP:LISTEN")
	output, err := cmd.CombinedOutput()

	// If lsof returns nothing or errors, port is available
	return err != nil || len(output) == 0
}

// waitForPort waits for a port to become available.
func waitForPort(ctx context.Context, port string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for time.Now().Before(deadline) {
		if isPortAvailable(ctx, port) {
			return nil
		}

		<-ticker.C
	}

	return errors.New("timeout waiting for port to become available")
}

// resolveDebugPort returns the debug server port given the app's PORT env value.
// The debug port is the app port + 1000 (e.g. app on 8080 → debug on 9080).
// Falls back to "9080" if the app port is unknown or cannot be parsed.
func resolveDebugPort(appPort string) string {
	p := strings.TrimPrefix(appPort, ":")
	if n, err := strconv.Atoi(p); err == nil && n > 0 {
		return strconv.Itoa(n + 1000)
	}

	return "9080"
}
