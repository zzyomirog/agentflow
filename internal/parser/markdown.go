package parser

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Requirement struct {
	Name      string
	Text      string
	Scenarios []string
}

type Spec struct {
	Name         string
	Purpose      string
	Requirements []Requirement
}

type UseCase struct {
	ID, Title, Scenario, Acceptance string
}

type Delta struct {
	Operation, Spec, Description, Requirement string
}

type Change struct {
	ID          int
	DirName     string
	Name        string
	Title       string
	Why         string
	WhatChanges string
	UseCases    []UseCase
	Deltas      []Delta
}

type TaskStats struct {
	Done, Total int
	Incomplete  []string
	ByUC        map[string][]string
}

func read(path string) (string, error) { b, err := os.ReadFile(path); return string(b), err }

func ParseSpecFile(path string) (Spec, error) {
	t, err := read(path)
	if err != nil {
		return Spec{}, err
	}
	lines := strings.Split(t, "\n")
	s := Spec{}
	if len(lines) > 0 && strings.HasPrefix(lines[0], "# ") {
		s.Name = strings.TrimSuffix(strings.TrimPrefix(lines[0], "# "), " Specification")
	}
	s.Purpose = section(lines, "## Purpose")
	reqRe := regexp.MustCompile(`^### Requirement: (.+)$`)
	scRe := regexp.MustCompile(`^#### Scenario: (.+)$`)
	var cur *Requirement
	for _, ln := range lines {
		if m := reqRe.FindStringSubmatch(ln); m != nil {
			r := Requirement{Name: strings.TrimSpace(m[1])}
			s.Requirements = append(s.Requirements, r)
			cur = &s.Requirements[len(s.Requirements)-1]
			continue
		}
		if cur != nil {
			if m := scRe.FindStringSubmatch(ln); m != nil {
				cur.Scenarios = append(cur.Scenarios, strings.TrimSpace(m[1]))
				continue
			}
			if strings.TrimSpace(ln) != "" && !strings.HasPrefix(ln, "### ") && !strings.HasPrefix(ln, "## ") {
				cur.Text += strings.TrimSpace(ln) + "\n"
			}
		}
	}
	for i := range s.Requirements {
		s.Requirements[i].Text = strings.TrimSpace(s.Requirements[i].Text)
	}
	return s, nil
}

func section(lines []string, h string) string {
	idx := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == h {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ""
	}
	var b strings.Builder
	for i := idx + 1; i < len(lines); i++ {
		ln := lines[i]
		if strings.HasPrefix(ln, "## ") {
			break
		}
		b.WriteString(ln + "\n")
	}
	return strings.TrimSpace(b.String())
}

func ParseChangeProposal(path, dirName string, id int) (Change, error) {
	t, err := read(path)
	if err != nil {
		return Change{}, err
	}
	lines := strings.Split(t, "\n")
	c := Change{ID: id, DirName: dirName, Title: strings.TrimSpace(strings.TrimPrefix(lines[0], "# Change:"))}
	c.Name = section(lines, "## Name")
	c.Why = section(lines, "## Why")
	c.WhatChanges = section(lines, "## What Changes")
	deltaRe := regexp.MustCompile(`^- (ADDED|MODIFIED|REMOVED|RENAMED)\s+([^:]+):\s*(.+)$`)
	for _, ln := range strings.Split(c.WhatChanges, "\n") {
		if m := deltaRe.FindStringSubmatch(strings.TrimSpace(ln)); m != nil {
			c.Deltas = append(c.Deltas, Delta{Operation: m[1], Spec: strings.TrimSpace(m[2]), Description: strings.TrimSpace(m[3])})
		}
	}
	ucID := regexp.MustCompile(`^### (UC-[0-9]+):\s*(.+)$`)
	var cur *UseCase
	for _, ln := range lines {
		if m := ucID.FindStringSubmatch(ln); m != nil {
			c.UseCases = append(c.UseCases, UseCase{ID: m[1], Title: m[2]})
			cur = &c.UseCases[len(c.UseCases)-1]
			continue
		}
		if cur != nil {
			if strings.HasPrefix(strings.TrimSpace(ln), "- Scenario:") {
				cur.Scenario = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(ln), "- Scenario:"))
			}
			if strings.HasPrefix(strings.TrimSpace(ln), "- Acceptance Test:") {
				cur.Acceptance = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(ln), "- Acceptance Test:"))
			}
		}
	}
	return c, nil
}

func ParseTasks(path string) (TaskStats, error) {
	f, err := os.Open(path)
	if err != nil {
		return TaskStats{}, err
	}
	defer f.Close()
	st := TaskStats{ByUC: map[string][]string{}}
	sc := bufio.NewScanner(f)
	uc := ""
	for sc.Scan() {
		ln := sc.Text()
		if strings.HasPrefix(ln, "### UC-") {
			uc = strings.TrimSpace(strings.TrimPrefix(strings.SplitN(ln, ":", 2)[0], "### "))
		}
		if strings.HasPrefix(strings.TrimSpace(ln), "- [") {
			st.Total++
			done := strings.Contains(ln, "[x]") || strings.Contains(ln, "[X]")
			if done {
				st.Done++
			} else {
				st.Incomplete = append(st.Incomplete, strings.TrimSpace(ln))
			}
			if uc != "" {
				st.ByUC[uc] = append(st.ByUC[uc], ln)
			}
		}
	}
	return st, sc.Err()
}

func DiscoverActiveChanges(agentflowDir string) ([]string, error) {
	base := filepath.Join(agentflowDir, "changes")
	ents, err := os.ReadDir(base)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range ents {
		if e.IsDir() && e.Name() != "archive" {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

func ParseDeltaSpec(path string) (map[string][]string, error) {
	t, err := read(path)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{"ADDED": {}, "MODIFIED": {}, "REMOVED": {}, "RENAMED": {}}
	sec := ""
	for _, ln := range strings.Split(t, "\n") {
		ln = strings.TrimSpace(ln)
		switch ln {
		case "## ADDED Requirements":
			sec = "ADDED"
			continue
		case "## MODIFIED Requirements":
			sec = "MODIFIED"
			continue
		case "## REMOVED Requirements":
			sec = "REMOVED"
			continue
		case "## RENAMED Requirements":
			sec = "RENAMED"
			continue
		}
		if strings.HasPrefix(ln, "### Requirement:") {
			out[sec] = append(out[sec], strings.TrimSpace(strings.TrimPrefix(ln, "### Requirement:")))
		}
		if sec == "RENAMED" && strings.HasPrefix(ln, "- FROM:") {
			out[sec] = append(out[sec], ln)
		}
		if sec == "RENAMED" && strings.HasPrefix(ln, "- TO:") {
			out[sec] = append(out[sec], ln)
		}
	}
	return out, nil
}

func ReadSpec(path string) (string, error) { return read(path) }
func Write(path, txt string) error         { return os.WriteFile(path, []byte(txt), 0o644) }
func Exists(path string) bool              { _, err := os.Stat(path); return err == nil }
func ParseChangeDirName(dir string) (int, string, error) {
	var id int
	var name string
	_, err := fmt.Sscanf(dir, "%d-%s", &id, &name)
	return id, name, err
}
