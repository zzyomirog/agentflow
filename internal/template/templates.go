package template

import "strings"

const ManagedStart = "<!-- AGENTFLOW:START -->"
const ManagedEnd = "<!-- AGENTFLOW:END -->"

func RootManagedBlock() string {
	return strings.TrimSpace(`This section is managed by AgentFlow.
- Read agentflow/AGENTS.md for project workflow.
- Run agentflow update after upgrading tooling.`)
}

func AgentflowAGENTS() string {
	return `# AgentFlow Instructions

1. Read agentflow/project.md before proposing changes.
2. Use agentflow/changes/<id-name>/ for active changes.
3. Keep specs in agentflow/specs/<capability>/spec.md.
`
}

func ProjectTemplate() string {
	return `# Project Context

## Product
Describe your product goals.

## Architecture
Describe key modules and boundaries.

## Conventions
Describe coding, testing, and release conventions.
`
}
