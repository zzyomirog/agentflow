package cli

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/example/agentflow/internal/config"
	"github.com/example/agentflow/internal/confluence"
	"github.com/example/agentflow/internal/fs"
	"github.com/example/agentflow/internal/output"
	"github.com/example/agentflow/internal/parser"
	"github.com/example/agentflow/internal/specmerge"
	"github.com/example/agentflow/internal/template"
	"github.com/example/agentflow/internal/tool"
	"github.com/example/agentflow/internal/validator"
)

var version = "0.1.0"

func NewRootCmd() *cobra.Command {
	var noColor bool
	cmd := &cobra.Command{Use: "agentflow", Short: "AgentFlow CLI", Version: version}
	cmd.PersistentFlags().BoolVar(&noColor, "no-color", false, "disable ANSI color")
	p := output.New(noColor)
	cmd.AddCommand(initCmd(p), updateCmd(p), listCmd(p), specCmd(p), showCmd(p), validateCmd(p), archiveCmd(p), confluenceCmd(), reviewCmd())
	return cmd
}

func initCmd(p output.Printer) *cobra.Command {
	var toolsRaw string
	c := &cobra.Command{Use: "init [path]", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		path := "."
		if len(args) == 1 {
			path = args[0]
		}
		tools, err := config.ParseTools(toolsRaw)
		if err != nil {
			return err
		}
		abs, _ := filepath.Abs(path)
		p.Info("Initializing: " + abs)
		for _, d := range []string{"agentflow", "agentflow/specs", "agentflow/changes", "agentflow/changes/archive"} {
			if err := fs.EnsureDir(filepath.Join(abs, d)); err != nil {
				return err
			}
		}
		if err := fs.UpdateManagedBlock(filepath.Join(abs, "AGENTS.md"), template.RootManagedBlock(), template.ManagedStart, template.ManagedEnd); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(abs, "agentflow/AGENTS.md"), []byte(template.AgentflowAGENTS()), 0o644); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(abs, "agentflow/project.md"), []byte(template.ProjectTemplate()), 0o644); err != nil {
			return err
		}
		if err := tool.WriteToolSkills(abs, tools); err != nil {
			return err
		}
		p.Success("Initialized successfully")
		p.Info("Tools: " + strings.Join(tools, ", "))
		fmt.Println("Next: create change folder under agentflow/changes and run agentflow validate")
		return nil
	}}
	c.Flags().StringVar(&toolsRaw, "tools", "", "tool list (all|cursor,codex,claude,gemini)")
	_ = c.MarkFlagRequired("tools")
	return c
}

func updateCmd(p output.Printer) *cobra.Command {
	return &cobra.Command{Use: "update [path]", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		path := "."
		if len(args) == 1 {
			path = args[0]
		}
		abs, _ := filepath.Abs(path)
		tools := tool.DetectConfiguredTools(abs)
		if err := fs.UpdateManagedBlock(filepath.Join(abs, "AGENTS.md"), template.RootManagedBlock(), template.ManagedStart, template.ManagedEnd); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(abs, "agentflow/AGENTS.md"), []byte(template.AgentflowAGENTS()), 0o644); err != nil {
			return err
		}
		if err := tool.WriteToolSkills(abs, tools); err != nil {
			return err
		}
		p.Success("Updated AgentFlow files and regenerated skills")
		return nil
	}}
}

type listed struct {
	Dir        string `json:"dirName"`
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	TasksDone  int    `json:"tasksDone"`
	TasksTotal int    `json:"tasksTotal"`
	SpecCount  int    `json:"specCount"`
	Source     string `json:"source"`
	Status     string `json:"status,omitempty"`
}

func listCmd(p output.Printer) *cobra.Command {
	var all, jsonOut, specs bool
	c := &cobra.Command{Use: "list", RunE: func(cmd *cobra.Command, args []string) error {
		if specs && (all || jsonOut) {
			return fmt.Errorf("--specs cannot be combined with --all or --json")
		}
		afDir, err := fs.FindFlowSpecDir(".")
		if err != nil {
			return err
		}
		repoRoot := filepath.Dir(afDir)
		if specs {
			return listSpecs(afDir)
		}
		changes, maxID, err := collectChanges(repoRoot, all)
		if err != nil {
			return err
		}
		if jsonOut {
			payload := map[string]any{"changes": changes}
			if all {
				payload["nextProposalId"] = maxID + 1
			}
			return output.PrintJSON(payload)
		}
		for _, ch := range changes {
			line := fmt.Sprintf("%d\t%s\t%s\t%d/%d\t%d\t%s", ch.ID, ch.Name, ch.Title, ch.TasksDone, ch.TasksTotal, ch.SpecCount, ch.Source)
			if all {
				line += "\t" + ch.Status
			}
			fmt.Println(line)
		}
		return nil
	}}
	c.Flags().BoolVar(&all, "all", false, "include archive")
	c.Flags().BoolVar(&jsonOut, "json", false, "json")
	c.Flags().BoolVar(&specs, "specs", false, "list specs")
	return c
}

func listSpecs(agentflowDir string) error {
	entries, err := os.ReadDir(filepath.Join(agentflowDir, "specs"))
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		_, err := os.Stat(filepath.Join(agentflowDir, "specs", e.Name(), "spec.md"))
		ok := err == nil
		fmt.Printf("%s\tspec.md=%v\n", e.Name(), ok)
	}
	return nil
}

func specCmd(p output.Printer) *cobra.Command {
	c := &cobra.Command{Use: "spec"}
	c.AddCommand(&cobra.Command{Use: "list", RunE: func(cmd *cobra.Command, args []string) error {
		af, err := fs.FindFlowSpecDir(".")
		if err != nil {
			return err
		}
		return listSpecs(af)
	}})
	return c
}

func showCmd(p output.Printer) *cobra.Command {
	var typ string
	var jsonOut, deltasOnly bool
	c := &cobra.Command{Use: "show <target>", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		target := args[0]
		af, err := fs.FindFlowSpecDir(".")
		if err != nil {
			return err
		}
		repo := filepath.Dir(af)
		if typ == "spec" {
			return showSpec(af, target, jsonOut)
		}
		ch, _, err := findChange(repo, target)
		if err != nil {
			return err
		}
		if jsonOut {
			return output.PrintJSON(ch)
		}
		fmt.Printf("Change: %s (%s)\n", ch.Dir, ch.Source)
		if deltasOnly {
			for _, d := range ch.Parsed.Deltas {
				fmt.Printf("- %s | %s | %s\n", d.Operation, d.Spec, d.Description)
			}
			return nil
		}
		fmt.Println("Why:\n" + ch.Parsed.Why)
		fmt.Println("What Changes:\n" + ch.Parsed.WhatChanges)
		fmt.Println("Deltas:")
		for _, d := range ch.Parsed.Deltas {
			fmt.Printf("- %s %s: %s\n", d.Operation, d.Spec, d.Description)
		}
		fmt.Printf("Tasks: %d/%d\n", ch.Tasks.Done, ch.Tasks.Total)
		fmt.Println("Incomplete:")
		for _, it := range ch.Tasks.Incomplete {
			fmt.Println("- " + it)
		}
		return nil
	}}
	c.Flags().StringVar(&typ, "type", "change", "change|spec")
	c.Flags().BoolVar(&jsonOut, "json", false, "json")
	c.Flags().BoolVar(&deltasOnly, "deltas-only", false, "show deltas only")
	return c
}

func showSpec(agentflowDir, name string, jsonOut bool) error {
	s, err := parser.ParseSpecFile(filepath.Join(agentflowDir, "specs", name, "spec.md"))
	if err != nil {
		return err
	}
	if jsonOut {
		return output.PrintJSON(s)
	}
	fmt.Println("Spec: " + name)
	fmt.Println("Overview:\n" + s.Purpose)
	fmt.Println("Requirements:")
	for _, r := range s.Requirements {
		fmt.Println("- " + r.Name)
	}
	return nil
}

func validateCmd(p output.Printer) *cobra.Command {
	var typ string
	var strict bool
	c := &cobra.Command{Use: "validate [target]", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		af, err := fs.FindFlowSpecDir(".")
		if err != nil {
			return err
		}
		repo := filepath.Dir(af)
		if len(args) == 0 {
			return validateAll(af, repo, strict)
		}
		target := args[0]
		if typ == "spec" {
			s, err := parser.ParseSpecFile(filepath.Join(af, "specs", target, "spec.md"))
			if err != nil {
				return err
			}
			res := validator.ValidateSpec(s, strict)
			return printValidate(res)
		}
		ch, _, err := findChange(repo, target)
		if err != nil {
			return err
		}
		res := validator.ValidateChange(ch.Parsed, &ch.Tasks, strict)
		return printValidate(res)
	}}
	c.Flags().StringVar(&typ, "type", "change", "change|spec")
	c.Flags().BoolVar(&strict, "strict", false, "strict")
	return c
}

func printValidate(res validator.Result) error {
	for _, w := range res.Warnings {
		fmt.Println("WARN: " + w)
	}
	if len(res.Errors) > 0 {
		for _, e := range res.Errors {
			fmt.Println("ERR: " + e)
		}
		return fmt.Errorf("validation failed")
	}
	fmt.Println("OK")
	return nil
}

func archiveCmd(p output.Printer) *cobra.Command {
	var yes, skipSpecs bool
	c := &cobra.Command{Use: "archive <change-id-or-name>", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		af, err := fs.FindFlowSpecDir(".")
		if err != nil {
			return err
		}
		repo := filepath.Dir(af)
		ch, path, err := findChange(repo, args[0])
		if err != nil {
			return err
		}
		if !yes {
			fmt.Printf("Archive %s? [y/N]: ", ch.Dir)
			rd := bufio.NewReader(os.Stdin)
			in, _ := rd.ReadString('\n')
			if strings.ToLower(strings.TrimSpace(in)) != "y" {
				return fmt.Errorf("aborted")
			}
		}
		if ch.Tasks.Total > 0 && ch.Tasks.Done != ch.Tasks.Total {
			return fmt.Errorf("tasks not completed")
		}
		if !skipSpecs {
			deltaSpecs := filepath.Join(path, "specs")
			_ = filepath.Walk(deltaSpecs, func(p string, info os.FileInfo, err error) error {
				if err != nil || info.IsDir() || info.Name() != "spec.md" {
					return nil
				}
				rel, _ := filepath.Rel(deltaSpecs, p)
				capability := strings.Split(rel, string(filepath.Separator))[0]
				deltaText, _ := os.ReadFile(p)
				target := filepath.Join(af, "specs", capability, "spec.md")
				current, _ := os.ReadFile(target)
				merged, err := specmerge.Merge(specmerge.MergeInput{DeltaSpecText: string(deltaText), CurrentSpecText: string(current), TargetExists: parser.Exists(target), SpecName: capability, ChangeName: ch.Parsed.Name})
				if err != nil {
					return err
				}
				if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(target, []byte(merged), 0o644); err != nil {
					return err
				}
				s, err := parser.ParseSpecFile(target)
				if err != nil {
					return err
				}
				if !validator.ValidateSpec(s, false).OK() {
					return fmt.Errorf("merged spec invalid: %s", capability)
				}
				return nil
			})
		}
		dst := filepath.Join(af, "changes", "archive", time.Now().Format("2006-01-02")+"-"+ch.Dir)
		if err := os.Rename(path, dst); err != nil {
			return err
		}
		_ = os.Remove(filepath.Join(dst, "tasks.md"))
		_ = os.RemoveAll(filepath.Join(dst, "specs"))
		fmt.Println("Archived: " + dst)
		return nil
	}}
	c.Flags().BoolVar(&yes, "yes", false, "no prompt")
	c.Flags().BoolVar(&skipSpecs, "skip-specs", false, "skip spec merge")
	return c
}

func confluenceCmd() *cobra.Command {
	var token, username, apiToken string
	c := &cobra.Command{Use: "confluence"}
	g := &cobra.Command{Use: "get-page <page-url>", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		plain, _ := cmd.Flags().GetBool("plain-text")
		auth, err := confluence.ResolveAuth(token, username, apiToken)
		if err != nil {
			return err
		}
		base, id, space, title, err := confluence.ParsePageRef(args[0])
		if err != nil {
			return err
		}
		cl := confluence.Client{HTTP: http.DefaultClient, Base: base, Auth: auth}
		pid, err := cl.ResolvePageID(space, title, id)
		if err != nil {
			return err
		}
		out, err := confluence.GetPage(cl, pid, plain)
		if err != nil {
			return err
		}
		return output.PrintJSON(out)
	}}
	g.Flags().Bool("plain-text", false, "include plain text")
	u := &cobra.Command{Use: "update-page <page-url>", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		auth, err := confluence.ResolveAuth(token, username, apiToken)
		if err != nil {
			return err
		}
		content, _ := cmd.Flags().GetString("content")
		contentFile, _ := cmd.Flags().GetString("content-file")
		stdin, _ := cmd.Flags().GetBool("stdin")
		format, _ := cmd.Flags().GetString("content-format")
		n := 0
		if content != "" {
			n++
		}
		if contentFile != "" {
			n++
		}
		if stdin {
			n++
		}
		if n != 1 {
			return fmt.Errorf("exactly one of --content --content-file --stdin")
		}
		if contentFile != "" {
			b, err := os.ReadFile(contentFile)
			if err != nil {
				return err
			}
			content = string(b)
		}
		if stdin {
			b, err := ioReadAll(os.Stdin)
			if err != nil {
				return err
			}
			content = string(b)
		}
		if format != "storage" && format != "markdown" {
			return fmt.Errorf("invalid --content-format")
		}
		base, id, space, title, err := confluence.ParsePageRef(args[0])
		if err != nil {
			return err
		}
		cl := confluence.Client{HTTP: http.DefaultClient, Base: base, Auth: auth}
		pid, err := cl.ResolvePageID(space, title, id)
		if err != nil {
			return err
		}
		out, err := confluence.UpdatePage(cl, pid, content, format)
		if err != nil {
			return err
		}
		return output.PrintJSON(out)
	}}
	u.Flags().String("content", "", "")
	u.Flags().String("content-file", "", "")
	u.Flags().Bool("stdin", false, "")
	u.Flags().String("content-format", "storage", "storage|markdown")
	for _, cc := range []*cobra.Command{g, u} {
		cc.Flags().StringVar(&token, "confluence-token", "", "")
		cc.Flags().StringVar(&username, "username", "", "")
		cc.Flags().StringVar(&apiToken, "api-token", "", "")
	}
	c.AddCommand(g, u)
	return c
}

func reviewCmd() *cobra.Command {
	var show bool
	c := &cobra.Command{Use: "review <jsonl-file>", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		out, err := tool.ReviewJSONL(args[0], show)
		if err != nil {
			return err
		}
		return output.PrintJSON(out)
	}}
	c.Flags().BoolVar(&show, "show-patches", false, "include patch excerpts")
	return c
}

type foundChange struct {
	listed
	Parsed parser.Change
	Tasks  parser.TaskStats
}

func collectChanges(repo string, includeArchive bool) ([]listed, int, error) {
	wt, _ := tool.WorktreePaths(repo)
	byDir := map[string]listed{}
	maxID := 0
	for _, w := range wt {
		changeDir := filepath.Join(w.Path, "agentflow", "changes")
		ents, err := os.ReadDir(changeDir)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if !e.IsDir() || e.Name() == "archive" {
				continue
			}
			id, name, err := parseIDNameSafe(e.Name())
			if err != nil {
				continue
			}
			if id > maxID {
				maxID = id
			}
			prop := filepath.Join(changeDir, e.Name(), "proposal.md")
			ch, err := parser.ParseChangeProposal(prop, e.Name(), id)
			if err != nil {
				continue
			}
			tasksPath := filepath.Join(changeDir, e.Name(), "tasks.md")
			ts, _ := parser.ParseTasks(tasksPath)
			specCount := countSpecs(filepath.Join(changeDir, e.Name(), "specs"))
			byDir[e.Name()] = listed{Dir: e.Name(), ID: id, Name: name, Title: ch.Title, TasksDone: ts.Done, TasksTotal: ts.Total, SpecCount: specCount, Source: w.Source, Status: "active"}
		}
		if includeArchive {
			arch := filepath.Join(changeDir, "archive")
			aents, _ := os.ReadDir(arch)
			for _, a := range aents {
				if !a.IsDir() {
					continue
				}
				dir := a.Name()
				re := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-(\d+)-(.+)$`)
				m := re.FindStringSubmatch(dir)
				if m == nil {
					continue
				}
				id, _ := strconv.Atoi(m[1])
				name := m[2]
				if id > maxID {
					maxID = id
				}
				byDir[dir] = listed{Dir: dir, ID: id, Name: name, Title: "", TasksDone: 0, TasksTotal: 0, SpecCount: 0, Source: w.Source, Status: "archived"}
			}
		}
	}
	out := make([]listed, 0, len(byDir))
	for _, v := range byDir {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, maxID, nil
}

func findChange(repo, target string) (foundChange, string, error) {
	changes, _, err := collectChanges(repo, false)
	if err != nil {
		return foundChange{}, "", err
	}
	var cand []listed
	if id, err := strconv.Atoi(target); err == nil {
		for _, c := range changes {
			if c.ID == id {
				cand = append(cand, c)
			}
		}
	} else {
		for _, c := range changes {
			if c.Name == target {
				cand = append(cand, c)
			}
		}
	}
	if len(cand) == 0 {
		return foundChange{}, "", fmt.Errorf("change not found")
	}
	first := cand[0]
	for _, c := range cand[1:] {
		if c.ID != first.ID || c.Name != first.Name {
			return foundChange{}, "", fmt.Errorf("ambiguous change")
		}
	}
	changePath := filepath.Join(repo, "agentflow", "changes", first.Dir)
	if _, err := os.Stat(changePath); err != nil {
		wt, _ := tool.WorktreePaths(repo)
		for _, w := range wt {
			cp := filepath.Join(w.Path, "agentflow", "changes", first.Dir)
			if _, e := os.Stat(cp); e == nil {
				changePath = cp
				break
			}
		}
	}
	ch, err := parser.ParseChangeProposal(filepath.Join(changePath, "proposal.md"), first.Dir, first.ID)
	if err != nil {
		return foundChange{}, "", err
	}
	ts, _ := parser.ParseTasks(filepath.Join(changePath, "tasks.md"))
	return foundChange{listed: first, Parsed: ch, Tasks: ts}, changePath, nil
}

func parseIDNameSafe(s string) (int, string, error) {
	var id int
	var name string
	_, err := fmt.Sscanf(s, "%d-%s", &id, &name)
	return id, name, err
}
func countSpecs(dir string) int {
	n := 0
	_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && info.Name() == "spec.md" {
			n++
		}
		return nil
	})
	return n
}
func validateAll(agentflowDir, repo string, strict bool) error {
	entries, _, err := collectChanges(repo, false)
	if err != nil {
		return err
	}
	for _, e := range entries {
		ch, _, err := findChange(repo, e.Name)
		if err != nil {
			return err
		}
		if r := validator.ValidateChange(ch.Parsed, &ch.Tasks, strict); !r.OK() {
			return fmt.Errorf("change %s invalid", e.Dir)
		}
	}
	specs, _ := os.ReadDir(filepath.Join(agentflowDir, "specs"))
	for _, sp := range specs {
		if !sp.IsDir() {
			continue
		}
		s, err := parser.ParseSpecFile(filepath.Join(agentflowDir, "specs", sp.Name(), "spec.md"))
		if err != nil {
			return err
		}
		if r := validator.ValidateSpec(s, strict); !r.OK() {
			return fmt.Errorf("spec %s invalid", sp.Name())
		}
	}
	fmt.Println("OK")
	return nil
}
func ioReadAll(f *os.File) ([]byte, error) { return io.ReadAll(f) }
