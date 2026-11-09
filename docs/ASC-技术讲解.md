# AI-Native Skill Compiler（ASC）技术讲解

> 版本：v0.3.1 · 2026-10 · 作者 teleAgent ·《星辰超级智能体》团队 · 基于 12 个 skill（内部 4 + 外部头部 8）114 样本编译与基准验证

## 1. 背景与问题

Agent Skill 目前主要以自然语言 Markdown（SKILL.md）形式存在。随着 skill 数量与复杂度增长，出现四类问题：

1. **规则隐式化**：义务、禁止、条件分散在散文中，LLM 需自行推导"什么时候适用哪条规则"，造成执行不一致；
2. **规则分散与重复**：同一语义规则出现在多个段落，注意力被稀释；
3. **Token 成本**：冗余叙述全部进入 Context；
4. **生态约束**：已有大量标准 Skill 包（SKILL.md + scripts/ + references/ + assets/）与 Runtime，不能发明新 DSL 或新执行协议。

**ASC 的定位**：输入人类可读的标准 Skill，输出 LLM 更易理解和执行的同标准 Skill——AI 原生伪代码化，但完全兼容现有生态。

## 2. 第一性原则与目标函数

一切手段服务于同一个比值：

```text
            执行效果（指令遵循度 x 语义保真 x 资源可定位性）
效果成本比 = ----------------------------------------------
            Token 成本（每轮注入 + 单任务实际加载 + 编译摊销）
```

六条核心设计原则：

| 原则 | 含义 |
|---|---|
| Standard In / Standard Out | 输入输出都是标准 Skill 包 |
| IR Internal Only | Skill IR 仅为编译期中间表示，Runtime 无感知 |
| LLM Driven | 语义解析/优化/验证由 LLM 阶段完成，各阶段独立结构化 Prompt |
| Deterministic Guard | Go 实现的确定性校验兜底，不完全信任 LLM |
| Semantic Preservation | 三层验证保证语义不丢，验证不过不发布 |
| 不编译也是合法输出 | 小而紧凑的散文 skill 编译无收益，评估器直接建议保留 |

**实证定理**（40+ 轮编译与基准得出的规律）：

- T1：效果与成本可同时逼近——上界存在（pptx 曾达注入 +0.1% 且遵循 14.7/15）；
- T2：Token 膨胀 = 伪代码自足性 + URI 全量锚点 + 严验证下保守压缩，三者皆可调；
- T3：编译收益与源文档散文冗余度成正比（大文档 +10%，紧凑小 skill +103% 换零收益）；
- T4：文件体积不等于上下文体积，真实收益在按任务加载；
- T5：数值/枚举/路径/命令是遵循度杠杆，叙述文字不是。

## 3. 总体架构

```text
标准 Skill 包 --> Compile Value Estimator --不值得--> 原样返回+建议
                      | 值得
                      v
  Format Adapter（幂等：已编译产物自动从备份恢复源）
                      v
  LLM Semantic Parser（+第一性原则契约）--> Skill IR
                      v
  Static Analyzer（schema/冲突/重复/不可达/正交性 REP）
                      v
  RRO Pass（资源图 / LoadPolicy / 三态）
                      v
  LLM Optimizer（+Profile 指令 +KEEP-LIST）
                      v
  Guard（确定性拦截禁止变换）+ L1 确定性验证 + L2 LLM 语义验证（失败带反馈重试）
                      v
  Generator（--ref-mode native/full/registry x --mode quality/balanced）
                      v
  SKILL.md（伪代码） + manifest.json（URI 路由） + compile-report.json
```

工程结构（Go 1.24，零外部依赖）：

```text
cmd/asc/            CLI（compile / config / registry-check / bench）
internal/adapter/   Skill 包加载与幂等重编译
internal/semantic/  LLM 语义解析 + 离线启发式引擎 + 价值评估器
internal/analyzer/  确定性静态分析（含第一性正交性检查）
internal/optimizer/ LLM 优化器 + 确定性守护（Guard）
internal/validator/ L1 确定性 / L2 语义 / L3 回归 / 知识完整性 / 引用完整性
internal/resource/  RRO：资源图、注册表、门禁（P1/P2）
internal/generator/ 伪代码渲染（三地址模式 x 两质量模式）
internal/config/    TeleAgent 兼容配置链
internal/cache/     编译缓存（含 prompt 哈希与分阶段模型）
```

## 4. 核心设计

### 4.1 Skill IR（中间表示）

严格 JSON（ir_version 0.3），语义对象按第一性职责正交划分：

```text
GOAL 唯一目的 | INPUTS 外部契约 | POLICY 义务的第一性载体(MUST/MUST_NOT/...)
CONSTRAINT 仅限不变量 | RULE 条件->动作 | DECISION 互斥分支
FLOW 执行顺序(引用规则不复制) | TOOL 工具契约 | KNOWLEDGE 仅背景
OUTPUT/ERROR 产物与异常契约 | RESOURCES 资源图(P1)
```

**第一性三原则**（注入 LLM Prompt 的生成时约束 + analyzer 的确定性审计 REP-001/002/003）：

1. 唯一表示：每条语义只存在于一个对象（FLOW 用 skill:// URI 引用而非复制正文）；
2. 非冲突：同一谓词核心不得同时 MUST 与 MUST_NOT，禁止极性翻转；
3. 正交：任何对象不复述其他对象。

### 4.2 LLM 三阶段（独立结构化 Prompt）

| 阶段 | 职责 | 关键 Prompt 契约 |
|---|---|---|
| SemanticParser | 只理解只抽取 | 不优化不发明；表格/代码块整块保留；链接保持原形式 |
| Optimizer | 压缩重组 | Profile 指令（safe=无损 / aggressive=KEEP-LIST 白名单外可删）；每规则恰好表示一次 |
| Validator | 行为等价判定 | 输出 PASS/FAIL + 问题清单，喂回重试 |

### 4.3 验证体系（效果红线，任何 token 优化不得越过）

| 层 | 机制 | 拦截内容 |
|---|---|---|
| Guard | 语义指纹（谓词核心词集包含匹配） | MUST 删除/弱化、极性翻转、SHOULD->MUST 强化、工具路径/参数篡改 |
| L1 确定性 | Schema/冲突/重复 + KNO 硬内容 + REF 悬空 + REP 正交 | 表格行/代码块的表达式、数值、路径丢失；R02..R06 类区间引用；缺失文件 |
| L2 LLM 语义 | 紧凑指纹视图对比（防超时） | 行为等价性最终裁决 |
| L3 回归 | 可插拔 Runner | 关键 CASE 任务回归（registry 门禁第三关） |

失败自动重试：问题清单回喂 Optimizer（阶段级错误也消耗重试）。

### 4.4 关键工程决策

- **KNOWLEDGE 按语义单元切分**（不按句子）：表格/代码块/列表项/段落为原子，根除 0.85、calculator.py 被句号截断和示例表碎尸问题；
- **KNO 硬内容分级**：表达式/枚举/路径/命令为硬内容（HIGH 拦截），描述性文字与等价改写交 L2 裁决（MEDIUM/LOW 审计）——实测消除了全部已知误报且不放过真实丢失；
- **执行契约注释**：编译产物头部一行 CONTRACT（规范 vs 执行意图），修复伪代码祈使语气诱导模型跳过"输出计划"直接执行的问题；
- **幂等重编译**：识别已编译入口，从 .skill-compiler/source/ 恢复源文本参与哈希与解析；
- **缓存键七元组**：源哈希 + 编译器版本 + 三阶段模型 + profile/mode + 全阶段 Prompt 哈希（改 prompt 不 bump 版本也不吃旧缓存）。

## 5. 资源引用优化（RRO）

### 5.1 问题

v0.1.2 引入全量 skill:// URI 后，pptx 产物含 204 个 URI、约 60% 所属对象从未被引用——注入 +47%，与"效果优先"冲突。

### 5.2 三层地址模型

| 层 | 形态 | 适用 |
|---|---|---|
| L-DOC 文档内对象 | 裸 ID（K13/F03） | 定义在同文档，零加载动作，天然可解析 |
| L-FILE 包内文件 | 原生相对路径 | 格式兼容任何 Runtime；执行兼容由 Adapter 能力声明 |
| L-REG 注册表 | Resource Map + 短码 | opt-in，需四条门禁 |

### 5.3 分期落地

**P0（渲染层，零风险）**：native 模式默认——文档内 ID 引用、POLICY 尾注 // P02、KNOWLEDGE 短头、文件原生路径、NativeCompress 反向压缩本 skill URI（跨 skill 保留）；完整 URI 仅存于 manifest 注册表。7 skill 实测注入一致节省 19-25%。

**P1（资源图）**：ResourceRef 一等 IR 对象（ID/URI/Kind/Path/LoadPolicy/UsedBy/RefCount/ResolveStatus/State）；LoadPolicy 阶梯——源显式全文指令→eager（保真义务，不可降级），其余→conditional，体积永不直接改策略；三态保守分类 no-anchor / dead(仅标记) / unknown(动态入口永不消除)；reference_metrics 三指标（主文件/完整包/单流程注入估算，标注 mode: simulated-estimate）。

**P2（注册表模式）**：Registry 确定性解析器（短码→路径→内容由代码完成，模型只消费）；四条启用门禁——(1)确定性定位零缺失 (2)解析回归 100% (3)关键 CASE 回归全过 (4)版本封存（registry-gate.json，变更触发重验）；--ref-mode registry 强制要求 --adapter-caps registry-resolve（R8：只有声明了确定性解析能力的 Runtime 才能启用）。

### 5.4 评审修正被采纳的关键点

- 无引用不等于死代码（动态选择/隐式入口归 unknown 态保守保留）；
- eager 判定分离 Policy residency（约束常驻）与 Resource LoadPolicy（正文加载）；
- 注册表兼容门禁弃用"2/3 冒烟比例"，采用确定性测试 + 回归 + 版本封存；
- 格式兼容不等于执行兼容（Markdown 不赋予读文件能力）。

## 6. 编译模式与配置

### 6.1 quality / balanced 双配方（v0.3.1）

| 维度 | quality（默认） | balanced |
|---|---|---|
| profile | 空链默认提升为 safe | 走配置链 |
| reasoning_effort | 空链默认 high | 不设 |
| 渲染 | KNOWLEDGE 保留 [reference] 完整层标签 | 压缩为 [ref] |

显式设置永不被覆盖；缓存键含 mode。选择依据：quality 在 7-skill 基准中 5 提升 + 2 持平满分、4 个满分/近满分。

### 6.2 配置体系（与 TeleAgent.json 完全兼容）

```json
{"provider": {"zhipuai": {"api": "...", "options": {"apiKey": "..."},
  "models": {"glm-5.3": {"reasoning": true, "tool_call": true}}}},
 "compiler": {"provider": "zhipuai", "model": "glm-5.3",
   "mode": "quality", "profile": "safe", "ref_mode": "native",
   "reasoning_effort": "high",
   "semantic_model": "glm-5.3", "optimizer_model": "glm-5-turbo",
   "validator_model": "glm-5.3"}}
```

优先级统一为 flag > ASC_* 环境变量 > 配置文件 > 默认；自动发现 asc.json/.asc.json/asc.config.json/TeleAgent.json（向上遍历）；三阶段可用不同模型；asc config 诊断脱敏输出。

## 7. 效果评测

### 7.1 方法与评测体系

评测包 2.7.0-rc.1 · 效果均分为 0-2 分制（机器 + 人工评分）· 12 技能 114 样本。

| 评测集 | 技能数 | 样本数 | 说明 |
|---|---|---|---|
| 内部平台 | 4（news-aggregator / deep-research / PPT / Excel） | 40 | 办公场景 |
| 外部开源 | 8（Anthropic + WorkBuddy 双榜单头部） | 74 | 泛化性验证 |

### 7.2 内部平台：4 技能（4/4 效果提升）

| 技能 | 效果变化 | 输入 Token 变化 | 输出 Token 变化 | 耗时变化 |
|---|---|---|---|---|
| news-aggregator | **+0.106** | **-22%** | **-33%** | **-6%** |
| deep-research | +0.015 | **-44%** | **-32%** | **-14%** |
| PPT 生成 | **+0.169** | +8% | -1% | **-4%** |
| Excel 数据处理 | **+0.168** | **-14%** | 0% | +16% |

**内部小结**：4/4 效果均分全部提升（平均 +0.115）；3/4 输入 Token 下降；3/4 耗时缩短。

### 7.3 外部开源：双榜单头部 8 技能

| 技能 | 效果变化 | 总 Token 变化 | 耗时变化 | 备注 |
|---|---|---|---|---|
| find-skills | +0.045 | **-75%** | **-71%** | 标杆案例 |
| agent-browser | **+0.209** | +9% | +59% | 最大效果增益 |
| hyperframes-cli | 0.000 | **-31%** | +44% | |
| systematic-debugging | -0.017 | **-25%** | **-49%** | 微降≤0.017 |
| test-driven-development | +0.006 | +24% | +37% | |
| vercel-react-best-practices | -0.014 | -1% | +247% | T3 定律验证 |
| ~~grill-me~~ | +0.058 | -27% | +90% | **判断器拦截** |
| ~~writing-plans~~ | +0.071 | -7% | -6% | **判断器拦截** |

**外部小结**：价值判断器 2/2 命中；有效样本中 3 升 2 平 1 微降；find-skills 总 Token -75% 为上界样本。
### 7.3 演进对比

| 里程碑 | 关键变化 | 效果 |
|---|---|---|
| v0.1.0 | 基础流水线 | pptx 注入 -19.2% |
| v0.1.2 | 全量 skill:// URI | 可定位性升但注入 +47% |
| v0.2.0 | RRO P0 三层地址 | 注入一致 -19~25%，deep-research +11% |
| v0.3.0 | P1 资源图 | 三指标可度量 |
| v0.3.1 | quality 默认配方 | 12 技能 114 样本：内部 4/4 提升、判断器 2/2 命中 |

## 8. 工程实践与踩坑（真实案例）

| 案例 | 根因 | 修复 |
|---|---|---|
| 199 * 0.85 被截断成两段 | 按句号切分知识 | 语义单元原子化 |
| 编号禁令变执行步骤 | 流程路由优先于情态 | 情态分类优先 |
| R02..R06 区间 URI 悬空 | Prompt 无 URI 格式契约 | URIContract + 报错指引 |
| subject="agent" 假冲突 | 无粒度约束 | 具体谓词对象契约 |
| [x](y) 改写成 x (y) 判丢 | 字面匹配 | 拆解为 text+path 子 token |
| 优化器解码黑盒 | 错误无内容 | raw 头 200 字符 + 转储开关 |
| 缓存掩盖 prompt 修复 | 键缺 prompt 哈希 | 七元组缓存键 |
| tools 段整表丢失 | 只提取列表 | 表格/代码块回填 knowledge |
| 评测误判编译版"直接执行" | 任务措辞自相矛盾 | 无歧义计划式任务模板 |

## 9. 局限与路线图

**已知局限**：中文 token 估算偏低（bench 以 API usage 为准）；指令遵循为正则证据而非行为级验证（L3 未接真实 Runtime）；注册表模式在当前 7 skill 中无 CASE->模板文件引用（Map 为空，等价 native，由单测覆盖完整路径）；小 skill 骨架常数导致注入翻倍（由价值评估器建议保留）。

**P3（未做）**：LoadPolicy 与 Skill Manager L1/L2/L3 渐进加载打通，真实 Runtime trace 度量（mode: measured），单任务注入 <=50% 目标。

## 10. 快速上手

```powershell
go build -o asc.exe ./cmd/asc
# 编译（默认 quality 配方）
asc compile <skill-dir> --engine llm --config TeleAgent.json
# 诊断 / 门禁 / 基准
asc config --config TeleAgent.json
asc registry-check <skill-dir> --regression pass,pass --runtime my-rt
go run ./cmd/bench --skill <SKILL.md> --config ... --task "..." --repeats 3
# 一键冒烟（离线）
powershell -File scripts/smoke-test.ps1
```

编译产物：SKILL.md（伪代码）+ .skill-compiler/（IR、报告、manifest、缓存、源备份）——scripts/references/assets 原样保留，任何标准 Runtime 直接可执行。

## 11. 附录：编译后 SKILL.md 结构解析

编译产物仍是标准 Markdown（frontmatter + 正文），但正文由固定顺序的伪代码段落构成。以 pdf skill（quality 模式）为例，自上而下十个部分：

```markdown
---
name: pdf                        ← ① Frontmatter（原样保留）
description: "Full-spectrum PDF skill: ..."
name_cn: "PDF助手"
license: ...
---

# Pdf                            ← ② 标题

<!-- compiled by ai-skill-compiler 0.3.1 | engine=llm | profile=safe | ir=0.3 -->
                                  ← ③ 编译溯源注释
<!-- CONTRACT: this document is the skill's instruction SPECIFICATION. ... -->
                                  ← ④ 执行契约

## GOAL                          ← ⑤ 目标

## REQUIRED INPUTS               ← ⑥ 输入契约

## POLICY                        ← ⑦ 策略（义务/禁令）

## RULES                         ← ⑧ 条件规则

## FLOW                          ← ⑨ 执行流（可多段）

## TOOLS / KNOWLEDGE / DECISIONS / CONSTRAINTS / ERROR HANDLING / OUTPUT
                                  ← ⑩ 按需出现的辅助段
```

各部分作用与设计意图：

| # | 部分 | 作用 | 设计意图 |
|---|---|---|---|
| ① | Frontmatter | name/description/触发词等元数据 | **逐字保留**（含引号格式），任何 Runtime 的 skill 索引/加载不受影响 |
| ② | 标题 | 人类可读的 skill 名 | 由 IR meta 派生，保持文档可读性 |
| ③ | 溯源注释 | 编译器版本/引擎/配置/IR 版本 | 追溯产物由哪套配方生成（对应缓存键），幂等重编译的识别标记 |
| ④ | CONTRACT | 声明本文档是"指令规范"而非"待执行动作" | 修复伪代码祈使语气诱导模型跳过计划直接执行的问题（实测案例固化） |
| ⑤ | GOAL | 一句话目的（what & why） | 第一性：不含步骤与条件，为注意力锚定方向 |
| ⑥ | REQUIRED INPUTS | `INPUT x REQUIRED/OPTIONAL // 说明` | 外部契约显式化：Runtime/调用方一眼看清依赖 |
| ⑦ | POLICY | `MUST/MUST_NOT/SHOULD/MAY 动作 WHEN 条件 // Pxx` | **义务的第一性载体**；行尾短码 `// P01` 是可追溯锚点（被其他规则引用时可字面定位）；quality 模式下 KNOWLEDGE 层标签保持全写 |
| ⑧ | RULES | `RULE Rxx / WHEN…/ THEN…/ ELSE…` | 条件→动作映射，处理特定情形；条件显式化消除"模型自行推导适用场景" |
| ⑨ | FLOW | `FLOW Fxx 名称` + 有序步骤 + `IF 条件 缩进动作` + `// TERMINAL` | 主执行序列；步骤**引用**规则（`apply R01`、`enforce P05`）而非复制正文（唯一表示原则）；`// TERMINAL` 标记流程终点 |
| ⑩ | 辅助段 | TOOLS（含 `PATH 原生相对路径` 与 PARAM 表）/ KNOWLEDGE（背景，`[reference]` 层级）/ DECISIONS（互斥 CASE）/ CONSTRAINTS（不变量）/ ERROR / OUTPUT | 均按需渲染；文件引用用原生相对路径（native 模式），跨文件加载意图由 `skill://` 仅在 registry 模式的 Resource Map 中表达 |

**引用与寻址速查**（native 模式默认）：

```text
// P01            POLICY 行尾锚点（同段内定位）
RULE R01          规则定义行
FLOW F02 名称      流程定义行（ID+语义名）
K19               KNOWLEDGE 条目（正文引用裸 ID）
scripts/make.sh   包内文件 → 原生相对路径，直接可执行
```

完整 URI（`skill://<skill>/<kind>/<ID>[-slug]`）不出现在 native 产物正文中，仅存于 `.skill-compiler/manifest.json` 注册表（供 Skill Manager 渐进加载路由）；registry 模式（P2）才在文档头渲染 Resource Map 并要求 Runtime 具备确定性解析能力。


