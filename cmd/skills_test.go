package cmd

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
)

func runSkillsCommand(t *testing.T, args ...string) (string, error) {
	t.Helper()

	root := &cobra.Command{Use: "forge", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newSkillsCommand())
	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs(args)
	err := root.Execute()
	return output.String(), err
}

func TestSkillsNoWrites(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		args      []string
		outputDir bool
		wantError bool
	}{
		{name: "group help", args: []string{"skills"}},
		{name: "explicit group help", args: []string{"skills", "--help"}},
		{name: "dump help", args: []string{"skills", "dump", "--help"}, outputDir: true},
		{name: "missing destination", args: []string{"skills", "dump"}, wantError: true},
		{name: "empty destination", args: []string{"skills", "dump", "--output-dir="}, wantError: true},
		{name: "blank destination", args: []string{"skills", "dump", "--output-dir", " "}, wantError: true},
		{name: "unexpected argument", args: []string{"skills", "dump", "extra"}, outputDir: true, wantError: true},
		{name: "unknown flag", args: []string{"skills", "dump", "--unknown"}, outputDir: true, wantError: true},
		{name: "unknown subcommand", args: []string{"skills", "unknown"}, wantError: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			base := t.TempDir()
			args := slices.Clone(tc.args)
			if tc.outputDir {
				args = append(args, "--output-dir", filepath.Join(base, "absent"))
			}

			out, err := runSkillsCommand(t, args...)
			if tc.wantError {
				assert.Error(t, err, out)
			} else {
				assert.NoError(t, err, out)
				assert.Contains(t, out, "dump")
			}

			entries, err := os.ReadDir(base)
			assert.NoError(t, err)
			assert.Empty(t, entries)
		})
	}
}

type skillsFailedWriter struct{}

func (skillsFailedWriter) Write(data []byte) (int, error) {
	return 0, io.ErrClosedPipe
}

func TestSkillsOutputFailure(t *testing.T) {
	t.Parallel()

	command := newSkillsCommand()
	command.SetOut(skillsFailedWriter{})
	command.SetErr(io.Discard)
	command.SetArgs([]string{"dump", "--output-dir", t.TempDir()})
	err := command.Execute()
	assert.ErrorIs(t, err, io.ErrClosedPipe)
}

func runProcess(t *testing.T, dir, executable string, env []string, args ...string) (string, error) {
	t.Helper()

	command := exec.Command(executable, args...)
	command.Dir = dir
	command.Env = env
	output, err := command.CombinedOutput()
	return string(output), err
}

func TestSkillsCLI(t *testing.T) {
	t.Parallel()

	binary := filepath.Join(t.TempDir(), "forge")
	build := exec.Command("go", "build", "-o", binary, "..")
	out, err := build.CombinedOutput()
	if !assert.NoError(t, err, string(out)) {
		return
	}

	dir := t.TempDir()
	env := append(os.Environ(), "PATH="+t.TempDir())
	output, err := runProcess(t, dir, binary, env, "skills", "dump", "--output-dir", "nested/export")
	if !assert.NoError(t, err, output) {
		return
	}

	path := filepath.Join(dir, "nested", "export", "forge", "SKILL.md")
	got, err := os.ReadFile(path)
	assert.NoError(t, err)
	source, err := os.ReadFile("../skills/forge/SKILL.md")
	assert.NoError(t, err)
	assert.Equal(t, source, got)
	assert.Contains(t, output, filepath.Join("nested", "export", "forge", "SKILL.md"))

	err = os.WriteFile(path, []byte("customized"), 0644)
	assert.NoError(t, err)
	output, err = runProcess(t, dir, binary, env, "skills", "dump", "--output-dir", "nested/export")
	assert.Error(t, err, output)
	assert.Contains(t, output, "--force")
	got, err = os.ReadFile(path)
	assert.NoError(t, err)
	assert.Equal(t, "customized", string(got))

	output, err = runProcess(t, dir, binary, env, "skills", "dump", "--output-dir", "nested/export", "--force")
	assert.NoError(t, err, output)
	got, err = os.ReadFile(path)
	assert.NoError(t, err)
	assert.Equal(t, source, got)

	output, err = runProcess(t, dir, binary, env, "help", "skills", "dump")
	assert.NoError(t, err, output)
	assert.Contains(t, output, "--output-dir")

	for _, args := range [][]string{
		{"init", "-q"},
		{"-c", "user.name=Forge Test", "-c", "user.email=forge@example.invalid", "commit", "--allow-empty", "-qm", "initial"},
	} {
		output, err = runProcess(t, dir, "git", os.Environ(), args...)
		if !assert.NoError(t, err, output) {
			return
		}
	}

	config := "project:\n  name: test\nsteps:\n  skills:\n    cmd: 'printf skills > skills-ran'\n  normal:\n    cmd: 'printf normal > normal-ran'\n  parent:\n    steps: [skills]\n"
	err = os.WriteFile(filepath.Join(dir, "forge.yaml"), []byte(config), 0644)
	assert.NoError(t, err)

	output, err = runProcess(t, dir, binary, os.Environ(), "skills")
	assert.NoError(t, err, output)
	assert.Contains(t, output, "dump")
	_, err = os.Stat(filepath.Join(dir, "skills-ran"))
	assert.True(t, errors.Is(err, os.ErrNotExist))

	output, err = runProcess(t, dir, binary, os.Environ(), "normal", "skills")
	assert.NoError(t, err, output)
	_, err = os.Stat(filepath.Join(dir, "normal-ran"))
	assert.NoError(t, err)
	err = os.Remove(filepath.Join(dir, "skills-ran"))
	assert.NoError(t, err)

	output, err = runProcess(t, dir, binary, os.Environ(), "parent")
	assert.NoError(t, err, output)
	_, err = os.Stat(filepath.Join(dir, "skills-ran"))
	assert.NoError(t, err)
}
