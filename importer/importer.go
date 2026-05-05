package importer

import (
	"context"
	"fmt"
	"os"
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/go-task/task/v3/errors"
	"github.com/go-task/task/v3/internal/deepcopy"
	"github.com/go-task/task/v3/internal/filepathext"
	"github.com/go-task/task/v3/taskfile/ast"
)

type ImportStrategy string

const (
	StrategySkip    ImportStrategy = "skip"
	StrategyReplace ImportStrategy = "replace"
	StrategyMerge   ImportStrategy = "merge"
)

var ValidStrategies = []ImportStrategy{StrategySkip, StrategyReplace, StrategyMerge}

type ImportOptions struct {
	Strategy    ImportStrategy
	DryRun      bool
	Precheck    bool
	Interactive bool
}

type ImportResult struct {
	ImportedTasks   []string
	SkippedTasks    []string
	ReplacedTasks   []string
	MergedTasks     []string
	Conflicts       []string
	Issues          []errors.ImportIssue
	TaskfileWritten bool
}

func (r *ImportResult) HasChanges() bool {
	return len(r.ImportedTasks) > 0 || len(r.ReplacedTasks) > 0 || len(r.MergedTasks) > 0
}

type Importer struct {
	baseDir string
}

func NewImporter(baseDir string) *Importer {
	return &Importer{
		baseDir: baseDir,
	}
}

func (i *Importer) ParseImportFile(ctx context.Context, path string) (*ast.Taskfile, error) {
	absPath := filepathext.SmartJoin(i.baseDir, path)

	if _, err := os.Stat(absPath); os.IsNotExist(err) {
		return nil, &errors.ImportFileNotFoundError{Path: absPath, Err: err}
	}

	b, err := os.ReadFile(absPath)
	if err != nil {
		return nil, &errors.ImportParseFailedError{Path: absPath, Err: err}
	}

	var tf ast.Taskfile
	if err := yaml.Unmarshal(b, &tf); err != nil {
		return nil, &errors.ImportParseFailedError{Path: absPath, Err: err}
	}

	if tf.Version == nil {
		return nil, &errors.ImportFileInvalidError{
			Path: absPath,
			Err:  errors.New("missing version field"),
		}
	}

	tf.Location = absPath

	for taskName, task := range tf.Tasks.All(nil) {
		if task.Location == nil {
			task.Location = &ast.Location{}
		}
		task.Location.Taskfile = absPath
		task.Task = taskName
	}

	return &tf, nil
}

func (i *Importer) Precheck(existing, imported *ast.Taskfile, opts ImportOptions) (*ImportResult, error) {
	result := &ImportResult{}
	var issues []errors.ImportIssue

	for taskName, importedTask := range imported.Tasks.All(nil) {
		existingTask, exists := existing.Tasks.Get(taskName)

		if exists {
			conflictType := detectConflictType(existingTask, importedTask)

			switch opts.Strategy {
			case StrategySkip:
				result.SkippedTasks = append(result.SkippedTasks, taskName)
				result.Conflicts = append(result.Conflicts, taskName)
				issues = append(issues, errors.ImportIssue{
					TaskName: taskName,
					Severity: "warning",
					Message:  fmt.Sprintf("Task '%s' already exists, will be skipped (strategy: skip)", taskName),
				})

			case StrategyReplace:
				result.ReplacedTasks = append(result.ReplacedTasks, taskName)
				issues = append(issues, errors.ImportIssue{
					TaskName: taskName,
					Severity: "info",
					Message:  fmt.Sprintf("Task '%s' already exists, will be replaced (strategy: replace)", taskName),
				})

			case StrategyMerge:
				result.MergedTasks = append(result.MergedTasks, taskName)
				if conflictType != "" {
					issues = append(issues, errors.ImportIssue{
						TaskName: taskName,
						Severity: "warning",
						Message:  fmt.Sprintf("Task '%s' has conflicts in %s, will be merged (strategy: merge)", taskName, conflictType),
					})
				}
			}
		} else {
			result.ImportedTasks = append(result.ImportedTasks, taskName)
		}

		validationIssues := validateTask(importedTask, taskName)
		issues = append(issues, validationIssues...)
	}

	result.Issues = issues

	hasErrors := false
	for _, issue := range issues {
		if issue.Severity == "error" {
			hasErrors = true
			break
		}
	}

	if hasErrors {
		return result, &errors.ImportPrecheckError{Issues: issues}
	}

	return result, nil
}

func (i *Importer) Merge(existing, imported *ast.Taskfile, opts ImportOptions) (*ast.Taskfile, *ImportResult, error) {
	result, err := i.Precheck(existing, imported, opts)
	if err != nil {
		if _, ok := err.(*errors.ImportPrecheckError); !ok {
			return nil, result, err
		}
	}

	merged := deepCopyTaskfile(existing)

	for taskName, importedTask := range imported.Tasks.All(nil) {
		existingTask, exists := merged.Tasks.Get(taskName)

		if !exists {
			merged.Tasks.Set(taskName, importedTask.DeepCopy())
			continue
		}

		switch opts.Strategy {
		case StrategySkip:
			continue

		case StrategyReplace:
			merged.Tasks.Set(taskName, importedTask.DeepCopy())

		case StrategyMerge:
			mergedTask := MergeTasks(existingTask, importedTask)
			merged.Tasks.Set(taskName, mergedTask)
		}
	}

	if imported.Vars != nil {
		if merged.Vars == nil {
			merged.Vars = ast.NewVars()
		}
		for k, v := range imported.Vars.All() {
			if _, exists := merged.Vars.Get(k); !exists || opts.Strategy == StrategyReplace {
				merged.Vars.Set(k, v)
			}
		}
	}

	if imported.Env != nil {
		if merged.Env == nil {
			merged.Env = ast.NewVars()
		}
		for k, v := range imported.Env.All() {
			if _, exists := merged.Env.Get(k); !exists || opts.Strategy == StrategyReplace {
				merged.Env.Set(k, v)
			}
		}
	}

	return merged, result, nil
}

func deepCopyTaskfile(tf *ast.Taskfile) *ast.Taskfile {
	if tf == nil {
		return nil
	}

	copied := &ast.Taskfile{
		Location: tf.Location,
		Version:  tf.Version,
		Output:   tf.Output,
		Method:   tf.Method,
		Set:      deepcopy.Slice(tf.Set),
		Shopt:    deepcopy.Slice(tf.Shopt),
		Silent:   tf.Silent,
		Dotenv:   deepcopy.Slice(tf.Dotenv),
		Run:      tf.Run,
		Interval: tf.Interval,
	}

	if tf.Includes != nil {
		copied.Includes = &ast.Includes{}
	}
	if tf.Vars != nil {
		copied.Vars = tf.Vars.DeepCopy()
	}
	if tf.Env != nil {
		copied.Env = tf.Env.DeepCopy()
	}
	if tf.Tasks != nil {
		copied.Tasks = ast.NewTasks()
		for taskName, task := range tf.Tasks.All(nil) {
			copied.Tasks.Set(taskName, task.DeepCopy())
		}
	}

	return copied
}

func (i *Importer) ReadExistingTaskfile(path string) (*ast.Taskfile, error) {
	absPath := filepathext.SmartJoin(i.baseDir, path)

	if _, err := os.Stat(absPath); os.IsNotExist(err) {
		return &ast.Taskfile{
			Location: absPath,
			Version:  ast.V3,
			Vars:     ast.NewVars(),
			Env:      ast.NewVars(),
			Tasks:    ast.NewTasks(),
		}, nil
	}

	b, err := os.ReadFile(absPath)
	if err != nil {
		return nil, &errors.ImportFileNotFoundError{Path: absPath, Err: err}
	}

	var tf ast.Taskfile
	if err := yaml.Unmarshal(b, &tf); err != nil {
		return nil, &errors.ImportParseFailedError{Path: absPath, Err: err}
	}

	tf.Location = absPath
	return &tf, nil
}

func MergeTasks(existing, imported *ast.Task) *ast.Task {
	merged := existing.DeepCopy()

	if imported.Desc != "" && merged.Desc == "" {
		merged.Desc = imported.Desc
	}
	if imported.Summary != "" && merged.Summary == "" {
		merged.Summary = imported.Summary
	}
	if imported.Label != "" && merged.Label == "" {
		merged.Label = imported.Label
	}
	if imported.Method != "" && merged.Method == "" {
		merged.Method = imported.Method
	}
	if imported.Dir != "" && merged.Dir == "" {
		merged.Dir = imported.Dir
	}
	if imported.Prefix != "" && merged.Prefix == "" {
		merged.Prefix = imported.Prefix
	}
	if imported.If != "" && merged.If == "" {
		merged.If = imported.If
	}
	if imported.Run != "" && merged.Run == "" {
		merged.Run = imported.Run
	}

	merged.Aliases = mergeSlicesUnique(merged.Aliases, imported.Aliases)
	merged.Set = mergeSlicesUnique(merged.Set, imported.Set)
	merged.Shopt = mergeSlicesUnique(merged.Shopt, imported.Shopt)
	merged.Dotenv = mergeSlicesUnique(merged.Dotenv, imported.Dotenv)
	merged.Status = mergeSlicesUnique(merged.Status, imported.Status)

	if imported.Cmds != nil && len(imported.Cmds) > 0 {
		if merged.Cmds == nil {
			merged.Cmds = deepcopy.Slice(imported.Cmds)
		} else {
			merged.Cmds = append(merged.Cmds, deepcopy.Slice(imported.Cmds)...)
		}
	}

	if imported.Deps != nil && len(imported.Deps) > 0 {
		if merged.Deps == nil {
			merged.Deps = deepcopy.Slice(imported.Deps)
		} else {
			merged.Deps = append(merged.Deps, deepcopy.Slice(imported.Deps)...)
		}
	}

	if imported.Sources != nil && len(imported.Sources) > 0 {
		if merged.Sources == nil {
			merged.Sources = deepcopy.Slice(imported.Sources)
		} else {
			merged.Sources = append(merged.Sources, deepcopy.Slice(imported.Sources)...)
		}
	}

	if imported.Generates != nil && len(imported.Generates) > 0 {
		if merged.Generates == nil {
			merged.Generates = deepcopy.Slice(imported.Generates)
		} else {
			merged.Generates = append(merged.Generates, deepcopy.Slice(imported.Generates)...)
		}
	}

	if imported.Preconditions != nil && len(imported.Preconditions) > 0 {
		if merged.Preconditions == nil {
			merged.Preconditions = deepcopy.Slice(imported.Preconditions)
		} else {
			merged.Preconditions = append(merged.Preconditions, deepcopy.Slice(imported.Preconditions)...)
		}
	}

	if imported.Platforms != nil && len(imported.Platforms) > 0 {
		if merged.Platforms == nil {
			merged.Platforms = deepcopy.Slice(imported.Platforms)
		}
	}

	if imported.Vars != nil {
		if merged.Vars == nil {
			merged.Vars = ast.NewVars()
		}
		for k, v := range imported.Vars.All() {
			if _, exists := merged.Vars.Get(k); !exists {
				merged.Vars.Set(k, v)
			}
		}
	}

	if imported.Env != nil {
		if merged.Env == nil {
			merged.Env = ast.NewVars()
		}
		for k, v := range imported.Env.All() {
			if _, exists := merged.Env.Get(k); !exists {
				merged.Env.Set(k, v)
			}
		}
	}

	if merged.Silent == nil && imported.Silent != nil {
		merged.Silent = deepcopy.Scalar(imported.Silent)
	}

	if !merged.Interactive && imported.Interactive {
		merged.Interactive = imported.Interactive
	}

	if !merged.Internal && imported.Internal {
		merged.Internal = imported.Internal
	}

	if !merged.IgnoreError && imported.IgnoreError {
		merged.IgnoreError = imported.IgnoreError
	}

	if !merged.Watch && imported.Watch {
		merged.Watch = imported.Watch
	}

	if !merged.Failfast && imported.Failfast {
		merged.Failfast = imported.Failfast
	}

	if imported.Requires != nil {
		if merged.Requires == nil {
			merged.Requires = imported.Requires.DeepCopy()
		}
	}

	return merged
}

func IsValidStrategy(s ImportStrategy) bool {
	return slices.Contains(ValidStrategies, s)
}

func ParseStrategy(s string) (ImportStrategy, error) {
	strategy := ImportStrategy(s)
	if !IsValidStrategy(strategy) {
		return "", &errors.ImportInvalidStrategyError{
			Strategy:        s,
			ValidStrategies: strategyStrings(ValidStrategies),
		}
	}
	return strategy, nil
}

func strategyStrings(strategies []ImportStrategy) []string {
	result := make([]string, len(strategies))
	for i, s := range strategies {
		result[i] = string(s)
	}
	return result
}

func detectConflictType(existing, imported *ast.Task) string {
	if existing.Cmds != nil && len(existing.Cmds) > 0 && imported.Cmds != nil && len(imported.Cmds) > 0 {
		return "cmds"
	}
	if existing.Deps != nil && len(existing.Deps) > 0 && imported.Deps != nil && len(imported.Deps) > 0 {
		return "deps"
	}
	if existing.Vars != nil && existing.Vars.Len() > 0 && imported.Vars != nil && imported.Vars.Len() > 0 {
		return "vars"
	}
	return ""
}

func validateTask(task *ast.Task, taskName string) []errors.ImportIssue {
	var issues []errors.ImportIssue

	if taskName == "" {
		issues = append(issues, errors.ImportIssue{
			TaskName: "(unnamed)",
			Severity: "error",
			Message:  "Task name is empty",
		})
		return issues
	}

	if task.Cmds == nil || len(task.Cmds) == 0 {
		if task.Deps == nil || len(task.Deps) == 0 {
			issues = append(issues, errors.ImportIssue{
				TaskName: taskName,
				Severity: "warning",
				Message:  "Task has no commands or dependencies",
			})
		}
	}

	for i, cmd := range task.Cmds {
		if cmd == nil {
			issues = append(issues, errors.ImportIssue{
				TaskName: taskName,
				Severity: "warning",
				Message:  fmt.Sprintf("Command %d is nil", i),
			})
			continue
		}
		if cmd.Cmd == "" && cmd.Task == "" {
			issues = append(issues, errors.ImportIssue{
				TaskName: taskName,
				Severity: "warning",
				Message:  fmt.Sprintf("Command %d has no cmd or task reference", i),
			})
		}
	}

	for i, dep := range task.Deps {
		if dep == nil {
			issues = append(issues, errors.ImportIssue{
				TaskName: taskName,
				Severity: "warning",
				Message:  fmt.Sprintf("Dependency %d is nil", i),
			})
			continue
		}
		if dep.Task == "" {
			issues = append(issues, errors.ImportIssue{
				TaskName: taskName,
				Severity: "warning",
				Message:  fmt.Sprintf("Dependency %d has no task name", i),
			})
		}
	}

	return issues
}

func mergeSlicesUnique[T comparable](a, b []T) []T {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}

	seen := make(map[T]bool)
	result := make([]T, 0, len(a)+len(b))

	for _, v := range a {
		if !seen[v] {
			seen[v] = true
			result = append(result, v)
		}
	}

	for _, v := range b {
		if !seen[v] {
			seen[v] = true
			result = append(result, v)
		}
	}

	return result
}
