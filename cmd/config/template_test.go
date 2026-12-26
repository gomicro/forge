package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

const goFixture = `name: Go
match:
  - '^go\.mod$'
  - any:
      - '^main\.go$'
      - all: ['^cmd$', '^go\.sum$']
forge: |
  # project comment
  project:
    name: '[[.ProjectName]]'
  steps:
    build:
      cmd: go build -o {{.Project}} .
`

const rustFixture = `name: Rust
match: ['^Cargo\.toml$']
forge: |
  project:
    name: '[[.ProjectName]]'
  steps:
    build:
      cmd: cargo build
`

func writeFixture(t *testing.T, path, content string) {
	t.Helper()

	err := os.WriteFile(path, []byte(content), 0644)
	if !assert.NoError(t, err) {
		t.FailNow()
	}
}

func TestTemplateMatching(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "go.tmpl")
	writeFixture(t, path, goFixture)
	tmpl, err := loadTemplate(path)
	if !assert.NoError(t, err) {
		t.FailNow()
	}

	tests := []struct {
		name  string
		files []string
		want  bool
	}{
		{name: "first alternative", files: []string{"go.mod", "main.go"}, want: true},
		{name: "nested all", files: []string{"go.mod", "cmd", "go.sum"}, want: true},
		{name: "nested all incomplete", files: []string{"go.mod", "cmd"}, want: false},
		{name: "outer all incomplete", files: []string{"main.go"}, want: false},
		{name: "anchors apply to full child names", files: []string{"mygo.mod", "main.go"}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tmpl.Match.matches(tt.files))
		})
	}
}

func TestInvalidTemplates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		want    string
	}{
		{name: "invalid regex", content: "name: bad\nmatch: ['[']\nforge: test\n", want: "compiling pattern"},
		{name: "missing match", content: "name: bad\nforge: test\n", want: "match must"},
		{name: "empty group", content: "name: bad\nmatch: {any: []}\nforge: test\n", want: "nonempty list"},
		{name: "unknown group", content: "name: bad\nmatch: {not: ['x']}\nforge: test\n", want: "all or any"},
		{name: "unknown field", content: "name: bad\nmatch: ['x']\nforge: test\nextra: true\n", want: "field extra not found"},
		{name: "multiple documents", content: "name: bad\nmatch: ['x']\nforge: test\n---\nname: other\n", want: "exactly one YAML document"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "bad.tmpl")
			writeFixture(t, path, tt.content)
			_, err := loadTemplate(path)
			assert.ErrorContains(t, err, tt.want)
		})
	}
}

func TestInitializeWithTemplates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		templates   map[string]string
		project     []string
		id          string
		explicit    bool
		interactive bool
		input       string
		existing    string
		want        string
		wantErr     string
	}{
		{name: "built-in fallback", want: `cmd: echo "run the build"`},
		{name: "sole match", templates: map[string]string{"go": goFixture, "rust": rustFixture}, project: []string{"go.mod", "main.go"}, want: "cmd: go build -o {{.Project}} ."},
		{name: "multiple matches prompt", templates: map[string]string{"go": goFixture, "rust": rustFixture}, project: []string{"go.mod", "main.go", "Cargo.toml"}, interactive: true, input: "2\n", want: "cmd: cargo build"},
		{name: "no matches prompt", templates: map[string]string{"go": goFixture, "rust": rustFixture}, interactive: true, input: "1\n", want: "# project comment"},
		{name: "multiple matches noninteractive", templates: map[string]string{"go": goFixture, "rust": rustFixture}, project: []string{"go.mod", "main.go", "Cargo.toml"}, wantErr: "use --template"},
		{name: "no matches noninteractive", templates: map[string]string{"go": goFixture}, wantErr: "use --template"},
		{name: "explicit ignores unrelated invalid template", templates: map[string]string{"go": goFixture, "bad": "invalid: ["}, id: "go", explicit: true, want: "cmd: go build -o {{.Project}} ."},
		{name: "discovery rejects invalid template", templates: map[string]string{"go": goFixture, "bad": "invalid: ["}, wantErr: "bad.tmpl"},
		{name: "missing explicit template", id: "missing", explicit: true, wantErr: "missing.tmpl"},
		{name: "explicit path traversal", id: "../go", explicit: true, wantErr: "template ID"},
		{name: "invalid choice", templates: map[string]string{"go": goFixture}, interactive: true, input: "9\n", wantErr: "invalid template choice"},
		{name: "invalid rendered config", templates: map[string]string{"go": strings.Replace(goFixture, "cmd: go build -o {{.Project}} .", "pre: [missing]", 1)}, id: "go", explicit: true, wantErr: "validating rendered template"},
		{name: "invalid go template", templates: map[string]string{"go": strings.Replace(goFixture, "[[.ProjectName]]", "[[.Unknown]]", 1)}, id: "go", explicit: true, wantErr: "rendering template"},
		{name: "existing config", existing: "do not replace", wantErr: "config file already exists"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			base := t.TempDir()
			projectDir := filepath.Join(base, "my-project")
			templateDir := filepath.Join(base, "templates")
			if !assert.NoError(t, os.Mkdir(projectDir, 0755)) {
				t.FailNow()
			}
			if len(tt.templates) > 0 {
				if !assert.NoError(t, os.Mkdir(templateDir, 0755)) {
					t.FailNow()
				}
			}
			for name, content := range tt.templates {
				writeFixture(t, filepath.Join(templateDir, name+".tmpl"), content)
			}
			for _, name := range tt.project {
				writeFixture(t, filepath.Join(projectDir, name), "")
			}

			outputPath := filepath.Join(projectDir, "forge.yaml")
			if tt.existing != "" {
				writeFixture(t, outputPath, tt.existing)
			}
			var prompt bytes.Buffer
			options := initOptions{
				configPath:  outputPath,
				currentDir:  projectDir,
				templateDir: templateDir,
				templateID:  tt.id,
				explicit:    tt.explicit,
				input:       strings.NewReader(tt.input),
				output:      &prompt,
				interactive: tt.interactive,
			}
			err := initializeWithTemplates(options)
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				if tt.existing != "" {
					content, readErr := os.ReadFile(outputPath)
					if !assert.NoError(t, readErr) {
						t.FailNow()
					}
					assert.Equal(t, tt.existing, string(content))
				} else {
					_, statErr := os.Stat(outputPath)
					assert.ErrorIs(t, statErr, os.ErrNotExist)
				}
				return
			}

			if !assert.NoError(t, err) {
				t.FailNow()
			}
			content, err := os.ReadFile(outputPath)
			if !assert.NoError(t, err) {
				t.FailNow()
			}
			assert.Contains(t, string(content), tt.want)
			assert.Contains(t, string(content), "my-project")
			if tt.interactive {
				assert.Contains(t, prompt.String(), "Select a template:")
			}
		})
	}
}

func TestWriteNewConfigDoesNotOverwrite(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "forge.yaml")
	writeFixture(t, path, "original")
	err := writeNewConfig(path, []byte("replacement"))
	assert.ErrorContains(t, err, "already exists")
	content, err := os.ReadFile(path)
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	assert.Equal(t, "original", string(content))
}

func TestTemplateDirectoryError(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "not-a-directory")
	writeFixture(t, path, "file")
	_, err := discoverTemplates(path)
	if !assert.Error(t, err) {
		t.FailNow()
	}
	assert.Contains(t, fmt.Sprint(err), "reading template directory")
}

func TestNonTerminalInput(t *testing.T) {
	t.Parallel()

	file, err := os.Open(os.DevNull)
	if !assert.NoError(t, err) {
		return
	}
	t.Cleanup(func() {
		assert.NoError(t, file.Close())
	})
	assert.False(t, isTerminal(file))
}
