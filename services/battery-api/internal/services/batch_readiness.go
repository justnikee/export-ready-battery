package services

import "strings"

// BatchReadiness describes the outcome of evaluating one batch lifecycle stage.
// Field-based rule IDs are stable across draft previews and the corresponding
// write. A field can have more than one message for the same rule.
type BatchReadiness struct {
	Stage  string                `json:"stage"`
	Status string                `json:"status"`
	Issues []BatchReadinessIssue `json:"issues"`
}

const (
	BatchReadinessDraft       = "draft"
	BatchReadinessCreation    = "creation"
	BatchReadinessPublication = "publication"
)

type BatchReadinessIssue struct {
	RuleID     string `json:"rule_id"`
	Field      string `json:"field"`
	Regulation string `json:"regulation,omitempty"`
	EditTarget string `json:"edit_target"`
	Market     string `json:"market,omitempty"`
	Severity   string `json:"severity"`
	Status     string `json:"status"`
	Message    string `json:"message"`
}

func NewBatchReadiness(stage string) BatchReadiness {
	return BatchReadiness{Stage: stage, Status: "ready", Issues: []BatchReadinessIssue{}}
}

func (r *BatchReadiness) AddIssue(issue BatchReadinessIssue) {
	ruleID := r.Stage + "."
	if issue.Market != "" {
		ruleID += issue.Market + "."
	}
	issue.RuleID = ruleID + strings.TrimPrefix(issue.Field, "batch.")
	issue.EditTarget = "batch"
	if strings.HasPrefix(issue.Field, "tenant.") {
		issue.EditTarget = "workspace_profile"
	}
	issue.Status = "warning"
	if issue.Severity == "ERROR" {
		issue.Status = "blocking"
		r.Status = "blocked"
	}
	r.Issues = append(r.Issues, issue)
}
