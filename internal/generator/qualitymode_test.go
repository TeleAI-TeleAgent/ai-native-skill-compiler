package generator

import (
	"strings"
	"testing"

	"asc/internal/model"
)

func TestQualityModeKeepsFullLayerTag(t *testing.T) {
	ir := &model.SkillIR{Meta: model.Meta{Name: "s"}}
	ir.Knowledge = append(ir.Knowledge, model.Knowledge{ID: "K01", Topic: "t", Content: "x", Layer: "reference"})
	q := RenderSKILL(ir, nil, PseudocodeOptions{RefMode: "native", QualityMode: true})
	if !strings.Contains(q, "[reference]") || strings.Contains(q, "[ref]") {
		t.Fatalf("quality must keep full layer tag:\n%s", q)
	}
	b := RenderSKILL(ir, nil, PseudocodeOptions{RefMode: "native"})
	if !strings.Contains(b, "[ref]") {
		t.Fatalf("balanced must compact layer tag:\n%s", b)
	}
}
