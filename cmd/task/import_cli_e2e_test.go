package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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

	output, exitCode, err := runTask(t, "--import", "import.yml", "--dir", tmpDir)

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

	output, exitCode, err := runTask(t, "--import", "import.yml", "--import-strategy", "skip", "--dir", tmpDir)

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

	output, exitCode, err := runTask(t, "--import", "import.yml", "--dry", "--dir", tmpDir)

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

	output, exitCode, err := runTask(t, "--import", "import.yml", "--import-precheck", "--dir", tmpDir)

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

	output, exitCode, err := runTask(t, "--import", "nonexistent.yml", "--dir", tmpDir)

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

	output, exitCode, err := runTask(t, "--import", "import.yml", "--import-strategy", "invalid", "--dir", tmpDir)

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

	output, exitCode, err := runTask(t, "--import", "import.yml", "--dir", tmpDir)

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

func TestCLI_Import_JSONFormat(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.json", `{
  "version": "3",
  "tasks": {
    "json-imported-task": {
      "desc": "Imported from JSON",
      "cmds": [
        "echo \"json import\""
      ]
    }
  }
}`)

	createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  existing-task:
    desc: "Existing task"
    cmds:
      - echo "existing"
`)

	output, exitCode, err := runTask(t, "--import", "import.json", "--dir", tmpDir)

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

	if !strings.Contains(string(content), "json-imported-task") {
		t.Error("expected target Taskfile to contain 'json-imported-task'")
	}

	if !strings.Contains(string(content), "existing-task") {
		t.Error("expected target Taskfile to still contain 'existing-task'")
	}
}

func TestCLI_Import_ComplexFields_Stability(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  complex-task:
    desc: "A complex task with many fields"
    summary: "This is a summary for the complex task"
    label: "complex-{{.TASK}}"
    aliases:
      - ct
      - complex
    cmds:
      - echo "command 1"
      - echo "command 2"
    deps:
      - dep-task
    sources:
      - src/*.go
      - config/**/*.yml
    generates:
      - dist/**
      - output.txt
    status:
      - test -f output.txt
    preconditions:
      - sh: test -f src/main.go
        msg: "Missing src/main.go"
    dir: ./workdir
    set:
      - errexit
      - nounset
    shopt:
      - globstar
      - nullglob
    vars:
      VAR1: "value1"
      VAR2:
        sh: "echo dynamic"
    env:
      ENV_VAR: "env_value"
    dotenv:
      - .env.local
      - .env
    silent: true
    interactive: false
    internal: false
    method: timestamp
    prefix: "complex"
    ignore_error: true
    run: always
    if: '{{ ne .ENV "production" }}'
    requires:
      vars:
        - REQUIRED_VAR
    watch: true
    failfast: true
  dep-task:
    desc: "A dependency task"
    cmds:
      - echo "dependency"
`)

	createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  existing-task:
    desc: "Existing task"
    cmds:
      - echo "existing"
`)

	output, exitCode, err := runTask(t, "--import", "import.yml", "--import-strategy", "merge", "--dir", tmpDir)

	if err != nil {
		t.Errorf("unexpected error: %v\nOutput: %s", err, output)
	}

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
	}

	if !strings.Contains(output, "Imported 2 new task(s)") {
		t.Errorf("expected import confirmation, got: %s", output)
	}

	content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to read target Taskfile: %v", err)
	}

	contentStr := string(content)

	if !strings.Contains(contentStr, "complex-task") {
		t.Error("expected 'complex-task' in Taskfile")
	}
	if !strings.Contains(contentStr, "A complex task with many fields") {
		t.Error("expected description in Taskfile")
	}
	if !strings.Contains(contentStr, "This is a summary for the complex task") {
		t.Error("expected summary in Taskfile")
	}
	if !strings.Contains(contentStr, "complex-{{.TASK}}") {
		t.Error("expected label in Taskfile")
	}
	if !strings.Contains(contentStr, "dep-task") {
		t.Error("expected dep-task in Taskfile")
	}
	if !strings.Contains(contentStr, "src/*.go") {
		t.Error("expected sources in Taskfile")
	}
	if !strings.Contains(contentStr, "dist/**") {
		t.Error("expected generates in Taskfile")
	}
	if !strings.Contains(contentStr, "VAR1") {
		t.Error("expected vars in Taskfile")
	}
	if !strings.Contains(contentStr, "ENV_VAR") {
		t.Error("expected env in Taskfile")
	}
}

func TestCLI_Import_Serialized_ReadableByListAndRun(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  test-list-task:
    desc: "Task for listing test"
    cmds:
      - echo "list test"
  test-exec-task:
    desc: "Task for execution test"
    cmds:
      - echo "executed task"
  task-with-deps:
    desc: "Task with dependencies"
    deps:
      - test-exec-task
    cmds:
      - echo "task with deps"
`)

	createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  existing-task:
    desc: "Existing task"
    cmds:
      - echo "existing"
`)

	importOutput, importExitCode, err := runTask(t, "--import", "import.yml", "--dir", tmpDir)
	if err != nil {
		t.Errorf("unexpected import error: %v\nOutput: %s", err, importOutput)
	}
	if importExitCode != 0 {
		t.Errorf("expected import exit code 0, got %d\nOutput: %s", importExitCode, importOutput)
	}

	listOutput, listExitCode, err := runTask(t, "--list", "--dir", tmpDir)
	if err != nil {
		t.Errorf("unexpected list error: %v\nOutput: %s", err, listOutput)
	}
	if listExitCode != 0 {
		t.Errorf("expected list exit code 0, got %d\nOutput: %s", listExitCode, listOutput)
	}

	if !strings.Contains(listOutput, "test-list-task") {
		t.Errorf("expected 'test-list-task' in list output, got: %s", listOutput)
	}
	if !strings.Contains(listOutput, "test-exec-task") {
		t.Errorf("expected 'test-exec-task' in list output, got: %s", listOutput)
	}
	if !strings.Contains(listOutput, "task-with-deps") {
		t.Errorf("expected 'task-with-deps' in list output, got: %s", listOutput)
	}
}

func TestCLI_Import_DryRun_NeverWrites(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  dry-run-task:
    desc: "Dry run only task"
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

	originalStat, err := os.Stat(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to stat original file: %v", err)
	}
	originalModTime := originalStat.ModTime()

	output, exitCode, err := runTask(t, "--import", "import.yml", "--dry", "--dir", tmpDir)

	if err != nil {
		t.Errorf("unexpected error: %v\nOutput: %s", err, output)
	}

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
	}

	if !strings.Contains(output, "No changes written") {
		t.Errorf("expected dry-run confirmation, got: %s", output)
	}

	content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to read target Taskfile: %v", err)
	}

	if string(content) != targetContent {
		t.Error("expected target file to be unchanged in dry-run mode")
	}

	newStat, err := os.Stat(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to stat file after dry-run: %v", err)
	}

	if !newStat.ModTime().Equal(originalModTime) {
		t.Error("expected file modification time to be unchanged in dry-run mode")
	}
}

func TestCLI_Import_Precheck_NeverWrites(t *testing.T) {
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

	originalStat, err := os.Stat(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to stat original file: %v", err)
	}
	originalModTime := originalStat.ModTime()

	output, exitCode, err := runTask(t, "--import", "import.yml", "--import-precheck", "--dir", tmpDir)

	if err != nil {
		t.Errorf("unexpected error: %v\nOutput: %s", err, output)
	}

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
	}

	if !strings.Contains(output, "No changes written") {
		t.Errorf("expected precheck confirmation, got: %s", output)
	}

	content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to read target Taskfile: %v", err)
	}

	if string(content) != targetContent {
		t.Error("expected target file to be unchanged in precheck mode")
	}

	newStat, err := os.Stat(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to stat file after precheck: %v", err)
	}

	if !newStat.ModTime().Equal(originalModTime) {
		t.Error("expected file modification time to be unchanged in precheck mode")
	}
}

func TestCLI_Import_InvalidFile_NeverWrites(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "invalid.yml", `invalid: yaml: [content
that is broken`)

	targetContent := `version: '3'
tasks:
  existing-task:
    desc: "Existing task"
    cmds:
      - echo "existing"
`
	createTestTaskfile(t, tmpDir, "Taskfile.yml", targetContent)

	originalStat, err := os.Stat(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to stat original file: %v", err)
	}
	originalModTime := originalStat.ModTime()

	_, exitCode, _ := runTask(t, "--import", "invalid.yml", "--dir", tmpDir)

	if exitCode == 0 {
		t.Error("expected non-zero exit code for invalid file")
	}

	content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to read target Taskfile: %v", err)
	}

	if string(content) != targetContent {
		t.Error("expected target file to be unchanged on import failure")
	}

	newStat, err := os.Stat(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to stat file after failed import: %v", err)
	}

	if !newStat.ModTime().Equal(originalModTime) {
		t.Error("expected file modification time to be unchanged on import failure")
	}
}

func TestCLI_Import_Strategy_Compare(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	importContent := `version: '3'
tasks:
  conflict-task:
    desc: "Imported conflict task"
    cmds:
      - echo "imported conflict"
    vars:
      IMPORTED_VAR: "imported"
  new-task:
    desc: "New task"
    cmds:
      - echo "new"
`

	targetContent := `version: '3'
tasks:
  conflict-task:
    desc: "Original conflict task"
    cmds:
      - echo "original conflict"
    vars:
      ORIGINAL_VAR: "original"
  existing-task:
    desc: "Existing task"
    cmds:
      - echo "existing"
`

	testCases := []struct {
		name               string
		strategy           string
		expectConflictDesc string
		expectNewTask      bool
		expectExistingTask bool
	}{
		{
			name:               "skip strategy",
			strategy:           "skip",
			expectConflictDesc: "Original conflict task",
			expectNewTask:      true,
			expectExistingTask: true,
		},
		{
			name:               "replace strategy",
			strategy:           "replace",
			expectConflictDesc: "Imported conflict task",
			expectNewTask:      true,
			expectExistingTask: true,
		},
		{
			name:               "merge strategy",
			strategy:           "merge",
			expectConflictDesc: "Original conflict task",
			expectNewTask:      true,
			expectExistingTask: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()

			createTestTaskfile(t, tmpDir, "import.yml", importContent)
			createTestTaskfile(t, tmpDir, "Taskfile.yml", targetContent)

			output, exitCode, err := runTask(t, "--import", "import.yml", "--import-strategy", tc.strategy, "--dir", tmpDir)

			if err != nil {
				t.Errorf("unexpected error: %v\nOutput: %s", err, output)
			}

			if exitCode != 0 {
				t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
			}

			content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
			if err != nil {
				t.Fatalf("failed to read target Taskfile: %v", err)
			}

			contentStr := string(content)

			if !strings.Contains(contentStr, tc.expectConflictDesc) {
				t.Errorf("expected conflict task description '%s', got content: %s", tc.expectConflictDesc, contentStr)
			}

			if tc.expectNewTask && !strings.Contains(contentStr, "new-task") {
				t.Error("expected 'new-task' in Taskfile")
			}

			if tc.expectExistingTask && !strings.Contains(contentStr, "existing-task") {
				t.Error("expected 'existing-task' in Taskfile")
			}
		})
	}
}

func TestCLI_Import_Strategy_Merge_VarsAndCmds(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  merge-task:
    desc: "Imported merge task"
    summary: "Imported summary"
    cmds:
      - echo "imported cmd 1"
      - echo "imported cmd 2"
    vars:
      IMPORTED_VAR: "imported_value"
      SHARED_VAR: "imported_shared"
`)

	createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  merge-task:
    desc: "Original merge task"
    cmds:
      - echo "original cmd 1"
    vars:
      ORIGINAL_VAR: "original_value"
      SHARED_VAR: "original_shared"
`)

	output, exitCode, err := runTask(t, "--import", "import.yml", "--import-strategy", "merge", "--dir", tmpDir)

	if err != nil {
		t.Errorf("unexpected error: %v\nOutput: %s", err, output)
	}

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
	}

	content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to read target Taskfile: %v", err)
	}

	contentStr := string(content)

	if !strings.Contains(contentStr, "Original merge task") {
		t.Error("expected original description to be preserved in merge strategy")
	}

	if !strings.Contains(contentStr, "Imported summary") {
		t.Error("expected imported summary to be added in merge strategy")
	}

	if !strings.Contains(contentStr, "original cmd 1") {
		t.Error("expected original cmd to be preserved in merge strategy")
	}
	if !strings.Contains(contentStr, "imported cmd 1") {
		t.Error("expected imported cmd to be added in merge strategy")
	}

	if !strings.Contains(contentStr, "ORIGINAL_VAR") {
		t.Error("expected ORIGINAL_VAR to be preserved in merge strategy")
	}
	if !strings.Contains(contentStr, "IMPORTED_VAR") {
		t.Error("expected IMPORTED_VAR to be added in merge strategy")
	}

	if strings.Contains(contentStr, "imported_shared") && strings.Contains(contentStr, "original_shared") {
		if strings.Index(contentStr, "original_shared") > strings.Index(contentStr, "imported_shared") {
			t.Error("expected SHARED_VAR to keep original value in merge strategy")
		}
	}
}

func TestCLI_Import_ErrorCodes(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	t.Run("FileNotFound", func(t *testing.T) {
		tmpDir := t.TempDir()

		createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  existing-task:
    cmds:
      - echo "existing"
`)

		output, exitCode, _ := runTask(t, "--import", "nonexistent.yml", "--dir", tmpDir)

		if exitCode == 0 {
			t.Error("expected non-zero exit code for nonexistent file")
		}

		if !strings.Contains(output, "not found") && !strings.Contains(output, "Import file") {
			t.Errorf("expected file not found error message, got: %s", output)
		}
	})

	t.Run("InvalidStrategy", func(t *testing.T) {
		tmpDir := t.TempDir()

		createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  test:
    cmds:
      - echo hello
`)

		createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  existing:
    cmds:
      - echo existing
`)

		output, exitCode, _ := runTask(t, "--import", "import.yml", "--import-strategy", "invalid-strategy", "--dir", tmpDir)

		if exitCode == 0 {
			t.Error("expected non-zero exit code for invalid strategy")
		}

		if !strings.Contains(output, "import-strategy") && !strings.Contains(output, "Invalid") {
			t.Errorf("expected invalid strategy error message, got: %s", output)
		}
	})

	t.Run("InvalidYAML", func(t *testing.T) {
		tmpDir := t.TempDir()

		createTestTaskfile(t, tmpDir, "invalid.yml", `invalid: yaml: [content
that is broken [really broken`)

		createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  existing:
    cmds:
      - echo existing
`)

		_, exitCode, _ := runTask(t, "--import", "invalid.yml", "--dir", tmpDir)

		if exitCode == 0 {
			t.Error("expected non-zero exit code for invalid YAML")
		}
	})

	t.Run("MissingVersion", func(t *testing.T) {
		tmpDir := t.TempDir()

		createTestTaskfile(t, tmpDir, "noversion.yml", `tasks:
  test:
    cmds:
      - echo hello
`)

		createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
tasks:
  existing:
    cmds:
      - echo existing
`)

		output, exitCode, _ := runTask(t, "--import", "noversion.yml", "--dir", tmpDir)

		if exitCode == 0 {
			t.Error("expected non-zero exit code for missing version")
		}

		if !strings.Contains(output, "missing version") && !strings.Contains(output, "invalid") {
			t.Errorf("expected missing version error message, got: %s", output)
		}
	})
}

func TestCLI_Import_WithTaskArgs_DoesNotRunTasks(t *testing.T) {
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
    desc: "Default task"
    cmds:
      - echo "default task ran"
      - exit 1
  specific-task:
    desc: "Specific task"
    cmds:
      - echo "specific task ran"
      - exit 1
`)

	t.Run("Import with default task (no args)", func(t *testing.T) {
		testDir := t.TempDir()

		createTestTaskfile(t, testDir, "import.yml", `version: '3'
tasks:
  imported-task:
    cmds:
      - echo "imported"
`)

		createTestTaskfile(t, testDir, "Taskfile.yml", `version: '3'
tasks:
  default:
    desc: "Default task"
    cmds:
      - echo "default task ran"
      - exit 1
`)

		output, exitCode, err := runTask(t, "--import", "import.yml", "--dir", testDir)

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
	})

	t.Run("Import with specific task args", func(t *testing.T) {
		testDir := t.TempDir()

		createTestTaskfile(t, testDir, "import.yml", `version: '3'
tasks:
  imported-task:
    cmds:
      - echo "imported"
`)

		createTestTaskfile(t, testDir, "Taskfile.yml", `version: '3'
tasks:
  specific-task:
    desc: "Specific task"
    cmds:
      - echo "specific task ran"
      - exit 1
`)

		output, exitCode, err := runTask(t, "--import", "import.yml", "--dir", testDir, "specific-task")

		if err != nil {
			t.Errorf("unexpected error: %v\nOutput: %s", err, output)
		}

		if exitCode != 0 {
			t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
		}

		if strings.Contains(output, "specific task ran") {
			t.Error("specific task should not run after import")
		}

		if !strings.Contains(output, "Taskfile updated") {
			t.Errorf("expected import confirmation, got: %s", output)
		}

		content, err := os.ReadFile(filepath.Join(testDir, "Taskfile.yml"))
		if err != nil {
			t.Fatalf("failed to read target Taskfile: %v", err)
		}

		if !strings.Contains(string(content), "imported-task") {
			t.Error("expected 'imported-task' in Taskfile")
		}
	})
}

func TestCLI_Import_VarsAndEnv_Merge(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	t.Run("Import with top-level vars", func(t *testing.T) {
		tmpDir := t.TempDir()

		createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
vars:
  GLOBAL_VAR: "global_value"
  IMPORTED_VAR: "imported_global"
tasks:
  test-task:
    cmds:
      - echo "test"
`)

		createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
vars:
  GLOBAL_VAR: "original_global"
  ORIGINAL_VAR: "original_value"
tasks:
  existing-task:
    cmds:
      - echo "existing"
`)

		output, exitCode, err := runTask(t, "--import", "import.yml", "--import-strategy", "merge", "--dir", tmpDir)

		if err != nil {
			t.Errorf("unexpected error: %v\nOutput: %s", err, output)
		}

		if exitCode != 0 {
			t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
		}

		content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
		if err != nil {
			t.Fatalf("failed to read target Taskfile: %v", err)
		}

		contentStr := string(content)

		if !strings.Contains(contentStr, "ORIGINAL_VAR") {
			t.Error("expected ORIGINAL_VAR to be preserved")
		}
		if !strings.Contains(contentStr, "IMPORTED_VAR") {
			t.Error("expected IMPORTED_VAR to be added")
		}
	})

	t.Run("Import with top-level env", func(t *testing.T) {
		tmpDir := t.TempDir()

		createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
env:
  GLOBAL_ENV: "global_env_value"
  IMPORTED_ENV: "imported_global_env"
tasks:
  test-task:
    cmds:
      - echo "test"
`)

		createTestTaskfile(t, tmpDir, "Taskfile.yml", `version: '3'
env:
  GLOBAL_ENV: "original_global_env"
  ORIGINAL_ENV: "original_env_value"
tasks:
  existing-task:
    cmds:
      - echo "existing"
`)

		output, exitCode, err := runTask(t, "--import", "import.yml", "--import-strategy", "merge", "--dir", tmpDir)

		if err != nil {
			t.Errorf("unexpected error: %v\nOutput: %s", err, output)
		}

		if exitCode != 0 {
			t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
		}

		content, err := os.ReadFile(filepath.Join(tmpDir, "Taskfile.yml"))
		if err != nil {
			t.Fatalf("failed to read target Taskfile: %v", err)
		}

		contentStr := string(content)

		if !strings.Contains(contentStr, "ORIGINAL_ENV") {
			t.Error("expected ORIGINAL_ENV to be preserved")
		}
		if !strings.Contains(contentStr, "IMPORTED_ENV") {
			t.Error("expected IMPORTED_ENV to be added")
		}
	})
}

func TestCLI_Import_EmptyTarget_CreatesNew(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  new-task:
    desc: "New task for empty target"
    cmds:
      - echo "new task"
`)

	targetPath := filepath.Join(tmpDir, "Taskfile.yml")

	_, err := os.Stat(targetPath)
	if !os.IsNotExist(err) {
		t.Fatalf("expected target file not to exist")
	}

	output, exitCode, err := runTask(t, "--import", "import.yml", "--dir", tmpDir)

	if err != nil {
		t.Errorf("unexpected error: %v\nOutput: %s", err, output)
	}

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
	}

	if !strings.Contains(output, "Imported 1 new task(s)") {
		t.Errorf("expected import confirmation, got: %s", output)
	}

	content, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("failed to read created Taskfile: %v", err)
	}

	contentStr := string(content)

	if !strings.Contains(contentStr, "new-task") {
		t.Error("expected 'new-task' in created Taskfile")
	}

	if !strings.Contains(contentStr, "version:") {
		t.Error("expected version in created Taskfile")
	}
}

func TestCLI_Import_NoChanges_NothingWritten(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	tmpDir := t.TempDir()

	createTestTaskfile(t, tmpDir, "import.yml", `version: '3'
tasks:
  existing-task:
    desc: "Existing task"
    cmds:
      - echo "existing"
`)

	targetContent := `version: '3'
tasks:
  existing-task:
    desc: "Existing task"
    cmds:
      - echo "existing"
`
	createTestTaskfile(t, tmpDir, "Taskfile.yml", targetContent)

	originalStat, err := os.Stat(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to stat original file: %v", err)
	}
	originalModTime := originalStat.ModTime()

	output, exitCode, err := runTask(t, "--import", "import.yml", "--import-strategy", "skip", "--dir", tmpDir)

	if err != nil {
		t.Errorf("unexpected error: %v\nOutput: %s", err, output)
	}

	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d\nOutput: %s", exitCode, output)
	}

	if !strings.Contains(output, "Skipped 1 existing task(s)") {
		t.Errorf("expected skip confirmation, got: %s", output)
	}

	if !strings.Contains(output, "No changes needed") {
		t.Errorf("expected 'No changes needed' message, got: %s", output)
	}

	newStat, err := os.Stat(filepath.Join(tmpDir, "Taskfile.yml"))
	if err != nil {
		t.Fatalf("failed to stat file after import: %v", err)
	}

	if !newStat.ModTime().Equal(originalModTime) {
		t.Error("expected file modification time to be unchanged when no changes needed")
	}
}
