package errors

import (
	"fmt"
	"strings"
)

const (
	CodeImportFileNotFound int = iota + 300
	CodeImportFileInvalid
	CodeImportParseFailed
	CodeImportPrecheckFailed
	CodeImportTaskConflict
	CodeImportWriteFailed
	CodeImportInvalidStrategy
)

type ImportFileNotFoundError struct {
	Path string
	Err  error
}

func (err *ImportFileNotFoundError) Error() string {
	if err.Err != nil {
		return fmt.Sprintf(`task: Import file "%s" not found: %v`, err.Path, err.Err)
	}
	return fmt.Sprintf(`task: Import file "%s" not found`, err.Path)
}

func (err *ImportFileNotFoundError) Code() int {
	return CodeImportFileNotFound
}

func (err *ImportFileNotFoundError) Unwrap() error {
	return err.Err
}

type ImportFileInvalidError struct {
	Path string
	Err  error
}

func (err *ImportFileInvalidError) Error() string {
	if err.Err != nil {
		return fmt.Sprintf(`task: Import file "%s" is invalid: %v`, err.Path, err.Err)
	}
	return fmt.Sprintf(`task: Import file "%s" is invalid`, err.Path)
}

func (err *ImportFileInvalidError) Code() int {
	return CodeImportFileInvalid
}

func (err *ImportFileInvalidError) Unwrap() error {
	return err.Err
}

type ImportParseFailedError struct {
	Path string
	Err  error
}

func (err *ImportParseFailedError) Error() string {
	if err.Err != nil {
		return fmt.Sprintf(`task: Failed to parse import file "%s": %v`, err.Path, err.Err)
	}
	return fmt.Sprintf(`task: Failed to parse import file "%s"`, err.Path)
}

func (err *ImportParseFailedError) Code() int {
	return CodeImportParseFailed
}

func (err *ImportParseFailedError) Unwrap() error {
	return err.Err
}

type ImportPrecheckError struct {
	Issues []ImportIssue
}

type ImportIssue struct {
	TaskName string
	Severity string
	Message  string
}

func (err *ImportPrecheckError) Error() string {
	if len(err.Issues) == 0 {
		return "task: Import precheck failed with no specific issues"
	}

	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("task: Import precheck failed with %d issue(s):\n", len(err.Issues)))

	for _, issue := range err.Issues {
		builder.WriteString(fmt.Sprintf("  - [%s] %s: %s\n", issue.Severity, issue.TaskName, issue.Message))
	}

	return builder.String()
}

func (err *ImportPrecheckError) Code() int {
	return CodeImportPrecheckFailed
}

type ImportTaskConflictError struct {
	TaskName    string
	ConflictType string
	ExistingTask string
	ImportedTask string
}

func (err *ImportTaskConflictError) Error() string {
	return fmt.Sprintf(
		`task: Conflict when importing task "%s": %s`,
		err.TaskName, err.ConflictType,
	)
}

func (err *ImportTaskConflictError) Code() int {
	return CodeImportTaskConflict
}

type ImportWriteFailedError struct {
	Path string
	Err  error
}

func (err *ImportWriteFailedError) Error() string {
	if err.Err != nil {
		return fmt.Sprintf(`task: Failed to write Taskfile "%s": %v`, err.Path, err.Err)
	}
	return fmt.Sprintf(`task: Failed to write Taskfile "%s"`, err.Path)
}

func (err *ImportWriteFailedError) Code() int {
	return CodeImportWriteFailed
}

func (err *ImportWriteFailedError) Unwrap() error {
	return err.Err
}

type ImportInvalidStrategyError struct {
	Strategy string
	ValidStrategies []string
}

func (err *ImportInvalidStrategyError) Error() string {
	return fmt.Sprintf(
		`task: Invalid import strategy "%s". Valid strategies are: %s`,
		err.Strategy, strings.Join(err.ValidStrategies, ", "),
	)
}

func (err *ImportInvalidStrategyError) Code() int {
	return CodeImportInvalidStrategy
}
