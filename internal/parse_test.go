package internal

import (
	"bytes"
	"context"
	"os"
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (sb *syncBuffer) Write(p []byte) (n int, err error) {
	sb.mu.Lock()
	defer sb.mu.Unlock()
	return sb.buf.Write(p)
}

func (sb *syncBuffer) String() string {
	sb.mu.Lock()
	defer sb.mu.Unlock()
	return sb.buf.String()
}

func (sb *syncBuffer) Reset() {
	sb.mu.Lock()
	defer sb.mu.Unlock()
	sb.buf.Reset()
}

func TestEcho(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"simple", []string{"test"}, "test\n"},
		{"empty", []string{""}, "\n"},
		{"multiple words", []string{"hello", "world"}, "hello world\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, echo(tt.args))
		})
	}
}

func TestIsBuiltin(t *testing.T) {
	tests := []struct {
		cmd  string
		want bool
	}{
		{"cd", true},
		{"pwd", true},
		{"echo", true},
		{"kill", true},
		{"ps", true},
		{"ls", false},
		{"grep", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.cmd, func(t *testing.T) {
			require.Equal(t, tt.want, isBuiltin(tt.cmd))
		})
	}
}

func TestPwd(t *testing.T) {
	var stderr bytes.Buffer
	expected, err := os.Getwd()
	require.NoError(t, err)
	require.Equal(t, expected+"\n", pwd(&stderr))
	require.Empty(t, stderr.String())
}

func TestCd(t *testing.T) {
	originalDir, err := os.Getwd()
	require.NoError(t, err)

	t.Run("cd home", func(t *testing.T) {
		t.Cleanup(func() { require.NoError(t, os.Chdir(originalDir)) })

		var stderr bytes.Buffer
		cd([]string{}, &stderr)

		homeDir, err := os.UserHomeDir()
		require.NoError(t, err)
		currentDir, err := os.Getwd()
		require.NoError(t, err)

		require.Equal(t, homeDir, currentDir)
		require.Empty(t, stderr.String())
	})

	t.Run("cd ~", func(t *testing.T) {
		t.Cleanup(func() { require.NoError(t, os.Chdir(originalDir)) })

		var stderr bytes.Buffer
		cd([]string{"~"}, &stderr)

		homeDir, err := os.UserHomeDir()
		require.NoError(t, err)
		currentDir, err := os.Getwd()
		require.NoError(t, err)

		require.Equal(t, homeDir, currentDir)
		require.Empty(t, stderr.String())
	})

	t.Run("cd /tmp", func(t *testing.T) {
		t.Cleanup(func() { require.NoError(t, os.Chdir(originalDir)) })

		var stderr bytes.Buffer
		cd([]string{"/tmp"}, &stderr)

		currentDir, err := os.Getwd()
		require.NoError(t, err)
		require.Equal(t, "/tmp", currentDir)
		require.Empty(t, stderr.String())
	})

	t.Run("cd too many args", func(t *testing.T) {
		t.Cleanup(func() { require.NoError(t, os.Chdir(originalDir)) })

		var stderr bytes.Buffer
		cd([]string{"dir1", "dir2"}, &stderr)
		require.Contains(t, stderr.String(), "too many arguments")

		currentDir, err := os.Getwd()
		require.NoError(t, err)
		require.Equal(t, originalDir, currentDir)
	})
}

func TestProcessManagement(t *testing.T) {
	pm := NewProcessManager()

	t.Run("add and delete multiple processes", func(t *testing.T) {
		processList := []Process{
			{Pid: 1, Name: "test1"},
			{Pid: 2, Name: "test2"},
			{Pid: 3, Name: "test3"},
			{Pid: 4, Name: "test4"},
			{Pid: 5, Name: "test5"},
		}

		for _, p := range processList {
			pm.add(p.Name)
		}

		require.ElementsMatch(t, processList, pm.getAll())

		for _, p := range processList {
			pm.delete(p.Pid)
		}

		require.Empty(t, pm.processes)
	})
}

func TestPs(t *testing.T) {
	pm := NewProcessManager()

	t.Run("empty ps", func(t *testing.T) {
		got := pm.ps()
		require.Contains(t, got, "PID")
		require.Contains(t, got, "CMD")
	})

	t.Run("ps with processes", func(t *testing.T) {
		pid1 := pm.add("echo")
		pid2 := pm.add("pwd")

		got := pm.ps()

		require.Contains(t, got, "echo")
		require.Contains(t, got, "pwd")

		pm.delete(pid1)
		pm.delete(pid2)
	})
}

func TestExecuteCmd(t *testing.T) {
	pm := NewProcessManager()
	ctx := context.Background()

	t.Run("echo", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		pm.execCmd(ctx, []string{"echo", "test"}, nil, &stdout, &stderr, true, false)
		require.Equal(t, "test\n", stdout.String())
		require.Empty(t, stderr.String())
	})

	t.Run("pwd", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		pm.execCmd(ctx, []string{"pwd"}, nil, &stdout, &stderr, true, false)
		require.Empty(t, stderr.String())

		expected, err := os.Getwd()
		require.NoError(t, err)
		require.Equal(t, expected+"\n", stdout.String())
	})

	t.Run("kill invalid pid", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		pm.execCmd(ctx, []string{"kill", "abc"}, nil, &stdout, &stderr, true, false)
		require.Empty(t, stdout.String())
		require.Contains(t, stderr.String(), "invalid pid")
	})

	t.Run("kill valid pid", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		pid := pm.add("test_process")

		pm.execCmd(ctx, []string{"kill", strconv.Itoa(pid)}, nil, &stdout, &stderr, true, false)
		require.Empty(t, stdout.String())
		require.Empty(t, stderr.String())

		require.NotContains(t, pm.ps(), "test_process")
	})

	t.Run("kill usage", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		pm.execCmd(ctx, []string{"kill"}, nil, &stdout, &stderr, true, false)
		require.Empty(t, stdout.String())
		require.Contains(t, stderr.String(), "usage")
	})

	t.Run("ps", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		pid := pm.add("test_process")
		pm.execCmd(ctx, []string{"ps"}, nil, &stdout, &stderr, true, false)
		require.Contains(t, stdout.String(), "test_process")
		require.Empty(t, stderr.String())
		pm.delete(pid)
	})

	t.Run("cd", func(t *testing.T) {
		originalDir, err := os.Getwd()
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, os.Chdir(originalDir)) })

		var stdout, stderr bytes.Buffer
		pm.execCmd(ctx, []string{"cd", "/tmp"}, nil, &stdout, &stderr, true, false)
		require.Empty(t, stdout.String())
		require.Empty(t, stderr.String())

		currentDir, err := os.Getwd()
		require.NoError(t, err)
		require.Equal(t, "/tmp", currentDir)
	})

	t.Run("echo multiple args", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		pm.execCmd(ctx, []string{"echo", "hello", "world", "test"}, nil, &stdout, &stderr, true, false)
		require.Equal(t, "hello world test\n", stdout.String())
		require.Empty(t, stderr.String())
	})

	t.Run("cd in pipe", func(t *testing.T) {
		originalDir, err := os.Getwd()
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, os.Chdir(originalDir)) })

		var stdout, stderr bytes.Buffer
		pm.execCmd(ctx, []string{"cd", "/"}, nil, &stdout, &stderr, true, true)
		require.Empty(t, stdout.String())
		require.Empty(t, stderr.String())

		currentDir, err := os.Getwd()
		require.NoError(t, err)
		require.Equal(t, originalDir, currentDir)
	})

	t.Run("not builtin command", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		pm.execCmd(ctx, []string{"ls", "-la"}, nil, &stdout, &stderr, false, false)
		require.NotEmpty(t, stdout.String())
		require.Empty(t, stderr.String())
	})

	t.Run("command not found", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		pm.execCmd(ctx, []string{"nonexistent_command_xyz"}, nil, &stdout, &stderr, false, false)
		require.Empty(t, stdout.String())
		require.NotEmpty(t, stderr.String())
	})
}

func TestParse(t *testing.T) {
	ctx := context.Background()
	pm := NewProcessManager()

	t.Run("simple echo", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		defer goleak.VerifyNone(t)

		pm.ParseLine(ctx, "echo hello", &stdout, &stderr)
		require.Equal(t, "hello\n", stdout.String())
		require.Empty(t, stderr.String())
	})

	t.Run("pwd", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		defer goleak.VerifyNone(t)

		pm.ParseLine(ctx, "pwd", &stdout, &stderr)
		require.Empty(t, stderr.String())

		expected, err := os.Getwd()
		require.NoError(t, err)
		require.Equal(t, expected+"\n", stdout.String())
	})

	t.Run("pipe echo to cat", func(t *testing.T) {
		var stdout, stderr syncBuffer
		defer goleak.VerifyNone(t)

		pm.ParseLine(ctx, "echo test | cat", &stdout, &stderr)
		require.Equal(t, "test\n", stdout.String())
		require.Empty(t, stderr.String())
	})

	t.Run("multiple pipe", func(t *testing.T) {
		var stdout, stderr syncBuffer
		defer goleak.VerifyNone(t)

		pm.ParseLine(ctx, "echo hello world | grep hello | cat", &stdout, &stderr)
		require.Equal(t, "hello world\n", stdout.String())
		require.Empty(t, stderr.String())
	})

	t.Run("ps shows processes", func(t *testing.T) {
		var stdout, stderr syncBuffer
		defer goleak.VerifyNone(t)

		pm.ParseLine(ctx, "sleep 1 | ps", &stdout, &stderr)
		require.Contains(t, stdout.String(), "ps")
		require.Contains(t, stdout.String(), "sleep")
	})

	t.Run("cd in pipe not affected", func(t *testing.T) {
		var stdout, stderr syncBuffer
		defer goleak.VerifyNone(t)

		originalDir, err := os.Getwd()
		require.NoError(t, err)

		pm.ParseLine(ctx, "cd / | ps", &stdout, &stderr)
		require.Empty(t, stderr.String())

		currentDir, err := os.Getwd()
		require.NoError(t, err)
		require.Equal(t, originalDir, currentDir)
	})

	t.Run("pipe syntax error", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		defer goleak.VerifyNone(t)

		pm.ParseLine(ctx, "|", &stdout, &stderr)
		require.Empty(t, stdout.String())
		require.Contains(t, stderr.String(), "syntax error")

		stderr.Reset()

		pm.ParseLine(ctx, "echo|", &stdout, &stderr)
		require.Contains(t, stderr.String(), "syntax error")
		require.Empty(t, stdout.String())

		stderr.Reset()

		pm.ParseLine(ctx, "|echo", &stdout, &stderr)
		require.Contains(t, stderr.String(), "syntax error")
		require.Empty(t, stdout.String())
	})

	t.Run("empty line", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		defer goleak.VerifyNone(t)

		pm.ParseLine(ctx, "", &stdout, &stderr)
		require.Empty(t, stdout.String())
		require.Empty(t, stderr.String())
	})
}
