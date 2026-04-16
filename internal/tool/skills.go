package tool

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/example/agentflow/internal/config"
	"github.com/example/agentflow/internal/skill"
)

func DetectConfiguredTools(root string) []string {
	var out []string
	for _, t := range config.ValidTools {
		d := filepath.Join(root, config.ToolDirs[t])
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			out = append(out, t)
		}
	}
	return out
}

func WriteToolSkills(root string, tools []string) error {
	for _, t := range tools {
		base := filepath.Join(root, config.ToolDirs[t], "skills")
		all := append([]string{}, skill.WorkflowSkills...)
		all = append(all, skill.AuxiliarySkills...)
		all = append(all, skill.WorktreeSkill)
		for _, s := range all {
			dir := filepath.Join(base, s)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			doc, _ := skill.SkillDoc(s)
			if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(doc+"\n"), 0o644); err != nil {
				return err
			}
			if s == "rationale-map-writer" {
				for p, c := range skill.RationaleBundle() {
					fp := filepath.Join(dir, p)
					if err := os.MkdirAll(filepath.Dir(fp), 0o755); err != nil {
						return err
					}
					if err := os.WriteFile(fp, []byte(c), 0o644); err != nil {
						return err
					}
				}
			}
			if s == "confluence-template-editor" {
				for p, c := range skill.ConfluenceBundle() {
					fp := filepath.Join(dir, p)
					if err := os.MkdirAll(filepath.Dir(fp), 0o755); err != nil {
						return err
					}
					if err := os.WriteFile(fp, []byte(c), 0o644); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

type ReviewOutput struct {
	Session         string              `json:"session"`
	TimelineSummary []string            `json:"timeline_summary"`
	ToolActivity    map[string]int      `json:"tool_activity"`
	FileChanges     []map[string]string `json:"file_changes"`
	Limitations     []string            `json:"limitations"`
	PatchContent    []map[string]string `json:"patch_content,omitempty"`
}

func ReviewJSONL(path string, showPatches bool) (ReviewOutput, error) {
	f, err := os.Open(path)
	if err != nil {
		return ReviewOutput{}, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	out := ReviewOutput{ToolActivity: map[string]int{}}
	patchRe := regexp.MustCompile(`\*\*\* (Add|Update|Delete) File: (.+)$`)
	seenFiles := map[string]bool{}
	for sc.Scan() {
		line := sc.Bytes()
		var m map[string]any
		if err := json.Unmarshal(line, &m); err != nil {
			continue
		}
		t, _ := m["type"].(string)
		switch t {
		case "session_meta":
			if out.Session == "" {
				if id, _ := m["session_id"].(string); id != "" {
					out.Session = id
				} else {
					out.Session = "primary"
				}
			}
		case "turn_context":
			out.TimelineSummary = append(out.TimelineSummary, "turn_context")
		case "response_item", "event_msg", "compacted":
			out.TimelineSummary = append(out.TimelineSummary, t)
		}
		s, _ := json.Marshal(m)
		for _, mm := range patchRe.FindAllStringSubmatch(string(s), -1) {
			op := strings.ToLower(mm[1])
			fp := mm[2]
			if !seenFiles[fp] {
				out.FileChanges = append(out.FileChanges, map[string]string{"file": fp, "operation": op})
				seenFiles[fp] = true
			}
			if showPatches {
				out.PatchContent = append(out.PatchContent, map[string]string{"file": fp, "operation": op, "excerpt": mm[0]})
			}
		}
	}
	out.Limitations = []string{
		"Encrypted reasoning cannot be read directly.",
		"Command side effects are potential unless confirmed by structured patch/apply output.",
		"Compacted history may omit earlier detailed context.",
	}
	sort.Strings(out.TimelineSummary)
	return out, sc.Err()
}

type Worktree struct{ Path, Source string }

func WorktreePaths(repoRoot string) ([]Worktree, error) {
	cmd := exec.Command("git", "worktree", "list", "--porcelain")
	cmd.Dir = repoRoot
	b, err := cmd.Output()
	if err != nil {
		return []Worktree{{Path: repoRoot, Source: "main"}}, nil
	}
	var out []Worktree
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "worktree ") {
			p := strings.TrimSpace(strings.TrimPrefix(line, "worktree "))
			s := "worktree"
			if filepath.Clean(p) == filepath.Clean(repoRoot) {
				s = "main"
			}
			out = append(out, Worktree{Path: p, Source: s})
		}
	}
	if len(out) == 0 {
		out = append(out, Worktree{Path: repoRoot, Source: "main"})
	}
	return out, nil
}

func ParseIDName(dir string) (int, string, error) {
	var id int
	var name string
	_, err := fmt.Sscanf(dir, "%d-%s", &id, &name)
	if err != nil || id <= 0 || name == "" {
		return 0, "", fmt.Errorf("bad change dir: %s", dir)
	}
	return id, name, nil
}
