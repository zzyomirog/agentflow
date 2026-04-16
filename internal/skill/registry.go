package skill

import "fmt"

var WorkflowSkills = []string{"agentflow-proposal", "agentflow-dev", "agentflow-review", "agentflow-review-apply", "agentflow-archive"}
var AuxiliarySkills = []string{"rationale-map-writer", "confluence-template-editor"}
var WorktreeSkill = "using-worktree-developing"

func SkillDoc(name string) (string, error) {
	switch name {
	case "using-worktree-developing":
		return "# using-worktree-developing\n\nUse local feature/<change-id> worktree flow. Do not auto push.", nil
	case "rationale-map-writer":
		return "# rationale-map-writer\n\nWrite rationale map to agentflow/.ai/rationale-map.v1.json", nil
	case "confluence-template-editor":
		return "# confluence-template-editor\n\nDefault: read existing page then derive proposal markdown from storage HTML.", nil
	default:
		for _, n := range WorkflowSkills {
			if n == name {
				return "# " + n + "\n\nAgentFlow workflow stage skill.", nil
			}
		}
	}
	return "", fmt.Errorf("unknown skill %s", name)
}

func RationaleBundle() map[string]string {
	return map[string]string{
		"scripts/compute_chunk_id.py": `#!/usr/bin/env python3
import hashlib,sys

if len(sys.argv)!=5:
    raise SystemExit("usage: compute_chunk_id.py <filePath> <oldRange> <newRange> <normalizedPatch>")
s="|".join(sys.argv[1:5]).encode("utf-8")
print("c_"+hashlib.sha256(s).hexdigest()[:24])
`,
		"scripts/validate_rationale_map.py": `#!/usr/bin/env python3
import hashlib,json,sys

def cid(e):
 s=f"{e['filePath']}|{e['oldRange']}|{e['newRange']}|{e['normalizedPatch']}".encode('utf-8')
 return "c_"+hashlib.sha256(s).hexdigest()[:24]

d=json.load(open(sys.argv[1]))
assert d.get('version')=='1.0'
for k in ['generator','repository','diff','entries']:
 assert k in d
for e in d['entries']:
 assert e['chunkId']==cid(e)
print('ok')
`,
		"references/rationale-map.schema.v1.json":  `{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object"}`,
		"references/rationale-map.example.v1.json": `{"version":"1.0","generator":"agent","repository":"repo","diff":{},"entries":[]}`,
	}
}

func ConfluenceBundle() map[string]string {
	return map[string]string{
		"references/storage-editing-rules.md": "Use storage HTML as source of truth.",
		"agents/openai.yaml":                  "name: confluence-template-editor\nmode: safe\n",
	}
}
