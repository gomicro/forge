package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/gomicro/forge/confile"
	"github.com/gomicro/forge/vars"
	"github.com/gomicro/scribe"
	"github.com/stretchr/testify/assert"
)

func TestReportError(t *testing.T) {
	t.Parallel()

	exitErr := exec.Command("bash", "-c", "exit 3").Run()

	tests := []struct {
		name     string
		err      error
		wantCode int
		wantOut  string
	}{
		{
			name:     "plain error",
			err:      errors.New("target not found: nope"),
			wantCode: 1,
			wantOut:  "Error: target not found: nope\n",
		},
		{
			name:     "wrapped exit error",
			err:      fmt.Errorf("executing step build: %w", exitErr),
			wantCode: 3,
			wantOut:  "Error: executing step build: exit status 3\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer
			code := reportError(tt.err, &out)

			assert.Equal(t, tt.wantCode, code)
			assert.Equal(t, tt.wantOut, out.String())
		})
	}
}

func TestReportInvalidConfigError(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), confile.DefaultPath)
	config := "project:\n  name: demo\nsteps:\n  build:\n    cmd: echo build\n    cmds: [echo duplicate]\n"
	err := os.WriteFile(path, []byte(config), 0600)
	if !assert.NoError(t, err) {
		return
	}

	_, err = confile.Parse(path)
	var invalidConfigErr *confile.InvalidConfigError
	if !assert.ErrorAs(t, err, &invalidConfigErr) {
		return
	}

	var out bytes.Buffer
	code := reportError(&invalidConfigRunError{configErr: invalidConfigErr}, &out)

	assert.Equal(t, 1, code)
	assert.Equal(t, "Error: forge.yaml is invalid; no steps were run.\ninvalid config:\n  - step 'build': only one of cmd, cmds, or steps may be defined, found cmd, cmds\n", out.String())
}

func TestIgnoreErrorsFlag(t *testing.T) {
	t.Parallel()

	flag := RootCmd.PersistentFlags().Lookup("ignore-errors")
	if assert.NotNil(t, flag) {
		assert.Equal(t, "false", flag.DefValue)
	}
}

func TestExecuteNamedSteps(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		ignoreErrors bool
		wantContinue bool
	}{
		{name: "default remains fail-fast"},
		{
			name:         "continues and collects errors",
			ignoreErrors: true,
			wantContinue: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			steps := map[string]*confile.Step{
				"fail-one": {Cmd: "exit 3"},
				"middle":   {Cmd: "printf 'middle\\n'"},
				"fail-two": {Cmd: "exit 4"},
			}
			v := vars.Vars{}
			var output bytes.Buffer
			scrb, err := scribe.NewScribe(&output, &scribe.Theme{
				Describe: func(s string) string { return s },
				Print:    func(s string) string { return s },
				Error:    func(err error) string { return err.Error() },
			})
			if !assert.NoError(t, err) {
				return
			}

			options := confile.RunOptions{
				Steps: steps, Vars: &v, Scriber: scrb, IgnoreErrors: tt.ignoreErrors, Verbose: true,
			}
			err = executeNamedSteps(context.Background(), []string{"fail-one", "middle", "fail-two"}, steps, options)
			if !assert.Error(t, err) {
				return
			}

			var report bytes.Buffer
			code := reportError(err, &report)
			assert.NotZero(t, code)
			assert.Contains(t, report.String(), "fail-one")
			if tt.wantContinue {
				assert.Contains(t, output.String(), "middle")
				assert.Contains(t, report.String(), "fail-two")
			} else {
				assert.NotContains(t, output.String(), "middle")
				assert.NotContains(t, report.String(), "fail-two")
			}
		})
	}
}
