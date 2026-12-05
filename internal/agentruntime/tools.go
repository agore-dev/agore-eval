package agentruntime

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
)

const maxReadBytes = 1 << 20

type readFileArgs struct {
	Path string `json:"path" jsonschema:"File path relative to the workspace"`
}

type readFileResult struct {
	Content string `json:"content"`
}

type writeFileArgs struct {
	Path    string `json:"path" jsonschema:"File path relative to the workspace"`
	Content string `json:"content" jsonschema:"Complete file content"`
}

type writeFileResult struct {
	Path  string `json:"path"`
	Bytes int    `json:"bytes"`
}

type listDirArgs struct {
	Path string `json:"path,omitempty" jsonschema:"Directory path relative to the workspace; defaults to the workspace root"`
}

type listDirResult struct {
	Entries []string `json:"entries"`
}

type shellArgs struct {
	Command string `json:"command" jsonschema:"Shell command to run in the workspace"`
	Timeout int    `json:"timeout_s,omitempty" jsonschema:"Timeout in seconds; defaults to 30"`
}

type shellResult struct {
	Output   string `json:"output"`
	ExitCode int    `json:"exit_code"`
}

func buildTools(ctx context.Context, in Input) ([]tool.Tool, error) {
	names := in.Agent.Driver.Tools
	if len(names) == 0 {
		names = []string{"read_file", "write_file", "list_dir"}
	}
	seen := map[string]bool{}
	out := make([]tool.Tool, 0, len(names))
	if len(names) == 1 && names[0] == "none" {
		names = nil
	}
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		var (
			t   tool.Tool
			err error
		)
		switch name {
		case "read_file":
			t, err = functiontool.New(functiontool.Config{
				Name:        "read_file",
				Description: "Read a UTF-8 file from the workspace.",
			}, readFile(in.Workspace))
		case "write_file":
			t, err = functiontool.New(functiontool.Config{
				Name:        "write_file",
				Description: "Write a file inside the workspace, creating parent directories.",
			}, writeFile(in.Workspace))
		case "list_dir":
			t, err = functiontool.New(functiontool.Config{
				Name:        "list_dir",
				Description: "List files and directories inside the workspace.",
			}, listDir(in.Workspace))
		case "shell":
			t, err = functiontool.New(functiontool.Config{
				Name:        "shell",
				Description: "Run a shell command in the workspace. Use only when the task requires it.",
			}, runShell(in.Workspace))
		default:
			return nil, fmt.Errorf("agent %q: unsupported builtin tool %q", in.Agent.Metadata.Name, name)
		}
		if err != nil {
			return nil, fmt.Errorf("create builtin tool %q: %w", name, err)
		}
		out = append(out, t)
	}
	if in.MCPURL != "" {
		mcpTools, err := buildMCPTools(ctx, in.MCPURL, in.MCPName)
		if err != nil {
			return nil, err
		}
		for _, t := range mcpTools {
			if seen[t.Name()] {
				return nil, fmt.Errorf("agent %q: builtin tool %q collides with an MCP tool", in.Agent.Metadata.Name, t.Name())
			}
			out = append(out, t)
		}
	}
	return out, nil
}

func mcpToolNames(tools []tool.Tool) map[string]bool {
	names := map[string]bool{}
	for _, t := range tools {
		if _, ok := t.(*mcpTool); ok {
			names[t.Name()] = true
		}
	}
	return names
}

func readFile(workspace string) func(agent.Context, readFileArgs) (readFileResult, error) {
	return func(_ agent.Context, in readFileArgs) (readFileResult, error) {
		path, err := workspacePath(workspace, in.Path)
		if err != nil {
			return readFileResult{}, err
		}
		info, err := os.Stat(path)
		if err != nil {
			return readFileResult{}, err
		}
		if info.IsDir() {
			return readFileResult{}, fmt.Errorf("%s is a directory", in.Path)
		}
		if info.Size() > maxReadBytes {
			return readFileResult{}, fmt.Errorf("%s exceeds %d bytes", in.Path, maxReadBytes)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return readFileResult{}, err
		}
		return readFileResult{Content: string(b)}, nil
	}
}

func writeFile(workspace string) func(agent.Context, writeFileArgs) (writeFileResult, error) {
	return func(_ agent.Context, in writeFileArgs) (writeFileResult, error) {
		path, err := workspacePath(workspace, in.Path)
		if err != nil {
			return writeFileResult{}, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return writeFileResult{}, err
		}
		if err := os.WriteFile(path, []byte(in.Content), 0o644); err != nil {
			return writeFileResult{}, err
		}
		return writeFileResult{Path: in.Path, Bytes: len(in.Content)}, nil
	}
}

func listDir(workspace string) func(agent.Context, listDirArgs) (listDirResult, error) {
	return func(_ agent.Context, in listDirArgs) (listDirResult, error) {
		path, err := workspacePath(workspace, in.Path)
		if err != nil {
			return listDirResult{}, err
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return listDirResult{}, err
		}
		out := make([]string, 0, len(entries))
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() {
				name += "/"
			}
			out = append(out, name)
		}
		return listDirResult{Entries: out}, nil
	}
}

func runShell(workspace string) func(agent.Context, shellArgs) (shellResult, error) {
	return func(ctx agent.Context, in shellArgs) (shellResult, error) {
		if strings.TrimSpace(in.Command) == "" {
			return shellResult{}, fmt.Errorf("command is required")
		}
		timeout := in.Timeout
		if timeout <= 0 {
			timeout = 30
		}
		runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
		defer cancel()

		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.CommandContext(runCtx, "cmd", "/C", in.Command)
		} else {
			cmd = exec.CommandContext(runCtx, "sh", "-c", in.Command)
		}
		cmd.Dir = workspace
		cmd.Env = shellEnv()
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		err := cmd.Run()
		code := 0
		if err != nil {
			code = -1
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			}
			if runCtx.Err() == context.DeadlineExceeded {
				code = -2
			}
		}
		return shellResult{Output: out.String(), ExitCode: code}, nil
	}
}

func workspacePath(workspace, rel string) (string, error) {
	if strings.TrimSpace(rel) == "" {
		rel = "."
	}
	clean := filepath.Clean(rel)
	if filepath.IsAbs(clean) {
		return "", fmt.Errorf("path %q must be relative to the workspace", rel)
	}
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes the workspace", rel)
	}
	full := filepath.Join(workspace, clean)
	within, err := filepath.Rel(workspace, full)
	if err != nil || within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes the workspace", rel)
	}
	return full, nil
}

func shellEnv() []string {
	keys := []string{"PATH", "HOME", "TMPDIR", "LANG", "LC_ALL"}
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		if value, ok := os.LookupEnv(key); ok {
			out = append(out, key+"="+value)
		}
	}
	return out
}

func dirOf(path string) string {
	return filepath.Dir(path)
}
