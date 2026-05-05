package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var (
	taskBinaryPath string
)

func getProjectRoot(t *testing.T) string {
	t.Helper()

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working directory: %v", err)
	}

	base := filepath.Base(cwd)
	if base == "task" && strings.Contains(cwd, filepath.Join("cmd", "task")) {
		return filepath.Join(cwd, "..", "..")
	}

	return cwd
}

func buildTaskBinary(t *testing.T) string {
	t.Helper()

	if taskBinaryPath != "" {
		if _, err := os.Stat(taskBinaryPath); err == nil {
			return taskBinaryPath
		}
	}

	projectRoot := getProjectRoot(t)

	var buildDir string
	var err error
	if taskBinaryPath != "" {
		buildDir = filepath.Dir(taskBinaryPath)
	} else {
		buildDir, err = os.MkdirTemp("", "task-binary-*")
		if err != nil {
			t.Fatalf("failed to create temp dir for binary: %v", err)
		}
	}

	binaryPath := filepath.Join(buildDir, "task")

	cmd := exec.Command("go", "build", "-o", binaryPath, "./cmd/task")
	cmd.Dir = projectRoot

	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("failed to build task binary: %v\nOutput: %s", err, string(output))
	}

	taskBinaryPath = binaryPath
	return binaryPath
}

func runTask(t *testing.T, args ...string) (string, int, error) {
	t.Helper()

	projectRoot := getProjectRoot(t)

	allArgs := append([]string{"run", "./cmd/task"}, args...)
	cmd := exec.Command("go", allArgs...)
	cmd.Dir = projectRoot

	output, err := cmd.CombinedOutput()
	outputStr := string(output)

	exitCode := 0
	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			exitCode = exitError.ExitCode()
		} else {
			return outputStr, -1, err
		}
	}

	return outputStr, exitCode, nil
}

func runTaskBinary(t *testing.T, workingDir string, args ...string) (string, int, error) {
	t.Helper()

	binaryPath := buildTaskBinary(t)

	cmd := exec.Command(binaryPath, args...)
	cmd.Dir = workingDir

	output, err := cmd.CombinedOutput()
	outputStr := string(output)

	exitCode := 0
	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			exitCode = exitError.ExitCode()
		} else {
			return outputStr, -1, err
		}
	}

	return outputStr, exitCode, nil
}

type ListTaskItem struct {
	Name     string   `json:"name"`
	Task     string   `json:"task"`
	Desc     string   `json:"desc"`
	Summary  string   `json:"summary"`
	UpToDate bool     `json:"up_to_date"`
	Aliases  []string `json:"aliases"`
}

type ListOutput struct {
	Tasks []ListTaskItem `json:"tasks"`
}

func createTestTaskfile(t *testing.T, dir, name, content string) string {
	t.Helper()

	filePath := filepath.Join(dir, name)
	err := os.WriteFile(filePath, []byte(content), 0o644)
	if err != nil {
		t.Fatalf("failed to create test Taskfile: %v", err)
	}
	return filePath
}

func TestCLI_Import_Basic(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  imported-task:
    desc: "Imported task"
    cmds:
      - echo "imported"
`)

	createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  existing-task:
    desc: "Existing task"
    cmds:
      - echo "existing"
`)

	output, exitCode, err := runTask(t, "--import", "import.yml", "-d", tmpDir)

	if err != nil {
		t.Errorf("unexpected error: %v\nOutput: %s", err, output)
	}

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
	}

	if !strings.Contains(output, "Imported 1 new task(s)") {
		t.Errorf("expected import confirmation in output, got: %s", output)
	}

	content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to read target Taskfile: %v", err)
	}

	if !strings.Contains(string(content), "imported-task") {
		t.Error("expected target Taskfile to contain 'imported-task'")
	}

	if !strings.Contains(string(content), "existing-task") {
		t.Error("expected target Taskfile to still contain 'existing-task'")
	}
}

func TestCLI_Import_StrategySkip(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  conflict-task:
    desc: "Imported conflict task"
    cmds:
      - echo "imported conflict"
  new-task:
    desc: "New task"
    cmds:
      - echo "new"
`)

	createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  conflict-task:
    desc: "Original conflict task"
    cmds:
      - echo "original conflict"
`)

	output, exitCode, err := runTask(t, "--import", "import.yml", "--import-strategy", "skip", "-d", tmpDir)

	if err != nil {
		t.Errorf("unexpected error: %v\nOutput: %s", err, output)
	}

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
	}

	if !strings.Contains(output, "Skipped 1 existing task(s)") {
		t.Errorf("expected skip confirmation in output, got: %s", output)
	}

	content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to read target Taskfile: %v", err)
	}

	if !strings.Contains(string(content), "Original conflict task") {
		t.Error("expected original description to be preserved with skip strategy")
	}
}

func TestCLI_Import_DryRun(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  dry-task:
    desc: "Dry run task"
    cmds:
      - echo "dry run"
`)

	targetContent := `version: '3'
tasks:
  existing-task:
    desc: "Existing task"
    cmds:
      - echo "existing"
`
	createTestTaskfile(t, tmpDir, "Taskfile.yml", targetContent)

	output, exitCode, err := runTask(t, "--import", "import.yml", "--dry", "-d", tmpDir)

	if err != nil {
		t.Errorf("unexpected error: %v\nOutput: %s", err, output)
	}

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
	}

	if !strings.Contains(output, "No changes written") {
		t.Errorf("expected dry-run confirmation in output, got: %s", output)
	}

	content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to read target Taskfile: %v", err)
	}

	if string(content) != targetContent {
		t.Error("expected target file to be unchanged in dry-run mode")
	}
}

func TestCLI_Import_Precheck(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  precheck-task:
    desc: "Precheck task"
    cmds:
      - echo "precheck"
`)

	targetContent := `version: '3'
tasks:
  existing-task:
    desc: "Existing task"
    cmds:
      - echo "existing"
`
	createTestTaskfile(t, tmpDir, "Taskfile.yml", targetContent)

	output, exitCode, err := runTask(t, "--import", "import.yml", "--import-precheck", "-d", tmpDir)

	if err != nil {
		t.Errorf("unexpected error: %v\nOutput: %s", err, output)
	}

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
	}

	if !strings.Contains(output, "No changes written") {
		t.Errorf("expected precheck confirmation in output, got: %s", output)
	}

	content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to read target Taskfile: %v", err)
	}

	if string(content) != targetContent {
		t.Error("expected target file to be unchanged in precheck mode")
	}
}

func TestCLI_Import_FileNotFound(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	output, exitCode, err := runTask(t, "--import", "nonexistent.yml", "-d", tmpDir)

	if exitCode == 0 {
		t.Error("expected non-zero exit code for nonexistent file")
	}

	if err != nil && exitCode == -1 {
		t.Errorf("unexpected execution error: %v\nOutput: %s", err, output)
	}
}

func TestCLI_Import_InvalidStrategy(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  test:
    cmds:
      - echo hello
`)

	output, exitCode, err := runTask(t, "--import", "import.yml", "--import-strategy", "invalid", "-d", tmpDir)

	if exitCode == 0 {
		t.Error("expected non-zero exit code for invalid strategy")
	}

	if err != nil && exitCode == -1 {
		t.Errorf("unexpected execution error: %v\nOutput: %s", err, output)
	}
}

func TestCLI_Import_ExitAfterImport(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  imported-task:
    cmds:
      - echo "imported"
`)

	createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  default:
    desc: "Default task that should NOT run after import"
    cmds:
      - echo "default task ran - this should not happen"
      - exit 1
`)

	output, exitCode, err := runTask(t, "--import", "import.yml", "-d", tmpDir)

	if err != nil {
		t.Errorf("unexpected error: %v\nOutput: %s", err, output)
	}

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
	}

	if strings.Contains(output, "default task ran") {
		t.Error("default task should not run after import")
	}

	if !strings.Contains(output, "Taskfile updated") {
		t.Errorf("expected import confirmation, got: %s", output)
	}
}

func TestCLI_Import_FailureDoesNotModifyOriginal(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	originalContent := `version: '3'
tasks:
  original-task:
    desc: "Original task that should remain"
    cmds:
      - echo "original"
`

	createTestTaskfile(t, tmpDir, "Taskfile.yml", originalContent)

	createTestTaskfile(t, tmpDir, "invalid.yml", `this is not valid yaml
  and definitely not a taskfile
`)

	output, exitCode, err := runTask(t, "--import", "invalid.yml", "-d", tmpDir)

	if exitCode == 0 {
		t.Error("expected non-zero exit code for invalid import file")
	}

	if err != nil && exitCode == -1 {
		t.Errorf("unexpected execution error: %v\nOutput: %s", err, output)
	}

	content, readErr := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
	if readErr != nil {
		t.Fatalf("failed to read target Taskfile: %v", readErr)
	}

	if string(content) != originalContent {
		t.Errorf("original Taskfile was modified after failed import!\nExpected:\n%s\nGot:\n%s", originalContent, string(content))
	}
}

func TestCLI_Import_StrategyReplace(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  conflict-task:
    desc: "Imported conflict task - REPLACEMENT"
    cmds:
      - echo "imported conflict"
  new-task:
    desc: "New task from import"
    cmds:
      - echo "new"
`)

	createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  conflict-task:
    desc: "Original conflict task"
    cmds:
      - echo "original conflict"
  existing-task:
    desc: "Existing task"
    cmds:
      - echo "existing"
`)

	output, exitCode, err := runTask(t, "--import", "import.yml", "--import-strategy", "replace", "-d", tmpDir)

	if err != nil {
		t.Errorf("unexpected error: %v\nOutput: %s", err, output)
	}

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
	}

	if !strings.Contains(output, "Replaced") {
		t.Errorf("expected 'Replaced' confirmation in output, got: %s", output)
	}

	content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to read target Taskfile: %v", err)
	}

	contentStr := string(content)

	if !strings.Contains(contentStr, "REPLACEMENT") {
		t.Error("expected conflict-task to be replaced with imported version")
	}

	if strings.Contains(contentStr, "Original conflict task") {
		t.Error("expected original description to be replaced")
	}

	if !strings.Contains(contentStr, "existing-task") {
		t.Error("expected existing-task to still exist")
	}

	if !strings.Contains(contentStr, "new-task") {
		t.Error("expected new-task to be added")
	}
}

func TestCLI_Import_StrategyMerge(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  merge-task:
    desc: "Imported merge task"
    cmds:
      - echo "imported cmd"
  new-merge-task:
    desc: "New task from import"
    cmds:
      - echo "new merge"
`)

	createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  merge-task:
    desc: "Original merge task"
    cmds:
      - echo "original cmd"
    deps:
      - existing-dependency
  existing-task:
    desc: "Existing task"
    cmds:
      - echo "existing"
`)

	output, exitCode, err := runTask(t, "--import", "import.yml", "--import-strategy", "merge", "-d", tmpDir)

	if err != nil {
		t.Errorf("unexpected error: %v\nOutput: %s", err, output)
	}

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
	}

	if !strings.Contains(output, "Merged") {
		t.Errorf("expected 'Merged' confirmation in output, got: %s", output)
	}

	content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to read target Taskfile: %v", err)
	}

	contentStr := string(content)

	if !strings.Contains(contentStr, "original cmd") {
		t.Error("expected original commands to be preserved in merge")
	}

	if !strings.Contains(contentStr, "imported cmd") {
		t.Error("expected imported commands to be added in merge")
	}

	if !strings.Contains(contentStr, "existing-dependency") {
		t.Error("expected original deps to be preserved")
	}

	if !strings.Contains(contentStr, "existing-task") {
		t.Error("expected existing-task to still exist")
	}

	if !strings.Contains(contentStr, "new-merge-task") {
		t.Error("expected new-merge-task to be added")
	}
}

func TestCLI_Import_ErrorCode_FileNotFound(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	output, exitCode, err := runTask(t, "--import", "nonexistent-12345.yml", "-d", tmpDir)

	if exitCode == 0 {
		t.Errorf("expected non-zero exit code for file not found, got %d\nOutput: %s", exitCode, output)
	}

	if err != nil && exitCode == -1 {
		t.Errorf("unexpected execution error: %v\nOutput: %s", err, output)
	}

	if !strings.Contains(output, "not found") {
		t.Errorf("expected 'not found' error message, got: %s", output)
	}
}

func TestCLI_Import_ErrorCode_InvalidFile(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "invalid-no-version.yml", `tasks:
  test:
    cmds:
      - echo "no version"
`)

	output, exitCode, err := runTask(t, "--import", "invalid-no-version.yml", "-d", tmpDir)

	if exitCode == 0 {
		t.Errorf("expected non-zero exit code for invalid file, got %d\nOutput: %s", exitCode, output)
	}

	if err != nil && exitCode == -1 {
		t.Errorf("unexpected execution error: %v\nOutput: %s", err, output)
	}

	if !strings.Contains(output, "invalid") && !strings.Contains(output, "version") {
		t.Errorf("expected 'invalid' or 'version' error message, got: %s", output)
	}
}

func TestCLI_Import_ErrorCode_ParseFailed(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "malformed.yml", `version: '3'
tasks:
  test:
    cmds:
      - [ this is invalid yaml ]
      - :::
`)

	output, exitCode, err := runTask(t, "--import", "malformed.yml", "-d", tmpDir)

	if exitCode == 0 {
		t.Errorf("expected non-zero exit code for parse failure, got %d\nOutput: %s", exitCode, output)
	}

	if err != nil && exitCode == -1 {
		t.Errorf("unexpected execution error: %v\nOutput: %s", err, output)
	}
}

func TestCLI_Import_ErrorCode_InvalidStrategy(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  test:
    cmds:
      - echo hello
`)

	output, exitCode, err := runTask(t, "--import", "import.yml", "--import-strategy", "invalid-strategy-xyz", "-d", tmpDir)

	if exitCode == 0 {
		t.Errorf("expected non-zero exit code for invalid strategy, got %d\nOutput: %s", exitCode, output)
	}

	if err != nil && exitCode == -1 {
		t.Errorf("unexpected execution error: %v\nOutput: %s", err, output)
	}

	if !strings.Contains(output, "strategy") {
		t.Errorf("expected 'strategy' error message, got: %s", output)
	}
}

func TestCLI_Import_SerializedTaskfileCanBeRead(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  complex-imported:
    desc: "Complex imported task"
    summary: "This is a summary"
    cmds:
      - echo "first command"
      - echo "second command"
    deps:
      - dependency-task
    vars:
      IMPORT_VAR: "imported value"
  dependency-task:
    desc: "Dependency task"
    cmds:
      - echo "dependency"
`)

	createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  original-task:
    desc: "Original task"
    cmds:
      - echo "original"
`)

	_, exitCode, err := runTask(t, "--import", "import.yml", "--import-strategy", "merge", "-d", tmpDir)

	if err != nil {
		t.Fatalf("unexpected error during import: %v", err)
	}

	if exitCode != 0 {
		t.Fatalf("expected exit code 0 after import, got %d", exitCode)
	}

	listOutput, listExitCode, listErr := runTask(t, "--list", "-d", tmpDir)

	if listErr != nil {
		t.Errorf("unexpected error listing tasks: %v\nOutput: %s", listErr, listOutput)
	}

	if listExitCode != 0 {
		t.Errorf("expected exit code 0 for task list, got %d\nOutput: %s", listExitCode, listOutput)
	}

	expectedTasks := []string{"original-task", "complex-imported", "dependency-task"}
	for _, task := range expectedTasks {
		if !strings.Contains(listOutput, task) {
			t.Errorf("expected task '%s' to be listed after import, got: %s", task, listOutput)
		}
	}
}

func TestCLI_Import_ComplexTaskStructure(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import-complex.yml", `version: '3'
vars:
  GLOBAL_VAR: "global value"
tasks:
  task-with-vars:
    desc: "Task with variables"
    vars:
      LOCAL_VAR: "local value"
    cmds:
      - echo "{{.LOCAL_VAR}}"
  task-with-deps:
    desc: "Task with dependencies"
    deps:
      - dependency-1
      - dependency-2
  dependency-1:
    cmds:
      - echo "dep 1"
  dependency-2:
    cmds:
      - echo "dep 2"
  task-with-aliases:
    desc: "Task with aliases"
    aliases:
      - twa
      - alias2
    cmds:
      - echo "aliased"
  task-with-output:
    desc: "Task with output config"
    silent: true
    cmds:
      - echo "silent"
  task-with-env:
    desc: "Task with env"
    env:
      TASK_ENV: "test"
    cmds:
      - echo "$TASK_ENV"
`)

	createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  existing-task:
    desc: "Existing task"
    cmds:
      - echo "existing"
`)

	output, exitCode, err := runTask(t, "--import", "import-complex.yml", "-d", tmpDir)

	if err != nil {
		t.Errorf("unexpected error: %v\nOutput: %s", err, output)
	}

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
	}

	if !strings.Contains(output, "Imported") {
		t.Errorf("expected import confirmation, got: %s", output)
	}

	content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to read target Taskfile: %v", err)
	}

	contentStr := string(content)

	requiredElements := []string{
		"task-with-vars",
		"task-with-deps",
		"dependency-1",
		"dependency-2",
		"task-with-aliases",
		"task-with-output",
		"task-with-env",
		"existing-task",
	}

	for _, elem := range requiredElements {
		if !strings.Contains(contentStr, elem) {
			t.Errorf("expected '%s' in merged Taskfile", elem)
		}
	}
}

func TestCLI_Import_DryRunWithConflicts(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  conflict-task:
    desc: "Imported conflict"
    cmds:
      - echo "imported"
  new-task:
    desc: "New task"
    cmds:
      - echo "new"
`)

	originalContent := `version: '3'
tasks:
  conflict-task:
    desc: "Original conflict"
    cmds:
      - echo "original"
  existing-task:
    desc: "Existing task"
    cmds:
      - echo "existing"
`
	createTestTaskfile(t, tmpDir, "Taskfile.yml", originalContent)

	output, exitCode, err := runTask(t, "--import", "import.yml", "--dry", "-d", tmpDir)

	if err != nil {
		t.Errorf("unexpected error: %v\nOutput: %s", err, output)
	}

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
	}

	if !strings.Contains(output, "No changes written") {
		t.Errorf("expected 'No changes written' in dry-run output, got: %s", output)
	}

	if !strings.Contains(output, "Merged") && !strings.Contains(output, "conflict-task") {
		t.Errorf("expected conflict info in dry-run output, got: %s", output)
	}

	content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to read target Taskfile: %v", err)
	}

	if string(content) != originalContent {
		t.Errorf("Taskfile was modified during dry-run!\nExpected:\n%s\nGot:\n%s", originalContent, string(content))
	}
}

func TestCLI_Import_PrecheckWithConflicts(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  conflict-task:
    desc: "Imported conflict"
    cmds:
      - echo "imported"
`)

	originalContent := `version: '3'
tasks:
  conflict-task:
    desc: "Original conflict"
    cmds:
      - echo "original"
`
	createTestTaskfile(t, tmpDir, "Taskfile.yml", originalContent)

	output, exitCode, err := runTask(t, "--import", "import.yml", "--import-precheck", "-d", tmpDir)

	if err != nil {
		t.Errorf("unexpected error: %v\nOutput: %s", err, output)
	}

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
	}

	if !strings.Contains(output, "No changes written") {
		t.Errorf("expected 'No changes written' in precheck output, got: %s", output)
	}

	content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to read target Taskfile: %v", err)
	}

	if string(content) != originalContent {
		t.Errorf("Taskfile was modified during precheck!\nExpected:\n%s\nGot:\n%s", originalContent, string(content))
	}
}

func TestCLI_Import_WithJsonListValidation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  json-imported-task:
    desc: "Imported task for JSON validation"
    summary: "This task is imported and should appear in --list --json"
    aliases:
      - jit
      - imported-alias
    cmds:
      - echo "json import test"
  another-json-task:
    desc: "Another imported task"
    cmds:
      - echo "another"
`)

	createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  existing-json-task:
    desc: "Existing task for JSON validation"
    cmds:
      - echo "existing"
`)

	importOutput, importExitCode, importErr := runTask(t, "--import", "import.yml", "-d", tmpDir)

	if importErr != nil {
		t.Errorf("unexpected error during import: %v\nOutput: %s", importErr, importOutput)
	}

	if importExitCode != 0 {
		t.Errorf("expected exit code 0 for import, got %d\nOutput: %s", importExitCode, importOutput)
	}

	if !strings.Contains(importOutput, "Imported") {
		t.Errorf("expected 'Imported' confirmation, got: %s", importOutput)
	}

	jsonOutput, jsonExitCode, jsonErr := runTask(t, "--list", "--json", "-d", tmpDir)

	if jsonErr != nil {
		t.Errorf("unexpected error during --list --json: %v\nOutput: %s", jsonErr, jsonOutput)
	}

	if jsonExitCode != 0 {
		t.Errorf("expected exit code 0 for --list --json, got %d\nOutput: %s", jsonExitCode, jsonOutput)
	}

	t.Logf("JSON Output:\n%s", jsonOutput)

	var listOut ListOutput
	if err := json.Unmarshal([]byte(jsonOutput), &listOut); err != nil {
		t.Fatalf("failed to parse JSON output: %v\nOutput: %s", err, jsonOutput)
	}

	if len(listOut.Tasks) == 0 {
		t.Error("expected at least one task in JSON output")
	}

	foundImportedTask := false
	foundAnotherTask := false
	foundExistingTask := false

	for _, task := range listOut.Tasks {
		switch task.Name {
		case "json-imported-task":
			foundImportedTask = true
			if task.Desc != "Imported task for JSON validation" {
				t.Errorf("expected desc 'Imported task for JSON validation', got '%s'", task.Desc)
			}
			if !slicesContain(task.Aliases, "jit") {
				t.Errorf("expected alias 'jit' in %v", task.Aliases)
			}
			if !slicesContain(task.Aliases, "imported-alias") {
				t.Errorf("expected alias 'imported-alias' in %v", task.Aliases)
			}
		case "another-json-task":
			foundAnotherTask = true
		case "existing-json-task":
			foundExistingTask = true
		}
	}

	if !foundImportedTask {
		t.Error("expected 'json-imported-task' in JSON output")
	}
	if !foundAnotherTask {
		t.Error("expected 'another-json-task' in JSON output")
	}
	if !foundExistingTask {
		t.Error("expected 'existing-json-task' in JSON output")
	}
}

func TestCLI_Import_Binary_ExitCodes(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	_ = buildTaskBinary(t)

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  test-task:
    cmds:
      - echo "test"
`)

	t.Run("FileNotFound", func(t *testing.T) {
		output, exitCode, err := runTaskBinary(t, tmpDir, "--import", "nonexistent-file-12345.yml")

		if err != nil && exitCode == -1 {
			t.Errorf("unexpected execution error: %v\nOutput: %s", err, output)
		}

		if exitCode == 0 {
			t.Errorf("expected non-zero exit code for file not found, got %d\nOutput: %s", exitCode, output)
		}

		if !strings.Contains(output, "not found") {
			t.Errorf("expected 'not found' error message, got: %s", output)
		}

		if !strings.Contains(output, "Import file") {
			t.Errorf("expected 'Import file' error prefix, got: %s", output)
		}
	})

	t.Run("InvalidFile", func(t *testing.T) {
		invalidDir := t.TempDir()
		createTestTaskfile(t, invalidDir, "Taskfile.yml", `version: '3'
tasks:
  test:
    cmds:
      - echo test
`)
		createTestTaskfile(t, invalidDir, "invalid-no-version.yml", `tasks:
  test:
    cmds:
      - echo "no version"
`)

		output, exitCode, err := runTaskBinary(t, invalidDir, "--import", "invalid-no-version.yml")

		if err != nil && exitCode == -1 {
			t.Errorf("unexpected execution error: %v\nOutput: %s", err, output)
		}

		if exitCode == 0 {
			t.Errorf("expected non-zero exit code for invalid file, got %d\nOutput: %s", exitCode, output)
		}

		if !strings.Contains(output, "version") {
			t.Errorf("expected 'version' error message, got: %s", output)
		}
	})

	t.Run("InvalidStrategy", func(t *testing.T) {
		strategyDir := t.TempDir()
		createTestTaskfile(t, strategyDir, "Taskfile.yml", `version: '3'
tasks:
  test:
    cmds:
      - echo test
`)
		createTestTaskfile(t, strategyDir, "valid-import.yml", `version: '3'
tasks:
  test:
    cmds:
      - echo hello
`)

		output, exitCode, err := runTaskBinary(t, strategyDir, "--import", "valid-import.yml", "--import-strategy", "invalid-strategy-xyz")

		if err != nil && exitCode == -1 {
			t.Errorf("unexpected execution error: %v\nOutput: %s", err, output)
		}

		if exitCode == 0 {
			t.Errorf("expected non-zero exit code for invalid strategy, got %d\nOutput: %s", exitCode, output)
		}

		if !strings.Contains(output, "strategy") {
			t.Errorf("expected 'strategy' error message, got: %s", output)
		}
	})
}

func TestCLI_Import_ExecutableAfterImport(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  executable-imported-task:
    desc: "Task that should be executable after import"
    cmds:
      - echo "EXECUTABLE_TASK_OUTPUT"
  dependent-task:
    desc: "Task with deps"
    deps:
      - executable-imported-task
    cmds:
      - echo "DEPENDENT_TASK_OUTPUT"
`)

	createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  existing-executable-task:
    desc: "Existing task that should remain executable"
    cmds:
      - echo "EXISTING_TASK_OUTPUT"
`)

	importOutput, importExitCode, importErr := runTask(t, "--import", "import.yml", "-d", tmpDir)

	if importErr != nil {
		t.Fatalf("unexpected error during import: %v\nOutput: %s", importErr, importOutput)
	}

	if importExitCode != 0 {
		t.Fatalf("expected exit code 0 for import, got %d\nOutput: %s", importExitCode, importOutput)
	}

	t.Log("Verifying imported tasks are executable...")

	t.Run("Execute_Imported_Task", func(t *testing.T) {
		output, exitCode, err := runTask(t, "executable-imported-task", "-d", tmpDir)

		if err != nil {
			t.Errorf("unexpected error: %v\nOutput: %s", err, output)
		}

		if exitCode != 0 {
			t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
		}

		if !strings.Contains(output, "EXECUTABLE_TASK_OUTPUT") {
			t.Errorf("expected 'EXECUTABLE_TASK_OUTPUT' in output, got: %s", output)
		}
	})

	t.Run("Execute_Existing_Task", func(t *testing.T) {
		output, exitCode, err := runTask(t, "existing-executable-task", "-d", tmpDir)

		if err != nil {
			t.Errorf("unexpected error: %v\nOutput: %s", err, output)
		}

		if exitCode != 0 {
			t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
		}

		if !strings.Contains(output, "EXISTING_TASK_OUTPUT") {
			t.Errorf("expected 'EXISTING_TASK_OUTPUT' in output, got: %s", output)
		}
	})

	t.Run("Execute_Dependent_Task", func(t *testing.T) {
		output, exitCode, err := runTask(t, "dependent-task", "-d", tmpDir)

		if err != nil {
			t.Errorf("unexpected error: %v\nOutput: %s", err, output)
		}

		if exitCode != 0 {
			t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
		}

		if !strings.Contains(output, "EXECUTABLE_TASK_OUTPUT") {
			t.Errorf("expected 'EXECUTABLE_TASK_OUTPUT' from dep in output, got: %s", output)
		}

		if !strings.Contains(output, "DEPENDENT_TASK_OUTPUT") {
			t.Errorf("expected 'DEPENDENT_TASK_OUTPUT' in output, got: %s", output)
		}
	})

	t.Run("List_Shows_All_Tasks", func(t *testing.T) {
		output, exitCode, err := runTask(t, "--list", "-d", tmpDir)

		if err != nil {
			t.Errorf("unexpected error: %v\nOutput: %s", err, output)
		}

		if exitCode != 0 {
			t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
		}

		expectedTasks := []string{"executable-imported-task", "existing-executable-task", "dependent-task"}
		for _, taskName := range expectedTasks {
			if !strings.Contains(output, taskName) {
				t.Errorf("expected task '%s' to be listed, got: %s", taskName, output)
			}
		}
	})
}

func slicesContain(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}
