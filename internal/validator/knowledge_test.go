package validator

import (
	"testing"

	"asc/internal/model"
)

func hasCode(issues []model.Issue, code string) bool {
	for _, is := range issues {
		if is.Code == code {
			return true
		}
	}
	return false
}

func TestKnowledgeIntegrityDetectsFragmentedTable(t *testing.T) {
	src := "示例：\n\n| a | b |\n| --- | --- |\n| x | `1.5` |\n"
	ir := &model.SkillIR{Knowledge: []model.Knowledge{
		{ID: "K01", Content: "| a | b |"},
		{ID: "K02", Content: "| --- | --- |"},
		{ID: "K03", Content: "| x | `1.5` |"},
	}}
	issues := KnowledgeIntegrity(src, ir)
	if !hasCode(issues, "KNO-003") {
		t.Fatalf("fragmented table not detected: %+v", issues)
	}
}

func TestKnowledgeIntegrityDetectsDroppedCodeBlock(t *testing.T) {
	src := "运行：\n\n```bash\npython3 scripts/calculator.py \"1+1\"\n```\n"
	ir := &model.SkillIR{Knowledge: []model.Knowledge{
		{ID: "K01", Content: "python3 scripts/calculator."},
	}}
	issues := KnowledgeIntegrity(src, ir)
	if !hasCode(issues, "KNO-001") {
		t.Fatalf("dropped code block not detected: %+v", issues)
	}
}

func TestKnowledgeIntegrityDetectsUnbalancedFence(t *testing.T) {
	src := "```bash\nfoo\n```\n"
	ir := &model.SkillIR{Knowledge: []model.Knowledge{
		{ID: "K01", Content: "```bash\nfoo"},
	}}
	issues := KnowledgeIntegrity(src, ir)
	if !hasCode(issues, "KNO-003") {
		t.Fatalf("unbalanced fence not detected: %+v", issues)
	}
}

func TestKnowledgeIntegrityPassesWholeUnits(t *testing.T) {
	src := "示例：\n\n| a | b |\n| --- | --- |\n| x | `1.5` |\n\n```bash\nrun.py\n```\n"
	ir := &model.SkillIR{Knowledge: []model.Knowledge{
		{ID: "K01", Content: "| a | b |\n| --- | --- |\n| x | `1.5` |"},
		{ID: "K02", Content: "```bash\nrun.py\n```"},
	}}
	if issues := KnowledgeIntegrity(src, ir); len(issues) != 0 {
		t.Fatalf("whole units must pass: %+v", issues)
	}
}

// TestKnowledgeIntegrityAcceptsRewrittenMarkdownLinks is a regression test
// for deploy feedback P3: a table row containing [text](path) links kept as
// the semantically equivalent "text (path)" must not be flagged KNO-002.
func TestKnowledgeIntegrityAcceptsRewrittenMarkdownLinks(t *testing.T) {
	src := "| Command | Trigger | Doc |\n| --- | --- | --- |\n" +
		"| **Create Task** | \"每天\", \"每隔\" | [add-task.md](references/add-task.md) |\n" +
		"| **List Tasks** | \"我的任务\" | [list-tasks.md](references/list-tasks.md) |\n"
	ir := &model.SkillIR{Knowledge: []model.Knowledge{
		{ID: "K01", Content: "| Command | Trigger | Doc |\n| --- | --- | --- |\n" +
			"| **Create Task** | \"每天\", \"每隔\" | add-task.md (references/add-task.md) |\n" +
			"| **List Tasks** | \"我的任务\" | list-tasks.md (references/list-tasks.md) |\n"},
	}}
	for _, is := range KnowledgeIntegrity(src, ir) {
		if is.Severity == "HIGH" {
			t.Errorf("equivalent link rewrite flagged: %s %s", is.Code, is.Message)
		}
	}
}
