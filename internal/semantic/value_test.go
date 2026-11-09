package semantic

import "testing"

func TestEstimateCompileValueSkipsSmallProseOnly(t *testing.T) {
	src := "# Tiny\n\nDo things carefully. Ask the user when unsure. Be polite and concise."
	v := EstimateCompileValue(src)
	if v.Recommendation != "skip" {
		t.Fatalf("small prose-only should skip: %+v", v)
	}
}

func TestEstimateCompileValuePassesSmallStructured(t *testing.T) {
	// scheduler-like: small but has a trigger->reference mapping table.
	src := "# Scheduler\n\n| Action | Doc |\n| --- | --- |\n| create | [add.md](references/add.md) |\n\nYou must read the doc first."
	v := EstimateCompileValue(src)
	if v.Recommendation == "skip" {
		t.Fatalf("structured small skill must not be skipped: %+v", v)
	}
}

func TestEstimateCompileValueCompilesLargeProse(t *testing.T) {
	src := "# Big\n\n" + repeat("You must always verify identity before proceeding. ", 200)
	v := EstimateCompileValue(src)
	if v.Recommendation != "compile" {
		t.Fatalf("large prose should compile: %+v", v)
	}
}

func repeat(s string, n int) string {
	out := ""
	for i := 0; i < n; i++ {
		out += s
	}
	return out
}
