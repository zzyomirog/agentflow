package validator

import (
	"fmt"
	"strings"

	"github.com/example/agentflow/internal/parser"
)

type Result struct {
	Errors   []string `json:"errors,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

func (r Result) OK() bool { return len(r.Errors) == 0 }

func ValidateSpec(s parser.Spec, strict bool) Result {
	r := Result{}
	if strings.TrimSpace(s.Name) == "" {
		r.Errors = append(r.Errors, "spec name is required")
	}
	if strings.TrimSpace(s.Purpose) == "" {
		r.Errors = append(r.Errors, "Purpose is required")
	}
	if len(s.Requirements) == 0 {
		r.Errors = append(r.Errors, "at least one requirement is required")
	}
	for _, req := range s.Requirements {
		if strings.TrimSpace(req.Text) == "" {
			r.Errors = append(r.Errors, fmt.Sprintf("requirement %q text is empty", req.Name))
		}
		if len(req.Scenarios) == 0 {
			r.Errors = append(r.Errors, fmt.Sprintf("requirement %q needs at least one scenario", req.Name))
		}
		if strict {
			t := strings.ToUpper(req.Text)
			if !strings.Contains(t, "SHALL") && !strings.Contains(t, "MUST") {
				r.Warnings = append(r.Warnings, fmt.Sprintf("requirement %q should include SHALL or MUST", req.Name))
			}
			for _, sc := range req.Scenarios {
				u := strings.ToUpper(sc)
				if !strings.Contains(u, "WHEN") || !strings.Contains(u, "THEN") {
					r.Warnings = append(r.Warnings, fmt.Sprintf("scenario %q should include WHEN and THEN", sc))
				}
			}
		}
	}
	return r
}

func ValidateChange(c parser.Change, tasks *parser.TaskStats, strict bool) Result {
	r := Result{}
	if strings.TrimSpace(c.Name) == "" {
		r.Errors = append(r.Errors, "Name is required")
	}
	if strings.TrimSpace(c.Why) == "" {
		r.Errors = append(r.Errors, "Why is required")
	}
	if strings.TrimSpace(c.WhatChanges) == "" {
		r.Errors = append(r.Errors, "What Changes is required")
	}
	if len(c.Deltas) == 0 {
		r.Errors = append(r.Errors, "at least one delta is required")
	}
	for _, d := range c.Deltas {
		switch d.Operation {
		case "ADDED", "MODIFIED", "REMOVED", "RENAMED":
		default:
			r.Errors = append(r.Errors, "invalid delta op: "+d.Operation)
		}
	}
	if strict && len(c.UseCases) > 0 {
		for _, uc := range c.UseCases {
			if uc.ID == "" || uc.Scenario == "" || uc.Acceptance == "" {
				r.Errors = append(r.Errors, "use case incomplete: "+uc.ID)
			}
			if tasks != nil {
				steps := strings.ToUpper(strings.Join(tasks.ByUC[uc.ID], "\n"))
				for _, need := range []string{"TEST", "FAIL", "IMPL", "PASS"} {
					if !strings.Contains(steps, need) {
						r.Errors = append(r.Errors, fmt.Sprintf("%s missing %s step", uc.ID, need))
					}
				}
			}
		}
	}
	return r
}
