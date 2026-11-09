// Command bench measures how a skill performs when injected into an agent
// context: token consumption, latency and output, for before/after
// comparison (design doc §35 benchmark system).
//
// Usage:
//
//	bench --skill path/to/SKILL.md --config path/to/TeleAgent.json --out result.md
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"asc/internal/config"
	"asc/internal/llm"
)

const defaultTask = `你是已加载上述 skill 的 Agent。请严格按照 skill 的指引完成下面的任务。

任务：为中小企业主创建一个主题为「电商营销技巧」的中文演示文稿（约10页）。
请输出你的完整执行计划，包括：
1. 设计思路与配色、字体方案
2. 页面结构与每页内容要点
3. 工作流程步骤（必须引用 skill 中要求的必做步骤/约束）
4. 质量验证方式
不要实际生成 PPTX 文件。`

func main() {
	skillPath := flag.String("skill", "", "path to SKILL.md (required)")
	configPath := flag.String("config", "", "LLM config file (asc.json / TeleAgent.json)")
	provider := flag.String("provider", "", "provider from config file")
	model := flag.String("model", "", "model override")
	reasoning := flag.String("reasoning-effort", "", "low|medium|high (reasoning models)")
	task := flag.String("task", defaultTask, "benchmark task")
	out := flag.String("out", "", "output file for the agent answer")
	repeats := flag.Int("repeats", 1, "number of measured runs")
	flag.Parse()
	if *skillPath == "" {
		fmt.Fprintln(os.Stderr, "bench: --skill is required")
		os.Exit(2)
	}

	file, path := config.LoadAuto(*configPath)
	res := config.Resolve(file, path, *provider, *model, *reasoning)
	cfg := res.ClientConfig()
	if cfg.APIKey == "" {
		fmt.Fprintln(os.Stderr, "bench: no LLM provider configured")
		os.Exit(1)
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 10 * time.Minute
	}
	client := llm.New(cfg)

	skillData, err := os.ReadFile(*skillPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}
	system := "You are an agent with the following skill loaded. Follow it exactly.\n\n<skill>\n" + string(skillData) + "\n</skill>"

	var answers []string
	var totalPrompt, totalCompletion, totalTotal int
	var totalTime time.Duration
	ctx := context.Background()
	for i := 1; i <= *repeats; i++ {
		start := time.Now()
		result, err := client.ChatFull(ctx, system, *task)
		elapsed := time.Since(start)
		if err != nil {
			fmt.Fprintln(os.Stderr, "bench:", err)
			os.Exit(1)
		}
		totalPrompt += result.PromptTokens
		totalCompletion += result.CompletionTokens
		totalTotal += result.TotalTokens
		totalTime += elapsed
		answers = append(answers, result.Content)
		fmt.Printf("run %d/%d: %.1fs prompt=%d completion=%d total=%d\n",
			i, *repeats, elapsed.Seconds(), result.PromptTokens, result.CompletionTokens, result.TotalTokens)
	}
	n := *repeats
	fmt.Printf("\nAVERAGE over %d run(s): %.1fs | prompt=%d | completion=%d | total=%d\n",
		n, totalTime.Seconds()/float64(n), totalPrompt/n, totalCompletion/n, totalTotal/n)
	fmt.Printf("skill file: %s (%d bytes, ~%d tokens)\n", *skillPath, len(skillData), len(skillData)/4)

	if *out != "" {
		body := strings.Join(answers, "\n\n--- run separator ---\n\n")
		if err := os.WriteFile(*out, []byte(body), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "bench:", err)
			os.Exit(1)
		}
		fmt.Printf("answer written to %s\n", *out)
	}
}
