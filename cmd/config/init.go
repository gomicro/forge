package config

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gomicro/forge/confile"

	"github.com/spf13/cobra"
)

type initOptions struct {
	configPath  string
	currentDir  string
	templateDir string
	templateID  string
	explicit    bool
	input       io.Reader
	output      io.Writer
	interactive bool
}

func init() {
	ConfigCmd.AddCommand(initCmd)
	initCmd.Flags().String("template", "", "select a user template by filename (without .tmpl)")
}

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Create a forge.yaml in the current directory",
	Long: `Create forge.yaml from a user template in ~/.forge, or use the built-in
sample if no templates exist. Templates are YAML files named <id>.tmpl:

  name: Go project
  match:
    - '^go\.mod$'
    - any: ['^main\.go$', '^cmd$']
  forge: |
    project:
      name: '[[.ProjectName]]'
    steps:
      build:
        cmd: go build -o {{.Project}} .

Match rules use Go regular expressions against direct child names. Lists and
all groups require every rule; any groups require at least one. Nest all and
any groups as needed. [[.ProjectName]] is the directory name; {{...}} remains
available for Forge runtime variables.

A single match is used automatically. Multiple matches, or no matches, prompt
for a choice. Use --template for explicit or noninteractive selection.`,
	Args: cobra.NoArgs,
	RunE: initFunc,
}

func initFunc(cmd *cobra.Command, args []string) error {
	currentDir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting current working dir: %w", err)
	}

	if confile.Exists(confile.DefaultPath) {
		return errors.New("config file already exists")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("finding home directory: %w", err)
	}

	templateID, err := cmd.Flags().GetString("template")
	if err != nil {
		return fmt.Errorf("reading template option: %w", err)
	}

	templateDir := filepath.Join(home, ".forge")
	input := cmd.InOrStdin()
	file, isFile := input.(*os.File)
	interactive := isFile && isTerminal(file)
	options := initOptions{
		configPath:  confile.DefaultPath,
		currentDir:  currentDir,
		templateDir: templateDir,
		templateID:  templateID,
		explicit:    cmd.Flags().Changed("template"),
		input:       input,
		output:      cmd.ErrOrStderr(),
		interactive: interactive,
	}
	err = initializeWithTemplates(options)
	if err != nil {
		return fmt.Errorf("initializing config file: %w", err)
	}

	return nil
}

func initializeConfig(configPath, currentDir string) error {
	if confile.Exists(configPath) {
		return errors.New("config file already exists")
	}

	projName := filepath.Base(currentDir)
	f := &confile.File{
		Project: &confile.Project{
			Name: projName,
		},
		Steps: map[string]*confile.Step{
			"build": {
				Help: "build the project",
				Cmd:  "echo \"run the build\"",
			},
		},
	}

	content, err := f.Format()
	if err != nil {
		return fmt.Errorf("formatting initialized file: %w", err)
	}

	err = writeNewConfig(configPath, content)
	if err != nil {
		return fmt.Errorf("writing initialized file: %w", err)
	}

	return nil
}

func initializeWithTemplates(options initOptions) error {
	if confile.Exists(options.configPath) {
		return errors.New("config file already exists")
	}

	var selected *initTemplate
	if options.explicit {
		if options.templateID == "." || !filepath.IsLocal(options.templateID) || strings.ContainsAny(options.templateID, `/\`) {
			return errors.New("template ID must be a nonempty filename without path separators")
		}

		path := filepath.Join(options.templateDir, options.templateID+".tmpl")
		tmpl, err := loadTemplate(path)
		if err != nil {
			return fmt.Errorf("loading template %s: %w", path, err)
		}

		selected = tmpl
	} else {
		templates, err := discoverTemplates(options.templateDir)
		if err != nil {
			return fmt.Errorf("discovering templates: %w", err)
		}
		if len(templates) == 0 {
			return initializeConfig(options.configPath, options.currentDir)
		}

		entries, err := os.ReadDir(options.currentDir)
		if err != nil {
			return fmt.Errorf("reading project directory: %w", err)
		}

		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}

		var matches []*initTemplate
		for _, tmpl := range templates {
			if tmpl.Match.matches(names) {
				matches = append(matches, tmpl)
			}
		}

		if len(matches) == 1 {
			selected = matches[0]
		} else {
			choices := matches
			if len(choices) == 0 {
				choices = templates
			}

			selected, err = selectTemplate(choices, options.input, options.output, options.interactive)
			if err != nil {
				return fmt.Errorf("selecting template: %w", err)
			}
		}
	}

	content, err := renderTemplate(selected, filepath.Base(options.currentDir))
	if err != nil {
		return fmt.Errorf("rendering template %s: %w", selected.ID, err)
	}

	_, err = confile.ParseBytes(content)
	if err != nil {
		return fmt.Errorf("validating rendered template %s: %w", selected.ID, err)
	}

	err = writeNewConfig(options.configPath, content)
	if err != nil {
		return fmt.Errorf("writing initialized file: %w", err)
	}

	return nil
}

func selectTemplate(choices []*initTemplate, input io.Reader, output io.Writer, interactive bool) (*initTemplate, error) {
	if !interactive {
		return nil, errors.New("template choice requires an interactive terminal; use --template")
	}

	_, err := fmt.Fprintln(output, "Select a template:")
	if err != nil {
		return nil, fmt.Errorf("writing prompt: %w", err)
	}

	for i, tmpl := range choices {
		_, err = fmt.Fprintf(output, "  %d. %s (%s)\n", i+1, tmpl.Name, tmpl.ID)
		if err != nil {
			return nil, fmt.Errorf("writing choices: %w", err)
		}
	}

	_, err = fmt.Fprint(output, "Choice: ")
	if err != nil {
		return nil, fmt.Errorf("writing prompt: %w", err)
	}

	line, err := bufio.NewReader(input).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("reading choice: %w", err)
	}

	choice, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || choice < 1 || choice > len(choices) {
		return nil, errors.New("invalid template choice")
	}

	return choices[choice-1], nil
}

func writeNewConfig(path string, content []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if errors.Is(err, os.ErrExist) {
		return errors.New("config file already exists")
	}
	if err != nil {
		return fmt.Errorf("creating config: %w", err)
	}

	_, writeErr := file.Write(content)
	info, statErr := file.Stat()
	closeErr := file.Close()
	err = errors.Join(writeErr, statErr, closeErr)
	if err != nil {
		current, currentErr := os.Lstat(path)
		if currentErr == nil && info != nil && os.SameFile(info, current) {
			removeErr := os.Remove(path)
			err = errors.Join(err, removeErr)
		}

		return fmt.Errorf("writing config: %w", err)
	}

	return nil
}
