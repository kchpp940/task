package importer

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/go-task/task/v3/taskfile/ast"
)

type (
	PrecheckResult struct {
		Success      bool
		TotalTasks   int
		ValidTasks   int
		Errors       []PrecheckError
		Warnings     []PrecheckWarning
		Dependencies *DependencyGraph
	}

	PrecheckError struct {
		TaskName string
		Code     PrecheckErrorCode
		Message  string
		Details  map[string]any
	}

	PrecheckWarning struct {
		TaskName string
		Message  string
	}

	PrecheckErrorCode string

	DependencyGraph struct {
		Nodes        map[string]*DependencyNode
		HasCycle     bool
		CyclePath    []string
		Topological  []string
	}

	DependencyNode struct {
		Name         string
		Dependencies []string
		InDegree     int
		OutDegree    int
	}
)

const (
	PrecheckErrorMissingField       PrecheckErrorCode = "missing_field"
	PrecheckErrorInvalidField       PrecheckErrorCode = "invalid_field"
	PrecheckErrorMissingDep         PrecheckErrorCode = "missing_dependency"
	PrecheckErrorCycle              PrecheckErrorCode = "cycle_detected"
	PrecheckErrorCommandNotFound    PrecheckErrorCode = "command_not_found"
	PrecheckErrorEnvVarMissing      PrecheckErrorCode = "env_var_missing"
	PrecheckErrorWorkingDirNotFound PrecheckErrorCode = "working_dir_not_found"
	PrecheckErrorInvalidEnvVarRef   PrecheckErrorCode = "invalid_env_var_ref"
)

func RunPrechecks(newTasks []*ast.Task, existingTasks *ast.Tasks) *PrecheckResult {
	result := &PrecheckResult{
		Success:    true,
		TotalTasks: len(newTasks),
		ValidTasks: 0,
		Errors:     []PrecheckError{},
		Warnings:   []PrecheckWarning{},
	}

	allTasks := make(map[string]*ast.Task)
	if existingTasks != nil {
		for name, task := range existingTasks.All(nil) {
			allTasks[name] = task
		}
	}
	for _, task := range newTasks {
		allTasks[task.Task] = task
	}

	for _, task := range newTasks {
		taskErrors := validateTask(task, allTasks)
		if len(taskErrors) > 0 {
			result.Errors = append(result.Errors, taskErrors...)
			result.Success = false
		}
	}

	result.Dependencies = buildDependencyGraph(allTasks)
	if result.Dependencies.HasCycle {
		result.Success = false
		result.Errors = append(result.Errors, PrecheckError{
			Code:    PrecheckErrorCycle,
			Message: fmt.Sprintf("cycle detected in dependencies: %v", result.Dependencies.CyclePath),
			Details: map[string]any{
				"cycle_path": result.Dependencies.CyclePath,
			},
		})
	}

	for _, task := range newTasks {
		checkCommandExecutability(task, result)
	}

	for _, task := range newTasks {
		checkEnvVarReferences(task, result)
	}

	for _, task := range newTasks {
		checkWorkingDirectory(task, result)
	}

	result.ValidTasks = result.TotalTasks
	for _, err := range result.Errors {
		if err.TaskName != "" {
			result.ValidTasks--
		}
	}

	return result
}

func validateTask(task *ast.Task, allTasks map[string]*ast.Task) []PrecheckError {
	var errs []PrecheckError

	if task.Task == "" {
		errs = append(errs, PrecheckError{
			TaskName: task.Task,
			Code:     PrecheckErrorMissingField,
			Message:  "task name is required",
		})
	}

	if len(task.Cmds) == 0 && len(task.Deps) == 0 && !task.Internal {
		errs = append(errs, PrecheckError{
			TaskName: task.Task,
			Code:     PrecheckErrorMissingField,
			Message:  "task has no commands or dependencies and is not internal",
		})
	}

	for i, cmd := range task.Cmds {
		if cmd.Cmd == "" && cmd.Task == "" {
			errs = append(errs, PrecheckError{
				TaskName: task.Task,
				Code:     PrecheckErrorMissingField,
				Message:  fmt.Sprintf("command at index %d has no cmd or task", i),
				Details: map[string]any{
					"command_index": i,
				},
			})
		}
		if cmd.Task != "" {
			if _, exists := allTasks[cmd.Task]; !exists {
				errs = append(errs, PrecheckError{
					TaskName: task.Task,
					Code:     PrecheckErrorMissingDep,
					Message:  fmt.Sprintf("command references missing task: %s", cmd.Task),
					Details: map[string]any{
						"referenced_task": cmd.Task,
					},
				})
			}
		}
	}

	for i, dep := range task.Deps {
		if dep.Task == "" {
			errs = append(errs, PrecheckError{
				TaskName: task.Task,
				Code:     PrecheckErrorMissingField,
				Message:  fmt.Sprintf("dependency at index %d has no task name", i),
				Details: map[string]any{
					"dep_index": i,
				},
			})
		} else {
			if _, exists := allTasks[dep.Task]; !exists {
				errs = append(errs, PrecheckError{
					TaskName: task.Task,
					Code:     PrecheckErrorMissingDep,
					Message:  fmt.Sprintf("dependency references missing task: %s", dep.Task),
					Details: map[string]any{
						"referenced_task": dep.Task,
					},
				})
			}
		}
	}

	if task.Method != "" && task.Method != "checksum" && task.Method != "timestamp" && task.Method != "none" {
		errs = append(errs, PrecheckError{
			TaskName: task.Task,
			Code:     PrecheckErrorInvalidField,
			Message:  fmt.Sprintf("invalid method: %s (must be checksum, timestamp, or none)", task.Method),
			Details: map[string]any{
				"method": task.Method,
			},
		})
	}

	if task.Run != "" && task.Run != "always" && task.Run != "once" && task.Run != "when_changed" {
		errs = append(errs, PrecheckError{
			TaskName: task.Task,
			Code:     PrecheckErrorInvalidField,
			Message:  fmt.Sprintf("invalid run value: %s (must be always, once, or when_changed)", task.Run),
			Details: map[string]any{
				"run": task.Run,
			},
		})
	}

	return errs
}

func buildDependencyGraph(allTasks map[string]*ast.Task) *DependencyGraph {
	graph := &DependencyGraph{
		Nodes: make(map[string]*DependencyNode),
	}

	for name := range allTasks {
		graph.Nodes[name] = &DependencyNode{
			Name:         name,
			Dependencies: []string{},
			InDegree:     0,
			OutDegree:    0,
		}
	}

	for name, task := range allTasks {
		node := graph.Nodes[name]

		for _, dep := range task.Deps {
			if dep.Task != "" {
				if _, exists := graph.Nodes[dep.Task]; exists {
					node.Dependencies = append(node.Dependencies, dep.Task)
					node.OutDegree++
					graph.Nodes[dep.Task].InDegree++
				}
			}
		}

		for _, cmd := range task.Cmds {
			if cmd.Task != "" {
				if _, exists := graph.Nodes[cmd.Task]; exists {
					alreadyExists := false
					for _, d := range node.Dependencies {
						if d == cmd.Task {
							alreadyExists = true
							break
						}
					}
					if !alreadyExists {
						node.Dependencies = append(node.Dependencies, cmd.Task)
						node.OutDegree++
						graph.Nodes[cmd.Task].InDegree++
					}
				}
			}
		}
	}

	graph.HasCycle, graph.CyclePath = detectCycle(graph)
	graph.Topological = topologicalSort(graph)

	return graph
}

func detectCycle(graph *DependencyGraph) (bool, []string) {
	visited := make(map[string]bool)
	recStack := make(map[string]bool)
	path := []string{}

	var dfs func(string) bool
	dfs = func(node string) bool {
		visited[node] = true
		recStack[node] = true
		path = append(path, node)

		if n, exists := graph.Nodes[node]; exists {
			for _, dep := range n.Dependencies {
				if !visited[dep] {
					if dfs(dep) {
						return true
					}
				} else if recStack[dep] {
					cycleStart := -1
					for i, p := range path {
						if p == dep {
							cycleStart = i
							break
						}
					}
					if cycleStart >= 0 {
						graph.CyclePath = append(path[cycleStart:], dep)
					}
					return true
				}
			}
		}

		recStack[node] = false
		path = path[:len(path)-1]
		return false
	}

	for name := range graph.Nodes {
		if !visited[name] {
			if dfs(name) {
				return true, graph.CyclePath
			}
		}
	}

	return false, nil
}

func topologicalSort(graph *DependencyGraph) []string {
	inDegree := make(map[string]int)
	for name, node := range graph.Nodes {
		inDegree[name] = node.InDegree
	}

	queue := []string{}
	for name, degree := range inDegree {
		if degree == 0 {
			queue = append(queue, name)
		}
	}

	result := []string{}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		result = append(result, node)

		for name, n := range graph.Nodes {
			for _, dep := range n.Dependencies {
				if dep == node {
					inDegree[name]--
					if inDegree[name] == 0 {
						queue = append(queue, name)
					}
				}
			}
		}
	}

	return result
}

func checkCommandExecutability(task *ast.Task, result *PrecheckResult) {
	for i, cmd := range task.Cmds {
		if cmd.Cmd == "" {
			continue
		}

		cmdStr := cmd.Cmd
		firstWord := extractFirstWord(cmdStr)

		if firstWord == "" {
			continue
		}

		if strings.Contains(firstWord, "{{") || strings.Contains(firstWord, "$") {
			continue
		}

		if isBuiltinShellCommand(firstWord) {
			continue
		}

		if filepath.IsAbs(firstWord) {
			if _, err := os.Stat(firstWord); os.IsNotExist(err) {
				result.Errors = append(result.Errors, PrecheckError{
					TaskName: task.Task,
					Code:     PrecheckErrorCommandNotFound,
					Message:  fmt.Sprintf("command not found: %s", firstWord),
					Details: map[string]any{
						"command":        firstWord,
						"command_index":  i,
						"full_command":   cmdStr,
					},
				})
				result.Success = false
				continue
			}
		} else {
			if _, err := exec.LookPath(firstWord); err != nil {
				result.Errors = append(result.Errors, PrecheckError{
					TaskName: task.Task,
					Code:     PrecheckErrorCommandNotFound,
					Message:  fmt.Sprintf("command not found in PATH: %s", firstWord),
					Details: map[string]any{
						"command":       firstWord,
						"command_index": i,
						"full_command":  cmdStr,
					},
				})
				result.Success = false
			}
		}
	}
}

func extractFirstWord(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return ""
	}

	idx := strings.IndexAny(cmd, " \t")
	if idx == -1 {
		return cmd
	}
	return cmd[:idx]
}

func isBuiltinShellCommand(cmd string) bool {
	builtinCommands := map[string]bool{
		"cd":        true,
		"echo":      true,
		"printf":    true,
		"read":      true,
		"set":       true,
		"unset":     true,
		"export":    true,
		"alias":     true,
		"unalias":   true,
		"source":    true,
		".":         true,
		"builtin":   true,
		"command":   true,
		"type":      true,
		"which":     true,
		"hash":      true,
		"history":   true,
		"dirs":      true,
		"pushd":     true,
		"popd":      true,
		"exit":      true,
		"return":    true,
		"break":     true,
		"continue":  true,
		"shift":     true,
		"test":      true,
		"[":         true,
		"]":         true,
		"[[":        true,
		"]]":        true,
		"if":        true,
		"then":      true,
		"else":      true,
		"elif":      true,
		"fi":        true,
		"for":       true,
		"while":     true,
		"until":     true,
		"do":        true,
		"done":      true,
		"case":      true,
		"esac":      true,
		"function":  true,
		"local":     true,
		"declare":   true,
		"typeset":   true,
		"readonly":  true,
		"integer":   true,
		"string":    true,
		"array":     true,
		"assoc":     true,
		"true":      true,
		"false":     true,
		"null":      true,
		":":         true,
	}
	return builtinCommands[cmd]
}

func checkEnvVarReferences(task *ast.Task, result *PrecheckResult) {
	envVarPattern := regexp.MustCompile(`\$\{?([A-Za-z_][A-Za-z0-9_]*)\}?`)

	for _, cmd := range task.Cmds {
		if cmd.Cmd == "" {
			continue
		}
		checkStringForEnvVars(cmd.Cmd, envVarPattern, task, result)
	}

	if task.Dir != "" {
		checkStringForEnvVars(task.Dir, envVarPattern, task, result)
	}

	for _, source := range task.Sources {
		if source.Glob != "" {
			checkStringForEnvVars(source.Glob, envVarPattern, task, result)
		}
	}

	for _, generate := range task.Generates {
		if generate.Glob != "" {
			checkStringForEnvVars(generate.Glob, envVarPattern, task, result)
		}
	}

	for _, status := range task.Status {
		checkStringForEnvVars(status, envVarPattern, task, result)
	}
}

func checkStringForEnvVars(s string, pattern *regexp.Regexp, task *ast.Task, result *PrecheckResult) {
	matches := pattern.FindAllStringSubmatch(s, -1)
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		varName := match[1]

		if varName == "" {
			continue
		}

		if strings.HasPrefix(varName, "TASK_") {
			continue
		}

		if task.Vars != nil {
			if _, exists := task.Vars.Get(varName); exists {
				continue
			}
		}
		if task.Env != nil {
			if _, exists := task.Env.Get(varName); exists {
				continue
			}
		}

		if os.Getenv(varName) != "" {
			continue
		}

		result.Errors = append(result.Errors, PrecheckError{
			TaskName: task.Task,
			Code:     PrecheckErrorEnvVarMissing,
			Message:  fmt.Sprintf("environment variable '%s' referenced but not found", varName),
			Details: map[string]any{
				"var_name":    varName,
				"context":     s,
				"is_task_var": false,
			},
		})
		result.Success = false
	}
}

func checkWorkingDirectory(task *ast.Task, result *PrecheckResult) {
	if task.Dir == "" {
		return
	}

	if strings.Contains(task.Dir, "{{") || strings.Contains(task.Dir, "$") {
		return
	}

	dir := task.Dir
	if !filepath.IsAbs(dir) {
		wd, err := os.Getwd()
		if err == nil {
			dir = filepath.Join(wd, dir)
		}
	}

	info, err := os.Stat(dir)
	if os.IsNotExist(err) {
		result.Errors = append(result.Errors, PrecheckError{
			TaskName: task.Task,
			Code:     PrecheckErrorWorkingDirNotFound,
			Message:  fmt.Sprintf("working directory does not exist: %s", dir),
			Details: map[string]any{
				"dir":          dir,
				"original_dir": task.Dir,
			},
		})
		result.Success = false
		return
	}
	if err != nil {
		result.Errors = append(result.Errors, PrecheckError{
			TaskName: task.Task,
			Code:     PrecheckErrorWorkingDirNotFound,
			Message:  fmt.Sprintf("error accessing working directory '%s': %v", dir, err),
			Details: map[string]any{
				"dir":          dir,
				"original_dir": task.Dir,
				"error":        err.Error(),
			},
		})
		result.Success = false
		return
	}

	if !info.IsDir() {
		result.Errors = append(result.Errors, PrecheckError{
			TaskName: task.Task,
			Code:     PrecheckErrorInvalidField,
			Message:  fmt.Sprintf("path is not a directory: %s", dir),
			Details: map[string]any{
				"dir":          dir,
				"original_dir": task.Dir,
			},
		})
		result.Success = false
	}
}

func (r *PrecheckResult) ToJSON() (string, error) {
	data := map[string]any{
		"success":      r.Success,
		"total_tasks":  r.TotalTasks,
		"valid_tasks":  r.ValidTasks,
		"errors":       r.Errors,
		"warnings":     r.Warnings,
	}

	if r.Dependencies != nil {
		data["dependencies"] = map[string]any{
			"has_cycle":   r.Dependencies.HasCycle,
			"cycle_path":  r.Dependencies.CyclePath,
			"topological": r.Dependencies.Topological,
		}
	}

	jsonBytes, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return "", err
	}
	return string(jsonBytes), nil
}

func (r *PrecheckResult) ToSummary() string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("Precheck Summary: %d/%d tasks valid\n", r.ValidTasks, r.TotalTasks))

	if len(r.Errors) > 0 {
		sb.WriteString(fmt.Sprintf("\nErrors (%d):\n", len(r.Errors)))
		for i, err := range r.Errors {
			taskPrefix := ""
			if err.TaskName != "" {
				taskPrefix = fmt.Sprintf("[%s] ", err.TaskName)
			}
			sb.WriteString(fmt.Sprintf("  %d. %s%s: %s\n", i+1, taskPrefix, err.Code, err.Message))
		}
	}

	if len(r.Warnings) > 0 {
		sb.WriteString(fmt.Sprintf("\nWarnings (%d):\n", len(r.Warnings)))
		for i, w := range r.Warnings {
			taskPrefix := ""
			if w.TaskName != "" {
				taskPrefix = fmt.Sprintf("[%s] ", w.TaskName)
			}
			sb.WriteString(fmt.Sprintf("  %d. %s%s\n", i+1, taskPrefix, w.Message))
		}
	}

	if r.Dependencies != nil && len(r.Dependencies.Topological) > 0 {
		sb.WriteString("\nDependency Order (topological):\n")
		for i, name := range r.Dependencies.Topological {
			sb.WriteString(fmt.Sprintf("  %d. %s\n", i+1, name))
		}
	}

	return sb.String()
}
