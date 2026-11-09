package generator

import (
	"strings"
	"testing"

	"asc/internal/model"
)

func TestResourceMapRenderedInRegistryMode(t *testing.T) {
	ir := &model.SkillIR{Meta: model.Meta{Name: "canvas"}}
	ir.Knowledge = append(ir.Knowledge, model.Knowledge{ID: "K13", Topic: "radiant", Source: "references/templates/radiant.md"})
	ir.Decisions = append(ir.Decisions, model.Decision{
		ID: "D01", On: "template selection",
		Options: []model.DecisionOption{{When: "radiant centrifugal", Then: "use K13"}},
	})
	ir.Resources = []model.ResourceRef{{
		ID: "K13", Kind: "knowledge", LoadPolicy: "conditional",
		UsedBy: []string{"D01"},
	}}
	md := RenderSKILL(ir, nil, PseudocodeOptions{RefMode: "registry"})
	if !strings.Contains(md, "## Resource Map") {
		t.Fatalf("resource map missing:\n%s", md[:400])
	}
	if !strings.Contains(md, "K13 = references/templates/radiant.md") {
		t.Fatalf("map entry missing:\n%s", md[:600])
	}
	if !strings.Contains(md, "load ONLY the resource selected by the active CASE") {
		t.Fatal("on-demand directive missing")
	}
	native := RenderSKILL(ir, nil, PseudocodeOptions{RefMode: "native"})
	if strings.Contains(native, "## Resource Map") {
		t.Fatal("native mode must not render the resource map")
	}
}
