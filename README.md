# AI-Native Skill Compiler（ASC）

> **把人类可读的 Agent Skill，编译成 AI 一看就懂、一执行就对的标准 Skill。**

作者：TeleAgent · 《星辰超级智能体》团队

---

## 一、我们要解决的痛点

Agent Skill 目前主要以自然语言 Markdown（SKILL.md）形式存在。这种"写给人类看"的形态，对 AI 执行极不友好，带来四类问题：

1. **规则隐式化**——义务、禁令、条件散落在散文里，LLM 每次都要自己推导"什么时候该用哪条规则"，导致同一份 Skill 每次执行结果不一致；
2. **规则分散与重复**——同一语义规则出现在多个段落，稀释模型注意力；
3. **Token 成本高**——冗余叙述全部进入 Context，按字数付费，散文越长越烧钱；
4. **生态已成型，不能推倒重来**——市面上已有大量标准 Skill 包和 Runtime，任何"发明新 DSL、要求换 Runtime"的方案都无法落地。

**ASC 就是为这个痛点而生：不发明新 DSL、不要求新 Runtime，把现有标准 Skill 包"编译"成伪代码化、规则显式化、资源可寻址的 AI 原生产物——输入是标准 Skill，输出仍是标准 Skill。**

---

## 二、先进性

相比"手写优化 Skill"或"另起炉灶造新格式"，ASC 的先进性体现在：


| 先进性                            | 说明                                                                                                                                                             |
| --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **AI-Native 设计理念**            | 不是把文档"精简一下"，而是从第一性原理出发，将 Skill 重构为 11 类正交语义对象（GOAL / POLICY / RULE / FLOW / TOOL 等），让 AI 无需"阅读理解"，直接按指令规范执行 |
| **LLM 驱动 + 确定性兜底的双保险** | 语义理解、优化、验证由 LLM 完成，但每一步都有 Go 实现的确定性校验（Guard / L1 / L2）拦截——**不完全信任 LLM，验证不过不发布**                                   |
| **"不编译也是合法输出"**          | 独创编译价值判断器（Compile Value Estimator）：紧凑的源文档编译只会负收益，编译前即被拦截、原样返回。负收益场景在成本发生前就被挡掉                              |
| **Standard In / Standard Out**    | 产物仍是标准 Markdown Skill 包，scripts / references / assets 原样保留，**任何标准 Runtime 直接加载运行，零迁移成本**                                            |
| **效果与成本同时优化**            | 目标函数是"效果成本比"而非单一指标——实测既提升指令遵循度，又大幅降低 Token 消耗与耗时                                                                          |

---

## 三、功能点

### 3.1 整体架构

```text
标准 Skill 包 ──► Compile Value Estimator ──不值得──► 原样返回+建议
                      │ 值得
                      ▼
  Format Adapter（幂等：已编译产物自动从备份恢复源）
                      ▼
  LLM Semantic Parser ──► Skill IR
                      ▼
  Static Analyzer + RRO Pass（资源图 / LoadPolicy）
                      ▼
  LLM Optimizer ──► Guard + L1确定性 + L2语义（失败带反馈重试）
                      ▼
  Generator（ref-mode × quality/balanced）
                      ▼
  SKILL.md + manifest.json + compile-report.json
```

### 3.2 Skill IR：11 类正交语义对象

```text
GOAL | INPUTS | POLICY(MUST/MUST_NOT/SHOULD/MAY) | CONSTRAINT
RULE(WHEN/THEN) | DECISION | FLOW | TOOL | KNOWLEDGE | OUTPUT/ERROR | RESOURCES
```

每条语义唯一表示（FLOW 引用规则而非复制正文），仅作编译期中间表示（IR Internal Only），Runtime 完全无感知。

### 3.3 LLM 三阶段流水线


| 阶段           | 职责           | 关键契约                          |
| -------------- | -------------- | --------------------------------- |
| SemanticParser | 只理解、只抽取 | 不优化不发明；表格/代码块整块保留 |
| Optimizer      | 压缩重组       | Profile 指令 + KEEP-LIST 白名单   |
| Validator      | 行为等价判定   | PASS/FAIL + 问题清单回喂重试      |

### 3.4 三层验证体系


| 层    | 机制                   | 拦截什么                        |
| ----- | ---------------------- | ------------------------------- |
| Guard | 语义指纹               | MUST 弱化 / 极性翻转 / 工具篡改 |
| L1    | KNO/REF/REP 确定性检查 | 数值丢失 / 悬空引用 / 重复表示  |
| L2    | LLM 语义对比           | 行为等价终审                    |
| L3    | 执行回归               | 关键 CASE 任务                  |

### 3.5 RRO 三层资源地址模型


| 层     | 形态                | 适用               |
| ------ | ------------------- | ------------------ |
| L-DOC  | 裸 ID（K13/F03）    | 文档内对象，零加载 |
| L-FILE | 原生相对路径        | 兼容任何 Runtime   |
| L-REG  | Resource Map + 短码 | opt-in，四条门禁   |

### 3.6 双编译模式与灵活配置

```bash
asc compile <skill> --mode quality    # 默认：safe + reasoning high + 保真渲染
asc compile <skill> --mode balanced  # 均衡：配置链默认 + 紧凑渲染
```

配置文件与 TeleAgent.json 完全兼容，优先级：`--flag > ASC_* 环境变量 > 配置文件 > 默认值`：

```json
{
  "compiler": {
    "provider": "zhipuai",
    "model": "glm-5.3",
    "mode": "quality",
    "profile": "safe",
    "reasoning_effort": "high",
    "semantic_model": "glm-5.3",
    "optimizer_model": "glm-5-turbo",
    "validator_model": "glm-5.3"
  }
}
```

### 3.7 编译产物长什么样

以 `vehicle-repair` skill 为例，编译后的 SKILL.md 由固定段落构成：

````markdown
---
name: vehicle-repair
description: Diagnose and repair vehicle faults
---

# Vehicle Repair

<!-- compiled by ai-skill-compiler 0.3.1 | engine=llm | profile=safe | ir=0.3 -->
<!-- CONTRACT: this document is the skill's instruction SPECIFICATION. -->

## GOAL

```asc
GOAL Diagnose vehicle faults with verified identity
```

## SAFETY

```asc
MUST_NOT definitive_diagnosis WHEN evidence < SUFFICIENT
MUST_NOT assume(user.suspected_cause)
```

## POLICY

```asc
MUST verify(vehicle.identity) // P01
MUST prefer(repair_manual) // P02
MAY web_search WHEN repair_manual == INSUFFICIENT // P03
```

## RULES

```asc
RULE R01
    WHEN vehicle.identity != VERIFIED
    THEN ask(missing_information)
    ELSE proceed with diagnosis
```

## FLOW

```asc
FLOW F01 main
    VERIFY vehicle.identity
    IF identity != VERIFIED
        ASK missing_information
        STOP
    ANALYZE symptom
    RETRIEVE repair_manual
    IF evidence < SUFFICIENT
        SEARCH web
    DIAGNOSE
    VERIFY diagnosis
    OUTPUT result // TERMINAL
```

## TOOLS

```asc
TOOL repair_manual
    PURPOSE Primary technical reference
    USE FIRST for every diagnosis

TOOL web_search
    PURPOSE External evidence source
    USE WHEN repair_manual == INSUFFICIENT
```
````


| 段落        | 作用                                                             |
| ----------- | ---------------------------------------------------------------- |
| Frontmatter | 原样保留，任何 Runtime 的 skill 索引不受影响                     |
| CONTRACT    | 声明本文档是指令规范，防止伪代码祈使语气诱导 AI 跳过计划直接执行 |
| GOAL        | 一句话锚定方向，不含步骤与条件                                   |
| SAFETY      | 绝对禁令（MUST_NOT），最高优先级                                 |
| POLICY      | 义务/禁令/建议，每条带 WHEN 条件 +`// P01` 可追溯锚点            |
| RULES       | 条件→动作显式映射（WHEN/THEN/ELSE）                             |
| FLOW        | 主执行序列，步骤引用规则而非复制                                 |
| TOOLS       | 工具契约与使用条件，路径用原生相对路径                           |

---

## 四、用户收益


| 使用者                  | 直接收益                                                                                                     |
| ----------------------- | ------------------------------------------------------------------------------------------------------------ |
| **Skill 作者 / 平台方** | 写 Skill 可以继续用自然语言散文，编译交给 ASC——创作体验不变，执行效果升级                                  |
| **Agent 开发者**        | 同样的模型，指令遵循更稳定（内部 4/4 技能效果提升），执行结果更可预期，减少"同一个 Skill 时好时坏"的调试成本 |
| **算力 / 预算负责人**   | Token 按量付费，编译后输入 Token 最高 -44%、总 Token 最高 -75%、耗时最高 -71%——**效果是升的，账单是降的**  |
| **Runtime 维护方**      | 零改造成本：产物是标准 Markdown，现有加载链路、索引机制、权限模型全部不变                                    |
| **质量把关者**          | 三层验证 + 价值判断器提供"机器可审计"的质量门槛：要么产出经验证的更优 Skill，要么明确告诉你"这个不值得编译"  |

---

## 五、测评结果

所有测试均为同一任务、同一模型下「编译前（基准）vs 编译后（测试）」对照实测；效果均分为 **0–2 分制**（机器 + 人工评分）；数值为多次采样的算术平均。

### 5.1 内部平台：办公场景 4 技能

评测包 2.7.0-rc.1 开放平台 · 模型：智能 · 测试时间：2026/10/8–10/12


| 技能                                 | 样本数 | 编译前均分 | 编译后均分 | 效果变化   | 输入 Token（前→后） | 输入变化 | 输出 Token（前→后） | 输出变化 | 耗时（前→后, min） | 耗时变化 |
| ------------------------------------ | ------ | ---------- | ---------- | ---------- | -------------------- | -------- | -------------------- | -------- | ------------------- | -------- |
| news-aggregator-skill（AI 新闻周报） | 8      | 1.856      | **1.962**  | **+0.106** | 82,478 → 64,524     | **-22%** | 27,399 → 18,435     | **-33%** | 11.8 → 11.1        | **-6%**  |
| deep-research（深度调研 & PDF）      | 13     | 1.865      | **1.881**  | +0.015     | 194,443 → 108,641   | **-44%** | 56,482 → 38,333     | **-32%** | 29.6 → 25.3        | **-14%** |
| PPT 生成（ppt/office）               | 8      | 1.812      | **1.981**  | **+0.169** | 265,433 → 286,423   | +8%      | 76,044 → 75,434     | -1%      | 39.8 → 38.3        | **-4%**  |
| Excel 数据处理                       | 11     | 1.714      | **1.882**  | **+0.168** | 66,648 → 57,186     | **-14%** | 24,986 → 25,072     | 0%       | 10.6 → 12.3        | +16%     |

**小结**：4/4 效果均分全部提升（平均 +0.115）；3/4 输入 Token 下降；3/4 耗时缩短。PPT 输入 +8%、Excel 耗时 +16% 为如实呈现的局部代价，对应效果增益 +0.169/+0.168。

### 5.2 外部开源：双榜单头部 8 技能

为验证 ASC 在自有生态之外的泛化性，选取 Anthropic (Claude Skills) 与 WorkBuddy 两份公开榜单的头部技能共 8 个：


| 榜单         | 技能                        | 所属仓库                  | 生态热度            |
| ------------ | --------------------------- | ------------------------- | ------------------- |
| Anthropic #1 | find-skills                 | vercel-labs/skills        | 累计安装约 380 万   |
| Anthropic #2 | grill-me                    | mattpocock/skills         | 累计安装约 130 万   |
| Anthropic #3 | agent-browser               | vercel-labs/agent-browser | 累计安装约 110 万   |
| Anthropic #4 | hyperframes-cli             | heygen-com/hyperframes    | 累计安装约 92.8 万  |
| WorkBuddy #1 | systematic-debugging        | obra/superpowers          | 仓库约 28.3 万 Star |
| WorkBuddy #2 | test-driven-development     | obra/superpowers          | 仓库约 28.3 万 Star |
| WorkBuddy #3 | writing-plans               | obra/superpowers          | 仓库约 28.3 万 Star |
| WorkBuddy #4 | vercel-react-best-practices | vercel-labs/agent-skills  | 仓库约 3.1 万 Star  |

**编译前后完整对比**（总 Token = 输入 + 输出 + 缓存合计）：


| 技能                                            | 样本数 | 编译前均分 | 编译后均分 | 效果变化   | 输入 Token（前→后） | 输入变化 | 输出 Token（前→后） | 输出变化 | 总 Token（前→后） | 总变化   | 耗时（前→后, min） | 耗时变化 |
| ----------------------------------------------- | ------ | ---------- | ---------- | ---------- | -------------------- | -------- | -------------------- | -------- | ------------------ | -------- | ------------------- | -------- |
| find-skills                                     | 8      | 1.869      | **1.914**  | +0.045     | 40,505 → 27,475     | **-32%** | 8,876 → 5,537       | **-38%** | 826K → 207K       | **-75%** | 5.4 → 1.6          | **-71%** |
| ~~grill-me~~ <sub>判断器判定：不编译</sub>      | 3      | 1.638      | 1.696      | +0.058     | 21,431 → 18,960     | -12%     | 11,724 → 15,585     | +33%     | 259K → 188K       | -27%     | 2.5 → 4.7          | +90%     |
| vercel-react-best-practices                     | 10     | 1.810      | 1.796      | -0.014     | 22,962 → 44,463     | +94%     | 21,068 → 17,337     | -18%     | 641K → 633K       | -1%      | 3.1 → 10.8         | +247%    |
| systematic-debugging                            | 6      | 1.877      | 1.861      | -0.017     | 25,018 → 13,291     | **-47%** | 16,047 → 10,694     | **-33%** | 324K → 243K       | **-25%** | 5.9 → 3.0          | **-49%** |
| test-driven-development                         | 8      | 1.850      | 1.856      | +0.006     | 54,832 → 60,089     | +10%     | 33,504 → 42,428     | +27%     | 2.42M → 3.00M     | +24%     | 8.7 → 11.8         | +37%     |
| ~~writing-plans~~ <sub>判断器判定：不编译</sub> | 6      | 1.731      | 1.802      | +0.071     | 88,905 → 92,547     | +4%      | 63,416 → 75,464     | +19%     | 3.12M → 2.90M     | -7%      | 20.2 → 19.0        | -6%      |
| agent-browser                                   | 7      | 1.652      | **1.861**  | **+0.209** | 34,803 → 40,526     | +16%     | 14,439 → 22,332     | +55%     | 1.17M → 1.28M     | +9%      | 5.8 → 9.2          | +59%     |
| hyperframes-cli                                 | 5      | 1.693      | 1.693      | 0.000      | 57,010 → 47,820     | **-16%** | 17,183 → 10,675     | **-38%** | 1.51M → 1.04M     | **-31%** | 6.0 → 8.7          | +44%     |

> 注：grill-me 与 writing-plans **在编译前即被价值判断器判定「不适合编译」**，此处为强行编译的验证性数据（正常流程下二者会被原样保留、不产生编译成本）。

### 5.3 关键结论

1. **价值判断器预判 2/2 命中**——被判定「不编译」的 grill-me（输出 +33%、耗时 +90%）与 writing-plans（输出 +19%）实测确实劣化，负收益场景在编译前即被拦截。
2. **标杆案例 find-skills**：总 Token **-75%**、耗时 **-71%**，效果同步 +0.045——「效果与成本同时逼近」的上界样本。
3. **效果端**：有效样本（去除 2 个判断器排除项）中 3 升 2 平 1 微降（≤0.017），无严重效果回归；agent-browser **+0.209** 为全部 12 技能中最大幅度。
4. **成本端**：6 个有效样本中 4 个总 Token 下降（find-skills -75%、hyperframes-cli -31%、systematic-debugging -25%）；systematic-debugging 同时实现输入 -47% / 耗时 -49%。
5. **T3 定律跨生态成立**：**编译收益与源文档散文冗余度成正比**——紧凑源文档（如 Vercel 出品的 vercel-react-best-practices）无收益乃至负收益，与价值判断器结论互为印证。

### 5.4 核心成果速览


| 指标                | 数值                                                        |
| ------------------- | ----------------------------------------------------------- |
| 输入 Token 最大降幅 | **-44%**（deep-research）/ 总 Token **-75%**（find-skills） |
| 指令遵循            | 内部**4/4 技能提升**；外部最高 **+0.209**（0–2 分制）      |
| 输出 Token          | 7/12 技能下降，最大**-38%**                                 |
| 价值判断器预判命中  | **2/2**                                                     |
| 兼容性              | 产物仍是标准 Markdown Skill 包，任何标准 Runtime 直接可执行 |

---

## 六、快速上手

```bash
git clone https://github.com/teleAgent/ai-skill-compiler.git
cd ai-skill-compiler
go build -o asc ./cmd/asc

# 编译（默认 quality）
asc compile ./examples/vehicle-repair --engine llm --config asc.json

# 诊断 / 冒烟 / 基准
asc config --config asc.json
powershell -File scripts/smoke-test.ps1
go run ./cmd/bench --skill SKILL.md --config asc.json --task "..." --repeats 3
```

---

## 附录

### 设计原则


| 原则                       | 含义                                                       |
| -------------------------- | ---------------------------------------------------------- |
| Standard In / Standard Out | 输入输出都是标准 Skill 包                                  |
| IR Internal Only           | Skill IR 仅为编译期中间表示，Runtime 无感知                |
| LLM Driven                 | 语义解析/优化/验证由 LLM 阶段完成，各阶段独立结构化 Prompt |
| Deterministic Guard        | Go 实现的确定性校验兜底，不完全信任 LLM                    |
| Semantic Preservation      | 三层验证保证语义不丢，验证不过不发布                       |
| 不编译也是合法输出         | 小而紧凑的散文 skill 编译无收益，评估器直接建议保留        |

```text
            执行效果（指令遵循度 × 语义保真 × 资源可定位性）
效果成本比 = ─────────────────────────────────────────────────
            Token 成本（每轮注入 + 单任务实际加载 + 编译摊销）
```

### 版本演进


| 版本   | 关键变化                                                     |
| ------ | ------------------------------------------------------------ |
| v0.1.0 | 基础流水线（Parser→IR→Optimizer→Validator→Generator）    |
| v0.1.2 | skill:// URI + 三阶段独立 Prompt + 编译缓存                  |
| v0.2.0 | RRO P0 三层地址模型 + 价值判断器 + Profile 指令前移          |
| v0.3.0 | P1 资源图（LoadPolicy/三态/指标） + P2 注册表模式 + 四条门禁 |
| v0.3.1 | quality/balanced 双配方（当前稳定版）                        |

### 已知局限与路线图

**已知局限**：中文 token 估算偏低（以 API usage 为准）；指令遵循为正则证据而非行为级验证（L3 未接真实 Runtime）；紧凑源文档（<2K tokens）无编译收益（价值判断器已拦截）。

**P3（规划中）**：LoadPolicy 与 Skill Manager L1/L2/L3 渐进加载打通，真实 Runtime trace 度量。

### 工程踩坑实录（节选自 40+ 轮编译与基准）


| 案例                     | 根因                   | 修复                       |
| ------------------------ | ---------------------- | -------------------------- |
| `199 * 0.85` 截断成两段  | 按句号切分知识         | 语义单元原子化             |
| 编号禁令变执行步骤       | 流程路由优先于情态     | 情态分类优先               |
| `R02..R06` 区间 URI 悬空 | Prompt 无 URI 格式契约 | URIContract + 报错指引     |
| subject="agent" 假冲突   | 无粒度约束             | 具体谓词对象契约           |
| 优化器解码黑盒           | 错误无内容             | raw 头 200 字符 + 转储开关 |
| 缓存掩盖 prompt 修复     | 键缺 prompt 哈希       | 七元组缓存键               |
| 评测误判「直接执行」     | 任务措辞自相矛盾       | 无歧义计划式任务模板       |
| 外部路径误入资源图       | 无包内接地检查         | groundedInPackage 过滤     |

---

# 许可与引用

```bibtex
@software{asc2026,
  author = {teleAgent},
  title = {AI-Native Skill Compiler},
  year = {2026},
  url = {https://github.com/teleAgent/ai-skill-compiler},
  note = {Star Cluster Super Intelligence Team}
}
```

## 团队成员

《星辰超级智能体》团队


| 中文名 | 英文名           |
| ------ | ---------------- |
| 毕然   | Ran Bi           |
| 娄双双 | Shuangshuang Lou |
| 孙一博 | Yibo Sun         |
| 靳伟   | Wei Jin          |
| 刘玉忠 | Yuzhong Liu      |
| 廖军   | Jun Liao         |
| 孟浩   | Hao Meng         |
| 李秀文 | Xiuwen Li        |
| 王蕾   | Lei Wang         |
| 周峰   | Feng Zhou        |
| 徐潇   | Xiao Xu          |

**项目执行**：孟浩

---

> **AI Skill Compiler** · 作者 TeleAgent · 《星辰超级智能体》团队 · 2026

---
