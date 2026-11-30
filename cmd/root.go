package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"

	"github.com/gomicro/forge/cmd/config"
	"github.com/gomicro/forge/confile"
	"github.com/gomicro/scribe"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func init() {
	cobra.OnInitialize(initEnvs)

	RootCmd.AddCommand(config.ConfigCmd)
	RootCmd.AddCommand(newSkillsCommand())

	RootCmd.PersistentFlags().BoolP("verbose", "v", false, "show more verbose output")
	err := viper.BindPFlag("verbose", RootCmd.PersistentFlags().Lookup("verbose"))
	if err != nil {
		fmt.Printf("Error setting up: %s\n", err)
		os.Exit(1)
	}

	RootCmd.PersistentFlags().Bool("solo", false, "run a step solo, without its pre or post steps")
	err = viper.BindPFlag("solo", RootCmd.PersistentFlags().Lookup("solo"))
	if err != nil {
		fmt.Printf("Error setting up: %s\n", err)
		os.Exit(1)
	}

	RootCmd.PersistentFlags().Bool("no-pre", false, "skip running pre steps")
	err = viper.BindPFlag("no-pre", RootCmd.PersistentFlags().Lookup("no-pre"))
	if err != nil {
		fmt.Printf("Error setting up: %s\n", err)
		os.Exit(1)
	}

	RootCmd.PersistentFlags().Bool("no-post", false, "skip running post steps")
	err = viper.BindPFlag("no-post", RootCmd.PersistentFlags().Lookup("no-post"))
	if err != nil {
		fmt.Printf("Error setting up: %s\n", err)
		os.Exit(1)
	}

	RootCmd.PersistentFlags().Bool("recursive", false, "apply --solo, --no-pre, and --no-post to nested steps")
	err = viper.BindPFlag("recursive", RootCmd.PersistentFlags().Lookup("recursive"))
	if err != nil {
		fmt.Printf("Error setting up: %s\n", err)
		os.Exit(1)
	}

	RootCmd.PersistentFlags().Bool("ignore-errors", false, "continue after failed steps and report errors at the end")
	err = viper.BindPFlag("ignore-errors", RootCmd.PersistentFlags().Lookup("ignore-errors"))
	if err != nil {
		fmt.Printf("Error setting up: %s\n", err)
		os.Exit(1)
	}
}

func initEnvs() {
}

// RootCmd represents the base command without any params on it.
var RootCmd = &cobra.Command{
	Use:   "forge <step> [step]...",
	Short: "Run one or more steps defined in forge.yaml",
	Long: `forge reads forge.yaml in the current directory and executes the named step(s) in order.

Steps are defined under the steps: key in forge.yaml. Each step can run a shell command,
reference sub-steps, or define pre/post hooks. Pass --verbose to see each command as it runs.
Hook-skipping flags apply to named steps; pass --recursive to also apply them to nested steps.
Pass --ignore-errors to continue with later steps after a failure and report failures when execution ends.`,
	Args:              cobra.MinimumNArgs(1),
	RunE:              rootFunc,
	ValidArgsFunction: validArgsFunc,
	SilenceUsage:      true,
	SilenceErrors:     true,
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	err := RootCmd.Execute()
	if err != nil {
		os.Exit(reportError(err, os.Stderr))
	}
}

// reportError writes err to w and returns the exit code the process should
// use, propagating a failed command's own exit code when one is available.
func reportError(err error, w io.Writer) int {
	var configErr *invalidConfigRunError
	if errors.As(err, &configErr) {
		fmt.Fprintln(w, "Error: forge.yaml is invalid; no steps were run.")
		fmt.Fprintf(w, "%v\n", configErr.configErr)

		return 1
	}

	fmt.Fprintf(w, "Error: %v\n", err)

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}

	return 1
}

type invalidConfigRunError struct {
	configErr *confile.InvalidConfigError
}

func (e *invalidConfigRunError) Error() string {
	return e.configErr.Error()
}

func (e *invalidConfigRunError) Unwrap() error {
	return e.configErr
}

var forgeTheme = &scribe.Theme{
	Describe: func(s string) string {
		return "\033[1;36m" + s + "\033[0m"
	},
	Print: func(s string) string {
		return "\033[2m" + s + "\033[0m"
	},
	Error: func(err error) string {
		return "\033[1;31m" + err.Error() + "\033[0m"
	},
}

func rootFunc(cmd *cobra.Command, args []string) error {
	verbose := viper.GetBool("verbose")

	writer := io.Writer(io.Discard)
	if verbose {
		writer = os.Stdout
	}

	scrb, err := scribe.NewScribe(writer, forgeTheme)
	if err != nil {
		return fmt.Errorf("setting up output: %w", err)
	}

	conf, err := confile.Parse(confile.DefaultPath)
	if err != nil {
		var configErr *confile.InvalidConfigError
		if errors.As(err, &configErr) {
			return &invalidConfigRunError{configErr: configErr}
		}

		return fmt.Errorf("loading config: %w", err)
	}

	for _, a := range args {
		_, found := conf.Steps[a]
		if !found {
			return fmt.Errorf("target not found: %v", a)
		}
	}

	dir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting working directory: %w", err)
	}

	err = conf.ResolveVars(dir)
	if err != nil {
		return fmt.Errorf("resolving template variables: %w", err)
	}

	options := confile.RunOptions{
		Steps:        conf.Steps,
		ProjectEnvs:  conf.Envs,
		Shell:        conf.Project.Shell,
		Vars:         conf.Vars,
		Scriber:      scrb,
		Stdin:        os.Stdin,
		IgnoreErrors: conf.Project.IgnoreErrors || viper.GetBool("ignore-errors"),
		SkipPre:      viper.GetBool("solo") || viper.GetBool("no-pre"),
		SkipPost:     viper.GetBool("solo") || viper.GetBool("no-post"),
		Recursive:    viper.GetBool("recursive"),
		Verbose:      verbose,
	}

	err = executeNamedSteps(cmd.Context(), args, conf.Steps, options)
	if err != nil {
		return err
	}

	fmt.Fprintln(writer)

	return nil
}

func executeNamedSteps(ctx context.Context, names []string, steps map[string]*confile.Step, options confile.RunOptions) error {
	var failures []error

	for _, name := range names {
		err := steps[name].Execute(ctx, name, options)
		if err != nil {
			err = fmt.Errorf("executing step %v: %w", name, err)
			if !options.IgnoreErrors {
				return err
			}

			failures = append(failures, err)
		}
	}

	return errors.Join(failures...)
}

func validArgsFunc(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	return argStrings(), cobra.ShellCompDirectiveNoFileComp
}

func argStrings() []string {
	conf, err := confile.Parse(confile.DefaultPath)
	if err != nil {
		return nil
	}

	sorted := make([]string, 0, len(conf.Steps))

	for s := range conf.Steps {
		sorted = append(sorted, s)
	}

	sort.Strings(sorted)

	args := make([]string, 0, len(sorted))

	for _, t := range sorted {
		var help string

		help = conf.Steps[t].Help
		if help == "" {
			help = conf.Steps[t].Cmd
		}

		args = append(args, t+"\t"+help)
	}

	return args
}
