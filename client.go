package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const defaultV2Prefix = "/_/public-api/v2"

type Config struct {
	BaseURL    string
	Token      string
	APIVersion string
	Timeout    time.Duration
	DryRun     bool
	PageAll    bool
	Raw        bool
	Fields     string
	Out        string
	client     *http.Client
}

// buildURL fills {arg} placeholders with validated, escaped values.
func buildURL(cfg *Config, c *Cmd, argVals map[string]string, query url.Values) (string, error) {
	prefix := c.Prefix
	if prefix == "" {
		prefix = defaultV2Prefix
	}
	path := c.Path
	for _, a := range c.Args {
		v := argVals[a.Name]
		if err := validatePathArg(a.Name, v); err != nil {
			return "", err
		}
		path = strings.Replace(path, "{"+a.Name+"}", url.PathEscape(v), 1)
	}
	if strings.Contains(path, "{") {
		return "", fmt.Errorf("internal: unfilled path placeholder in %q", path)
	}
	u := strings.TrimRight(cfg.BaseURL, "/") + prefix + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	return u, nil
}

// buildBody parses --json input (literal, @file, or "-" for stdin), then
// merges typed flag fields on top. Returns nil when there is no body.
func buildBody(rawJSON string, flagBody map[string]any) ([]byte, error) {
	obj := map[string]any{}
	raw := strings.TrimSpace(rawJSON)
	if raw != "" {
		var src []byte
		var err error
		switch {
		case raw == "-":
			src, err = io.ReadAll(os.Stdin)
		case strings.HasPrefix(raw, "@"):
			src, err = os.ReadFile(raw[1:])
		default:
			src = []byte(raw)
		}
		if err != nil {
			return nil, fmt.Errorf("reading --json: %w", err)
		}
		if err := json.Unmarshal(src, &obj); err != nil {
			return nil, fmt.Errorf("--json is not a valid JSON object: %w", err)
		}
	}
	for k, v := range flagBody {
		obj[k] = v
	}
	if len(obj) == 0 {
		return nil, nil
	}
	return json.Marshal(obj)
}

// do sends the request with rate-limit (429) and transient-5xx retries.
// accept sets the Accept header; text/binary endpoints reject application/json.
func (cfg *Config) do(method, u string, body []byte, accept string) (*http.Response, error) {
	if accept == "" {
		accept = "application/json"
	}
	const maxRetries = 5
	for attempt := 0; ; attempt++ {
		var r io.Reader
		if body != nil {
			r = bytes.NewReader(body)
		}
		req, err := http.NewRequest(method, u, r)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+cfg.Token)
		req.Header.Set("Public-Api-Version", cfg.APIVersion)
		req.Header.Set("Accept", accept)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := cfg.client.Do(req)
		if err != nil {
			return nil, err
		}
		retryable := resp.StatusCode == 429 || resp.StatusCode == 502 || resp.StatusCode == 503 || resp.StatusCode == 504
		if !retryable || attempt >= maxRetries {
			return resp, nil
		}
		wait := backoff(resp, attempt)
		resp.Body.Close()
		fmt.Fprintf(os.Stderr, "grain: %d from API, retrying in %s (attempt %d/%d)\n", resp.StatusCode, wait, attempt+1, maxRetries)
		time.Sleep(wait)
	}
}

func backoff(resp *http.Response, attempt int) time.Duration {
	if ra := resp.Header.Get("Retry-After"); ra != "" {
		if secs, err := strconv.Atoi(strings.TrimSpace(ra)); err == nil && secs >= 0 {
			return time.Duration(secs) * time.Second
		}
	}
	d := time.Duration(1<<attempt) * time.Second
	if d > 30*time.Second {
		d = 30 * time.Second
	}
	return d
}

// dryRun prints the request that would be sent, token redacted, and returns.
func dryRun(method, u string, body []byte, version string) error {
	out := map[string]any{
		"method": method,
		"url":    u,
		"headers": map[string]string{
			"Authorization":      "Bearer ***redacted***",
			"Public-Api-Version": version,
		},
	}
	if body != nil {
		var b any
		_ = json.Unmarshal(body, &b)
		out["body"] = b
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// emitJSON prunes to --fields (if set) and pretty-prints unless --raw.
func (cfg *Config) emitJSON(v any) error {
	if paths := parseFields(cfg.Fields); len(paths) > 0 {
		v = pruneValue(v, paths)
	}
	enc := json.NewEncoder(os.Stdout)
	if !cfg.Raw {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(v)
}

// emitList prints a list envelope, applying --fields to the items array only
// (the wrapper and cursor are preserved).
func (cfg *Config) emitList(v any, listKey string) error {
	if paths := parseFields(cfg.Fields); len(paths) > 0 {
		if m, ok := v.(map[string]any); ok {
			if items, ok := m[listKey].([]any); ok {
				for i := range items {
					items[i] = pruneValue(items[i], paths)
				}
			}
		}
	}
	enc := json.NewEncoder(os.Stdout)
	if !cfg.Raw {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(v)
}

func parseFields(s string) [][]string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var out [][]string
	for _, f := range strings.Split(s, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		out = append(out, strings.Split(f, "."))
	}
	return out
}

// pruneValue keeps only the listed dotted paths, recursing into arrays.
func pruneValue(v any, paths [][]string) any {
	switch t := v.(type) {
	case []any:
		out := make([]any, len(t))
		for i := range t {
			out[i] = pruneValue(t[i], paths)
		}
		return out
	case map[string]any:
		leaf := map[string]bool{}
		byHead := map[string][][]string{}
		for _, p := range paths {
			if len(p) == 0 {
				continue
			}
			if len(p) == 1 {
				leaf[p[0]] = true
			} else {
				byHead[p[0]] = append(byHead[p[0]], p[1:])
			}
		}
		out := map[string]any{}
		for k, val := range t {
			if leaf[k] {
				out[k] = val
			} else if sub, ok := byHead[k]; ok {
				out[k] = pruneValue(val, sub)
			}
		}
		return out
	default:
		return v
	}
}
