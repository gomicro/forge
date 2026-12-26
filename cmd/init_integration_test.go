package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestConfigInitCLI(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	binary := filepath.Join(dir, "forge")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}

	build := exec.Command("go", "build", "-o", binary, "..")
	out, err := build.CombinedOutput()
	if !assert.NoError(t, err, string(out)) {
		return
	}

	home := filepath.Join(dir, "home")
	templates := filepath.Join(home, ".forge")
	project := filepath.Join(dir, "project")
	err = os.MkdirAll(templates, 0755)
	if !assert.NoError(t, err) {
		return
	}
	err = os.Mkdir(project, 0755)
	if !assert.NoError(t, err) {
		return
	}

	content := `name: Go
match: ['^go\.mod$']
forge: |
  project:
    name: '[[.ProjectName]]'
  steps:
    build:
      cmd: go build -o {{.Project}} .
`
	err = os.WriteFile(filepath.Join(templates, "go.tmpl"), []byte(content), 0644)
	if !assert.NoError(t, err) {
		return
	}

	run := func(args ...string) ([]byte, error) {
		command := exec.Command(binary, args...)
		command.Dir = project
		command.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home)
		return command.CombinedOutput()
	}

	out, err = run("config", "init")
	if !assert.Error(t, err) {
		return
	}
	assert.Contains(t, string(out), "use --template")

	out, err = run("config", "init", "--template", "go")
	if !assert.NoError(t, err, string(out)) {
		return
	}
	generated, err := os.ReadFile(filepath.Join(project, "forge.yaml"))
	if !assert.NoError(t, err) {
		return
	}
	assert.Contains(t, string(generated), "name: 'project'")
	assert.Contains(t, string(generated), "{{.Project}}")

	out, err = run("config", "init", "--template", "go")
	assert.Error(t, err)
	assert.Contains(t, string(out), "config file already exists")

	project = filepath.Join(dir, "auto-project")
	err = os.Mkdir(project, 0755)
	if !assert.NoError(t, err) {
		return
	}
	err = os.WriteFile(filepath.Join(project, "go.mod"), nil, 0644)
	if !assert.NoError(t, err) {
		return
	}
	out, err = run("config", "init")
	if !assert.NoError(t, err, string(out)) {
		return
	}
	generated, err = os.ReadFile(filepath.Join(project, "forge.yaml"))
	if !assert.NoError(t, err) {
		return
	}
	assert.Contains(t, string(generated), "name: 'auto-project'")
}
