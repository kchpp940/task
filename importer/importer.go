package importer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/go-task/task/v3/errors"
	"github.com/go-task/task/v3/taskfile/ast"
)

type (
	ImportOptions struct {
		FilePath    string
		Format      ImportFormat
		Precheck    bool
		DryRun      bool
		MergePolicy MergePolicy
	}

	ImportFormat string

	MergePolicy string

	ImportResult struct {
		Success    bool
		Precheck   *PrecheckResult
		Tasks      []*ast.Task
		NewTasks   []string
		Updated    []string
		Errors     []ImportError
		Warnings   []ImportWarning
	}

	ImportError struct {
		TaskName string
		Code     ImportErrorCode
		Message  string
		Details  map[string]any
	}

	ImportWarning struct {
		TaskName string
		Message  string
	}

	ImportErrorCode string
)

const (
	ImportFormatAuto   ImportFormat = "auto"
	ImportFormatYAML   ImportFormat = "yaml"
	ImportFormatJSON   ImportFormat = "json"

	MergePolicySkip    MergePolicy = "skip"
	MergePolicyReplace MergePolicy = "replace"
	MergePolicyMerge   MergePolicy = "merge"

	ImportErrorParse          ImportErrorCode = "parse_error"
	ImportErrorValidation     ImportErrorCode = "validation_error"
	ImportErrorDependency     ImportErrorCode = "dependency_error"
	ImportErrorCommand        ImportErrorCode = "command_error"
	ImportErrorEnvVar         ImportErrorCode = "env_var_error"
	ImportErrorWorkingDir     ImportErrorCode = "working_dir_error"
	ImportErrorCycle          ImportErrorCode = "cycle_error"
	ImportErrorConflict       ImportErrorCode = "conflict_error"
)

func (o *ImportOptions) Validate() error {
	if o.FilePath == "" {
		return errors.New("task: import file path is required")
	}
	if _, err := os.Stat(o.FilePath); os.IsNotExist(err) {
		return fmt.Errorf("task: import file not found: %s", o.FilePath)
	}
	if o.MergePolicy == "" {
		o.MergePolicy = MergePolicySkip
	}
	if o.Format == "" {
		o.Format = ImportFormatAuto
	}
	return nil
}

func (o *ImportOptions) DetectFormat() ImportFormat {
	if o.Format != ImportFormatAuto {
		return o.Format
	}
	ext := strings.ToLower(filepath.Ext(o.FilePath))
	switch ext {
	case ".yaml", ".yml":
		return ImportFormatYAML
	case ".json":
		return ImportFormatJSON
	default:
		return ImportFormatYAML
	}
}

func ImportTasks(existingTasks *ast.Tasks, opts *ImportOptions) (*ImportResult, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}

	data, err := os.ReadFile(opts.FilePath)
	if err != nil {
		return nil, fmt.Errorf("task: failed to read import file: %w", err)
	}

	var importData ImportData
	format := opts.DetectFormat()

	switch format {
	case ImportFormatJSON:
		if err := json.Unmarshal(data, &importData); err != nil {
			return nil, fmt.Errorf("task: failed to parse JSON import file: %w", err)
		}
	case ImportFormatYAML:
		fallthrough
	default:
		if err := yaml.Unmarshal(data, &importData); err != nil {
			return nil, fmt.Errorf("task: failed to parse YAML import file: %w", err)
		}
	}

	result := &ImportResult{
		Success:  true,
		NewTasks: []string{},
		Updated:  []string{},
		Errors:   []ImportError{},
		Warnings: []ImportWarning{},
	}

	tasks, errs := importData.ToASTTasks()
	if len(errs) > 0 {
		for _, e := range errs {
			result.Errors = append(result.Errors, ImportError{
				Code:    ImportErrorParse,
				Message: e.Error(),
			})
		}
		result.Success = false
	}
	result.Tasks = tasks

	if opts.Precheck {
		precheckResult := RunPrechecks(tasks, existingTasks)
		result.Precheck = precheckResult
		if !precheckResult.Success {
			result.Success = false
		}
		for _, e := range precheckResult.Errors {
			result.Errors = append(result.Errors, ImportError{
				TaskName: e.TaskName,
				Code:     mapPrecheckErrorToImportError(e.Code),
				Message:  e.Message,
				Details:  e.Details,
			})
		}
	}

	if opts.DryRun {
		return result, nil
	}

	if result.Success {
		for _, task := range tasks {
			if task.Task == "" {
				continue
			}
			existing, _ := existingTasks.Get(task.Task)
			if existing == nil {
				existingTasks.Set(task.Task, task)
				result.NewTasks = append(result.NewTasks, task.Task)
			} else {
				switch opts.MergePolicy {
				case MergePolicyReplace:
					existingTasks.Set(task.Task, task)
					result.Updated = append(result.Updated, task.Task)
				case MergePolicyMerge:
					mergedTask := mergeTasks(existing, task)
					existingTasks.Set(task.Task, mergedTask)
					result.Updated = append(result.Updated, task.Task)
				case MergePolicySkip:
					fallthrough
				default:
					result.Warnings = append(result.Warnings, ImportWarning{
						TaskName: task.Task,
						Message:  fmt.Sprintf("task '%s' already exists, skipped", task.Task),
					})
				}
			}
		}
	}

	return result, nil
}

type ImportData struct {
	Version string                   `yaml:"version" json:"version"`
	Tasks   map[string]*ImportedTask `yaml:"tasks" json:"tasks"`
}

type ImportedTask struct {
	Cmds          []any               `yaml:"cmds" json:"cmds"`
	Cmd           any                 `yaml:"cmd" json:"cmd"`
	Deps          []any               `yaml:"deps" json:"deps"`
	Label         string              `yaml:"label" json:"label"`
	Desc          string              `yaml:"desc" json:"desc"`
	Prompt        ast.Prompt          `yaml:"prompt" json:"prompt"`
	Summary       string              `yaml:"summary" json:"summary"`
	Requires      *ast.Requires       `yaml:"requires" json:"requires"`
	Aliases       []string            `yaml:"aliases" json:"aliases"`
	Sources       []*ast.Glob         `yaml:"sources" json:"sources"`
	Generates     []*ast.Glob         `yaml:"generates" json:"generates"`
	Status        []string            `yaml:"status" json:"status"`
	Preconditions []*ast.Precondition `yaml:"preconditions" json:"preconditions"`
	Dir           string              `yaml:"dir" json:"dir"`
	Set           []string            `yaml:"set" json:"set"`
	Shopt         []string            `yaml:"shopt" json:"shopt"`
	Vars          *ast.Vars           `yaml:"vars" json:"vars"`
	Env           *ast.Vars           `yaml:"env" json:"env"`
	Dotenv        []string            `yaml:"dotenv" json:"dotenv"`
	Silent        *bool               `yaml:"silent" json:"silent"`
	Interactive   bool                `yaml:"interactive" json:"interactive"`
	Internal      bool                `yaml:"internal" json:"internal"`
	Method        string              `yaml:"method" json:"method"`
	Prefix        string              `yaml:"prefix" json:"prefix"`
	IgnoreError   bool                `yaml:"ignore_error" json:"ignore_error"`
	Run           string              `yaml:"run" json:"run"`
	Platforms     []*ast.Platform     `yaml:"platforms" json:"platforms"`
	If            string              `yaml:"if" json:"if"`
	Watch         bool                `yaml:"watch" json:"watch"`
	Failfast      bool                `yaml:"failfast" json:"failfast"`
}

func (id *ImportData) ToASTTasks() ([]*ast.Task, []error) {
	var tasks []*ast.Task
	var errs []error

	for name, it := range id.Tasks {
		t, err := it.ToASTTask(name)
		if err != nil {
			errs = append(errs, fmt.Errorf("task '%s': %w", name, err))
			continue
		}
		tasks = append(tasks, t)
	}

	return tasks, errs
}

func (it *ImportedTask) ToASTTask(name string) (*ast.Task, error) {
	t := &ast.Task{
		Task:          name,
		Label:         it.Label,
		Desc:          it.Desc,
		Prompt:        it.Prompt,
		Summary:       it.Summary,
		Requires:      it.Requires,
		Aliases:       it.Aliases,
		Sources:       it.Sources,
		Generates:     it.Generates,
		Status:        it.Status,
		Preconditions: it.Preconditions,
		Dir:           it.Dir,
		Set:           it.Set,
		Shopt:         it.Shopt,
		Vars:          it.Vars,
		Env:           it.Env,
		Dotenv:        it.Dotenv,
		Silent:        it.Silent,
		Interactive:   it.Interactive,
		Internal:      it.Internal,
		Method:        it.Method,
		Prefix:        it.Prefix,
		IgnoreError:   it.IgnoreError,
		Run:           it.Run,
		Platforms:     it.Platforms,
		If:            it.If,
		Watch:         it.Watch,
		Failfast:      it.Failfast,
	}

	if t.Vars == nil {
		t.Vars = ast.NewVars()
	}
	if t.Env == nil {
		t.Env = ast.NewVars()
	}

	if it.Cmd != nil {
		cmd, err := parseCmd(it.Cmd)
		if err != nil {
			return nil, err
		}
		t.Cmds = []*ast.Cmd{cmd}
	} else if len(it.Cmds) > 0 {
		for _, c := range it.Cmds {
			cmd, err := parseCmd(c)
			if err != nil {
				return nil, err
			}
			t.Cmds = append(t.Cmds, cmd)
		}
	}

	for _, d := range it.Deps {
		dep, err := parseDep(d)
		if err != nil {
			return nil, err
		}
		t.Deps = append(t.Deps, dep)
	}

	return t, nil
}

func parseCmd(c any) (*ast.Cmd, error) {
	switch v := c.(type) {
	case string:
		return &ast.Cmd{Cmd: v}, nil
	case map[string]any:
		data, err := yaml.Marshal(v)
		if err != nil {
			return nil, err
		}
		var cmd ast.Cmd
		if err := yaml.Unmarshal(data, &cmd); err != nil {
			return nil, err
		}
		return &cmd, nil
	default:
		return nil, fmt.Errorf("invalid command type: %T", c)
	}
}

func parseDep(d any) (*ast.Dep, error) {
	switch v := d.(type) {
	case string:
		return &ast.Dep{Task: v}, nil
	case map[string]any:
		data, err := yaml.Marshal(v)
		if err != nil {
			return nil, err
		}
		var dep ast.Dep
		if err := yaml.Unmarshal(data, &dep); err != nil {
			return nil, err
		}
		return &dep, nil
	default:
		return nil, fmt.Errorf("invalid dependency type: %T", d)
	}
}

func mergeTasks(existing, newTask *ast.Task) *ast.Task {
	merged := existing.DeepCopy()

	if newTask.Label != "" {
		merged.Label = newTask.Label
	}
	if newTask.Desc != "" {
		merged.Desc = newTask.Desc
	}
	if newTask.Summary != "" {
		merged.Summary = newTask.Summary
	}
	if newTask.Dir != "" {
		merged.Dir = newTask.Dir
	}
	if newTask.Method != "" {
		merged.Method = newTask.Method
	}
	if newTask.Prefix != "" {
		merged.Prefix = newTask.Prefix
	}
	if newTask.Run != "" {
		merged.Run = newTask.Run
	}
	if newTask.If != "" {
		merged.If = newTask.If
	}
	if newTask.Silent != nil {
		merged.Silent = newTask.Silent
	}
	if newTask.Interactive {
		merged.Interactive = newTask.Interactive
	}
	if newTask.Internal {
		merged.Internal = newTask.Internal
	}
	if newTask.IgnoreError {
		merged.IgnoreError = newTask.IgnoreError
	}
	if newTask.Watch {
		merged.Watch = newTask.Watch
	}
	if newTask.Failfast {
		merged.Failfast = newTask.Failfast
	}

	if len(newTask.Cmds) > 0 {
		merged.Cmds = newTask.Cmds
	}
	if len(newTask.Deps) > 0 {
		merged.Deps = newTask.Deps
	}
	if len(newTask.Aliases) > 0 {
		merged.Aliases = newTask.Aliases
	}
	if len(newTask.Sources) > 0 {
		merged.Sources = newTask.Sources
	}
	if len(newTask.Generates) > 0 {
		merged.Generates = newTask.Generates
	}
	if len(newTask.Status) > 0 {
		merged.Status = newTask.Status
	}
	if len(newTask.Preconditions) > 0 {
		merged.Preconditions = newTask.Preconditions
	}
	if len(newTask.Set) > 0 {
		merged.Set = newTask.Set
	}
	if len(newTask.Shopt) > 0 {
		merged.Shopt = newTask.Shopt
	}
	if len(newTask.Dotenv) > 0 {
		merged.Dotenv = newTask.Dotenv
	}
	if len(newTask.Platforms) > 0 {
		merged.Platforms = newTask.Platforms
	}

	if newTask.Vars != nil && newTask.Vars.Len() > 0 {
		if merged.Vars == nil {
			merged.Vars = ast.NewVars()
		}
		for k, v := range newTask.Vars.All() {
			merged.Vars.Set(k, v)
		}
	}
	if newTask.Env != nil && newTask.Env.Len() > 0 {
		if merged.Env == nil {
			merged.Env = ast.NewVars()
		}
		for k, v := range newTask.Env.All() {
			merged.Env.Set(k, v)
		}
	}
	if newTask.Requires != nil {
		merged.Requires = newTask.Requires
	}

	return merged
}

func mapPrecheckErrorToImportError(code PrecheckErrorCode) ImportErrorCode {
	switch code {
	case PrecheckErrorMissingField:
		return ImportErrorValidation
	case PrecheckErrorInvalidField:
		return ImportErrorValidation
	case PrecheckErrorMissingDep:
		return ImportErrorDependency
	case PrecheckErrorCycle:
		return ImportErrorCycle
	case PrecheckErrorCommandNotFound:
		return ImportErrorCommand
	case PrecheckErrorEnvVarMissing:
		return ImportErrorEnvVar
	case PrecheckErrorWorkingDirNotFound:
		return ImportErrorWorkingDir
	default:
		return ImportErrorValidation
	}
}
