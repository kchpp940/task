package importer_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-task/task/v3/importer"
	"github.com/go-task/task/v3/taskfile/ast"
)

func createTestFile(t *testing.T, name, content string) string {
	t.Helper()
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, name)
	err := os.WriteFile(filePath, []byte(content), 0644)
	require.NoError(t, err)
	return filePath
}

func TestImportTasks_Success(t *testing.T) {
	t.Run("import from YAML file", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  build:
    cmds:
      - echo "Building..."
    desc: Build the project
  test:
    cmds:
      - echo "Testing..."
    deps:
      - build
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.True(t, result.Success)
		assert.Len(t, result.NewTasks, 2)
		assert.Contains(t, result.NewTasks, "build")
		assert.Contains(t, result.NewTasks, "test")
		assert.Len(t, result.Errors, 0)
	})

	t.Run("import from JSON file", func(t *testing.T) {
		jsonContent := `{
  "version": "3",
  "tasks": {
    "build": {
      "cmds": ["echo \"Building...\""],
      "desc": "Build the project"
    },
    "test": {
      "cmds": ["echo \"Testing...\""],
      "deps": ["build"]
    }
  }
}`
		filePath := createTestFile(t, "tasks.json", jsonContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatJSON,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.True(t, result.Success)
		assert.Len(t, result.NewTasks, 2)
		assert.Contains(t, result.NewTasks, "build")
		assert.Contains(t, result.NewTasks, "test")
	})

	t.Run("auto detect format", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  hello:
    cmds:
      - echo "Hello"
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatAuto,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.True(t, result.Success)
		assert.Len(t, result.NewTasks, 1)
		assert.Contains(t, result.NewTasks, "hello")
	})
}

func TestImportTasks_MissingField(t *testing.T) {
	t.Run("task with missing commands and deps", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  empty:
    desc: This task has no commands or dependencies
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.False(t, result.Success)
		assert.Len(t, result.Errors, 1)
		assert.Equal(t, importer.ImportErrorValidation, result.Errors[0].Code)
		assert.Contains(t, result.Errors[0].Message, "no commands")
	})

	t.Run("dependency with missing task name", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  test:
    cmds:
      - echo "Testing"
    deps:
      - ""
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.False(t, result.Success)
		assert.Len(t, result.Errors, 1)
		assert.Equal(t, importer.ImportErrorValidation, result.Errors[0].Code)
	})
}

func TestImportTasks_CycleDependency(t *testing.T) {
	t.Run("direct cycle", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  a:
    cmds:
      - echo "A"
    deps:
      - b
  b:
    cmds:
      - echo "B"
    deps:
      - a
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.False(t, result.Success)
		assert.NotNil(t, result.Precheck)
		assert.True(t, result.Precheck.Dependencies.HasCycle)
	})

	t.Run("indirect cycle", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  a:
    cmds:
      - echo "A"
    deps:
      - b
  b:
    cmds:
      - echo "B"
    deps:
      - c
  c:
    cmds:
      - echo "C"
    deps:
      - a
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.False(t, result.Success)
		assert.NotNil(t, result.Precheck)
		assert.True(t, result.Precheck.Dependencies.HasCycle)
	})
}

func TestImportTasks_MissingDependency(t *testing.T) {
	t.Run("missing external dependency", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  test:
    cmds:
      - echo "Testing"
    deps:
      - build
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.False(t, result.Success)
		assert.Len(t, result.Errors, 1)
		assert.Equal(t, importer.ImportErrorDependency, result.Errors[0].Code)
		assert.Contains(t, result.Errors[0].Message, "build")
	})

	t.Run("missing dependency in command", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  test:
    cmds:
      - task: build
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.False(t, result.Success)
		assert.Len(t, result.Errors, 1)
		assert.Equal(t, importer.ImportErrorDependency, result.Errors[0].Code)
	})
}

func TestImportTasks_CommandNotFound(t *testing.T) {
	t.Run("non-existent command", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  test:
    cmds:
      - nonexistent_command_xyz123 arg1 arg2
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.False(t, result.Success)
		assert.Len(t, result.Errors, 1)
		assert.Equal(t, importer.ImportErrorCommand, result.Errors[0].Code)
	})

	t.Run("builtin shell commands should pass", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  test:
    cmds:
      - echo "Hello"
      - cd /tmp
      - export FOO=bar
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.True(t, result.Success)
	})
}

func TestImportTasks_EnvVarMissing(t *testing.T) {
	t.Run("referenced env var not set", func(t *testing.T) {
		originalEnv := os.Getenv("NONEXISTENT_ENV_VAR_XYZ")
		defer os.Setenv("NONEXISTENT_ENV_VAR_XYZ", originalEnv)
		os.Unsetenv("NONEXISTENT_ENV_VAR_XYZ")

		yamlContent := `version: '3'
tasks:
  test:
    cmds:
      - echo ${NONEXISTENT_ENV_VAR_XYZ}
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.False(t, result.Success)
		assert.Len(t, result.Errors, 1)
		assert.Equal(t, importer.ImportErrorEnvVar, result.Errors[0].Code)
	})

	t.Run("env var defined in task vars should pass", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  test:
    cmds:
      - echo ${MY_VAR}
    vars:
      MY_VAR: "hello"
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.True(t, result.Success)
	})
}

func TestImportTasks_WorkingDirNotFound(t *testing.T) {
	t.Run("non-existent working directory", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  test:
    cmds:
      - echo "Hello"
    dir: /nonexistent/directory/path/xyz123
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.False(t, result.Success)
		assert.Len(t, result.Errors, 1)
		assert.Equal(t, importer.ImportErrorWorkingDir, result.Errors[0].Code)
	})

	t.Run("existing working directory should pass", func(t *testing.T) {
		tmpDir := t.TempDir()
		yamlContent := fmt.Sprintf(`version: '3'
tasks:
  test:
    cmds:
      - echo "Hello"
    dir: %s
`, tmpDir)
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.True(t, result.Success)
	})
}

func TestImportTasks_MergePolicy(t *testing.T) {
	t.Run("skip existing task", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  existing:
    cmds:
      - echo "New"
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		existingTasks.Set("existing", &ast.Task{
			Task: "existing",
			Cmds: []*ast.Cmd{{Cmd: "echo \"Original\""}},
		})

		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.True(t, result.Success)
		assert.Len(t, result.Warnings, 1)
		assert.Len(t, result.Updated, 0)
		assert.Len(t, result.NewTasks, 0)
	})

	t.Run("replace existing task", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  existing:
    cmds:
      - echo "New"
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		existingTasks.Set("existing", &ast.Task{
			Task: "existing",
			Cmds: []*ast.Cmd{{Cmd: "echo \"Original\""}},
		})

		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicyReplace,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.True(t, result.Success)
		assert.Len(t, result.Updated, 1)
		assert.Contains(t, result.Updated, "existing")
	})

	t.Run("merge existing task", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  existing:
    desc: "New description"
    cmds:
      - echo "New command"
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		existingTasks.Set("existing", &ast.Task{
			Task: "existing",
			Desc: "Original description",
			Cmds: []*ast.Cmd{{Cmd: "echo \"Original\""}},
		})

		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicyMerge,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.True(t, result.Success)
		assert.Len(t, result.Updated, 1)
		assert.Contains(t, result.Updated, "existing")
	})
}

func TestImportTasks_DryRun(t *testing.T) {
	t.Run("dry run should not modify existing tasks", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  newtask:
    cmds:
      - echo "Hello"
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      true,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.True(t, result.Success)

		_, exists := existingTasks.Get("newtask")
		assert.False(t, exists, "task should not be added in dry run mode")
	})
}

func TestImportTasks_InvalidFile(t *testing.T) {
	t.Run("file not found", func(t *testing.T) {
		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    "/nonexistent/path/tasks.yaml",
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		assert.Error(t, err)
		assert.Nil(t, result)
	})

	t.Run("invalid YAML", func(t *testing.T) {
		invalidContent := `version: '3'
tasks:
  invalid:
    cmds:
      - [invalid yaml
`
		filePath := createTestFile(t, "tasks.yaml", invalidContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		assert.Error(t, err)
		assert.Nil(t, result)
	})

	t.Run("invalid JSON", func(t *testing.T) {
		invalidContent := `{
  "version": "3",
  "tasks": {
    "invalid": {
      "cmds": ["echo"]
    }
  `
		filePath := createTestFile(t, "tasks.json", invalidContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatJSON,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		assert.Error(t, err)
		assert.Nil(t, result)
	})
}

func TestImportTasks_ExistingTasksModification(t *testing.T) {
	t.Run("new task should be added to existing tasks", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  newtask:
    cmds:
      - echo "New Task"
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		existingTasks.Set("existing", &ast.Task{
			Task: "existing",
			Cmds: []*ast.Cmd{{Cmd: `echo "Existing"`}},
		})

		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.True(t, result.Success)

		_, existingExists := existingTasks.Get("existing")
		assert.True(t, existingExists, "existing task should still exist")

		_, newExists := existingTasks.Get("newtask")
		assert.True(t, newExists, "new task should be added")
	})

	t.Run("skip policy should not modify existing task", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  existing:
    cmds:
      - echo "New Version"
    desc: New description
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		existingTasks.Set("existing", &ast.Task{
			Task: "existing",
			Cmds: []*ast.Cmd{{Cmd: `echo "Original"`}},
			Desc: "Original description",
		})

		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.True(t, result.Success)
		assert.Len(t, result.Warnings, 1)

		task, _ := existingTasks.Get("existing")
		assert.Equal(t, `echo "Original"`, task.Cmds[0].Cmd)
		assert.Equal(t, "Original description", task.Desc)
	})

	t.Run("replace policy should replace existing task", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  existing:
    cmds:
      - echo "New Version"
    desc: New description
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		existingTasks.Set("existing", &ast.Task{
			Task: "existing",
			Cmds: []*ast.Cmd{{Cmd: `echo "Original"`}},
			Desc: "Original description",
		})

		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicyReplace,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.True(t, result.Success)
		assert.Len(t, result.Updated, 1)

		task, _ := existingTasks.Get("existing")
		assert.Equal(t, `echo "New Version"`, task.Cmds[0].Cmd)
		assert.Equal(t, "New description", task.Desc)
	})

	t.Run("merge policy should merge existing task", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  existing:
    cmds:
      - echo "New Command"
    desc: New description
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		existingTasks.Set("existing", &ast.Task{
			Task:   "existing",
			Cmds:   []*ast.Cmd{{Cmd: `echo "Original"`}},
			Desc:   "Original description",
			Method: "checksum",
		})

		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicyMerge,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.True(t, result.Success)
		assert.Len(t, result.Updated, 1)

		task, _ := existingTasks.Get("existing")
		assert.Equal(t, `echo "New Command"`, task.Cmds[0].Cmd)
		assert.Equal(t, "New description", task.Desc)
		assert.Equal(t, "checksum", task.Method)
	})
}

func TestImportTasks_PrecheckFailureDoesNotModify(t *testing.T) {
	t.Run("precheck failure should not modify existing tasks", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  newtask:
    cmds:
      - nonexistent_command_xyz123
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		existingTasks.Set("existing", &ast.Task{
			Task: "existing",
			Cmds: []*ast.Cmd{{Cmd: `echo "Existing"`}},
		})

		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.False(t, result.Success)

		_, existingExists := existingTasks.Get("existing")
		assert.True(t, existingExists, "existing task should still exist")

		_, newExists := existingTasks.Get("newtask")
		assert.False(t, newExists, "new task should not be added when precheck fails")
	})

	t.Run("cycle detection should not modify existing tasks", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  a:
    cmds:
      - echo "A"
    deps:
      - b
  b:
    cmds:
      - echo "B"
    deps:
      - a
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		existingTasks.Set("existing", &ast.Task{
			Task: "existing",
			Cmds: []*ast.Cmd{{Cmd: `echo "Existing"`}},
		})

		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.False(t, result.Success)

		_, existingExists := existingTasks.Get("existing")
		assert.True(t, existingExists, "existing task should still exist")

		_, aExists := existingTasks.Get("a")
		assert.False(t, aExists, "task 'a' should not be added when cycle detected")

		_, bExists := existingTasks.Get("b")
		assert.False(t, bExists, "task 'b' should not be added when cycle detected")
	})
}

func TestImportTasks_ResultStructure(t *testing.T) {
	t.Run("result should contain correct new tasks", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  task1:
    cmds:
      - echo "Task 1"
  task2:
    cmds:
      - echo "Task 2"
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.True(t, result.Success)
		assert.Len(t, result.NewTasks, 2)
		assert.Contains(t, result.NewTasks, "task1")
		assert.Contains(t, result.NewTasks, "task2")
		assert.Len(t, result.Updated, 0)
		assert.Len(t, result.Errors, 0)
	})

	t.Run("result should contain precheck info", func(t *testing.T) {
		yamlContent := `version: '3'
tasks:
  build:
    cmds:
      - echo "Building"
  test:
    cmds:
      - echo "Testing"
    deps:
      - build
`
		filePath := createTestFile(t, "tasks.yaml", yamlContent)

		existingTasks := ast.NewTasks()
		opts := &importer.ImportOptions{
			FilePath:    filePath,
			Format:      importer.ImportFormatYAML,
			Precheck:    true,
			DryRun:      false,
			MergePolicy: importer.MergePolicySkip,
		}

		result, err := importer.ImportTasks(existingTasks, opts)
		require.NoError(t, err)
		assert.True(t, result.Success)
		assert.NotNil(t, result.Precheck)
		assert.Equal(t, 2, result.Precheck.TotalTasks)
		assert.Equal(t, 2, result.Precheck.ValidTasks)
		assert.NotNil(t, result.Precheck.Dependencies)
		assert.False(t, result.Precheck.Dependencies.HasCycle)
	})
}
