package importer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-task/task/v3/errors"
	"github.com/go-task/task/v3/taskfile/ast"
)

func TestParseStrategy(t *testing.T) {
	tests := []struct {
		name        string
		strategy    string
		expected    ImportStrategy
		expectError bool
	}{
		{
			name:        "valid skip strategy",
			strategy:    "skip",
			expected:    StrategySkip,
			expectError: false,
		},
		{
			name:        "valid replace strategy",
			strategy:    "replace",
			expected:    StrategyReplace,
			expectError: false,
		},
		{
			name:        "valid merge strategy",
			strategy:    "merge",
			expected:    StrategyMerge,
			expectError: false,
		},
		{
			name:        "invalid strategy",
			strategy:    "invalid",
			expected:    "",
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ParseStrategy(tt.strategy)
			if tt.expectError {
				if err == nil {
					t.Errorf("expected error for strategy '%s', got nil", tt.strategy)
				}
				if _, ok := err.(*errors.ImportInvalidStrategyError); !ok {
					t.Errorf("expected ImportInvalidStrategyError, got %T", err)
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error for strategy '%s': %v", tt.strategy, err)
				}
				if result != tt.expected {
					t.Errorf("expected strategy '%s', got '%s'", tt.expected, result)
				}
			}
		})
	}
}

func TestIsValidStrategy(t *testing.T) {
	tests := []struct {
		name     string
		strategy ImportStrategy
		expected bool
	}{
		{
			name:     "valid skip",
			strategy: StrategySkip,
			expected: true,
		},
		{
			name:     "valid replace",
			strategy: StrategyReplace,
			expected: true,
		},
		{
			name:     "valid merge",
			strategy: StrategyMerge,
			expected: true,
		},
		{
			name:     "invalid empty",
			strategy: "",
			expected: false,
		},
		{
			name:     "invalid other",
			strategy: "other",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsValidStrategy(tt.strategy)
			if result != tt.expected {
				t.Errorf("expected IsValidStrategy('%s') = %v, got %v", tt.strategy, tt.expected, result)
			}
		})
	}
}

func TestMergeTasks(t *testing.T) {
	existing := &ast.Task{
		Task: "test",
		Desc: "Existing description",
		Cmds: []*ast.Cmd{
			{Cmd: "echo existing"},
		},
		Vars: ast.NewVars(),
	}
	existing.Vars.Set("EXISTING_VAR", ast.Var{Value: "existing"})

	imported := &ast.Task{
		Task:    "test",
		Desc:    "Imported description",
		Summary: "Imported summary",
		Cmds: []*ast.Cmd{
			{Cmd: "echo imported"},
		},
		Vars: ast.NewVars(),
	}
	imported.Vars.Set("IMPORTED_VAR", ast.Var{Value: "imported"})

	merged := MergeTasks(existing, imported)

	if merged.Task != "test" {
		t.Errorf("expected task name 'test', got '%s'", merged.Task)
	}

	if merged.Desc != "Existing description" {
		t.Errorf("expected existing description, got '%s'", merged.Desc)
	}

	if merged.Summary != "Imported summary" {
		t.Errorf("expected imported summary, got '%s'", merged.Summary)
	}

	if len(merged.Cmds) != 2 {
		t.Errorf("expected 2 commands, got %d", len(merged.Cmds))
	}

	if _, exists := merged.Vars.Get("EXISTING_VAR"); !exists {
		t.Error("expected EXISTING_VAR to exist in merged task")
	}

	if _, exists := merged.Vars.Get("IMPORTED_VAR"); !exists {
		t.Error("expected IMPORTED_VAR to exist in merged task")
	}
}

func TestImportResult_HasChanges(t *testing.T) {
	tests := []struct {
		name     string
		result   *ImportResult
		expected bool
	}{
		{
			name: "no changes",
			result: &ImportResult{
				ImportedTasks: []string{},
				SkippedTasks:  []string{},
				ReplacedTasks: []string{},
				MergedTasks:   []string{},
			},
			expected: false,
		},
		{
			name: "has imported tasks",
			result: &ImportResult{
				ImportedTasks: []string{"new-task"},
			},
			expected: true,
		},
		{
			name: "has replaced tasks",
			result: &ImportResult{
				ReplacedTasks: []string{"existing-task"},
			},
			expected: true,
		},
		{
			name: "has merged tasks",
			result: &ImportResult{
				MergedTasks: []string{"existing-task"},
			},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.result.HasChanges()
			if result != tt.expected {
				t.Errorf("expected HasChanges() = %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestImporter_ParseImportFile_FileNotFound(t *testing.T) {
	tmpDir := t.TempDir()
	imp := NewImporter(tmpDir)

	ctx := context.Background()
	_, err := imp.ParseImportFile(ctx, "nonexistent.yml")

	if err == nil {
		t.Error("expected error for nonexistent file, got nil")
	}

	if _, ok := err.(*errors.ImportFileNotFoundError); !ok {
		t.Errorf("expected ImportFileNotFoundError, got %T", err)
	}
}

func TestImporter_ParseImportFile_InvalidFile(t *testing.T) {
	tmpDir := t.TempDir()
	invalidFile := filepath.Join(tmpDir, "invalid.yml")

	err := os.WriteFile(invalidFile, []byte("invalid: yaml: [content"), 0o644)
	if err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	imp := NewImporter(tmpDir)

	ctx := context.Background()
	_, err = imp.ParseImportFile(ctx, "invalid.yml")

	if err == nil {
		t.Error("expected error for invalid YAML, got nil")
	}

	if _, ok := err.(*errors.ImportParseFailedError); !ok {
		t.Errorf("expected ImportParseFailedError, got %T", err)
	}
}

func TestImporter_ParseImportFile_MissingVersion(t *testing.T) {
	tmpDir := t.TempDir()
	noVersionFile := filepath.Join(tmpDir, "noversion.yml")

	content := `tasks:
  test:
    cmds:
      - echo hello
`

	err := os.WriteFile(noVersionFile, []byte(content), 0o644)
	if err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	imp := NewImporter(tmpDir)

	ctx := context.Background()
	_, err = imp.ParseImportFile(ctx, "noversion.yml")

	if err == nil {
		t.Error("expected error for missing version, got nil")
	}

	if _, ok := err.(*errors.ImportFileInvalidError); !ok {
		t.Errorf("expected ImportFileInvalidError, got %T", err)
	}
}

func TestImporter_ParseImportFile_Success(t *testing.T) {
	tmpDir := t.TempDir()
	validFile := filepath.Join(tmpDir, "valid.yml")

	content := `version: '3'
tasks:
  test:
    desc: Test task
    cmds:
      - echo hello
`

	err := os.WriteFile(validFile, []byte(content), 0o644)
	if err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	imp := NewImporter(tmpDir)

	ctx := context.Background()
	tf, err := imp.ParseImportFile(ctx, "valid.yml")

	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	if tf == nil {
		t.Error("expected Taskfile, got nil")
	}

	if tf.Tasks.Len() != 1 {
		t.Errorf("expected 1 task, got %d", tf.Tasks.Len())
	}

	task, exists := tf.Tasks.Get("test")
	if !exists {
		t.Error("expected 'test' task to exist")
	}

	if task.Desc != "Test task" {
		t.Errorf("expected description 'Test task', got '%s'", task.Desc)
	}
}

func TestImporter_Precheck(t *testing.T) {
	existing := &ast.Taskfile{
		Version: ast.V3,
		Tasks:   ast.NewTasks(),
	}
	existing.Tasks.Set("existing-task", &ast.Task{
		Task: "existing-task",
		Cmds: []*ast.Cmd{{Cmd: "echo existing"}},
	})

	imported := &ast.Taskfile{
		Version: ast.V3,
		Tasks:   ast.NewTasks(),
	}
	imported.Tasks.Set("new-task", &ast.Task{
		Task: "new-task",
		Cmds: []*ast.Cmd{{Cmd: "echo new"}},
	})
	imported.Tasks.Set("existing-task", &ast.Task{
		Task: "existing-task",
		Cmds: []*ast.Cmd{{Cmd: "echo imported"}},
	})

	imp := NewImporter("")

	tests := []struct {
		name             string
		strategy         ImportStrategy
		expectedImported int
		expectedSkipped  int
		expectedReplaced int
		expectedMerged   int
	}{
		{
			name:             "skip strategy",
			strategy:         StrategySkip,
			expectedImported: 1,
			expectedSkipped:  1,
			expectedReplaced: 0,
			expectedMerged:   0,
		},
		{
			name:             "replace strategy",
			strategy:         StrategyReplace,
			expectedImported: 1,
			expectedSkipped:  0,
			expectedReplaced: 1,
			expectedMerged:   0,
		},
		{
			name:             "merge strategy",
			strategy:         StrategyMerge,
			expectedImported: 1,
			expectedSkipped:  0,
			expectedReplaced: 0,
			expectedMerged:   1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := imp.Precheck(existing, imported, ImportOptions{
				Strategy: tt.strategy,
			})

			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}

			if len(result.ImportedTasks) != tt.expectedImported {
				t.Errorf("expected %d imported tasks, got %d", tt.expectedImported, len(result.ImportedTasks))
			}

			if len(result.SkippedTasks) != tt.expectedSkipped {
				t.Errorf("expected %d skipped tasks, got %d", tt.expectedSkipped, len(result.SkippedTasks))
			}

			if len(result.ReplacedTasks) != tt.expectedReplaced {
				t.Errorf("expected %d replaced tasks, got %d", tt.expectedReplaced, len(result.ReplacedTasks))
			}

			if len(result.MergedTasks) != tt.expectedMerged {
				t.Errorf("expected %d merged tasks, got %d", tt.expectedMerged, len(result.MergedTasks))
			}
		})
	}
}

func TestImporter_Merge(t *testing.T) {
	tmpDir := t.TempDir()

	importFile := filepath.Join(tmpDir, "import.yml")
	importContent := `version: '3'
tasks:
  imported-task:
    cmds:
      - echo imported
`
	err := os.WriteFile(importFile, []byte(importContent), 0o644)
	if err != nil {
		t.Fatalf("failed to create import file: %v", err)
	}

	targetFile := filepath.Join(tmpDir, "Taskfile.yml")
	targetContent := `version: '3'
tasks:
  existing-task:
    cmds:
      - echo existing
`
	err = os.WriteFile(targetFile, []byte(targetContent), 0o644)
	if err != nil {
		t.Fatalf("failed to create target file: %v", err)
	}

	imp := NewImporter(tmpDir)

	ctx := context.Background()
	imported, err := imp.ParseImportFile(ctx, "import.yml")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	existing, err := imp.ReadExistingTaskfile("Taskfile.yml")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	merged, result, err := imp.Merge(existing, imported, ImportOptions{
		Strategy: StrategyMerge,
	})

	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	if len(result.ImportedTasks) != 1 {
		t.Errorf("expected 1 imported task, got %d", len(result.ImportedTasks))
	}

	if merged.Tasks.Len() != 2 {
		t.Errorf("expected 2 tasks in merged Taskfile, got %d", merged.Tasks.Len())
	}

	if _, exists := merged.Tasks.Get("existing-task"); !exists {
		t.Error("expected 'existing-task' to exist in merged Taskfile")
	}

	if _, exists := merged.Tasks.Get("imported-task"); !exists {
		t.Error("expected 'imported-task' to exist in merged Taskfile")
	}
}

func TestImporter_Merge_StrategySkip(t *testing.T) {
	existing := &ast.Taskfile{
		Version: ast.V3,
		Tasks:   ast.NewTasks(),
	}
	existing.Tasks.Set("conflict-task", &ast.Task{
		Task: "conflict-task",
		Desc: "Original conflict task",
		Cmds: []*ast.Cmd{{Cmd: "echo original"}},
	})

	imported := &ast.Taskfile{
		Version: ast.V3,
		Tasks:   ast.NewTasks(),
	}
	imported.Tasks.Set("conflict-task", &ast.Task{
		Task: "conflict-task",
		Desc: "Imported conflict task",
		Cmds: []*ast.Cmd{{Cmd: "echo imported"}},
	})
	imported.Tasks.Set("new-task", &ast.Task{
		Task: "new-task",
		Cmds: []*ast.Cmd{{Cmd: "echo new"}},
	})

	imp := NewImporter("")

	merged, result, err := imp.Merge(existing, imported, ImportOptions{
		Strategy: StrategySkip,
	})

	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	if len(result.SkippedTasks) != 1 {
		t.Errorf("expected 1 skipped task, got %d", len(result.SkippedTasks))
	}

	if len(result.ImportedTasks) != 1 {
		t.Errorf("expected 1 imported task, got %d", len(result.ImportedTasks))
	}

	conflictTask, exists := merged.Tasks.Get("conflict-task")
	if !exists {
		t.Fatal("expected 'conflict-task' to exist")
	}
	if conflictTask.Desc != "Original conflict task" {
		t.Error("expected original description to be preserved with skip strategy")
	}
}

func TestImporter_Merge_StrategyReplace(t *testing.T) {
	existing := &ast.Taskfile{
		Version: ast.V3,
		Tasks:   ast.NewTasks(),
	}
	existing.Tasks.Set("conflict-task", &ast.Task{
		Task: "conflict-task",
		Desc: "Original conflict task",
		Cmds: []*ast.Cmd{{Cmd: "echo original"}},
	})

	imported := &ast.Taskfile{
		Version: ast.V3,
		Tasks:   ast.NewTasks(),
	}
	imported.Tasks.Set("conflict-task", &ast.Task{
		Task: "conflict-task",
		Desc: "Imported conflict task",
		Cmds: []*ast.Cmd{{Cmd: "echo imported"}},
	})

	imp := NewImporter("")

	merged, result, err := imp.Merge(existing, imported, ImportOptions{
		Strategy: StrategyReplace,
	})

	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	if len(result.ReplacedTasks) != 1 {
		t.Errorf("expected 1 replaced task, got %d", len(result.ReplacedTasks))
	}

	conflictTask, exists := merged.Tasks.Get("conflict-task")
	if !exists {
		t.Fatal("expected 'conflict-task' to exist")
	}
	if conflictTask.Desc != "Imported conflict task" {
		t.Error("expected imported description with replace strategy")
	}
}
