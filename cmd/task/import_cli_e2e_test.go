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
