package generator

import (
	"strings"
	"testing"

	"asc/internal/model"
)

func testURIRegistry() *URIRegistry {
	ir := &model.SkillIR{
		Meta: model.Meta{Name: "pptx"},
		Flows: []model.Flow{
			{ID: "F03", Name: "create_new_without_template_html2pptx"},
		},
		Policies:  []model.Policy{{ID: "P06", Modality: model.ModalityMust, Action: "x"}},
		Knowledge: []model.Knowledge{{ID: "K12", Topic: "palette"}},
	}
	return BuildURIRegistry(ir, "", nil)
}

func TestURIFlowCarriesSlug(t *testing.T) {
	reg := testURIRegistry()
	want := "skill://pptx/flow/F03-create_new_without_template_html2pptx"
	if got := reg.URI("F03"); got != want {
		t.Fatalf("URI = %q, want %q", got, want)
	}
	if got := reg.URI("P06"); got != "skill://pptx/policy/P06" {
		t.Fatalf("policy URI = %q", got)
	}
}

func TestExpandReferencesSkipsURIsAndExpandsBare(t *testing.T) {
	reg := testURIRegistry()
	in := "MUST read html2pptx.md before workflow F03 (K12 palette)\nFLOW skill://pptx/flow/F03-create_new_without_template_html2pptx"
	out := ExpandReferences(in, reg)
	if !strings.Contains(out, "before workflow skill://pptx/flow/F03-create_new_without_template_html2pptx (") {
		t.Fatalf("bare F03 not expanded: %s", out)
	}
	if !strings.Contains(out, "(skill://pptx/knowledge/K12 palette)") {
		t.Fatalf("bare K12 not expanded: %s", out)
	}
	if strings.Count(out, "skill://pptx/flow/F03-create_new_without_template_html2pptx") != 2 {
		t.Fatalf("URI-internal ID must not be double-expanded: %s", out)
	}
}

func TestExpandFileRefsMarksPackageFiles(t *testing.T) {
	ir := &model.SkillIR{Meta: model.Meta{Name: "pptx"}}
	files := []model.FileRef{
		{Path: "html2pptx.md"},
		{Path: "scripts/html2pptx.js"},
		{Path: "SKILL.md"},
	}
	reg := BuildURIRegistry(ir, "", files)
	in := "MUST read html2pptx.md entirely; run scripts/html2pptx.js via node"
	out := ExpandFileRefs(in, reg)
	if !strings.Contains(out, "read skill://pptx/file/html2pptx.md entirely") {
		t.Fatalf("md file not URI-fied: %s", out)
	}
	if !strings.Contains(out, "run skill://pptx/file/scripts/html2pptx.js via node") {
		t.Fatalf("script file not URI-fied: %s", out)
	}
}

func TestNativeCompressOwnSkillOnly(t *testing.T) {
	reg := testURIRegistry() // skill=pptx, F03 flow with slug, P06, K12
	in := "run skill://pptx/flow/F03-create_new_without_template_html2pptx then skill://pptx/policy/P06; cross ref skill://other/flow/F09 stays"
	out := NativeCompress(in, reg)
	want := "run F03 then P06; cross ref skill://other/flow/F09 stays"
	if out != want {
		t.Fatalf("NativeCompress = %q, want %q", out, want)
	}
	fileReg := BuildURIRegistry(&model.SkillIR{Meta: model.Meta{Name: "pptx"}}, "", nil)
	if got := NativeCompress("read skill://pptx/file/references/x.md", fileReg); got != "read references/x.md" {
		t.Fatalf("file compress = %q", got)
	}
}
