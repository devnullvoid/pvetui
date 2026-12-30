package ansible

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// CommandResult stores process execution details.
type CommandResult struct {
	Command  string
	Output   string
	Duration time.Duration
	Err      error
}

// OutputLineHandler receives a single line of command output.
type OutputLineHandler func(line string)

// Runner executes local ansible commands.
type Runner struct {
	env []string // os.Environ() merged with user-configured extras
}

// NewRunner creates a new command runner.
func NewRunner() *Runner {
	return &Runner{}
}

// SetEnv merges the provided key/value pairs on top of os.Environ and stores
// the result so every subsequent ansible invocation inherits them.
func (r *Runner) SetEnv(env map[string]string) {
	if len(env) == 0 {
		r.env = nil
		return
	}
	base := os.Environ()
	merged := make([]string, 0, len(base)+len(env))
	merged = append(merged, base...)
	for k, v := range env {
		merged = append(merged, k+"="+v)
	}
	r.env = merged
}

// CheckAvailability verifies that required ansible binaries are available in PATH.
func (r *Runner) CheckAvailability() error {
	missing := make([]string, 0, 2)
	for _, bin := range []string{"ansible", "ansible-playbook"} {
		if _, err := exec.LookPath(bin); err != nil {
			missing = append(missing, bin)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required binaries in PATH: %s", strings.Join(missing, ", "))
	}

	return nil
}

// CheckInventoryAvailability verifies that ansible-inventory is available.
func (r *Runner) CheckInventoryAvailability() error {
	if _, err := exec.LookPath("ansible-inventory"); err != nil {
		return fmt.Errorf("missing required binary in PATH: ansible-inventory")
	}

	return nil
}

// RunPing executes `ansible -m ping` using the generated inventory.
func (r *Runner) RunPing(ctx context.Context, inventoryText, inventoryFormat, limit string, extraArgs []string) CommandResult {
	return r.RunPingStream(ctx, inventoryText, inventoryFormat, limit, extraArgs, nil)
}

// RunPingStream executes `ansible -m ping` and streams output lines when handler is provided.
func (r *Runner) RunPingStream(
	ctx context.Context,
	inventoryText,
	inventoryFormat,
	limit string,
	extraArgs []string,
	handler OutputLineHandler,
) CommandResult {
	inventoryPath, cleanup, err := writeTempInventory(inventoryText, inventoryFormat)
	if err != nil {
		return CommandResult{Err: fmt.Errorf("create temp inventory: %w", err)}
	}
	defer cleanup()

	args := buildAdhocArgs(inventoryPath, AdhocOptions{
		Pattern:   "all",
		Module:    "ping",
		Limit:     limit,
		ExtraArgs: extraArgs,
	})
	return runAnsibleCommand(ctx, r.env, args, handler)
}

// RunInventoryList resolves an inventory source with ansible-inventory --list.
func (r *Runner) RunInventoryList(ctx context.Context, inventory InventoryResult) CommandResult {
	return r.RunInventoryListStream(ctx, inventory, nil)
}

// RunInventoryListStream resolves an inventory source and streams output lines.
func (r *Runner) RunInventoryListStream(ctx context.Context, inventory InventoryResult, handler OutputLineHandler) CommandResult {
	inventoryPath, cleanup, err := writeTempInventoryResult(inventory)
	if err != nil {
		return CommandResult{Err: fmt.Errorf("create temp inventory: %w", err)}
	}
	defer cleanup()

	env := mergeEnvMap(r.env, inventory.Env)
	args := []string{"-i", inventoryPath, "--list"}
	started := time.Now()
	// #nosec G204 -- binary path is fixed to ansible-inventory; args are passed without shell interpolation.
	cmd := exec.CommandContext(ctx, "ansible-inventory", args...)
	cmd.Env = env
	return runCommandStreaming(cmd, "ansible-inventory "+strings.Join(args, " "), started, handler)
}

// RunAdhocInventory executes ansible ad-hoc commands with an inventory source.
func (r *Runner) RunAdhocInventory(
	ctx context.Context,
	inventory InventoryResult,
	opts AdhocOptions,
	handler OutputLineHandler,
) CommandResult {
	args, cleanup, err := PrepareAdhocInventory(inventory, opts)
	if err != nil {
		return CommandResult{Err: err}
	}
	defer cleanup()
	return runAnsibleCommand(ctx, mergeEnvMap(r.env, inventory.Env), args, handler)
}

// PrepareAdhocInventory builds argv and stages the inventory for an ad-hoc command.
// The caller must invoke the returned cleanup after the tool exits.
func PrepareAdhocInventory(inventory InventoryResult, opts AdhocOptions) (args []string, cleanup func(), err error) {
	if strings.TrimSpace(opts.Module) == "" {
		return nil, nil, fmt.Errorf("module is required")
	}
	path, cleanup, err := writeTempInventoryResult(inventory)
	if err != nil {
		return nil, nil, fmt.Errorf("create temp inventory: %w", err)
	}
	return buildAdhocArgs(path, opts), cleanup, nil
}

// RunPlaybookInventory executes ansible-playbook with an inventory source.
func (r *Runner) RunPlaybookInventory(
	ctx context.Context,
	inventory InventoryResult,
	opts PlaybookOptions,
	handler OutputLineHandler,
) CommandResult {
	args, cleanup, err := PreparePlaybookInventory(inventory, opts)
	if err != nil {
		return CommandResult{Err: err}
	}
	defer cleanup()
	return runAnsiblePlaybookCommand(ctx, mergeEnvMap(r.env, inventory.Env), args, handler)
}

// PreparePlaybookInventory stages a playbook inventory and returns argv.
// The caller must invoke the returned cleanup after the tool exits.
func PreparePlaybookInventory(inventory InventoryResult, opts PlaybookOptions) (args []string, cleanup func(), err error) {
	playbookPath := strings.TrimSpace(opts.PlaybookPath)
	if playbookPath == "" {
		return nil, nil, fmt.Errorf("playbook path is required")
	}
	path, cleanup, err := writeTempInventoryResult(inventory)
	if err != nil {
		return nil, nil, fmt.Errorf("create temp inventory: %w", err)
	}
	return buildPlaybookArgs(path, playbookPath, opts), cleanup, nil
}

// AdhocOptions describes ansible ad-hoc module invocation options.
type AdhocOptions struct {
	Pattern    string
	Module     string
	ModuleArgs string
	Limit      string
	ExtraArgs  []string
}

// RunAdhoc executes ansible ad-hoc commands with a generated temporary inventory.
func (r *Runner) RunAdhoc(ctx context.Context, inventoryText, inventoryFormat string, opts AdhocOptions) CommandResult {
	return r.RunAdhocStream(ctx, inventoryText, inventoryFormat, opts, nil)
}

// RunAdhocStream executes ansible ad-hoc commands and streams output lines when handler is provided.
func (r *Runner) RunAdhocStream(
	ctx context.Context,
	inventoryText,
	inventoryFormat string,
	opts AdhocOptions,
	handler OutputLineHandler,
) CommandResult {
	module := strings.TrimSpace(opts.Module)
	if module == "" {
		return CommandResult{Err: fmt.Errorf("module is required")}
	}

	inventoryPath, cleanup, err := writeTempInventory(inventoryText, inventoryFormat)
	if err != nil {
		return CommandResult{Err: fmt.Errorf("create temp inventory: %w", err)}
	}
	defer cleanup()

	args := buildAdhocArgs(inventoryPath, opts)
	return runAnsibleCommand(ctx, r.env, args, handler)
}

// PlaybookOptions describes ansible-playbook invocation options.
type PlaybookOptions struct {
	PlaybookPath string
	Limit        string
	ExtraArgs    []string
	CheckMode    bool
}

// RunPlaybook executes ansible-playbook with a generated temporary inventory.
func (r *Runner) RunPlaybook(ctx context.Context, inventoryText, inventoryFormat string, opts PlaybookOptions) CommandResult {
	return r.RunPlaybookStream(ctx, inventoryText, inventoryFormat, opts, nil)
}

// RunPlaybookStream executes ansible-playbook and streams output lines when handler is provided.
func (r *Runner) RunPlaybookStream(
	ctx context.Context,
	inventoryText,
	inventoryFormat string,
	opts PlaybookOptions,
	handler OutputLineHandler,
) CommandResult {
	playbookPath := strings.TrimSpace(opts.PlaybookPath)
	if playbookPath == "" {
		return CommandResult{Err: fmt.Errorf("playbook path is required")}
	}

	inventoryPath, cleanup, err := writeTempInventory(inventoryText, inventoryFormat)
	if err != nil {
		return CommandResult{Err: fmt.Errorf("create temp inventory: %w", err)}
	}
	defer cleanup()

	args := buildPlaybookArgs(inventoryPath, playbookPath, opts)
	return runAnsiblePlaybookCommand(ctx, r.env, args, handler)
}

func buildAdhocArgs(inventoryPath string, opts AdhocOptions) []string {
	pattern := strings.TrimSpace(opts.Pattern)
	if pattern == "" {
		pattern = "all"
	}

	args := []string{"-i", inventoryPath, pattern, "-m", strings.TrimSpace(opts.Module)}
	if strings.TrimSpace(opts.ModuleArgs) != "" {
		args = append(args, "-a", strings.TrimSpace(opts.ModuleArgs))
	}
	if strings.TrimSpace(opts.Limit) != "" {
		args = append(args, "--limit", strings.TrimSpace(opts.Limit))
	}
	args = append(args, opts.ExtraArgs...)

	return args
}

func buildPlaybookArgs(inventoryPath, playbookPath string, opts PlaybookOptions) []string {
	args := []string{"-i", inventoryPath, playbookPath}
	if strings.TrimSpace(opts.Limit) != "" {
		args = append(args, "--limit", strings.TrimSpace(opts.Limit))
	}
	if opts.CheckMode {
		args = append(args, "--check")
	}
	args = append(args, opts.ExtraArgs...)

	return args
}

func runAnsibleCommand(ctx context.Context, env, args []string, handler OutputLineHandler) CommandResult {
	started := time.Now()
	// #nosec G204 -- binary path is fixed to ansible; args are passed without shell interpolation.
	cmd := exec.CommandContext(ctx, "ansible", args...)
	cmd.Env = env
	return runCommandStreaming(cmd, "ansible "+strings.Join(args, " "), started, handler)
}

func runAnsiblePlaybookCommand(ctx context.Context, env, args []string, handler OutputLineHandler) CommandResult {
	started := time.Now()
	// #nosec G204 -- binary path is fixed to ansible-playbook; args are passed without shell interpolation.
	cmd := exec.CommandContext(ctx, "ansible-playbook", args...)
	cmd.Env = env
	return runCommandStreaming(cmd, "ansible-playbook "+strings.Join(args, " "), started, handler)
}

func runCommandStreaming(cmd *exec.Cmd, command string, started time.Time, handler OutputLineHandler) CommandResult {
	stdout, stdoutWriter := io.Pipe()
	stderr, stderrWriter := io.Pipe()
	defer func() {
		_ = stdout.Close()
		_ = stderr.Close()
		_ = stdoutWriter.Close()
		_ = stderrWriter.Close()
	}()
	cmd.Stdout, cmd.Stderr = stdoutWriter, stderrWriter
	configureProcessGroup(cmd)
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		return CommandResult{Command: strings.TrimSpace(command), Err: err}
	}

	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		b         bytes.Buffer
		truncated bool
	)
	appendLine := func(line string) {
		mu.Lock()
		defer mu.Unlock()
		const maxOutput = 256 << 10
		if truncated {
			return
		}
		if b.Len() > 0 && b.Len() < maxOutput {
			b.WriteByte('\n')
		}
		if remaining := maxOutput - b.Len(); len(line) > remaining {
			b.WriteString(line[:remaining])
			b.WriteString("\n[output truncated]")
			truncated = true
			return
		}
		b.WriteString(line)
	}
	streamReader := func(r io.Reader) {
		defer wg.Done()
		scanner := bufio.NewScanner(r)
		const maxScanToken = 1024 * 1024
		buf := make([]byte, 0, 64*1024)
		scanner.Buffer(buf, maxScanToken)
		for scanner.Scan() {
			line := scanner.Text()
			appendLine(line)
			if handler != nil {
				handler(line)
			}
		}
		// Continue draining after a line exceeds the scanner limit.
		_, _ = io.Copy(io.Discard, r)
	}

	wg.Add(2)
	go streamReader(stdout)
	go streamReader(stderr)

	waitErr := cmd.Wait()
	_ = stdoutWriter.Close()
	_ = stderrWriter.Close()
	wg.Wait()
	duration := time.Since(started)

	output := strings.TrimSpace(b.String())
	result := CommandResult{
		Command:  strings.TrimSpace(command),
		Output:   output,
		Duration: duration,
		Err:      waitErr,
	}
	if result.Output == "" {
		result.Output = "(no output)"
	}

	return result
}

func writeTempInventory(inventoryText, inventoryFormat string) (path string, cleanup func(), err error) {
	return writeTempInventoryResult(InventoryResult{
		Source: InventorySourcePvetui,
		Format: inventoryFormat,
		Text:   inventoryText,
	})
}

func writeTempInventoryResult(inventory InventoryResult) (path string, cleanup func(), err error) {
	ext := ".ini"
	if NormalizeInventorySource(inventory.Source) == InventorySourceProxmox {
		ext = ".proxmox.yml"
	} else if NormalizeInventoryFormat(inventory.Format) == InventoryFormatYAML {
		ext = ".yml"
	}

	tmpFile, err := os.CreateTemp("", "pvetui-ansible-inventory-*"+ext)
	if err != nil {
		return "", nil, err
	}

	defer func() {
		if err != nil {
			_ = tmpFile.Close()
			// #nosec G703 -- tmpFile path is created by os.CreateTemp in system temp dir.
			_ = os.Remove(tmpFile.Name())
		}
	}()

	if _, err = tmpFile.WriteString(inventory.Text); err != nil {
		return "", nil, err
	}
	if err = tmpFile.Close(); err != nil {
		return "", nil, err
	}
	// #nosec G703 -- tmpFile path is created by os.CreateTemp in system temp dir.
	if err = os.Chmod(tmpFile.Name(), 0o600); err != nil {
		return "", nil, err
	}

	cleanup = func() {
		// #nosec G703 -- tmpFile path is created by os.CreateTemp in system temp dir.
		_ = os.Remove(tmpFile.Name())
	}

	return tmpFile.Name(), cleanup, nil
}

func mergeEnvMap(base []string, extra map[string]string) []string {
	if len(extra) == 0 {
		return base
	}
	if len(base) == 0 {
		base = os.Environ()
	}
	merged := make([]string, 0, len(base)+len(extra))
	merged = append(merged, base...)
	for k, v := range extra {
		merged = append(merged, k+"="+v)
	}
	return merged
}

// SaveInventory writes inventory text to a user-selected path.
func SaveInventory(path, content string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("path is required")
	}
	cleanPath := filepath.Clean(path)
	dir := filepath.Dir(cleanPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create directory %q: %w", dir, err)
	}

	file, err := os.CreateTemp(dir, ".inventory-*")
	if err != nil {
		return fmt.Errorf("create inventory in %q: %w", dir, err)
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, writeErr := file.WriteString(content)
	closeErr := file.Close()
	if writeErr != nil {
		return fmt.Errorf("write inventory %q: %w", cleanPath, writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close inventory %q: %w", cleanPath, closeErr)
	}
	if err := os.Rename(file.Name(), cleanPath); err != nil {
		return fmt.Errorf("publish inventory %q: %w", cleanPath, err)
	}
	return nil
}
