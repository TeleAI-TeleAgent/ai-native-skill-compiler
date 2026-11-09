package parser

import "testing"

func TestSplitFrontMatter(t *testing.T) {
	raw := "---\nname: my-skill\nversion: \"1.2\"\ntags:\n  - alpha\n  - beta\n---\n\n# Title\n\nBody."
	fm, body := SplitFrontMatter(raw)
	if fm["name"] != "my-skill" {
		t.Fatalf("name = %v", fm["name"])
	}
	if fm["version"] != "1.2" {
		t.Fatalf("version = %v", fm["version"])
	}
	tags := fm["tags"]
	if tags != nil {
		list, ok := tags.([]string)
		if !ok || len(list) != 2 || list[0] != "alpha" {
			t.Fatalf("tags = %#v", tags)
		}
	}
	if body == "" || body[0] == '-' {
		t.Fatalf("body not split correctly: %q", body)
	}
}

func TestSplitMarkdown(t *testing.T) {
	body := "# Title\n\nIntro\n\n## Goal\n\nDo things.\n\n## Tools\n\n- hammer: hit\n- saw: cut\n"
	secs := SplitMarkdown(body)
	if len(secs) != 3 {
		t.Fatalf("sections = %d, want 3", len(secs))
	}
	if HeadingAliases(secs[1].Heading) != "goal" {
		t.Fatalf("goal alias mismatch: %q", HeadingAliases(secs[1].Heading))
	}
	items := ListItems(secs[2].Body)
	if len(items) != 2 || items[0] != "hammer: hit" {
		t.Fatalf("list items = %#v", items)
	}
}

func TestSplitMarkdownIgnoresFences(t *testing.T) {
	body := "# T\n\n```asc\n## not a heading\n```\n\nReal."
	secs := SplitMarkdown(body)
	if len(secs) != 1 {
		t.Fatalf("sections = %d, want 1 (fenced headings ignored)", len(secs))
	}
}
