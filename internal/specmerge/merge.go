package specmerge

import (
	"fmt"
	"regexp"
	"strings"
)

type MergeInput struct {
	DeltaSpecText   string
	CurrentSpecText string
	TargetExists    bool
	SpecName        string
	ChangeName      string
}

func Merge(in MergeInput) (string, error) {
	specText := in.CurrentSpecText
	if !in.TargetExists {
		if strings.Contains(in.DeltaSpecText, "## MODIFIED Requirements") || strings.Contains(in.DeltaSpecText, "## REMOVED Requirements") || strings.Contains(in.DeltaSpecText, "## RENAMED Requirements") {
			return "", fmt.Errorf("new spec only supports ADDED deltas")
		}
		specText = fmt.Sprintf("# %s Specification\n\n## Purpose\nTBD - created by archiving change %s. Update Purpose after archive.\n\n## Requirements\n", in.SpecName, in.ChangeName)
	}
	reqHeader := "## Requirements"
	idx := strings.Index(specText, reqHeader)
	if idx < 0 {
		return "", fmt.Errorf("spec missing Requirements section")
	}
	pre := specText[:idx+len(reqHeader)]
	rest := specText[idx+len(reqHeader):]

	added := parseReqs(in.DeltaSpecText, "ADDED")
	modified := parseReqs(in.DeltaSpecText, "MODIFIED")
	removed := parseReqs(in.DeltaSpecText, "REMOVED")
	rename := parseRename(in.DeltaSpecText)

	reqBlocks := splitReqBlocks(rest)
	for i, b := range reqBlocks {
		name := blockName(b)
		if to, ok := rename[name]; ok {
			reqBlocks[i] = strings.Replace(reqBlocks[i], "### Requirement: "+name, "### Requirement: "+to, 1)
			name = to
		}
		if _, ok := removed[name]; ok {
			reqBlocks[i] = ""
			continue
		}
		if m, ok := modified[name]; ok {
			reqBlocks[i] = m
		}
	}
	var kept []string
	for _, b := range reqBlocks {
		if strings.TrimSpace(b) != "" {
			kept = append(kept, b)
		}
	}
	for _, b := range added {
		kept = append(kept, b)
	}
	return strings.TrimRight(pre+"\n\n"+strings.Join(kept, "\n\n"), "\n") + "\n", nil
}

func section(text, name string) string {
	h := "## " + name + " Requirements"
	i := strings.Index(text, h)
	if i < 0 {
		return ""
	}
	t := text[i+len(h):]
	j := strings.Index(t, "## ")
	if j >= 0 {
		t = t[:j]
	}
	return t
}
func splitReqBlocks(t string) []string {
	re := regexp.MustCompile(`(?m)^### Requirement: `)
	idxs := re.FindAllStringIndex(t, -1)
	if len(idxs) == 0 {
		return nil
	}
	var out []string
	for i := 0; i < len(idxs); i++ {
		start := idxs[i][0]
		end := len(t)
		if i+1 < len(idxs) {
			end = idxs[i+1][0]
		}
		out = append(out, strings.TrimSpace(t[start:end]))
	}
	return out
}
func blockName(b string) string {
	for _, ln := range strings.Split(b, "\n") {
		if strings.HasPrefix(ln, "### Requirement: ") {
			return strings.TrimSpace(strings.TrimPrefix(ln, "### Requirement: "))
		}
	}
	return ""
}
func contains(a []string, s string) bool {
	for _, x := range a {
		if x == s {
			return true
		}
	}
	return false
}
func parseReqs(text, kind string) map[string]string {
	sec := section(text, kind)
	blocks := splitReqBlocks(sec)
	out := map[string]string{}
	for _, b := range blocks {
		out[blockName(b)] = b
	}
	return out
}
func parseReqNames(text, kind string) []string {
	m := parseReqs(text, kind)
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
func parseRename(text string) map[string]string {
	sec := section(text, "RENAMED")
	lines := strings.Split(sec, "\n")
	out := map[string]string{}
	from := ""
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if strings.HasPrefix(ln, "- FROM: ### Requirement: ") {
			from = strings.TrimSpace(strings.TrimPrefix(ln, "- FROM: ### Requirement: "))
		}
		if strings.HasPrefix(ln, "- TO: ### Requirement: ") && from != "" {
			out[from] = strings.TrimSpace(strings.TrimPrefix(ln, "- TO: ### Requirement: "))
			from = ""
		}
	}
	return out
}

func init() { _ = parseReqNames }
