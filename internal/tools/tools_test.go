package tools_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Devn913/aicli/internal/tools"
	"github.com/Devn913/aicli/pkg/types"
)

func TestReadFile(t *testing.T) {
	reg := tools.New()
	dir := t.TempDir()
	path := filepath.Join(dir, "hello.txt")
	os.WriteFile(path, []byte("line1\nline2\nline3\n"), 0o644)

	result := reg.Execute(context.Background(), types.ToolCall{
		ID:   "1",
		Type: "function",
		Function: types.ToolCallFunction{
			Name:      "read_file",
			Arguments: `{"path": "` + path + `"}`,
		},
	})

	if result.IsError {
		t.Fatalf("unexpected error: %s", result.Content)
	}
	if !strings.Contains(result.Content, "line1") {
		t.Errorf("expected content to contain 'line1', got: %s", result.Content)
	}
}

func TestWriteFile(t *testing.T) {
	reg := tools.New()
	dir := t.TempDir()
	path := filepath.Join(dir, "output.txt")

	result := reg.Execute(context.Background(), types.ToolCall{
		ID:   "2",
		Type: "function",
		Function: types.ToolCallFunction{
			Name:      "write_file",
			Arguments: `{"path": "` + path + `", "content": "written by tool\n"}`,
		},
	})

	if result.IsError {
		t.Fatalf("unexpected error: %s", result.Content)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "written by tool\n" {
		t.Errorf("unexpected file content: %q", got)
	}
}

func TestListDirectory(t *testing.T) {
	reg := tools.New()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.go"), []byte(""), 0o644)
	os.WriteFile(filepath.Join(dir, "b.go"), []byte(""), 0o644)

	result := reg.Execute(context.Background(), types.ToolCall{
		ID:   "3",
		Type: "function",
		Function: types.ToolCallFunction{
			Name:      "list_directory",
			Arguments: `{"path": "` + dir + `"}`,
		},
	})

	if result.IsError {
		t.Fatalf("unexpected error: %s", result.Content)
	}
	if !strings.Contains(result.Content, "a.go") {
		t.Errorf("expected a.go in listing, got: %s", result.Content)
	}
}

func TestRunCommand(t *testing.T) {
	reg := tools.New()

	result := reg.Execute(context.Background(), types.ToolCall{
		ID:   "4",
		Type: "function",
		Function: types.ToolCallFunction{
			Name:      "run_command",
			Arguments: `{"command": "echo hello world"}`,
		},
	})

	if result.IsError {
		t.Fatalf("unexpected error: %s", result.Content)
	}
	if !strings.Contains(result.Content, "hello world") {
		t.Errorf("expected 'hello world' in output, got: %s", result.Content)
	}
}

func TestUnknownTool(t *testing.T) {
	reg := tools.New()
	result := reg.Execute(context.Background(), types.ToolCall{
		ID:   "5",
		Type: "function",
		Function: types.ToolCallFunction{
			Name:      "nonexistent_tool",
			Arguments: `{}`,
		},
	})
	if !result.IsError {
		t.Error("expected error for unknown tool")
	}
}
