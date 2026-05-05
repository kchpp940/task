package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/spf13/pflag"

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

	if flags.Import != "" {
		return handleImport(log)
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

func handleImport(log *logger.Logger) error {
	wd, err := os.Getwd()
	if err != nil {
		return err
	}

	targetDir := wd
	if flags.Dir != "" {
		targetDir = flags.Dir
	}

	imp := importer.NewImporter(targetDir)

	strategy, err := importer.ParseStrategy(flags.ImportStrategy)
	if err != nil {
		return err
	}

	var targetPath string
	if flags.Entrypoint != "" {
		targetPath = flags.Entrypoint
	} else {
		targetPath = "Taskfile.yml"
	}

	opts := importer.ImportOptions{
		Strategy:    strategy,
		DryRun:      flags.Dry,
		Precheck:    flags.ImportPrecheck,
		Interactive: flags.Interactive,
	}

	ctx := context.Background()

	if flags.Verbose {
		log.Outf(logger.Default, "Importing tasks from: %s\n", flags.Import)
		log.Outf(logger.Default, "Target Taskfile: %s\n", targetPath)
		log.Outf(logger.Default, "Import strategy: %s\n", strategy)
		if opts.DryRun {
			log.Outf(logger.Yellow, "Dry run mode: no changes will be written\n")
		}
		if opts.Precheck {
			log.Outf(logger.Yellow, "Precheck mode: only validating, no changes will be written\n")
		}
	}

	imported, err := imp.ParseImportFile(ctx, flags.Import)
	if err != nil {
		return err
	}

	existing, err := imp.ReadExistingTaskfile(targetPath)
	if err != nil {
		return err
	}

	merged, result, err := imp.Merge(existing, imported, opts)
	if err != nil {
		if _, ok := err.(*errors.ImportPrecheckError); !ok {
			return err
		}
	}

	result.TaskfileWritten = false
	if result.HasChanges() && !opts.DryRun && !opts.Precheck {
		if err := importer.WriteTaskfile(targetDir, merged, targetPath, opts); err != nil {
			return err
		}
		result.TaskfileWritten = true
	}

	printImportResult(log, result, opts)

	return nil
}

func printImportResult(log *logger.Logger, result *importer.ImportResult, opts importer.ImportOptions) {
	if !flags.Silent {
		if len(result.ImportedTasks) > 0 {
			log.Outf(logger.Green, "Imported %d new task(s):\n", len(result.ImportedTasks))
			for _, task := range result.ImportedTasks {
				log.Outf(logger.Default, "  - %s\n", task)
			}
		}

		if len(result.SkippedTasks) > 0 {
			log.Outf(logger.Yellow, "Skipped %d existing task(s) (strategy: skip):\n", len(result.SkippedTasks))
			for _, task := range result.SkippedTasks {
				log.Outf(logger.Default, "  - %s\n", task)
			}
		}

		if len(result.ReplacedTasks) > 0 {
			log.Outf(logger.Magenta, "Replaced %d existing task(s) (strategy: replace):\n", len(result.ReplacedTasks))
			for _, task := range result.ReplacedTasks {
				log.Outf(logger.Default, "  - %s\n", task)
			}
		}

		if len(result.MergedTasks) > 0 {
			log.Outf(logger.Cyan, "Merged %d existing task(s) (strategy: merge):\n", len(result.MergedTasks))
			for _, task := range result.MergedTasks {
				log.Outf(logger.Default, "  - %s\n", task)
			}
		}

		if len(result.Issues) > 0 {
			log.Outf(logger.Yellow, "\nIssues found during import:\n")
			for _, issue := range result.Issues {
				var color logger.Color
				switch issue.Severity {
				case "error":
					color = logger.Red
				case "warning":
					color = logger.Yellow
				default:
					color = logger.Default
				}
				log.Outf(color, "  [%s] %s: %s\n", issue.Severity, issue.TaskName, issue.Message)
			}
		}

		if result.TaskfileWritten {
			log.Outf(logger.Green, "\nTaskfile updated successfully.\n")
		} else if opts.DryRun || opts.Precheck {
			log.Outf(logger.Yellow, "\nNo changes written (dry-run or precheck mode).\n")
		} else if !result.HasChanges() {
			log.Outf(logger.Default, "\nNo changes needed.\n")
		}
	}
}
