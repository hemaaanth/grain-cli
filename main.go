package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const version = "0.1.0"

// Exit codes: 0 ok, 1 usage/local error, 2 API 4xx, 3 API 5xx / network.

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(argv []string) int {
	if len(argv) == 0 || argv[0] == "help" || argv[0] == "-h" || argv[0] == "--help" {
		printHelp(argv)
		return 0
	}
	switch argv[0] {
	case "version", "--version":
		fmt.Println("grain " + version)
		return 0
	case "schema":
		if err := emitSchema(); err != nil {
			return fail(1, "%s", err.Error())
		}
		return 0
	}

	cmd, rest := findCmd(argv)
	if cmd == nil {
		return fail(1, "unknown command %q. Run `grain help` or `grain schema`.", strings.Join(argv, " "))
	}

	// Known flags: name -> takesValue.
	known := map[string]bool{
		"json": true, "fields": true, "page-all": false, "dry-run": false,
		"raw": false, "out": true, "timeout": true, "token": true,
	}
	for _, f := range cmd.Flags {
		known[f.Name] = f.Type != "bool"
	}
	flags, pos, err := parseArgs(rest, known)
	if err != nil {
		return fail(1, "%s", err.Error())
	}

	// Positionals fill Args in order.
	if len(pos) > len(cmd.Args) {
		return fail(1, "%q takes %d argument(s), got %d", cmd.Name, len(cmd.Args), len(pos))
	}
	argVals := map[string]string{}
	for i, a := range cmd.Args {
		if i < len(pos) {
			argVals[a.Name] = pos[i]
		} else if a.Required {
			return fail(1, "%q requires argument <%s>. Usage: %s", cmd.Name, a.Name, usageLine(cmd))
		}
	}

	cfg := loadConfig(flags)

	// Split typed flags into request body vs query, plus specials.
	flagBody := map[string]any{}
	query := url.Values{}
	transcriptFmt := "json"
	for _, f := range cmd.Flags {
		v, ok := flags[f.Name]
		if !ok {
			continue
		}
		switch f.Dest {
		case "body":
			flagBody[f.Name] = coerce(f.Type, v)
		case "query":
			query.Set(f.Name, v)
		case "special":
			if f.Name == "format" {
				transcriptFmt = v
			}
		}
	}

	return execute(cfg, cmd, argVals, flags["json"], flagBody, query, transcriptFmt)
}

func execute(cfg *Config, cmd *Cmd, argVals map[string]string, rawJSON string, flagBody map[string]any, query url.Values, transcriptFmt string) int {
	// Transcript format toggles path suffix and output kind.
	kind := cmd.Kind
	pathCmd := *cmd
	if cmd.Name == "recordings transcript" {
		switch transcriptFmt {
		case "", "json":
			kind = "json"
		case "txt", "vtt", "srt":
			pathCmd.Path = cmd.Path + "." + transcriptFmt
			kind = "text"
		default:
			return fail(1, "invalid --format %q (want json|txt|vtt|srt)", transcriptFmt)
		}
	}

	u, err := buildURL(cfg, &pathCmd, argVals, query)
	if err != nil {
		return fail(1, "%s", err.Error())
	}

	var body []byte
	if cmd.Body || len(flagBody) > 0 {
		body, err = buildBody(rawJSON, flagBody)
		if err != nil {
			return fail(1, "%s", err.Error())
		}
	} else if strings.TrimSpace(rawJSON) != "" {
		return fail(1, "%q does not accept a request body", cmd.Name)
	}

	if cfg.DryRun {
		if err := dryRun(cmd.Method, u, body, cfg.APIVersion); err != nil {
			return fail(1, "%s", err.Error())
		}
		return 0
	}
	if cfg.Token == "" {
		return fail(1, "no token: set GRAIN_TOKEN (or pass --token). Use --dry-run to preview without one.")
	}

	// Paginated list + --page-all: stream NDJSON, following the cursor.
	if cfg.PageAll && cmd.List != "" {
		return paginate(cfg, cmd, u, body)
	}

	accept := "application/json"
	if kind == "text" || kind == "binary" {
		accept = "*/*"
	}
	resp, err := cfg.do(cmd.Method, u, body, accept)
	if err != nil {
		return fail(3, "request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return apiError(resp)
	}

	switch kind {
	case "binary":
		return writeBinary(cfg, resp)
	case "text":
		if _, err := io.Copy(os.Stdout, resp.Body); err != nil {
			return fail(3, "reading response: %v", err)
		}
		return 0
	default: // json
		var v any
		if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
			return fail(3, "decoding JSON response: %v", err)
		}
		// For a list envelope, --fields prunes the items, not the wrapper
		// (matches --page-all), so `--fields id` keeps {list:[...], cursor}.
		if cmd.List != "" {
			if err := cfg.emitList(v, cmd.List); err != nil {
				return fail(1, "%s", err.Error())
			}
			return 0
		}
		if err := cfg.emitJSON(v); err != nil {
			return fail(1, "%s", err.Error())
		}
		return 0
	}
}

func paginate(cfg *Config, cmd *Cmd, u string, body []byte) int {
	obj := map[string]any{}
	if body != nil {
		_ = json.Unmarshal(body, &obj)
	}
	paths := parseFields(cfg.Fields)
	enc := json.NewEncoder(os.Stdout) // compact: NDJSON is one object per line
	for {
		b, _ := json.Marshal(obj)
		resp, err := cfg.do(cmd.Method, u, b, "application/json")
		if err != nil {
			return fail(3, "request failed: %v", err)
		}
		if resp.StatusCode >= 400 {
			return apiError(resp)
		}
		var page map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
			resp.Body.Close()
			return fail(3, "decoding JSON response: %v", err)
		}
		resp.Body.Close()
		if items, ok := page[cmd.List].([]any); ok {
			for _, it := range items {
				if len(paths) > 0 {
					it = pruneValue(it, paths)
				}
				if err := enc.Encode(it); err != nil {
					return fail(1, "%s", err.Error())
				}
			}
		}
		cursor, _ := page["cursor"].(string)
		if cursor == "" {
			return 0
		}
		obj["cursor"] = cursor
	}
}

func writeBinary(cfg *Config, resp *http.Response) int {
	out := os.Stdout
	if cfg.Out != "" {
		f, err := os.Create(cfg.Out)
		if err != nil {
			return fail(1, "creating --out file: %v", err)
		}
		defer f.Close()
		if _, err := io.Copy(f, resp.Body); err != nil {
			return fail(3, "writing file: %v", err)
		}
		fmt.Fprintf(os.Stderr, "grain: wrote %s\n", cfg.Out)
		return 0
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		return fail(3, "writing output: %v", err)
	}
	return 0
}

func apiError(resp *http.Response) int {
	raw, _ := io.ReadAll(resp.Body)
	env := map[string]any{"status": resp.StatusCode}
	var parsed any
	if json.Unmarshal(raw, &parsed) == nil {
		env["body"] = parsed
	} else if len(raw) > 0 {
		env["body"] = string(raw)
	}
	env["message"] = http.StatusText(resp.StatusCode)
	enc := json.NewEncoder(os.Stderr)
	enc.SetIndent("", "  ")
	_ = enc.Encode(map[string]any{"error": env})
	if resp.StatusCode >= 500 {
		return 3
	}
	return 2
}

func loadConfig(flags map[string]string) *Config {
	timeout := 60 * time.Second
	if v, ok := flags["timeout"]; ok {
		if s, err := strconv.Atoi(v); err == nil && s > 0 {
			timeout = time.Duration(s) * time.Second
		}
	}
	token := envOr("GRAIN_TOKEN", "")
	if v, ok := flags["token"]; ok {
		token = v
	}
	cfg := &Config{
		BaseURL:    envOr("GRAIN_BASE_URL", "https://api.grain.com"),
		Token:      token,
		APIVersion: envOr("GRAIN_API_VERSION", "2025-10-31"),
		Timeout:    timeout,
		DryRun:     flags["dry-run"] == "true",
		PageAll:    flags["page-all"] == "true",
		Raw:        flags["raw"] == "true",
		Fields:     flags["fields"],
		Out:        flags["out"],
	}
	cfg.client = &http.Client{Timeout: cfg.Timeout}
	return cfg
}

// parseArgs is a permissive parser: flags and positionals may interleave.
// Unknown flags are rejected to surface hallucinated options early.
func parseArgs(tokens []string, known map[string]bool) (map[string]string, []string, error) {
	flags := map[string]string{}
	var pos []string
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		if t == "--" {
			pos = append(pos, tokens[i+1:]...)
			break
		}
		if len(t) > 1 && t[0] == '-' {
			name := strings.TrimLeft(t, "-")
			val, hasEq := "", false
			if idx := strings.IndexByte(name, '='); idx >= 0 {
				val, name, hasEq = name[idx+1:], name[:idx], true
			}
			takesVal, ok := known[name]
			if !ok {
				return nil, nil, fmt.Errorf("unknown flag --%s. Valid: %s", name, knownList(known))
			}
			if takesVal && !hasEq {
				if i+1 >= len(tokens) {
					return nil, nil, fmt.Errorf("flag --%s needs a value", name)
				}
				val = tokens[i+1]
				i++
			}
			if takesVal || hasEq {
				flags[name] = val
			} else {
				flags[name] = "true"
			}
		} else {
			pos = append(pos, t)
		}
	}
	return flags, pos, nil
}

func coerce(typ, v string) any {
	switch typ {
	case "bool":
		return v == "true" || v == ""
	case "int":
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return v
}

func knownList(known map[string]bool) string {
	var names []string
	for k := range known {
		names = append(names, "--"+k)
	}
	sort.Strings(names)
	return strings.Join(names, " ")
}

func usageLine(c *Cmd) string {
	s := "grain " + c.Name
	for _, a := range c.Args {
		if a.Required {
			s += " <" + a.Name + ">"
		} else {
			s += " [" + a.Name + "]"
		}
	}
	return s
}

func printHelp(argv []string) {
	// `grain help <command>` shows one command in detail.
	if len(argv) > 1 {
		if c, _ := findCmd(argv[1:]); c != nil {
			fmt.Printf("%s\n  %s\n\n  Method: %s %s\n", usageLine(c), c.Summary, c.Method, c.Path)
			for _, a := range c.Args {
				fmt.Printf("  arg  <%s>  %s\n", a.Name, a.Help)
			}
			for _, f := range c.Flags {
				fmt.Printf("  flag --%s  %s\n", f.Name, f.Help)
			}
			return
		}
	}
	fmt.Print(`grain — a lightweight CLI for the Grain API, built for agents.

Usage: grain <command> [args] [flags]

Auth: set GRAIN_TOKEN (Personal or Workspace access token).
Docs: 'grain schema' prints the full command catalog as JSON.

Global flags:
  --json <literal|@file|->  Request body as raw JSON (blends with typed flags).
  --fields <a,b,c.d>        Keep only these dotted paths in the response.
  --page-all                Follow the cursor and stream all items as NDJSON.
  --dry-run                 Print the request (token redacted); make no call.
  --raw                     Compact JSON output (no indentation).
  --out <file>              Write binary output to a file.
  --timeout <secs>          HTTP timeout (default 60).
  --token <token>           Override GRAIN_TOKEN.

Commands:
`)
	for _, c := range commands {
		fmt.Printf("  %-24s %s\n", c.Name, c.Summary)
	}
	fmt.Println("\nRun `grain help <command>` for details.")
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func fail(code int, format string, a ...any) int {
	env := map[string]any{"error": map[string]any{"message": fmt.Sprintf(format, a...)}}
	enc := json.NewEncoder(os.Stderr)
	enc.SetIndent("", "  ")
	_ = enc.Encode(env)
	return code
}
