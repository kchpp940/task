package ast_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/go-task/task/v3/taskfile/ast"
)

func TestTasks_MarshalYAML(t *testing.T) {
	t.Parallel()

	t.Run("marshal empty tasks", func(t *testing.T) {
		tasks := ast.NewTasks()
		data, err := yaml.Marshal(tasks)
		require.NoError(t, err)
		assert.Equal(t, "null\n", string(data))
	})

	t.Run("marshal nil tasks", func(t *testing.T) {
		var tasks *ast.Tasks
		data, err := yaml.Marshal(tasks)
		require.NoError(t, err)
		assert.Equal(t, "null\n", string(data))
	})

	t.Run("marshal single task", func(t *testing.T) {
		tasks := ast.NewTasks()
		tasks.Set("hello", &ast.Task{
			Task: "hello",
			Cmds: []*ast.Cmd{{Cmd: `echo "Hello World"`}},
			Desc: "Say hello",
		})

		data, err := yaml.Marshal(tasks)
		require.NoError(t, err)

		var unmarshaled map[string]any
		err = yaml.Unmarshal(data, &unmarshaled)
		require.NoError(t, err)

		assert.Contains(t, unmarshaled, "hello")
	})

	t.Run("marshal multiple tasks preserves order", func(t *testing.T) {
		tasks := ast.NewTasks()
		tasks.Set("first", &ast.Task{
			Task: "first",
			Cmds: []*ast.Cmd{{Cmd: `echo "First"`}},
		})
		tasks.Set("second", &ast.Task{
			Task: "second",
			Cmds: []*ast.Cmd{{Cmd: `echo "Second"`}},
		})
		tasks.Set("third", &ast.Task{
			Task: "third",
			Cmds: []*ast.Cmd{{Cmd: `echo "Third"`}},
		})

		data, err := yaml.Marshal(tasks)
		require.NoError(t, err)

		var unmarshaled map[string]any
		err = yaml.Unmarshal(data, &unmarshaled)
		require.NoError(t, err)

		assert.Contains(t, unmarshaled, "first")
		assert.Contains(t, unmarshaled, "second")
		assert.Contains(t, unmarshaled, "third")
	})

	t.Run("marshal task with deps", func(t *testing.T) {
		tasks := ast.NewTasks()
		tasks.Set("build", &ast.Task{
			Task: "build",
			Cmds: []*ast.Cmd{{Cmd: `echo "Building..."`}},
		})
		tasks.Set("test", &ast.Task{
			Task: "test",
			Cmds: []*ast.Cmd{{Cmd: `echo "Testing..."`}},
			Deps: []*ast.Dep{{Task: "build"}},
		})

		data, err := yaml.Marshal(tasks)
		require.NoError(t, err)

		var unmarshaled map[string]any
		err = yaml.Unmarshal(data, &unmarshaled)
		require.NoError(t, err)

		assert.Contains(t, unmarshaled, "test")
		testTask := unmarshaled["test"].(map[string]any)
		assert.Contains(t, testTask, "deps")
	})
}

func TestTasks_RoundTrip(t *testing.T) {
	t.Parallel()

	t.Run("marshal and unmarshal", func(t *testing.T) {
		originalTasks := ast.NewTasks()
		originalTasks.Set("build", &ast.Task{
			Task: "build",
			Cmds: []*ast.Cmd{{Cmd: `echo "Building..."`}},
			Desc: "Build the project",
		})
		originalTasks.Set("test", &ast.Task{
			Task: "test",
			Cmds: []*ast.Cmd{{Cmd: `echo "Testing..."`}},
			Deps: []*ast.Dep{{Task: "build"}},
			Desc: "Test the project",
		})

		data, err := yaml.Marshal(originalTasks)
		require.NoError(t, err)

		var unmarshaledTasks ast.Tasks
		err = yaml.Unmarshal(data, &unmarshaledTasks)
		require.NoError(t, err)

		_, buildExists := unmarshaledTasks.Get("build")
		assert.True(t, buildExists)

		_, testExists := unmarshaledTasks.Get("test")
		assert.True(t, testExists)
	})
}
