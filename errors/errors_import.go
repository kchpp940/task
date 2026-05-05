package errors

import (
	"fmt"
	"path/filepath"
)

const (
	CodeImportError int = iota + 300
	CodeImportPrecheckFailed
	CodeImportFileNotFound
	CodeImportParseError
	CodeImportValidationError
	CodeImportDependencyError
	CodeImportCycleError
	CodeImportCommandNotFound
	CodeImportEnvVarMissing
	CodeImportWorkingDirNotFound
)

type ImportError struct {
	FilePath  string
	TaskName  string
	ErrorCode ImportErrorCode
	Message   string
	Details   map[string]any
}

type ImportErrorCode string

const (
	ImportErrorCodeFileNotFound     ImportErrorCode = "file_not_found"
	ImportErrorCodeParseError       ImportErrorCode = "parse_error"
	ImportErrorCodeValidationError  ImportErrorCode = "validation_error"
	ImportErrorCodeMissingField     ImportErrorCode = "missing_field"
	ImportErrorCodeInvalidField     ImportErrorCode = "invalid_field"
	ImportErrorCodeMissingDependency ImportErrorCode = "missing_dependency"
	ImportErrorCodeCycle            ImportErrorCode = "cycle_detected"
	ImportErrorCodeCommandNotFound  ImportErrorCode = "command_not_found"
	ImportErrorCodeEnvVarMissing    ImportErrorCode = "env_var_missing"
	ImportErrorCodeWorkingDirNotFound ImportErrorCode = "working_dir_not_found"
	ImportErrorCodePrecheckFailed   ImportErrorCode = "precheck_failed"
	ImportErrorCodeConflict         ImportErrorCode = "conflict"
)

func (err ImportError) Error() string {
	var prefix string
	if err.TaskName != "" {
		prefix = fmt.Sprintf("task: import error for task %q: ", err.TaskName)
	} else if err.FilePath != "" {
		prefix = fmt.Sprintf("task: import error for file %q: ", filepath.ToSlash(err.FilePath))
	} else {
		prefix = "task: import error: "
	}
	return prefix + err.Message
}

func (err ImportError) Code() int {
	switch err.ErrorCode {
	case ImportErrorCodeFileNotFound:
		return CodeImportFileNotFound
	case ImportErrorCodeParseError:
		return CodeImportParseError
	case ImportErrorCodeValidationError, ImportErrorCodeMissingField, ImportErrorCodeInvalidField:
		return CodeImportValidationError
	case ImportErrorCodeMissingDependency:
		return CodeImportDependencyError
	case ImportErrorCodeCycle:
		return CodeImportCycleError
	case ImportErrorCodeCommandNotFound:
		return CodeImportCommandNotFound
	case ImportErrorCodeEnvVarMissing:
		return CodeImportEnvVarMissing
	case ImportErrorCodeWorkingDirNotFound:
		return CodeImportWorkingDirNotFound
	case ImportErrorCodePrecheckFailed:
		return CodeImportPrecheckFailed
	case ImportErrorCodeConflict:
		return CodeImportError
	default:
		return CodeImportError
	}
}

type ImportPrecheckResult struct {
	Success      bool
	TotalTasks   int
	ValidTasks   int
	Errors       []PrecheckErrorItem
	Warnings     []PrecheckWarningItem
	Dependencies *DependencyGraphInfo
}

type PrecheckErrorItem struct {
	TaskName string
	Code     PrecheckErrorCode
	Message  string
	Details  map[string]any
}

type PrecheckWarningItem struct {
	TaskName string
	Message  string
}

type DependencyGraphInfo struct {
	HasCycle    bool
	CyclePath   []string
	Topological []string
}

type PrecheckErrorCode string

const (
	PrecheckErrorMissingField       PrecheckErrorCode = "missing_field"
	PrecheckErrorInvalidField       PrecheckErrorCode = "invalid_field"
	PrecheckErrorMissingDependency  PrecheckErrorCode = "missing_dependency"
	PrecheckErrorCycle              PrecheckErrorCode = "cycle_detected"
	PrecheckErrorCommandNotFound    PrecheckErrorCode = "command_not_found"
	PrecheckErrorEnvVarMissing      PrecheckErrorCode = "env_var_missing"
	PrecheckErrorWorkingDirNotFound PrecheckErrorCode = "working_dir_not_found"
)

type ImportPrecheckFailedError struct {
	Result *ImportPrecheckResult
}

func (err ImportPrecheckFailedError) Error() string {
	if err.Result == nil {
		return "task: import precheck failed"
	}
	return fmt.Sprintf("task: import precheck failed: %d/%d tasks valid",
		err.Result.ValidTasks, err.Result.TotalTasks)
}

func (err ImportPrecheckFailedError) Code() int {
	return CodeImportPrecheckFailed
}

func NewImportFileNotFoundError(filePath string) ImportError {
	return ImportError{
		FilePath:  filePath,
		ErrorCode: ImportErrorCodeFileNotFound,
		Message:   fmt.Sprintf("import file not found: %s", filePath),
	}
}

func NewImportParseError(filePath string, err error) ImportError {
	return ImportError{
		FilePath:  filePath,
		ErrorCode: ImportErrorCodeParseError,
		Message:   fmt.Sprintf("failed to parse import file: %v", err),
	}
}

func NewImportValidationError(taskName string, message string) ImportError {
	return ImportError{
		TaskName:  taskName,
		ErrorCode: ImportErrorCodeValidationError,
		Message:   message,
	}
}

func NewImportMissingFieldError(taskName string, field string) ImportError {
	return ImportError{
		TaskName:  taskName,
		ErrorCode: ImportErrorCodeMissingField,
		Message:   fmt.Sprintf("missing required field: %s", field),
		Details: map[string]any{
			"field": field,
		},
	}
}

func NewImportInvalidFieldError(taskName string, field string, value any, reason string) ImportError {
	return ImportError{
		TaskName:  taskName,
		ErrorCode: ImportErrorCodeInvalidField,
		Message:   fmt.Sprintf("invalid value for field %s: %v", field, reason),
		Details: map[string]any{
			"field": field,
			"value": value,
		},
	}
}

func NewImportMissingDependencyError(taskName string, depTaskName string) ImportError {
	return ImportError{
		TaskName:  taskName,
		ErrorCode: ImportErrorCodeMissingDependency,
		Message:   fmt.Sprintf("dependency task not found: %s", depTaskName),
		Details: map[string]any{
			"missing_task": depTaskName,
		},
	}
}

func NewImportCycleError(cyclePath []string) ImportError {
	return ImportError{
		ErrorCode: ImportErrorCodeCycle,
		Message:   fmt.Sprintf("cycle detected in task dependencies: %v", cyclePath),
		Details: map[string]any{
			"cycle_path": cyclePath,
		},
	}
}

func NewImportCommandNotFoundError(taskName string, command string) ImportError {
	return ImportError{
		TaskName:  taskName,
		ErrorCode: ImportErrorCodeCommandNotFound,
		Message:   fmt.Sprintf("command not found: %s", command),
		Details: map[string]any{
			"command": command,
		},
	}
}

func NewImportEnvVarMissingError(taskName string, varName string, context string) ImportError {
	return ImportError{
		TaskName:  taskName,
		ErrorCode: ImportErrorCodeEnvVarMissing,
		Message:   fmt.Sprintf("environment variable referenced but not found: %s", varName),
		Details: map[string]any{
			"var_name": varName,
			"context":  context,
		},
	}
}

func NewImportWorkingDirNotFoundError(taskName string, dir string) ImportError {
	return ImportError{
		TaskName:  taskName,
		ErrorCode: ImportErrorCodeWorkingDirNotFound,
		Message:   fmt.Sprintf("working directory does not exist: %s", dir),
		Details: map[string]any{
			"dir": dir,
		},
	}
}

func NewImportConflictError(taskName string, mergePolicy string) ImportError {
	return ImportError{
		TaskName:  taskName,
		ErrorCode: ImportErrorCodeConflict,
		Message:   fmt.Sprintf("task already exists and merge policy is %s", mergePolicy),
		Details: map[string]any{
			"merge_policy": mergePolicy,
		},
	}
}

func NewImportPrecheckFailedError(result *ImportPrecheckResult) ImportPrecheckFailedError {
	return ImportPrecheckFailedError{
		Result: result,
	}
}
