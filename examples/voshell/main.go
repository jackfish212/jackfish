package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/jackfish212/jackfish/vlinux/builtins"
	"github.com/jackfish212/jackfish/vos"
	"github.com/jackfish212/jackfish/vos/mounts"
	"golang.org/x/term"
)

var (
	debugFlag = flag.Bool("debug", false, "Enable debug logging")
	userFlag  = flag.String("user", "", "Set username (default: $USER or root)")
)

func main() {
	flag.Parse()

	// Setup logging
	logLevel := slog.LevelInfo
	if *debugFlag {
		logLevel = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel}))
	slog.SetDefault(logger)

	slog.Debug("starting voshell", "debug", *debugFlag, "user", *userFlag)

	fmt.Println("VOS Shell - Virtual Operating System Interactive Shell")
	fmt.Println("Type 'help' for available commands, Ctrl+D to exit.")
	fmt.Println()

	// Create VOS instance
	v, err := vos.StartVOS()
	if err != nil {
		slog.Error("failed to start VOS", "error", err)
		fmt.Fprintf(os.Stderr, "Failed to start VOS: %v\n", err)
		os.Exit(1)
	}
	slog.Debug("VOS instance created")

	// Register builtin commands at /bin
	if err := builtins.RegisterBuiltins(v, "/bin"); err != nil {
		slog.Error("failed to register builtins", "error", err)
		fmt.Fprintf(os.Stderr, "Failed to register builtins: %v\n", err)
		os.Exit(1)
	}
	slog.Debug("builtin commands registered at /bin")

	// Setup demo file system
	setupDemoFS(v)
	slog.Debug("demo filesystem mounted")

	// Determine username
	user := *userFlag
	if user == "" {
		user = os.Getenv("USER")
		if user == "" {
			user = "root"
		}
	}

	// Create shell
	shell := v.Shell(user)
	shell.Env.Set("PATH", "/bin")
	slog.Info("shell created", "user", user, "home", shell.Env.Get("HOME"))

	// Set terminal to raw mode for Ctrl+C and Ctrl+D handling
	oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		slog.Warn("failed to set raw mode, using line mode", "error", err)
		// Fallback to simple line mode
		runSimpleMode(shell, user)
		return
	}
	defer term.Restore(int(os.Stdin.Fd()), oldState)

	ctx := context.Background()
	reader := bufio.NewReader(os.Stdin)
	var lineBuf strings.Builder

	for {
		// Print prompt
		cwd := shell.Cwd()
		prompt := fmt.Sprintf("%s:%s$ ", user, cwd)
		fmt.Print(prompt)

		lineBuf.Reset()

		// Read character by character to handle Ctrl+C and Ctrl+D
	ReadLoop:
		for {
			b, err := reader.ReadByte()
			if err != nil {
				if err == io.EOF {
					fmt.Println()
					slog.Info("user exited via EOF")
					fmt.Println("Goodbye!")
					return
				}
				break ReadLoop
			}

			switch b {
			case 3: // Ctrl+C
				fmt.Println("^C")
				lineBuf.Reset()
				break ReadLoop
			case 4: // Ctrl+D
				if lineBuf.Len() == 0 {
					fmt.Println("exit")
					slog.Info("user exited via Ctrl+D")
					fmt.Println("Goodbye!")
					return
				}
				// If there's input, ignore Ctrl+D (or could act as delete)
				continue
			case '\r', '\n':
				fmt.Println()
				break ReadLoop
			case 127, 8: // Backspace (127 Unix, 8 Windows)
				if lineBuf.Len() > 0 {
					// Remove last character
					str := lineBuf.String()
					lineBuf.Reset()
					lineBuf.WriteString(str[:len(str)-1])
					// Move cursor back, clear character, move back again
					fmt.Print("\b \b")
				}
			default:
				if b >= 32 { // Printable characters
					lineBuf.WriteByte(b)
					fmt.Print(string(b))
				}
			}
		}

		line := strings.TrimSpace(lineBuf.String())
		if line == "" {
			continue
		}

		slog.Debug("executing command", "command", line)

		// Handle exit/quit
		if line == "exit" || line == "quit" {
			slog.Info("user exited")
			fmt.Println("Goodbye!")
			break
		}

		// Handle help
		if line == "help" {
			printHelp()
			continue
		}

		// Execute command
		result := shell.Execute(ctx, line)
		if result.Output != "" {
			fmt.Print(result.Output)
		}
		if result.Code != 0 {
			slog.Debug("command exited with non-zero code", "code", result.Code)
		}
	}
}

// runSimpleMode is a fallback when raw mode is not available
func runSimpleMode(shell *vos.Shell, user string) {
	ctx := context.Background()
	reader := bufio.NewReader(os.Stdin)

	for {
		// Print prompt
		cwd := shell.Cwd()
		prompt := fmt.Sprintf("%s:%s$ ", user, cwd)
		fmt.Print(prompt)

		// Read line
		line, err := reader.ReadString('\n')
		if err != nil {
			fmt.Println()
			break
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		slog.Debug("executing command", "command", line)

		// Handle exit/quit
		if line == "exit" || line == "quit" {
			slog.Info("user exited")
			fmt.Println("Goodbye!")
			break
		}

		// Handle help
		if line == "help" {
			printHelp()
			continue
		}

		// Execute command
		result := shell.Execute(ctx, line)
		if result.Output != "" {
			fmt.Print(result.Output)
		}
		if result.Code != 0 {
			slog.Debug("command exited with non-zero code", "code", result.Code)
		}
	}
}

func printHelp() {
	fmt.Println(`VOS Shell - Available Commands

Shell Builtins:
  cd [path]      Change current directory
  pwd            Print current directory
  echo [text]    Print text (supports $VAR expansion)
  env            Print environment variables
  history        Show command history

VOS Commands (/bin):
  ls [path]      List directory entries
  read <path>    Read file content
  cat <path>     Same as read
  write <path>   Write content to file
  stat <path>    Show entry metadata
  search <query> Search across mounts
  grep <query>   Same as search
  mount          List mount points
  which <cmd>    Show full path of command
  find [path]    Search for files
  head <file>    Show first lines of file
  tail <file>    Show last lines of file

Pipes and Redirection:
  cmd1 | cmd2    Pipe output of cmd1 to cmd2
  cmd > file     Redirect output to file
  cmd >> file    Append output to file

Other:
  help           Show this help
  exit/quit      Exit the shell

Demo Mounts:
  /docs          Documentation files
  /data          Sample data files
  /tmp           Temporary files (writable)
`)
}

func setupDemoFS(v *vos.VirtualOS) {
	slog.Debug("setting up demo filesystem")

	// Mount /docs with documentation
	docs := mounts.NewMemFS(vos.PermRW)
	docs.AddFile("readme.md", []byte(`# VOS - Virtual Operating System

VOS provides a unified filesystem interface where everything is accessed through paths.

## Features
- Mount-based namespace
- Multiple storage backends
- Shell interface with pipes
- Cross-mount search

Type 'help' to see available commands.
`), vos.PermRO)
	docs.AddFile("tutorial.md", []byte(`# VOS Shell Tutorial

## Getting Started

1. Use 'ls /' to see all mount points
2. Use 'cd /docs' to change directory
3. Use 'read readme.md' to read files
4. Use 'write /tmp/test.txt "content"' to write files
5. Use 'search readme' to search across mounts

## Pipes

Try: read /docs/readme.md | grep VOS
`), vos.PermRO)
	if err := v.Mount("/docs", docs); err != nil {
		slog.Error("failed to mount /docs", "error", err)
	}
	slog.Debug("mounted /docs")

	// Mount /data with sample data
	data := mounts.NewMemFS(vos.PermRW)
	data.AddFile("config.json", []byte(`{
  "app": "voshell",
  "version": "1.0.0",
  "debug": false
}`), vos.PermRO)
	data.AddFile("users.csv", []byte(`id,name,email
1,Alice,alice@example.com
2,Bob,bob@example.com
3,Charlie,charlie@example.com
`), vos.PermRO)
	if err := v.Mount("/data", data); err != nil {
		slog.Error("failed to mount /data", "error", err)
	}
	slog.Debug("mounted /data")

	// Mount /tmp for writable temp files
	tmp := mounts.NewMemFS(vos.PermRW)
	if err := v.Mount("/tmp", tmp); err != nil {
		slog.Error("failed to mount /tmp", "error", err)
	}
	slog.Debug("mounted /tmp")

	// Mount user home directory
	user := os.Getenv("USER")
	if user == "" {
		user = "root"
	}
	homePath := "/home/" + user
	if user == "root" {
		homePath = "/root"
	}
	home := mounts.NewMemFS(vos.PermRW)
	home.AddFile(".bash_history", []byte(""), vos.PermRW)
	if err := v.Mount(homePath, home); err != nil {
		slog.Error("failed to mount home directory", "path", homePath, "error", err)
	} else {
		slog.Debug("mounted home directory", "path", homePath)
	}
}
