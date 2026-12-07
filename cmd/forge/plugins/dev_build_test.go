package plugins

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xraph/forge/cmd/forge/config"
)

func TestMainPackage(t *testing.T) {
	sep := string(filepath.Separator)
	abs := filepath.Join(t.TempDir(), "cmd", "api")

	tests := []struct {
		name     string
		mainFile string
		want     string
	}{
		{"absolute path keeps its directory", filepath.Join(abs, "main.go"), abs},
		{"bare relative path gets a ./ prefix", filepath.Join("cmd", "api", "main.go"), "." + sep + filepath.Join("cmd", "api")},
		{"./ relative path is left alone", "." + sep + filepath.Join("cmd", "api", "main.go"), "." + sep + filepath.Join("cmd", "api")},
		{"../ relative path is left alone", ".." + sep + filepath.Join("api", "main.go"), ".." + sep + "api"},
		{"file in the working directory", "main.go", "."},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, mainPackage(tt.mainFile))
		})
	}
}

// A main package split across files used to fail: forge dev handed go build
// main.go alone, so anything a sibling file declared was undefined.
func TestBuildApp_multiFileMainPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go build")
	}

	// Build the temp module on its own, whatever the caller's go.work or flags.
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")

	root := t.TempDir()
	appDir := filepath.Join(root, "cmd", "api")
	require.NoError(t, os.MkdirAll(appDir, 0o755))

	files := map[string]string{
		filepath.Join(root, "go.mod"):     "module example.com/multi\n\ngo 1.22\n",
		filepath.Join(appDir, "main.go"):  "package main\n\nfunc main() { println(greeting()) }\n",
		filepath.Join(appDir, "greet.go"): "package main\n\nfunc greeting() string { return \"hi\" }\n",
	}
	for path, content := range files {
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}

	tests := []struct {
		name     string
		mainFile string
	}{
		{"absolute main file", filepath.Join(appDir, "main.go")},
		{"main file relative to the root", filepath.Join("cmd", "api", "main.go")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			aw := &appWatcher{
				config:   &config.ForgeConfig{RootDir: root},
				app:      &AppInfo{Name: "api"},
				mainFile: tt.mainFile,
			}

			binPath, err := aw.buildApp(context.Background())
			require.NoError(t, err)
			assert.FileExists(t, binPath)
		})
	}
}
