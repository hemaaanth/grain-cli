package main

import (
	"fmt"
	"strings"
)

// validatePathArg treats agent input as adversarial (per the agent-CLI guide).
// Path args become URL path segments, so reject anything that could break out
// of the segment or smuggle traversal / pre-encoding. Clean values are
// url.PathEscape'd by the caller, which handles spaces and the like.
func validatePathArg(name, val string) error {
	if val == "" {
		return fmt.Errorf("%s is required and must be non-empty", name)
	}
	if len(val) > 256 {
		return fmt.Errorf("%s is too long (max 256 chars)", name)
	}
	for _, r := range val {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%s contains a control character", name)
		}
	}
	for _, bad := range []string{"/", "\\", "..", "%"} {
		if strings.Contains(val, bad) {
			return fmt.Errorf("%s contains disallowed sequence %q", name, bad)
		}
	}
	return nil
}
