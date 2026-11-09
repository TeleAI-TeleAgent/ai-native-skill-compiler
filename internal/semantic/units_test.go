package semantic

import (
	"strings"
	"testing"
)

func TestSplitSemanticUnitsKeepsTablesAndCodeAtomic(t *testing.T) {
	body := "把自然语言翻译成一行数学表达式。示例：\n\n" +
		"| 用户需求 | 表达式 |\n| --- | --- |\n| 2 的 10 次方 | `2^10` |\n| 一件商品 85 折，原价 199 | `199 * 0.85` |\n\n" +
		"运行：\n\n```bash\npython3 scripts/calculator.py \"<表达式>\"\n```\n\n" +
		"- **幂**：`^` 或 `**`；支持负指数 `2^-3`。\n"

	units := SplitSemanticUnits(body)
	var tables, codes, lists, paras int
	for _, u := range units {
		switch u.Kind {
		case UnitTable:
			tables++
			if !strings.Contains(u.Text, "`199 * 0.85`") || !strings.Contains(u.Text, "| --- | --- |") {
				t.Fatalf("table unit not atomic: %q", u.Text)
			}
		case UnitCode:
			codes++
			if !strings.Contains(u.Text, "python3 scripts/calculator.py") {
				t.Fatalf("code unit not atomic: %q", u.Text)
			}
		case UnitList:
			lists++
		case UnitParagraph:
			paras++
		}
	}
	if tables != 1 || codes != 1 || lists != 1 || paras != 2 {
		t.Fatalf("units: tables=%d codes=%d lists=%d paras=%d, all=%+v", tables, codes, lists, paras, units)
	}
}

func TestSplitSemanticUnitsNeverSplitsDecimalsOrPaths(t *testing.T) {
	body := "交给 `scripts/calculator.py` 处理，价格是 199 * 0.85 元。"
	units := SplitSemanticUnits(body)
	if len(units) != 1 || units[0].Kind != UnitParagraph {
		t.Fatalf("paragraph split: %+v", units)
	}
	if !strings.Contains(units[0].Text, "scripts/calculator.py") || !strings.Contains(units[0].Text, "0.85") {
		t.Fatalf("content damaged: %q", units[0].Text)
	}
}
