package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mc-harness-bridge/cli/internal/config"
	"github.com/mc-harness-bridge/cli/internal/gui"
	"github.com/mc-harness-bridge/cli/internal/rpc"
	"github.com/mc-harness-bridge/cli/internal/snapshot"
)

var version = "dev"

type commandError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Exit    int    `json:"-"`
}

func fail(code string, exit int, err error) (any, *commandError) {
	return nil, &commandError{code, err.Error(), exit}
}

func usage(message string) (any, *commandError) {
	return fail("usage", 2, errors.New(message))
}

const commands = "profile list|get|set|delete|import-hmcl, gui, version, init-analysis RUN_DIR OWNER_UUID CERT KEY MANIFEST, info, rpc METHOD [JSON], world query [JSON], chat reply JSON, snapshot create [JSON]|list|download ID SIZE SHA256 OUTPUT, analysis status|pause|resume|step [JSON]"

func main() {
	result, problem := run(os.Args[1:], os.Stdin, os.Stdout)
	if problem != nil {
		json.NewEncoder(os.Stdout).Encode(map[string]any{"ok": false, "error": problem})
		os.Exit(problem.Exit)
	}
	if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"ok": true, "result": result}); err != nil {
		os.Exit(1)
	}
}

func run(args []string, in io.Reader, out io.Writer) (any, *commandError) {
	flags := flag.NewFlagSet("bridge", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	directory := flags.String("config", os.Getenv("BRIDGE_CONFIG_DIR"), "profile directory")
	selected := flags.String("profile", "default", "profile name")
	timeout := flags.Duration("timeout", 5*time.Minute, "per-request timeout")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return commands, nil
		}
		return usage(err.Error())
	}
	if *timeout <= 0 {
		return usage("timeout must be positive")
	}
	args = flags.Args()
	if len(args) == 0 || (len(args) == 1 && args[0] == "help") {
		return commands, nil
	}
	if len(args) == 1 && args[0] == "version" {
		return version, nil
	}
	if *directory == "" {
		root, err := os.UserConfigDir()
		if err != nil {
			return fail("config", 1, err)
		}
		*directory = filepath.Join(root, "mc-harness-bridge", "profiles")
	}
	store := config.Store(*directory)
	switch args[0] {
	case "init-analysis":
		if len(args) != 6 {
			return usage("expected init-analysis RUN_DIR OWNER_UUID CERT KEY MANIFEST")
		}
		result, err := config.InitAnalysis(args[1], args[2], args[3], args[4], args[5])
		if err != nil {
			return fail("config", 1, err)
		}
		return result, nil
	case "profile":
		return profiles(store, args[1:], in)
	case "gui":
		if len(args) != 1 {
			return usage("expected gui")
		}
		if err := gui.Serve(store, out); err != nil {
			return fail("gui", 1, err)
		}
		return nil, nil
	}

	method, params := "", args[1:]
	download := false
	switch args[0] {
	case "info":
		method = "info"
	case "rpc":
		if len(args) < 2 || args[1] == "" {
			return usage("expected rpc METHOD [JSON]")
		}
		method, params = args[1], args[2:]
	case "world", "chat", "snapshot", "analysis":
		if len(args) < 2 {
			return usage(commands)
		}
		method, params = args[0]+"."+args[1], args[2:]
		switch method {
		case "world.query", "chat.reply", "snapshot.create", "snapshot.list", "analysis.status", "analysis.pause", "analysis.resume", "analysis.step":
		case "snapshot.download":
			download = true
		default:
			return usage(commands)
		}
	default:
		return usage(commands)
	}

	var payload json.RawMessage
	var size int64
	var err error
	if download {
		if len(params) != 4 {
			return usage("expected snapshot download ID SIZE SHA256 OUTPUT")
		}
		size, err = strconv.ParseInt(params[1], 10, 64)
		if err != nil || size <= 0 {
			return usage("snapshot size must be a positive integer")
		}
	} else {
		if len(params) > 1 {
			return usage("expected at most one params JSON object")
		}
		payload = []byte("{}")
		if len(params) == 1 {
			payload, err = readArgument(params[0], in)
			if err != nil {
				return usage(err.Error())
			}
		}
		if !json.Valid(payload) || !strings.HasPrefix(strings.TrimSpace(string(payload)), "{") {
			return usage("params must be a JSON object")
		}
	}
	profile, err := store.Get(*selected)
	if err != nil {
		return fail("config", 1, err)
	}
	token, err := store.Token(profile)
	if err != nil {
		return fail("credential", 1, err)
	}
	client, err := rpc.New(profile.Address, store.Resolve(profile.CAFile), token, *timeout)
	if err != nil {
		return fail("config", 1, err)
	}
	if download {
		if err := snapshot.Download(client, params[0], size, params[2], params[3]); err != nil {
			return callError("download", err)
		}
		return map[string]any{"snapshotId": params[0], "size": size, "sha256": params[2], "output": params[3]}, nil
	}
	result, err := client.Call(method, payload)
	if err != nil {
		return callError("transport", err)
	}
	return result, nil
}

func callError(code string, err error) (any, *commandError) {
	var remote *rpc.RemoteError
	if errors.As(err, &remote) {
		return fail(remote.Code, 3, remote)
	}
	return fail(code, 1, err)
}

func readArgument(value string, in io.Reader) ([]byte, error) {
	if value != "-" {
		return []byte(value), nil
	}
	valueBytes, err := io.ReadAll(io.LimitReader(in, rpc.MaxRequest+1))
	if len(valueBytes) > rpc.MaxRequest {
		return nil, errors.New("stdin JSON exceeds 64 KiB")
	}
	return valueBytes, err
}

func profiles(store config.Store, args []string, in io.Reader) (any, *commandError) {
	if len(args) == 0 {
		return usage(commands)
	}
	switch args[0] {
	case "list":
		if len(args) == 1 {
			result, err := store.List()
			if err != nil {
				return fail("config", 1, err)
			}
			return result, nil
		}
	case "get", "delete":
		if len(args) == 2 {
			if args[0] == "get" {
				result, err := store.Get(args[1])
				if err != nil {
					return fail("config", 1, err)
				}
				return result, nil
			}
			if err := store.Delete(args[1]); err != nil {
				return fail("config", 1, err)
			}
			return args[1], nil
		}
	case "set":
		if len(args) == 3 {
			data, err := readArgument(args[2], in)
			if err != nil {
				return usage(err.Error())
			}
			profile, err := config.DecodeProfile(data)
			if err != nil {
				return usage(err.Error())
			}
			if err := store.Set(args[1], profile); err != nil {
				return fail("config", 1, err)
			}
			return profile, nil
		}
	case "import-hmcl":
		if len(args) == 5 {
			existing, err := store.Get(args[1])
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return fail("config", 1, err)
			}
			profile, err := config.ImportHMCL(existing, args[2], args[3], args[4])
			if err != nil {
				return fail("import", 1, err)
			}
			if err := store.Set(args[1], profile); err != nil {
				return fail("config", 1, err)
			}
			return profile, nil
		}
	}
	return usage(fmt.Sprintf("invalid profile arguments. Available commands: %s", commands))
}
