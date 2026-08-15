package main

import (
	"encoding/json"
	"os"
)

// emitSchema prints the full command catalog as JSON so an agent can
// self-serve documentation without preloaded context.
func emitSchema() error {
	type schemaArg struct {
		Name     string `json:"name"`
		Required bool   `json:"required"`
		Help     string `json:"help"`
	}
	type schemaFlag struct {
		Name string `json:"name"`
		Dest string `json:"dest"`
		Type string `json:"type"`
		Help string `json:"help"`
	}
	type schemaCmd struct {
		Name        string       `json:"name"`
		Summary     string       `json:"summary"`
		Method      string       `json:"method"`
		Path        string       `json:"path"`
		Args        []schemaArg  `json:"args,omitempty"`
		Flags       []schemaFlag `json:"flags,omitempty"`
		AcceptsBody bool         `json:"accepts_body"`
		Paginated   bool         `json:"paginated"`
		Kind        string       `json:"output"`
	}
	prefix := func(p string) string {
		if p == "" {
			return defaultV2Prefix
		}
		return p
	}
	out := struct {
		Tool        string      `json:"tool"`
		BaseURL     string      `json:"base_url"`
		AuthEnv     string      `json:"auth_env"`
		GlobalFlags []string    `json:"global_flags"`
		Commands    []schemaCmd `json:"commands"`
	}{
		Tool:    "grain",
		BaseURL: envOr("GRAIN_BASE_URL", "https://api.grain.com"),
		AuthEnv: "GRAIN_TOKEN",
		GlobalFlags: []string{
			"--json <literal|@file|->", "--fields <a,b,c.d>", "--page-all",
			"--dry-run", "--raw", "--out <file>", "--timeout <secs>", "--token <t>",
		},
	}
	for _, c := range commands {
		sc := schemaCmd{
			Name: c.Name, Summary: c.Summary, Method: c.Method,
			Path: prefix(c.Prefix) + c.Path, AcceptsBody: c.Body,
			Paginated: c.List != "", Kind: kindOr(c.Kind),
		}
		for _, a := range c.Args {
			sc.Args = append(sc.Args, schemaArg{a.Name, a.Required, a.Help})
		}
		for _, f := range c.Flags {
			sc.Flags = append(sc.Flags, schemaFlag{f.Name, f.Dest, f.Type, f.Help})
		}
		out.Commands = append(out.Commands, sc)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func kindOr(k string) string {
	if k == "" {
		return "json"
	}
	return k
}
