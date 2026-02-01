[![Minishell CI](https://github.com/alexey0b/minishell/actions/workflows/ci.yaml/badge.svg)](https://github.com/alexey0b/minishell/actions/workflows/ci.yaml)
[![Coverage Status](https://coveralls.io/repos/github/alexey0b/minishell/badge.svg?branch=main)](https://coveralls.io/github/alexey0b/minishell?branch=main)

# 👶🏼 Minishell

A lightweight shell implementation in Go with pipe support and builtin commands.

---

## ✅ Supported Features

### Builtin Commands

| Command          | Description             | Example                 |
| ---------------- | ----------------------- | ----------------------- |
| `cd <path>`      | Change directory        | `cd /tmp`, `cd ~`, `cd` |
| `pwd`            | Print working directory | `pwd`                   |
| `echo [args...]` | Print arguments         | `echo hello world`      |
| `ps`             | List running processes  | `ps`                    |
| `kill <pid>`     | Remove process by PID   | `kill 1`                |

### External Commands

- Full support for all system commands available in `$PATH` (`ls`, `cat`, `grep`, etc.)

### Pipeline Support

- Execute multiple commands connected with pipes: `echo test | cat | grep test`
- Commands in pipeline run concurrently in separate goroutines

![Pipelines visualization](doc/pipelines_visualization.png)

### Signal Handling

- `SIGINT` - Cancel current command execution
- `SIGTERM` or `Ctrl+D` - Graceful shutdown

---

## ▶️ Usage

- **Clone the repository:**

```bash
git clone https://github.com/alexey0b/minishell
cd minishell
```

- **Build the project:**

```bash
make build
```

- **Run the shell:**

```bash
./minishell
```

---

## 📖 Examples

### Basic Commands

```bash
$ ./minishell
> pwd
/home/user
> echo hello world
hello world
> cd /tmp
> pwd
/tmp
```

### Pipeline Commands

```bash
> echo test | cat
test
> echo hello world | grep hello | cat
hello world
```

---

## 🛠️ Technical Details

### Requirements

- Go 1.25+
- Unix/Linux/macOS

### Dependencies

- **[stretchr/testify](https://github.com/stretchr/testify)** - Testing framework
- **[uber-go/goleak](https://github.com/uber-go/goleak)** - Goroutine leak detection

---
