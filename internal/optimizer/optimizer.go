// Package optimizer implements the LLM semantic optimizer stage, its offline
// fallback and the deterministic guard that blocks forbidden transformations.
package optimizer

import (
	"context"

	"asc/internal/model"
)

// Optimizer optimizes an IR without changing its behavior.
type Optimizer interface {
	Optimize(ctx context.Context, original, current *model.SkillIR, profile string, analysisIssues []model.Issue) (*model.SkillIR, error)
}
