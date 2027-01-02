package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const defaultTemplate = "Hello, %s!"

type request struct {
	ProtocolVersion int    `json:"protocol_version"`
	Action          string `json:"action"`
	DataDir         string `json:"data_dir"`
	Input           struct {
		Command  string              `json:"command"`
		Args     []string            `json:"args"`
		Complete bool                `json:"complete"`
		Prefix   string              `json:"prefix"`
		Flags    map[string][]string `json:"flags"`
		Values   map[string]string   `json:"values"`
	} `json:"input"`
}

type settings struct {
	Template string `json:"template"`
}

type hostRequest struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Operation string `json:"operation"`
	Field     string `json:"field,omitempty"`
	Title     string `json:"title,omitempty"`
	AllowBack bool   `json:"allow_back,omitempty"`
}

type hostResponse struct {
	Type   string          `json:"type"`
	ID     string          `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  string          `json:"error"`
}

type guest struct {
	Status string `json:"status"`
}

type table struct {
	Title   string     `json:"title,omitempty"`
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

type result struct {
	Columns    []string       `json:"columns,omitempty"`
	Rows       [][]string     `json:"rows,omitempty"`
	JSON       map[string]any `json:"json,omitempty"`
	Candidates []string       `json:"candidates,omitempty"`
}

type encoder struct {
	out     *bufio.Writer
	scanner *bufio.Scanner
}

func (e encoder) send(message any) {
	data, err := json.Marshal(message)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if _, err := e.out.Write(append(data, '\n')); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := e.out.Flush(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func (e encoder) host(request hostRequest) hostResponse {
	request.Type = "host_request"
	if request.ID == "" {
		request.ID = "request"
	}
	e.send(request)
	if !e.scanner.Scan() {
		e.fail("host did not respond to " + request.Operation)
	}
	var response hostResponse
	if err := json.Unmarshal(e.scanner.Bytes(), &response); err != nil || response.Type != "host_response" || response.ID != request.ID {
		e.fail("invalid host response")
	}
	if response.Error != "" {
		e.fail(response.Error)
	}
	return response
}

func (e encoder) fail(message string) {
	e.send(map[string]any{"type": "error", "message": message})
	os.Exit(1)
}

func (e encoder) prompt(field, title string) string {
	response := e.host(hostRequest{ID: field, Operation: "ui.prompt", Field: field, Title: title, AllowBack: true})
	var value string
	if err := json.Unmarshal(response.Result, &value); err != nil {
		e.fail("invalid prompt response")
	}
	return value
}

func main() {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	if !scanner.Scan() {
		fmt.Fprintln(os.Stderr, "missing host request")
		os.Exit(1)
	}
	var req request
	if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if req.ProtocolVersion != 1 || req.DataDir == "" {
		fmt.Fprintln(os.Stderr, "unsupported protocol or missing data_dir")
		os.Exit(1)
	}
	e := encoder{out: bufio.NewWriter(os.Stdout), scanner: scanner}
	switch req.Action {
	case "compose":
		compose(e, req)
	case "configure":
		configure(e, req)
	case "guest-summary":
		guestSummary(e, req)
	case "lookup":
		lookup(e, req)
	case "store":
		store(e, req)
	default:
		e.fail("unknown action " + req.Action)
	}
}

func settingsPath(dataDir string) string {
	return filepath.Join(dataDir, "settings.json")
}

func loadTemplate(dataDir string) (string, error) {
	data, err := os.ReadFile(settingsPath(dataDir)) // #nosec G304 -- plugin-owned data directory.
	if os.IsNotExist(err) {
		return defaultTemplate, nil
	}
	if err != nil {
		return "", err
	}
	var current settings
	if err := json.Unmarshal(data, &current); err != nil {
		return "", fmt.Errorf("read settings: %w", err)
	}
	if current.Template == "" {
		return defaultTemplate, nil
	}
	return current.Template, nil
}

func saveTemplate(dataDir, template string) error {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("create plugin data directory: %w", err)
	}
	data, err := json.Marshal(settings{Template: template})
	if err != nil {
		return err
	}
	return os.WriteFile(settingsPath(dataDir), append(data, '\n'), 0o600)
}

func validateTemplate(template string) error {
	if strings.Count(template, "%s") != 1 || strings.Count(template, "%") != 1 {
		return fmt.Errorf("greeting template must contain exactly one %%s placeholder")
	}
	return nil
}

func compose(e encoder, req request) {
	template, err := loadTemplate(req.DataDir)
	if err != nil {
		e.fail(err.Error())
	}
	name := req.Input.Values["name"]
	if name == "" {
		name = e.prompt("name", "Greet someone")
	}
	if name == "" {
		e.send(table{Title: "Greeting", Columns: []string{"Message"}, Rows: [][]string{{"Canceled"}}})
		return
	}
	if err := validateTemplate(template); err != nil {
		e.fail(err.Error())
	}
	e.send(table{Title: "Greeting", Columns: []string{"Message"}, Rows: [][]string{{fmt.Sprintf(template, name)}}})
}

func configure(e encoder, req request) {
	template := req.Input.Values["template"]
	if template == "" {
		current, err := loadTemplate(req.DataDir)
		if err != nil {
			e.fail(err.Error())
		}
		template = e.prompt("template", "Greeting template (current: "+current+")")
		if template == "" {
			template = current
		}
	}
	if err := validateTemplate(template); err != nil {
		e.fail(err.Error())
	}
	if err := saveTemplate(req.DataDir, template); err != nil {
		e.fail(err.Error())
	}
	e.send(table{Title: "Greeting settings", Columns: []string{"Setting", "Value"}, Rows: [][]string{{"Template", template}}})
}

func guestSummary(e encoder, req request) {
	response := e.host(hostRequest{ID: "guests", Operation: "node.guests"})
	var guests []guest
	if err := json.Unmarshal(response.Result, &guests); err != nil {
		e.fail("invalid guest inventory")
	}
	running := 0
	for _, item := range guests {
		if item.Status == "running" {
			running++
		}
	}
	e.send(table{
		Title:   "Node guests",
		Columns: []string{"State", "Count"},
		Rows: [][]string{
			{"Running", fmt.Sprintf("%d", running)},
			{"Stopped", fmt.Sprintf("%d", len(guests)-running)},
			{"Total", fmt.Sprintf("%d", len(guests))},
		},
	})
}

func lookup(e encoder, req request) {
	if req.Input.Complete {
		names := []string{"Ada\tMathematician", "Grace\tAdmiral and compiler pioneer", "Linus\tKernel maintainer"}
		e.send(map[string]any{"type": "result", "result": result{Candidates: names}})
		return
	}
	if len(req.Input.Args) != 1 {
		e.fail("show requires one name")
	}
	template, err := loadTemplate(req.DataDir)
	if err != nil {
		e.fail(err.Error())
	}
	if err := validateTemplate(template); err != nil {
		e.fail(err.Error())
	}
	text := fmt.Sprintf(template, req.Input.Args[0])
	if values := req.Input.Flags["shout"]; len(values) > 0 && values[0] == "true" {
		text = strings.ToUpper(text)
	}
	e.send(map[string]any{"type": "result", "result": result{
		Columns: []string{"Greeting"},
		Rows:    [][]string{{text}},
		JSON:    map[string]any{"greeting": text},
	}})
}

func store(e encoder, req request) {
	if len(req.Input.Args) != 1 {
		e.fail("template requires one value")
	}
	template := req.Input.Args[0]
	if err := validateTemplate(template); err != nil {
		e.fail(err.Error())
	}
	if err := saveTemplate(req.DataDir, template); err != nil {
		e.fail(err.Error())
	}
	e.send(map[string]any{"type": "result", "result": result{
		Columns: []string{"Setting", "Value"},
		Rows:    [][]string{{"Template", template}},
		JSON:    map[string]any{"template": template},
	}})
}
