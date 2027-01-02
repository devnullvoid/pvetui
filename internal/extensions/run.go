package extensions

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/devnullvoid/pvetui/internal/config"
)

const maxMessageBytes = 4 << 20

// Directory returns the per-user directory for installed external plugins.
func Directory() string {
	return filepath.Join(filepath.Dir(config.GetDefaultConfigPath()), "plugins")
}

// Request is the initial message sent to an external plugin process.
type Request struct {
	ProtocolVersion int             `json:"protocol_version"`
	DataDir         string          `json:"data_dir"`
	Action          string          `json:"action"`
	Input           json.RawMessage `json:"input"`
}

// Run executes one declared action and decodes its single JSON result.
func Run(ctx context.Context, dir string, action Action, input, result any) error {
	return run(ctx, dir, action, input, result, nil, nil)
}

func run(ctx context.Context, dir string, action Action, input, result any, progress func(string), host func(context.Context, pluginEvent) (any, error)) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("inspect plugin package: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("plugin package must be a directory")
	}
	manifest, err := ReadManifest(dir)
	if err != nil {
		return err
	}
	declared, err := manifest.FindAction(action.ID)
	if err != nil {
		return err
	}
	if declared.Scope != action.Scope || declared.Profiles != action.Profiles || declared.LegacyProfileKey != action.LegacyProfileKey || declared.StructuredResult != action.StructuredResult || declared.GuestType != action.GuestType || declared.LocalTools != action.LocalTools || declared.ClusterInventory != action.ClusterInventory || declared.NodeGuests != action.NodeGuests || declared.GuestAgentStatus != action.GuestAgentStatus || !slices.Equal(declared.LegacySettingSecrets, action.LegacySettingSecrets) || !slices.Equal(declared.Fields, action.Fields) || !slices.Equal(declared.HostOperations, action.HostOperations) {
		return fmt.Errorf("action %q changed since plugin discovery", action.ID)
	}

	path, err := pluginExecutable(dir, manifest.ID)
	if err != nil {
		return err
	}

	payload, err := json.Marshal(input)
	if err != nil {
		return fmt.Errorf("encode plugin input: %w", err)
	}
	message, err := json.Marshal(Request{ProtocolVersion: manifest.ProtocolVersion, Action: action.ID, Input: payload, DataDir: pluginDataDir(filepath.Dir(path))})
	if err != nil {
		return fmt.Errorf("encode plugin request: %w", err)
	}
	if len(message) >= maxMessageBytes {
		return fmt.Errorf("plugin request exceeds size limit")
	}

	timeout := 30 * time.Second
	if action.PromptsForValues() && host != nil {
		timeout = 5 * time.Minute
	}
	if action.LocalTools || host != nil && (action.OpensTargetTerminal() || slices.Contains(action.HostOperations, CLISSHOperation)) {
		timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// #nosec G204 -- Installed and explicitly enabled plugins are trusted executables.
	cmd := exec.CommandContext(ctx, path)
	cmd.Dir = filepath.Dir(path)
	cmd.Env = []string{}
	for _, key := range []string{"HOME", "USERPROFILE"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("open plugin input: %w", err)
	}
	defer func() { _ = stdin.Close() }()
	if action.LocalTools {
		isolateLocalPlugin(cmd)
		cmd.Dir = ""
		cmd.Env = localToolEnv()
		cmd.Cancel = stdin.Close
		cmd.WaitDelay = 3 * time.Second
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("open plugin output: %w", err)
	}
	defer func() { _ = stdout.Close() }()
	stopIO := context.AfterFunc(ctx, func() {
		_ = stdin.Close()
		if action.LocalTools {
			// Let the plugin finish canceling its local process before closing stdout.
			time.AfterFunc(cmd.WaitDelay, func() { _ = stdout.Close() })
		} else {
			_ = stdout.Close()
		}
	})
	defer stopIO()
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start plugin %q: %w", manifest.ID, err)
	}
	exchangeErr := exchange(stdin, stdout, message, result, progress, func(event pluginEvent) (any, error) {
		if host == nil {
			if value, handled, err := runHostService(dir, action, event); handled {
				return value, err
			}
			return nil, fmt.Errorf("host operation unavailable")
		}
		return host(ctx, event)
	})
	canceled := ctx.Err()
	if exchangeErr != nil && canceled == nil {
		// A malformed stream can leave the child waiting for more input.
		if action.LocalTools {
			cancel()
		} else {
			_ = cmd.Process.Kill()
		}
	}
	waitErr := cmd.Wait()
	if canceled != nil {
		return fmt.Errorf("plugin %q canceled: %w", manifest.ID, canceled)
	}
	if exchangeErr != nil {
		return fmt.Errorf("plugin %q protocol: %w", manifest.ID, exchangeErr)
	}
	if ctx.Err() != nil {
		return fmt.Errorf("plugin %q canceled: %w", manifest.ID, ctx.Err())
	}
	if waitErr != nil {
		return fmt.Errorf("plugin %q failed: %w", manifest.ID, waitErr)
	}
	return nil
}

func pluginDataDir(dir string) string {
	return filepath.Join(filepath.Dir(filepath.Dir(dir)), "plugin-data", filepath.Base(dir))
}

func executableName(name string) string {
	return executableNameForOS(name, runtime.GOOS)
}

func executableNameForOS(name, goos string) string {
	if goos == "windows" {
		return name + ".exe"
	}
	return name
}

func pluginExecutable(dir, id string) (string, error) {
	path, err := filepath.Abs(filepath.Join(dir, executableName("pvetui-plugin-"+id)))
	if err != nil {
		return "", fmt.Errorf("resolve plugin executable: %w", err)
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		path = filepath.Join(filepath.Dir(path), executableName("plugin"))
		info, err = os.Lstat(path)
	}
	if err != nil {
		return "", fmt.Errorf("inspect plugin executable: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("plugin executable must be a regular file")
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		return "", fmt.Errorf("plugin executable has no execute permission")
	}
	return path, nil
}

type pluginEvent struct {
	InventoryScript    *InventoryScriptRequest `json:"inventory_script"`
	LocalTerminal      *LocalTerminalRequest   `json:"terminal"`
	Type               string                  `json:"type"`
	Message            string                  `json:"message"`
	Key                string                  `json:"key"`
	Value              json.RawMessage         `json:"value"`
	TTLMS              int64                   `json:"ttl_ms"`
	Level              string                  `json:"level"`
	ID                 string                  `json:"id"`
	Operation          string                  `json:"operation"`
	Field              string                  `json:"field"`
	IncludeCredentials bool                    `json:"include_credentials"`
	Unattended         bool                    `json:"unattended"`
	Command            string                  `json:"command"`
	SubmitLabel        string                  `json:"submit_label"`
	Form               []FormField             `json:"form"`
	Title              string                  `json:"title"`
	Selected           string                  `json:"selected"`
	Preview            string                  `json:"preview"`
	Filter             bool                    `json:"filter"`
	AllowBack          bool                    `json:"allow_back"`
	Descriptions       map[string]string       `json:"descriptions"`
	Labels             map[string]string       `json:"labels"`
	Shortcuts          map[string]string       `json:"shortcuts"`
	DeleteActions      map[string]ActionCall   `json:"delete_actions"`
	Choices            []string                `json:"choices"`
	Result             json.RawMessage         `json:"result"`
}

type hostResponse struct {
	Type   string `json:"type"`
	ID     string `json:"id"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

func exchange(stdin io.WriteCloser, stdout io.Reader, request []byte, result any, progress func(string), host func(pluginEvent) (any, error)) error {
	if _, err := stdin.Write(append(request, '\n')); err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	scan := bufio.NewScanner(stdout)
	scan.Buffer(make([]byte, 4096), maxMessageBytes)
	total, frames := 0, 0
	done := false
	for scan.Scan() {
		total += len(scan.Bytes())
		frames++
		if total > maxMessageBytes || frames > 1024 {
			return fmt.Errorf("plugin output exceeds session limit")
		}
		if done {
			return fmt.Errorf("unexpected output after result")
		}
		var event pluginEvent
		if err := json.Unmarshal(scan.Bytes(), &event); err != nil {
			return fmt.Errorf("decode plugin message: %w", err)
		}
		switch event.Type {
		case "progress":
			if progress != nil {
				progress(event.Message)
			}
			continue
		case "host_request":
			if event.ID == "" || len(event.ID) > 128 {
				return fmt.Errorf("invalid host request ID")
			}
			reply := hostResponse{Type: "host_response", ID: event.ID}
			if host == nil {
				reply.Error = "host operation unavailable"
			} else {
				value, err := host(event)
				if err != nil {
					reply.Error = err.Error()
				} else {
					reply.Result = value
				}
			}
			message, err := json.Marshal(reply)
			if err != nil || len(message) >= maxMessageBytes {
				return fmt.Errorf("invalid host response")
			}
			total += len(message)
			if total > maxMessageBytes {
				return fmt.Errorf("plugin exchange exceeds session limit")
			}
			if _, err := stdin.Write(append(message, '\n')); err != nil {
				return fmt.Errorf("send host response: %w", err)
			}
			continue
		case "error":
			if event.Message == "" {
				return fmt.Errorf("plugin reported failure")
			}
			return fmt.Errorf("plugin reported failure: %s", PlainText(event.Message))
		case "result":
			if err := json.Unmarshal(event.Result, result); err != nil {
				return fmt.Errorf("decode result: %w", err)
			}
		case "":
			if err := json.Unmarshal(scan.Bytes(), result); err != nil {
				return fmt.Errorf("decode result: %w", err)
			}
		default:
			return fmt.Errorf("unsupported plugin message type %q", event.Type)
		}
		done = true
		_ = stdin.Close()
	}
	if err := scan.Err(); err != nil {
		return fmt.Errorf("read plugin output: %w", err)
	}
	if !done {
		return fmt.Errorf("no result received")
	}
	return nil
}
