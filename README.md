# hit-it

面向 A 股短线结构复盘的自包含项目，提供 Go 编写的 `hit-it-cli`、`limit-report` 涨停复盘 Codex skill 和单元测试。

- `hit-it-cli`：Cobra 命令行入口，替代原 Python 取数与报告脚本。
- `limit-report`：按“数据 -> 决策 -> 报告”生成盘中与收盘涨停复盘。

所有报告均不构成投资建议。

当前版本：1.11.1

## 能力边界

- 采集层只取数、聚合、计算派生指标和标注数据质量，不设置数值门槛、评分表、情绪否决或候选过滤。
- 数据阶段生成固定模板的单日数据报告：`report/涨停复盘/数据/<data_date>.md`（供 SKILL）和 `report/涨停复盘/数据/JSON/<data_date>.json`（供 CLI）。
- 单日数据报告只包含目标交易日当日的涨停、炸板、跌停、最高板≥2的题材聚合、题材板块行情、全部当日涨停股量价/筹码/一字板字段与数据质量，不混入其他交易日数据。
- 决策阶段只使用当前单日 Markdown 数据报告、当前日向前最多 5 个交易日的 Markdown 数据报告、`compare-reports --date ...` 多报告对比输出和模型自行检索的消息面，不直接调用其他行情子命令或直接读取数据 JSON。
- 个股最终状态只能是“可打板 / 排除”，不创建观察池。
- 不输出推荐板块或板块内候选股票；生命周期只保留阶段、龙头与健康度。

## 目录结构

```text
hit-it/
├── hit-it-cli/
│   ├── main.go
│   ├── go.mod
│   ├── go.sum
│   └── internal/
│       ├── cli/       # Cobra 命令入口
│       ├── httpc/     # 强制直连 HTTP 客户端
│       ├── market/    # 行情、日K、筹码、资金流、新闻
│       ├── sector/    # 板块行情与成分股
│       ├── limitup/   # 涨停池、历史池、保存与复用
│       ├── comparison/# 多份单日数据报告对比
│       └── prepare/   # 数据装配与数据报告渲染
└── limit-report/
    ├── SKILL.md
    ├── agents/openai.yaml
    ├── references/
    └── scripts/hit-it-cli.exe
```

`limit-report/SKILL.md` 是唯一业务入口，其 `references/` 提供数据报告模板、决策参考、生命周期观察框架、运行边界和固定主报告模板。

## 环境与构建

- Go 1.26+。
- 目标平台：Windows amd64。
- 依赖：`github.com/spf13/cobra`、`golang.org/x/text`。

从 `hit-it-cli` 模块编译到技能目录：

```powershell
Push-Location hit-it-cli
go build -trimpath -ldflags "-s -w" -o ..\limit-report\scripts\hit-it-cli.exe .
Pop-Location
```

运行期强制直连并绕过系统代理，网络层位于 `internal/httpc`。

## 快速开始

项目根目录适合开发和测试；实际报告和涨停池文件从当前工作目录读写。生成复盘报告前先进入目标工作区。

进入目标工作区后生成目标交易日单日数据报告：

```powershell
cd <目标工作区>
limit-report\scripts\hit-it-cli.exe prepare-candidates --write-data-report
limit-report\scripts\hit-it-cli.exe prepare-candidates --date YYYYMMDD --write-data-report
```

数据报告固定写入：

```text
report/涨停复盘/数据/<data_date>.md
report/涨停复盘/数据/JSON/<data_date>.json
```

Markdown 数据报告给 SKILL 阅读；JSON 数据文件只给 CLI 处理，SKILL 不直接读取。`--compact` / `--json` 仅用于数据阶段审计；`--compact` 输出完整题材列表与全部当日涨停股的扁平化数据，`--json` 输出完整原始字段。决策阶段读取当前与最近 5 个交易日的 Markdown 数据报告、`compare-reports --date ...` 输出以及自行检索的消息面，决策报告写入：

```text
report/涨停复盘/<data_date>.md
```

涨停池可由 `save-limit-pool` 独立保存在 `report/涨停池/<date>.json`，已有文件不覆盖；它不是生成单日数据报告的前置条件。

跨日比较时显式调用：

```powershell
limit-report\scripts\hit-it-cli.exe compare-reports `
  --date YYYY-MM-DD `
  --date YYYY-MM-DD `
  --theme 题材
```

`data_date` 取行情实际日期，不取执行日期。凌晨、跨日或非交易日运行时，不使用本机日期改写报告文件名。

## 三阶段运行流程

1. 生成固定模板的单日数据报告：

```powershell
limit-report\scripts\hit-it-cli.exe prepare-candidates --write-data-report
```

当前交易日的数据阶段会同时采集目标日全部题材对应的概念板块行情；单日数据报告包含当日市场、行业、最高板≥2的题材聚合、板块行情、全部涨停股量价与筹码和数据质量，不含其他交易日数据。

指定早于最新行情日的交易日时，`prepare-candidates --date` 按目标交易日截断个股日K、均线与筹码，并用目标日K线判断一字板；目标日行情时间与题材板块行情无历史快照时写“未获取”，并在数据限制中标明“历史回补”。

2. 决策阶段读取：

- 当前单日数据报告 `report/涨停复盘/数据/<data_date>.md`；
- 历史单日数据报告 `report/涨停复盘/数据/<other_date>.md`，最多向前 5 个交易日；
- `compare-reports --date ...` 按日期读取 `数据/JSON/<date>.json` 后生成的多日序列与相邻日接力反馈；
- 模型自行搜索的新闻、公告与行业消息。

决策阶段仅可显式调用 `compare-reports` 做跨日计算、调用 `fetch-news` 做消息检索，不直接读取 `数据/JSON/*.json`、涨停池 JSON 或旧复盘报告结论。消息必须记录标题、来源、时间与链接。

3. 决策完成后按主报告模板写入 `report/涨停复盘/<data_date>.md`，并输出手机摘要。

## Cobra 命令

| 命令 | 用途 |
|---|---|
| `save-limit-pool` | 独立保存指定交易日涨停池，支持 `--date YYYYMMDD` |
| `prepare-candidates` | 汇总目标交易日当日数据，生成 Markdown 数据报告与供 CLI 使用的 JSON；`--compact` / `--json` 用于审计 |
| `compare-reports` | 输入 2 至 6 个日期（当前日+向前最多 5 个交易日），按日期读取 JSON，计算多日序列与相邻日接力反馈 |
| `fetch-limit-up` | 当日及昨日涨停、跌停、炸板池和昨日涨停今日表现；`--current-only` 供运行时使用 |
| `fetch-limit-up-history` | 按指定日期回补历史涨停成功池 |
| `fetch-stock-structure` | 概念归属、股东户数、日K与筹码推演 |
| `fetch-stock-metrics` | 批量日K趋势、均线、量比、开盘差和筹码指标 |
| `fetch-sector-boards` | 概念/行业板块行情榜 |
| `fetch-sector-leaders` | 板块完整成分股行情与扩散统计 |
| `fetch-news` | 东方财富新闻与公告 |
| `fetch-capital-flow` | 个股主力及超大单/大单/中单/小单净流入 |
| `fetch-quote` | 腾讯个股行情快照与日K |

每个子命令支持 `--help` 查看参数；数据类命令支持 `--json`，`fetch-sector-leaders` 额外支持 `--compact`。

## 数据口径

- 涨停池主要来自东方财富 `push2ex`，涨停池不含 ST 与科创板；这是数据源限制，不是程序二次筛选。
- 题材使用精确概念聚合；单票题材与高板股票同样保留。
- 个股日K优先东方财富；生产节点按顺序重试，节点错误或返回过期/周末数据时继续下一节点，全部不可用后回退腾讯；`push2test` 最近日K曾与涨停池冲突，不作为生产日K源。
- 腾讯日K自带的原始换手率与成交额直接使用；只有字段缺失时才按当前流通股本近似并标 `≈`、质量标 `degraded`。
- `metric_quality` 标记数据质量：`exact` 表示原始指标完整（不限东方财富或腾讯原始口径，来源单独记录）；`degraded` 表示备用源缺失字段或使用近似换手；`unavailable` 明确标缺失。
- 板块行情优先东方财富；不可用时回退腾讯，板块代码与口径会不同。
- 东财 `f109` 与 `f160` 整批同值时，10 日涨幅输出 `null`。
- 个股主力净流入优先东方财富；不可用时回退新浪，拆分字段标“未获取”。
- 历史涨停成功池可由同花顺回补，但不包含炸板池、跌停池和市场封板率；“几天几板”不是当前连板数。
- 不同口径数值不可混算；供应方信息只保留在 CLI 内部用于取数校验和排障，数据报告与复盘报告不展示行情来源。
- 筹码分布是日K换手率衰减与三角分布推演值，不是券商原始筹码。
- 历史回补日使用目标日日K与涨停池数据；目标日行情时间、题材板块快照无法取得时写“未获取”，不混入生成时的最新交易日数据。

接口未返回数据时输出 `null` 或 `-`，并标“未获取”；不得填 0，也不得用本机时间或最近一根K线冒充目标日数据。

## 测试

在 `hit-it-cli` 模块目录运行：

```powershell
Push-Location hit-it-cli
go test ./...
go vet ./...
Pop-Location
```

涉及取数命令时，还应至少运行一次真实数据，并分别验证文本和 `--json` 输出可解析。

## 报告要求

- 报告使用中文，数字进入表格，状态使用固定标记，不使用表情符号。
- 报告固定包含“上游复用”“昨日涨停今日集体开盘”“次日 9:25 开盘退出复核”。
- 报告必须写清数据日期、执行时间、盘中快照或收盘复盘口径。
- 最终回复提供适合手机阅读的简短摘要。
- 所有报告结尾必须写“不构成投资建议”。

更完整的业务规则以 `limit-report/SKILL.md` 及其 `references/` 为准；代码修改、测试和文档维护约束见 `AGENTS.md`。
