//go:build unix || darwin || linux

package plugins

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xraph/forge/cli"
	"github.com/xraph/forge/cmd/forge/config"
)

// restartContext is the slice of cli.CommandContext that Start uses. Every
// other method is left to the nil embedded interface, so a call this test
// did not expect panics rather than passing quietly.
type restartContext struct {
	cli.CommandContext
}

func (restartContext) Context() context.Context { return context.Background() }
func (restartContext) Success(string)           {}
func (restartContext) Warning(string)           {}
func (restartContext) Info(string)              {}
func (restartContext) Error(error)              {}
func (restartContext) Println(...any)           {}

// A stand-in app: a script that sleeps, so a test can see whether it is still
// running without building a Go program.
const sleeperScript = "#!/bin/sh\nexec sleep 30\n"

func newRestartWatcher(t *testing.T) *appWatcher {
	t.Helper()
	t.Setenv("PORT", "")

	aw := &appWatcher{
		config: &config.ForgeConfig{RootDir: t.TempDir()},
		app:    &AppInfo{Name: "demo"},
	}
	t.Cleanup(aw.Stop)

	return aw
}

// startRunning puts an already running app in place, as if an earlier Start
// had launched it.
func startRunning(t *testing.T, aw *appWatcher) *exec.Cmd {
	t.Helper()

	script := filepath.Join(t.TempDir(), "running")
	require.NoError(t, os.WriteFile(script, []byte(sleeperScript), 0o755))

	cmd := exec.CommandContext(context.Background(), script)
	setupProcessGroup(cmd)
	require.NoError(t, cmd.Start())

	go func() { _ = cmd.Wait() }()

	aw.cmd = cmd

	return cmd
}

func alive(cmd *exec.Cmd) bool {
	return syscall.Kill(cmd.Process.Pid, 0) == nil
}

func TestRestartKeepsTheRunningAppWhenTheBuildFails(t *testing.T) {
	aw := newRestartWatcher(t)
	running := startRunning(t, aw)

	aw.build = func(context.Context, string) error {
		return errors.New("undefined: broken")
	}

	err := aw.Start(restartContext{})

	require.Error(t, err)
	assert.Same(t, running, aw.cmd, "the app that was running stays the current one")
	assert.True(t, alive(running), "a failed build must not stop the app that is serving")
}

func TestRestartBuildsBeforeStoppingTheRunningApp(t *testing.T) {
	aw := newRestartWatcher(t)
	running := startRunning(t, aw)

	var aliveDuringBuild bool

	aw.build = func(_ context.Context, out string) error {
		aliveDuringBuild = alive(running)

		return os.WriteFile(out, []byte(sleeperScript), 0o755)
	}

	require.NoError(t, aw.Start(restartContext{}))

	assert.True(t, aliveDuringBuild, "the old app keeps serving while the new one builds")
	require.NotNil(t, aw.cmd)
	assert.NotSame(t, running, aw.cmd, "the new build replaces the old app")
	assert.True(t, alive(aw.cmd), "the new build is running")
	assert.False(t, alive(running), "the old app is stopped once the new one is ready")

	binPath := filepath.Join(aw.config.RootDir, ".forge", "dev", "demo")
	assert.Equal(t, binPath, aw.cmd.Path, "the app runs from its stable path")
	assert.FileExists(t, binPath)
}
