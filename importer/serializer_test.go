package importer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/go-task/task/v3/taskfile/ast"
)

func TestWriteTaskfile_DryRunDoesNotWrite(t *testing.T) {
	tmpDir := t.TempDir()
	targetPath := filepath.Join(tmpDir, "Taskfile.yml")

	originalContent := []byte(`version: '3'
tasks:
  original:
    cmds:
      - echo original
`)
	if err := os.WriteFile(targetPath, originalContent, 0o644); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	tf := &ast.Taskfile{
		Version: ast.V3,
		Tasks:   ast.NewTasks(),
	}
	tf.Tasks.Set("new-task", &ast.Task{
		Task: "new-task",
		Cmds: []*ast.Cmd{{Cmd: "echo new"}},
	})

	err := WriteTaskfile(tmpDir, tf, "Taskfile.yml", ImportOptions{
		DryRun: true,
	})
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	content, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("failed to read target file: %v", err)
	}

	if string(content) != string(originalContent) {
		t.Error("expected target file to be unchanged in dry-run mode")
	}
}

func TestWriteTaskfile_PrecheckDoesNotWrite(t *testing.T) {
	tmpDir := t.TempDir()
	targetPath := filepath.Join(tmpDir, "Taskfile.yml")

	originalContent := []byte(`version: '3'
tasks:
  original:
    cmds:
      - echo original
`)
	if err := os.WriteFile(targetPath, originalContent, 0o644); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	tf := &ast.Taskfile{
		Version: ast.V3,
		Tasks:   ast.NewTasks(),
	}
	tf.Tasks.Set("new-task", &ast.Task{
		Task: "new-task",
		Cmds: []*ast.Cmd{{Cmd: "echo new"}},
	})

	err := WriteTaskfile(tmpDir, tf, "Taskfile.yml", ImportOptions{
		Precheck: true,
	})
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	content, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("failed to read target file: %v", err)
	}

	if string(content) != string(originalContent) {
		t.Error("expected target file to be unchanged in precheck mode")
	}
}

func TestWriteTaskfile_BasicSerialization(t *testing.T) {
	tmpDir := t.TempDir()
	targetPath := filepath.Join(tmpDir, "Taskfile.yml")

	tf := &ast.Taskfile{
		Version: ast.V3,
		Tasks:   ast.NewTasks(),
	}
	tf.Tasks.Set("test-task", &ast.Task{
		Task: "test-task",
		Desc: "A test task",
		Cmds: []*ast.Cmd{{Cmd: "echo test"}},
	})

	err := WriteTaskfile(tmpDir, tf, "Taskfile.yml", ImportOptions{})
	if err != nil {
		t.Fatalf("failed to write Taskfile: %v", err)
	}

	content, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("failed to read Taskfile: %v", err)
	}

	contentStr := string(content)
	t.Logf("Written content:\n%s", contentStr)

	if !contains(contentStr, "version") {
		t.Error("expected version in serialized Taskfile")
	}
	if !contains(contentStr, "test-task") {
		t.Error("expected test-task in serialized Taskfile")
	}
	if !contains(contentStr, "echo test") {
		t.Error("expected echo test in serialized Taskfile")
	}
	if !contains(contentStr, "A test task") {
		t.Error("expected 'A test task' description in serialized Taskfile")
	}
}

func TestWriteTaskfile_WithVarsAndEnv(t *testing.T) {
	tmpDir := t.TempDir()
	targetPath := filepath.Join(tmpDir, "Taskfile.yml")

	tf := &ast.Taskfile{
		Version: ast.V3,
		Vars:    ast.NewVars(),
		Env:     ast.NewVars(),
		Tasks:   ast.NewTasks(),
	}

	tf.Vars.Set("SIMPLE_VAR", ast.Var{Value: "simple-value"})
	tf.Env.Set("ENV_VAR", ast.Var{Value: "env-value"})

	tf.Tasks.Set("test-vars", &ast.Task{
		Task: "test-vars",
		Cmds: []*ast.Cmd{{Cmd: "echo {{.SIMPLE_VAR}}"}},
	})

	err := WriteTaskfile(tmpDir, tf, "Taskfile.yml", ImportOptions{})
	if err != nil {
		t.Fatalf("failed to write Taskfile: %v", err)
	}

	content, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("failed to read Taskfile: %v", err)
	}

	contentStr := string(content)
	t.Logf("Written content:\n%s", contentStr)

	if !contains(contentStr, "SIMPLE_VAR") {
		t.Error("expected SIMPLE_VAR in serialized Taskfile")
	}
	if !contains(contentStr, "simple-value") {
		t.Error("expected simple-value in serialized Taskfile")
	}
	if !contains(contentStr, "ENV_VAR") {
		t.Error("expected ENV_VAR in serialized Taskfile")
	}
}

func TestWriteTaskfile_WithGlobalOptions(t *testing.T) {
	tmpDir := t.TempDir()
	targetPath := filepath.Join(tmpDir, "Taskfile.yml")

	tf := &ast.Taskfile{
		Version: ast.V3,
		Method:  "checksum",
		Set:     []string{"pipefail"},
		Shopt:   []string{"nullglob"},
		Dotenv:  []string{".env"},
		Run:     "always",
		Tasks:   ast.NewTasks(),
	}

	err := WriteTaskfile(tmpDir, tf, "Taskfile.yml", ImportOptions{})
	if err != nil {
		t.Fatalf("failed to write Taskfile: %v", err)
	}

	content, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("failed to read Taskfile: %v", err)
	}

	contentStr := string(content)
	t.Logf("Written content:\n%s", contentStr)

	if !contains(contentStr, "checksum") {
		t.Error("expected method checksum in serialized Taskfile")
	}
	if !contains(contentStr, "pipefail") {
		t.Error("expected set pipefail in serialized Taskfile")
	}
	if !contains(contentStr, "nullglob") {
		t.Error("expected shopt nullglob in serialized Taskfile")
	}
	if !contains(contentStr, ".env") {
		t.Error("expected dotenv .env in serialized Taskfile")
	}
	if !contains(contentStr, "always") {
		t.Error("expected run always in serialized Taskfile")
	}
}

func TestWriteTaskfile_WithTaskOptions(t *testing.T) {
	tmpDir := t.TempDir()
	targetPath := filepath.Join(tmpDir, "Taskfile.yml")

	tf := &ast.Taskfile{
		Version: ast.V3,
		Tasks:   ast.NewTasks(),
	}

	task := &ast.Task{
		Task:        "task-with-options",
		Desc:        "Task with various options",
		Summary:     "This is a summary",
		Aliases:     []string{"two", "t"},
		Dir:         "/tmp",
		Set:         []string{"errexit"},
		Shopt:       []string{"dotglob"},
		Internal:    true,
		Method:      "timestamp",
		Prefix:      "my-prefix",
		IgnoreError: true,
		Run:         "once",
		If:          `[ -f "file.txt" ]`,
		Watch:       true,
		Failfast:    true,
		Cmds:        []*ast.Cmd{{Cmd: "echo hello"}},
	}

	tf.Tasks.Set("task-with-options", task)

	err := WriteTaskfile(tmpDir, tf, "Taskfile.yml", ImportOptions{})
	if err != nil {
		t.Fatalf("failed to write Taskfile: %v", err)
	}

	content, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("failed to read Taskfile: %v", err)
	}

	contentStr := string(content)
	t.Logf("Written content:\n%s", contentStr)

	if !contains(contentStr, "task-with-options") {
		t.Error("expected task-with-options in serialized Taskfile")
	}
	if !contains(contentStr, "Task with various options") {
		t.Error("expected description in serialized Taskfile")
	}
	if !contains(contentStr, "This is a summary") {
		t.Error("expected summary in serialized Taskfile")
	}
	if !contains(contentStr, "two") || !contains(contentStr, "t") {
		t.Error("expected aliases in serialized Taskfile")
	}
	if !contains(contentStr, "/tmp") {
		t.Error("expected dir /tmp in serialized Taskfile")
	}
	if !contains(contentStr, "errexit") {
		t.Error("expected set errexit in serialized Taskfile")
	}
	if !contains(contentStr, "dotglob") {
		t.Error("expected shopt dotglob in serialized Taskfile")
	}
	if !contains(contentStr, "internal") {
		t.Error("expected internal flag in serialized Taskfile")
	}
	if !contains(contentStr, "timestamp") {
		t.Error("expected method timestamp in serialized Taskfile")
	}
	if !contains(contentStr, "my-prefix") {
		t.Error("expected prefix in serialized Taskfile")
	}
	if !contains(contentStr, "ignore_error") {
		t.Error("expected ignore_error in serialized Taskfile")
	}
	if !contains(contentStr, "once") {
		t.Error("expected run once in serialized Taskfile")
	}
	if !contains(contentStr, `[ -f "file.txt" ]`) {
		t.Error("expected if condition in serialized Taskfile")
	}
	if !contains(contentStr, "watch") {
		t.Error("expected watch flag in serialized Taskfile")
	}
	if !contains(contentStr, "failfast") {
		t.Error("expected failfast flag in serialized Taskfile")
	}
}

func TestWriteTaskfile_WithOutputConfig(t *testing.T) {
	tmpDir := t.TempDir()
	targetPath := filepath.Join(tmpDir, "Taskfile.yml")

	tf := &ast.Taskfile{
		Version: ast.V3,
		Output: ast.Output{
			Name: "group",
			Group: ast.OutputGroup{
				Begin:     "=== Begin ===",
				End:       "=== End ===",
				ErrorOnly: true,
			},
		},
		Tasks: ast.NewTasks(),
	}

	err := WriteTaskfile(tmpDir, tf, "Taskfile.yml", ImportOptions{})
	if err != nil {
		t.Fatalf("failed to write Taskfile: %v", err)
	}

	content, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("failed to read Taskfile: %v", err)
	}

	contentStr := string(content)
	t.Logf("Written content:\n%s", contentStr)

	if !contains(contentStr, "group") {
		t.Error("expected output group in serialized Taskfile")
	}
	if !contains(contentStr, "=== Begin ===") {
		t.Error("expected output group begin in serialized Taskfile")
	}
	if !contains(contentStr, "=== End ===") {
		t.Error("expected output group end in serialized Taskfile")
	}
	if !contains(contentStr, "error_only") {
		t.Error("expected output group error_only in serialized Taskfile")
	}
}

func TestImporter_MergeStrategy_Merge_Detailed(t *testing.T) {
	existing := &ast.Taskfile{
		Version: ast.V3,
		Tasks:   ast.NewTasks(),
	}
	existing.Tasks.Set("merged-task", &ast.Task{
		Task: "merged-task",
		Desc: "Existing description",
		Cmds: []*ast.Cmd{{Cmd: "echo existing"}},
		Deps: []*ast.Dep{{Task: "dep1"}},
	})

	imported := &ast.Taskfile{
		Version: ast.V3,
		Tasks:   ast.NewTasks(),
	}
	imported.Tasks.Set("merged-task", &ast.Task{
		Task:    "merged-task",
		Summary: "Imported summary",
		Cmds:    []*ast.Cmd{{Cmd: "echo imported"}},
		Deps:    []*ast.Dep{{Task: "dep2"}},
	})
	imported.Tasks.Set("new-task", &ast.Task{
		Task: "new-task",
		Cmds: []*ast.Cmd{{Cmd: "echo new"}},
	})

	imp := NewImporter("")

	merged, result, err := imp.Merge(existing, imported, ImportOptions{
		Strategy: StrategyMerge,
	})

	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	if len(result.MergedTasks) != 1 {
		t.Errorf("expected 1 merged task, got %d", len(result.MergedTasks))
	}
	if len(result.ImportedTasks) != 1 {
		t.Errorf("expected 1 imported task, got %d", len(result.ImportedTasks))
	}

	mergedTask, exists := merged.Tasks.Get("merged-task")
	if !exists {
		t.Fatal("expected 'merged-task' to exist")
	}

	if mergedTask.Desc != "Existing description" {
		t.Errorf("expected existing description to be preserved, got '%s'", mergedTask.Desc)
	}
	if mergedTask.Summary != "Imported summary" {
		t.Errorf("expected imported summary, got '%s'", mergedTask.Summary)
	}

	if len(mergedTask.Cmds) != 2 {
		t.Errorf("expected 2 commands, got %d", len(mergedTask.Cmds))
	}

	if len(mergedTask.Deps) != 2 {
		t.Errorf("expected 2 deps, got %d", len(mergedTask.Deps))
	}

	if _, exists := merged.Tasks.Get("new-task"); !exists {
		t.Error("expected 'new-task' to exist")
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (len(substr) == 0 || indexOf(s, substr) >= 0)
}

func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}
