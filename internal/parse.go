// Package internal implements a simple shell with pipe support and builtin commands.
package internal

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"text/tabwriter"
)

// ProcessManager thread-safe manages shell processes and their lifecycle.
type ProcessManager struct {
	lastPid   int // each PID is incremented by 1
	processes map[int]Process
	mu        sync.RWMutex // guards following
}

// Process represents a running command in the shell.
type Process struct {
	Pid  int    // process IDs
	Name string // command name
}

// NewProcessManager creates a new ProcessManager instance.
func NewProcessManager() *ProcessManager {
	return &ProcessManager{
		processes: map[int]Process{},
	}
}

// ParseLine parses and executes a command line with pipe support.
// It handles builtin commands [cd, pwd, echo, kill, ps] and external commands through execute.
// Commands in a pipeline run concurrently in separate goroutines.
func (pm *ProcessManager) ParseLine(ctx context.Context, line string, stdout, stderr io.Writer) {
	if len(line) == 0 {
		return
	}

	cmds := strings.Split(line, "|")
	inPipe := len(cmds) > 1

	cmdsWithArgs := make([][]string, len(cmds))
	for i, cmd := range cmds {
		cmdWithArgs := strings.Fields(cmd)
		if len(cmdWithArgs) == 0 {
			fmt.Fprintln(stderr, "syntax error near unexpected token '|'")
			return
		}
		cmdsWithArgs[i] = cmdWithArgs
	}

	var wg sync.WaitGroup
	var prevReader io.Reader

	defer wg.Wait()

	for i, cmdWithArgs := range cmdsWithArgs {
		reader := prevReader
		cmdName := cmdWithArgs[0]
		pid := pm.add(cmdName)
		if i != len(cmds)-1 {
			// intermediate command: pipe output to next command
			r, w := io.Pipe()
			wg.Go(func() {
				defer func() { _ = w.Close() }()
				defer pm.delete(pid)
				pm.execCmd(ctx, cmdWithArgs, reader, w, stderr, isBuiltin(cmdName), true)
			})
			prevReader = r
		} else {
			// last command: write to stdout
			wg.Go(func() {
				defer pm.delete(pid)
				pm.execCmd(ctx, cmdWithArgs, reader, stdout, stderr, isBuiltin(cmdName), inPipe)
			})
		}
	}
}

// isBuiltin checks if a command is a builtin command.
func isBuiltin(cmdName string) bool {
	switch cmdName {
	case "cd", "pwd", "echo", "kill", "ps":
		return true
	default:
		return false
	}
}

// execCmd dispatches command execution to builtin or external handlers.
func (pm *ProcessManager) execCmd(ctx context.Context, cmdWithArgs []string, stdin io.Reader, stdout, stderr io.Writer, isBuiltin, inPipe bool) {
	if len(cmdWithArgs) == 0 {
		fmt.Fprintln(stderr, "syntax error")
		return
	}

	// discard stdin for builtin commands to prevent pipe blocking
	if isBuiltin && stdin != nil {
		go func() { _, _ = io.Copy(io.Discard, stdin) }()
	}

	cmdName := cmdWithArgs[0]
	switch cmdName {
	case "cd":
		// cd in pipe should not affect the main process
		if !inPipe {
			cd(cmdWithArgs[1:], stderr)
		}
	case "pwd":
		fmt.Fprint(stdout, pwd(stderr))
	case "echo":
		fmt.Fprint(stdout, echo(cmdWithArgs[1:]))
	case "kill":
		if len(cmdWithArgs) != 2 {
			fmt.Fprintln(stderr, "kill: usage: kill <pid>")
			return
		}
		pid, err := strconv.Atoi(cmdWithArgs[1])
		if err != nil {
			fmt.Fprintln(stderr, "kill: invalid pid")
			return
		}
		pm.kill(pid)
	case "ps":
		fmt.Fprint(stdout, pm.ps())
	default:
		execExternal(ctx, cmdName, cmdWithArgs[1:], stdin, stdout, stderr)
	}
}

// cd changes the current working directory.
// Note: cd without argument equivalent cd ~ that go to home.
func cd(args []string, stderr io.Writer) {
	var dir string
	homeDir, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(stderr, "cd:", err)
		return
	}
	switch len(args) {
	case 0:
		dir = homeDir
	case 1:
		if args[0] == "~" {
			dir = homeDir
		} else {
			dir = args[0]
		}
	default:
		fmt.Fprintln(stderr, "cd: too many arguments")
		return
	}
	if err := os.Chdir(dir); err != nil {
		fmt.Fprintln(stderr, "cd:", err)
	}
}

// pwd returns the current working directory path in process.
func pwd(stderr io.Writer) string {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, "pwd:", err)
		return ""
	}
	return dir + "\n"
}

// echo returns a string with all arguments joined by spaces like standard shell echo.
func echo(args []string) string {
	if len(args) == 0 {
		return "\n"
	}
	return strings.Join(args, " ") + "\n"
}

// ps returns a formatted list of all running processes.
func (pm *ProcessManager) ps() string {
	var sb strings.Builder
	w := tabwriter.NewWriter(&sb, 0, 0, 2, ' ', 0)
	allProcesses := pm.getAll()
	fmt.Fprintln(w, "PID\tCMD")
	for _, process := range allProcesses {
		fmt.Fprintf(w, "%d\t%s\n", process.Pid, process.Name)
	}
	_ = w.Flush()
	return sb.String()
}

// kill removes a process from the process list by PID.
func (pm *ProcessManager) kill(pid int) {
	pm.delete(pid)
}

// execExternal runs an external command using exec.CommandContext.
func execExternal(ctx context.Context, cmdName string, args []string, stdin io.Reader, stdout, stderr io.Writer) {
	cmd := exec.CommandContext(ctx, cmdName, args...)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(stderr, "%s: %s\n", cmdName, err)
	}
}

// add registers a new process and returns its PID.
func (pm *ProcessManager) add(cmdName string) int {
	pm.mu.Lock()
	pm.lastPid++
	pid := pm.lastPid
	pm.processes[pid] = Process{Pid: pid, Name: cmdName}
	pm.mu.Unlock()
	return pid
}

// delete removes a process from the process list.
func (pm *ProcessManager) delete(pid int) {
	pm.mu.Lock()
	delete(pm.processes, pid)
	pm.mu.Unlock()
}

// getAll returns all current processes.
func (pm *ProcessManager) getAll() []Process {
	pm.mu.RLock()
	processList := make([]Process, 0, len(pm.processes))
	for _, p := range pm.processes {
		processList = append(processList, p)
	}
	pm.mu.RUnlock()
	return processList
}
