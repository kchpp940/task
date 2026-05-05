package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/spf13/pflag"
	"go.yaml.in/yaml/v3"

	"github.com/go-task/task/v3"
	"github.com/go-task/task/v3/args"
	"github.com/go-task/task/v3/errors"
	"github.com/go-task/task/v3/experiments"
	"github.com/go-task/task/v3/importer"
	"github.com/go-task/task/v3/internal/filepathext"
	"github.com/go-task/task/v3/internal/flags"
	"github.com/go-task/task/v3/internal/logger"
	"github.com/go-task/task/v3/internal/version"
	"github.com/go-task/task/v3/taskfile/ast"
)

func main() {
	if err := run(); err != nil {
		l := &logger.Logger{
			Stdout:  os.Stdout,
			Stderr:  os.Stderr,
			Verbose: flags.Verbose,
			Color:   flags.Color,
		}
		if err, ok := err.(*errors.TaskRunError); ok && flags.ExitCode {
			emitCIErrorAnnotation(err)
			l.Errf(logger.Red, "%v\n", err)
			os.Exit(err.TaskExitCode())
		}
		if err, ok := err.(errors.TaskError); ok {
			emitCIErrorAnnotation(err)
			l.Errf(logger.Red, "%v\n", err)
			os.Exit(err.Code())
		}
		emitCIErrorAnnotation(err)
		l.Errf(logger.Red, "%v\n", err)
		os.Exit(errors.CodeUnknown)
	}
	os.Exit(errors.CodeOk)
}

// emitCIErrorAnnotation emits an error annotation for supported CI providers.
func emitCIErrorAnnotation(err error) {
	if isGA, _ := strconv.ParseBool(os.Getenv("GITHUB_ACTIONS")); !isGA {
		return
	}
	if e, ok := err.(*errors.TaskRunError); ok {
		fmt.Fprintf(os.Stdout, "::error title=Task '%s' failed::%v\n", e.TaskName, e.Err)
		return
	}
	fmt.Fprintf(os.Stdout, "::error title=Task failed::%v\n", err)
}

func run() error {
	log := &logger.Logger{
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Verbose: flags.Verbose,
		Color:   flags.Color,
	}

	if err := flags.Validate(); err != nil {
		return err
	}

	if err := experiments.Validate(); err != nil {
		log.Warnf("%s\n", err.Error())
	}

	if flags.Version {
		fmt.Println(version.GetVersionWithBuildInfo())
		return nil
	}

	if flags.Help {
		pflag.Usage()
		return nil
	}

	if flags.Experiments {
		return log.PrintExperiments()
	}

	if flags.Init {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		args, _, err := args.Get()
		if err != nil {
			return err
		}
		path := wd
		if len(args) > 0 {
			name := args[0]
			if filepathext.IsExtOnly(name) {
				name = filepathext.SmartJoin(filepath.Dir(name), "Taskfile"+filepath.Ext(name))
			}
			path = filepathext.SmartJoin(wd, name)
		}
		finalPath, err := task.InitTaskfile(path)
		if err != nil {
			return err
		}
		if !flags.Silent {
			if flags.Verbose {
				log.Outf(logger.Default, "%s\n", task.DefaultTaskfile)
			}
			log.Outf(logger.Green, "Taskfile created: %s\n", filepathext.TryAbsToRel(finalPath))
		}
		return nil
	}

	if flags.Completion != "" {
		script, err := task.Completion(flags.Completion)
		if err != nil {
			return err
		}
		fmt.Println(script)
		return nil
	}

	e := task.NewExecutor(
		flags.WithFlags(),
		task.WithVersionCheck(true),
	)
	if err := e.Setup(); err != nil {
		return err
	}

	if flags.ClearCache {
		cachePath := filepath.Join(e.TempDir.Remote, "remote")
		return os.RemoveAll(cachePath)
	}

	if importOpts := flags.GetImportOptions(); importOpts != nil {
		importerOpts := &importer.ImportOptions{
			FilePath: importOpts.FilePath,
			Format:   importer.ImportFormat(importOpts.Format),
			Precheck: importOpts.Precheck || importOpts.DryRun,
			DryRun:   importOpts.DryRun,
		}
		switch importOpts.MergePolicy {
		case "replace":
			importerOpts.MergePolicy = importer.MergePolicyReplace
		case "merge":
			importerOpts.MergePolicy = importer.MergePolicyMerge
		case "skip":
			fallthrough
		default:
			importerOpts.MergePolicy = importer.MergePolicySkip
		}

		result, err := importer.ImportTasks(e.Taskfile.Tasks, importerOpts)
		if err != nil {
			return err
		}

		if importOpts.Output == "json" {
			output, err := json.MarshalIndent(result, "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(output))
		} else {
			printImportResult(log, result)
		}

		if !result.Success {
			os.Exit(errors.CodeImportPrecheckFailed)
		}

		if importOpts.DryRun || importOpts.Precheck {
			return nil
		}

		if err := saveTaskfile(e.Taskfile); err != nil {
			return err
		}

		return nil
	}

	listOptions := task.NewListOptions(
		flags.List,
		flags.ListAll,
		flags.ListJson,
		flags.NoStatus,
		flags.Nested,
	)
	if listOptions.ShouldListTasks() {
		if flags.Silent {
			return e.ListTaskNames(flags.ListAll)
		}
		foundTasks, err := e.ListTasks(listOptions)
		if err != nil {
			return err
		}
		if !foundTasks {
			os.Exit(errors.CodeUnknown)
		}
		return nil
	}

	// Parse the remaining arguments
	cliArgsPreDash, cliArgsPostDash, err := args.Get()
	if err != nil {
		return err
	}
	calls, globals := args.Parse(cliArgsPreDash...)

	// If there are no calls, run the default task instead
	if len(calls) == 0 {
		calls = append(calls, &task.Call{Task: "default"})
	}

	// Merge CLI variables first (e.g. FOO=bar) so they take priority over Taskfile defaults
	e.Taskfile.Vars.Merge(globals, nil)

	// Then ReverseMerge special variables so they're available for templating
	cliArgsPostDashQuoted, err := args.ToQuotedString(cliArgsPostDash)
	if err != nil {
		return err
	}
	specialVars := ast.NewVars()
	specialVars.Set("CLI_ARGS", ast.Var{Value: cliArgsPostDashQuoted})
	specialVars.Set("CLI_ARGS_LIST", ast.Var{Value: cliArgsPostDash})
	specialVars.Set("CLI_FORCE", ast.Var{Value: flags.Force || flags.ForceAll})
	specialVars.Set("CLI_SILENT", ast.Var{Value: flags.Silent})
	specialVars.Set("CLI_VERBOSE", ast.Var{Value: flags.Verbose})
	specialVars.Set("CLI_OFFLINE", ast.Var{Value: flags.Offline})
	specialVars.Set("CLI_ASSUME_YES", ast.Var{Value: flags.AssumeYes})
	e.Taskfile.Vars.ReverseMerge(specialVars, nil)
	if !flags.Watch {
		e.InterceptInterruptSignals()
	}

	ctx := context.Background()

	if flags.Status {
		return e.Status(ctx, calls...)
	}

	return e.Run(ctx, calls...)
}

func saveTaskfile(tf *ast.Taskfile) error {
	if tf.Location == "" {
		return errors.New("task: cannot save Taskfile - no location available")
	}

	type serializableTaskfile struct {
		Version  string        `yaml:"version"`
		Output   ast.Output    `yaml:"output,omitempty"`
		Method   string        `yaml:"method,omitempty"`
		Includes *ast.Includes `yaml:"includes,omitempty"`
		Set      []string      `yaml:"set,omitempty"`
		Shopt    []string      `yaml:"shopt,omitempty"`
		Vars     *ast.Vars     `yaml:"vars,omitempty"`
		Env      *ast.Vars     `yaml:"env,omitempty"`
		Tasks    *ast.Tasks    `yaml:"tasks"`
		Silent   bool          `yaml:"silent,omitempty"`
		Dotenv   []string      `yaml:"dotenv,omitempty"`
		Run      string        `yaml:"run,omitempty"`
	}

	stf := &serializableTaskfile{
		Version:  "3",
		Output:   tf.Output,
		Method:   tf.Method,
		Includes: tf.Includes,
		Set:      tf.Set,
		Shopt:    tf.Shopt,
		Vars:     tf.Vars,
		Env:      tf.Env,
		Tasks:    tf.Tasks,
		Silent:   tf.Silent,
		Dotenv:   tf.Dotenv,
		Run:      tf.Run,
	}
	if tf.Version != nil {
		stf.Version = tf.Version.String()
	}

	data, err := yaml.Marshal(stf)
	if err != nil {
		return err
	}

	return os.WriteFile(tf.Location, data, 0644)
}

func printImportResult(log *logger.Logger, result *importer.ImportResult) {
	if result.Success {
		log.Outf(logger.Green, "✓ Import successful\n")
	} else {
		log.Outf(logger.Red, "✗ Import failed\n")
	}

	if len(result.NewTasks) > 0 {
		log.Outf(logger.Default, "\nNew tasks (%d):\n", len(result.NewTasks))
		for _, name := range result.NewTasks {
			log.Outf(logger.Default, "  + %s\n", name)
		}
	}

	if len(result.Updated) > 0 {
		log.Outf(logger.Default, "\nUpdated tasks (%d):\n", len(result.Updated))
		for _, name := range result.Updated {
			log.Outf(logger.Default, "  ~ %s\n", name)
		}
	}

	if len(result.Warnings) > 0 {
		log.Outf(logger.Yellow, "\nWarnings (%d):\n", len(result.Warnings))
		for _, w := range result.Warnings {
			if w.TaskName != "" {
				log.Outf(logger.Yellow, "  [%s] %s\n", w.TaskName, w.Message)
			} else {
				log.Outf(logger.Yellow, "  %s\n", w.Message)
			}
		}
	}

	if len(result.Errors) > 0 {
		log.Outf(logger.Red, "\nErrors (%d):\n", len(result.Errors))
		for _, e := range result.Errors {
			if e.TaskName != "" {
				log.Outf(logger.Red, "  [%s] %s: %s\n", e.TaskName, e.Code, e.Message)
			} else {
				log.Outf(logger.Red, "  %s: %s\n", e.Code, e.Message)
			}
		}
	}

	if result.Precheck != nil {
		log.Outf(logger.Default, "\nPrecheck Summary:\n")
		log.Outf(logger.Default, "  Total tasks: %d\n", result.Precheck.TotalTasks)
		log.Outf(logger.Default, "  Valid tasks: %d\n", result.Precheck.ValidTasks)
		if result.Precheck.Dependencies != nil {
			if result.Precheck.Dependencies.HasCycle {
				log.Outf(logger.Red, "  Cycle detected: %v\n", result.Precheck.Dependencies.CyclePath)
			}
			if len(result.Precheck.Dependencies.Topological) > 0 {
				log.Outf(logger.Default, "  Dependency order: %v\n", result.Precheck.Dependencies.Topological)
			}
		}
	}
}
