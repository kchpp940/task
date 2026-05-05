package importer

import (
	"os"

	"go.yaml.in/yaml/v3"

	"github.com/go-task/task/v3/errors"
	"github.com/go-task/task/v3/internal/filepathext"
	"github.com/go-task/task/v3/taskfile/ast"
)

type serializableTaskfile struct {
	Version  string                 `yaml:"version,omitempty"`
	Output   *serializableOutput    `yaml:"output,omitempty"`
	Method   string                 `yaml:"method,omitempty"`
	Set      []string               `yaml:"set,omitempty"`
	Shopt    []string               `yaml:"shopt,omitempty"`
	Vars     map[string]any         `yaml:"vars,omitempty"`
	Env      map[string]any         `yaml:"env,omitempty"`
	Tasks    map[string]interface{} `yaml:"tasks,omitempty"`
	Silent   bool                   `yaml:"silent,omitempty"`
	Dotenv   []string               `yaml:"dotenv,omitempty"`
	Run      string                 `yaml:"run,omitempty"`
}

type serializableOutput struct {
	Name  string
	Group *ast.OutputGroup
}

func (o *serializableOutput) MarshalYAML() (interface{}, error) {
	if o.Name == "group" && o.Group != nil {
		return map[string]interface{}{
			"group": o.Group,
		}, nil
	}
	return o.Name, nil
}

type serializableTask struct {
	Cmd           string                 `yaml:"cmd,omitempty"`
	Cmds          []*ast.Cmd             `yaml:"cmds,omitempty"`
	Deps          []*ast.Dep             `yaml:"deps,omitempty"`
	Label         string                 `yaml:"label,omitempty"`
	Desc          string                 `yaml:"desc,omitempty"`
	Summary       string                 `yaml:"summary,omitempty"`
	Aliases       []string               `yaml:"aliases,omitempty"`
	Sources       []*ast.Glob            `yaml:"sources,omitempty"`
	Generates     []*ast.Glob            `yaml:"generates,omitempty"`
	Status        []string               `yaml:"status,omitempty"`
	Preconditions []*ast.Precondition    `yaml:"preconditions,omitempty"`
	Dir           string                 `yaml:"dir,omitempty"`
	Set           []string               `yaml:"set,omitempty"`
	Shopt         []string               `yaml:"shopt,omitempty"`
	Vars          map[string]any         `yaml:"vars,omitempty"`
	Env           map[string]any         `yaml:"env,omitempty"`
	Dotenv        []string               `yaml:"dotenv,omitempty"`
	Silent        *bool                  `yaml:"silent,omitempty"`
	Interactive   bool                   `yaml:"interactive,omitempty"`
	Internal      bool                   `yaml:"internal,omitempty"`
	Method        string                 `yaml:"method,omitempty"`
	Prefix        string                 `yaml:"prefix,omitempty"`
	IgnoreError   bool                   `yaml:"ignore_error,omitempty"`
	Run           string                 `yaml:"run,omitempty"`
	Platforms     []*ast.Platform        `yaml:"platforms,omitempty"`
	If            string                 `yaml:"if,omitempty"`
	Requires      *ast.Requires          `yaml:"requires,omitempty"`
	Watch         bool                   `yaml:"watch,omitempty"`
	Failfast      bool                   `yaml:"failfast,omitempty"`
}

func toSerializableTaskfile(tf *ast.Taskfile) *serializableTaskfile {
	if tf == nil {
		return nil
	}

	stf := &serializableTaskfile{
		Method: tf.Method,
		Set:    tf.Set,
		Shopt:  tf.Shopt,
		Silent: tf.Silent,
		Dotenv: tf.Dotenv,
		Run:    tf.Run,
	}

	if tf.Version != nil {
		stf.Version = "'" + tf.Version.String() + "'"
	}

	if tf.Output.IsSet() {
		stf.Output = &serializableOutput{
			Name:  tf.Output.Name,
			Group: &tf.Output.Group,
		}
	}

	if tf.Vars != nil && tf.Vars.Len() > 0 {
		stf.Vars = make(map[string]any)
		for k, v := range tf.Vars.All() {
			stf.Vars[k] = varToSerializable(v)
		}
	}

	if tf.Env != nil && tf.Env.Len() > 0 {
		stf.Env = make(map[string]any)
		for k, v := range tf.Env.All() {
			stf.Env[k] = varToSerializable(v)
		}
	}

	if tf.Tasks != nil && tf.Tasks.Len() > 0 {
		stf.Tasks = make(map[string]interface{})
		for taskName, task := range tf.Tasks.All(nil) {
			stf.Tasks[taskName] = taskToSerializable(task)
		}
	}

	return stf
}

func varToSerializable(v ast.Var) interface{} {
	if v.Sh != nil && *v.Sh != "" {
		return map[string]string{"sh": *v.Sh}
	}
	if v.Ref != "" {
		return map[string]string{"ref": v.Ref}
	}
	return v.Value
}

func taskToSerializable(t *ast.Task) interface{} {
	if t == nil {
		return nil
	}

	if len(t.Cmds) == 1 &&
		t.Deps == nil &&
		t.Label == "" &&
		t.Desc == "" &&
		t.Summary == "" &&
		t.Aliases == nil &&
		t.Sources == nil &&
		t.Generates == nil &&
		t.Status == nil &&
		t.Preconditions == nil &&
		t.Dir == "" &&
		t.Set == nil &&
		t.Shopt == nil &&
		t.Vars == nil &&
		t.Env == nil &&
		t.Dotenv == nil &&
		t.Silent == nil &&
		!t.Interactive &&
		!t.Internal &&
		t.Method == "" &&
		t.Prefix == "" &&
		!t.IgnoreError &&
		t.Run == "" &&
		t.Platforms == nil &&
		t.If == "" &&
		t.Requires == nil &&
		!t.Watch &&
		!t.Failfast {
		cmd := t.Cmds[0]
		if cmd.Task == "" && cmd.Cmd != "" {
			return cmd.Cmd
		}
	}

	st := &serializableTask{
		Label:         t.Label,
		Desc:          t.Desc,
		Summary:       t.Summary,
		Aliases:       t.Aliases,
		Dir:           t.Dir,
		Set:           t.Set,
		Shopt:         t.Shopt,
		Silent:        t.Silent,
		Interactive:   t.Interactive,
		Internal:      t.Internal,
		Method:        t.Method,
		Prefix:        t.Prefix,
		IgnoreError:   t.IgnoreError,
		Run:           t.Run,
		If:            t.If,
		Watch:         t.Watch,
		Failfast:      t.Failfast,
	}

	if len(t.Cmds) == 1 {
		cmd := t.Cmds[0]
		if cmd.Task == "" && cmd.Cmd != "" && !cmd.Silent && !cmd.Defer && !cmd.IgnoreError && cmd.For == nil && cmd.If == "" {
			st.Cmd = cmd.Cmd
		} else {
			st.Cmds = t.Cmds
		}
	} else if len(t.Cmds) > 1 {
		st.Cmds = t.Cmds
	}

	if len(t.Deps) > 0 {
		st.Deps = t.Deps
	}
	if len(t.Sources) > 0 {
		st.Sources = t.Sources
	}
	if len(t.Generates) > 0 {
		st.Generates = t.Generates
	}
	if len(t.Status) > 0 {
		st.Status = t.Status
	}
	if len(t.Preconditions) > 0 {
		st.Preconditions = t.Preconditions
	}
	if len(t.Dotenv) > 0 {
		st.Dotenv = t.Dotenv
	}
	if len(t.Platforms) > 0 {
		st.Platforms = t.Platforms
	}

	if t.Vars != nil && t.Vars.Len() > 0 {
		st.Vars = make(map[string]any)
		for k, v := range t.Vars.All() {
			st.Vars[k] = varToSerializable(v)
		}
	}

	if t.Env != nil && t.Env.Len() > 0 {
		st.Env = make(map[string]any)
		for k, v := range t.Env.All() {
			st.Env[k] = varToSerializable(v)
		}
	}

	if t.Requires != nil {
		st.Requires = t.Requires
	}

	return st
}

func WriteTaskfile(baseDir string, tf *ast.Taskfile, path string, opts ImportOptions) error {
	if opts.DryRun || opts.Precheck {
		return nil
	}

	stf := toSerializableTaskfile(tf)

	b, err := yaml.Marshal(stf)
	if err != nil {
		return &errors.ImportWriteFailedError{Path: path, Err: err}
	}

	absPath := filepathext.SmartJoin(baseDir, path)

	if err := os.WriteFile(absPath, b, 0o644); err != nil {
		return &errors.ImportWriteFailedError{Path: absPath, Err: err}
	}

	return nil
}
