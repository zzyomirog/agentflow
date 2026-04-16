package config

import (
	"fmt"
	"sort"
	"strings"
)

var ValidTools = []string{"cursor", "codex", "claude", "gemini"}

var ToolDirs = map[string]string{
	"cursor": ".cursor",
	"codex":  ".codex",
	"claude": ".claude",
	"gemini": ".gemini",
}

func ParseTools(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("--tools is required")
	}
	if raw == "all" {
		out := append([]string(nil), ValidTools...)
		return out, nil
	}
	set := map[string]struct{}{}
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(strings.ToLower(p))
		if p == "" {
			continue
		}
		if _, ok := ToolDirs[p]; !ok {
			return nil, fmt.Errorf("invalid tool: %s", p)
		}
		set[p] = struct{}{}
	}
	if len(set) == 0 {
		return nil, fmt.Errorf("--tools is required")
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out, nil
}
