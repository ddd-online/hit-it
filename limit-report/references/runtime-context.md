# 运行期三阶段边界与输出字段

## 固定顺序

`数据 -> 决策 -> 报告`

数据阶段每份报告只描述一个数据日期；决策阶段需要多日比较时，显式调用 `compare-reports`，其输入是 2 至 6 份单日数据报告，即当前交易日及最多向前 5 个交易日。

## 阶段一：数据

### 命令

```bash
limit-report/scripts/hit-it-cli.exe prepare-candidates --write-data-report
limit-report/scripts/hit-it-cli.exe prepare-candidates --date YYYYMMDD --write-data-report
```

输出文件：

```text
report/涨停复盘/数据/<data_date>.md
report/涨停复盘/数据/JSON/<data_date>.json
```

Markdown 数据报告供 SKILL 阅读；JSON 数据文件仅供 CLI 处理。同日重跑覆盖更新。单日数据报告使用目标日现场取数结果；`save-limit-pool` 独立保存指定交易日涨停池。

审计与调试输出：

- `--compact`：单行完整当日数据 JSON；
- `--json`：完整当日原始字段 JSON；
- 默认命令：当日文本摘要。

审计输出用于数据阶段排查。

### 数据阶段脚本职责

`hit-it-cli.exe prepare-candidates --write-data-report` 负责：

1. 只获取目标数据日当日的涨停、炸板、跌停与行情时间；
2. 按目标交易日现场取数并汇总当日数据；
3. 批量获取当日涨停股精确概念，聚合精确概念与名称情绪组；保留单票题材；
4. 按目标交易日截断全部当日涨停股的日K、均线、量比、涨跌、筹码推演与一字板原始字段；历史回补日的一字板由目标日日K判断；
5. 保留行业涨停分布、炸板池、跌停池；
6. 当前交易日通过 `fetch-sector-boards` 等价逻辑获取全部精确题材对应的概念板块行情；历史回补日将目标日题材板块行情写为“未获取”；
7. 按 [data-report-template.md](data-report-template.md) 生成只包含目标交易日事实的 Markdown 数据报告，并写出同内容结构的 `数据/JSON/<data_date>.json` 供 CLI 使用。

脚本输出当日数据、派生指标、质量状态与口径限制，判断由模型完成。

### 单日数据报告内容

- 数据范围与限制；
- 当日市场概览；
- 当日行业涨停分布、炸板池、跌停池；
- 最高板≥2的题材聚合；
- 当日题材板块行情；
- 当日全部涨停股清单、量价趋势、筹码推演、一字板原始字段；
- 数据质量与缺口。

单日数据报告呈现目标交易日当日的市场事实、质量状态与口径限制。

## 阶段二：决策

### 允许输入

1. 当前单日数据报告：`report/涨停复盘/数据/<current_date>.md`；
2. 历史单日数据报告：`report/涨停复盘/数据/<other_date>.md`，仅限当前日向前最多 5 个交易日；每个文件只描述自身日期；
3. `hit-it-cli compare-reports --date ...` 的多报告对比输出；CLI 按日期读取 JSON，SKILL 读取 Markdown 数据报告；
4. 模型自行检索的新闻、公告、公司或行业信息。

### 多报告对比命令

```bash
limit-report/scripts/hit-it-cli.exe compare-reports \
  --date <date1> \
  --date <date2> \
  [--date <date3>] \
  [--theme 题材1 --theme 题材2] \
  [--no-fetch] [--json]
```

- 传入 2 至 6 个 `--date`（当前交易日+向前最多 5 个交易日，支持 `YYYY-MM-DD` 或 `YYYYMMDD`）；超过 6 个日期时 CLI 直接报错；CLI 按数据日期排序并去重。
- CLI 根据日期读取 `report/涨停复盘/数据/JSON/<date>.json`。
- 默认按相邻报告运行下一交易日行情拉取，计算上一交易日涨停股在下一交易日的表现、分模式反馈与最高板状态。
- `--no-fetch` 只计算报告内的市场、题材、板块行情多日序列。
- 默认输出 Markdown 到终端，`--json` 输出结构化结果。

### 决策阶段执行方式

- 读取当前与历史 Markdown 数据报告。
- 跨日数字通过 `compare-reports --date ...` 获取，CLI 按日期读取数据 JSON。
- 消息核验通过网页、公告页面或 `fetch-news` 完成。
- 结论依据写入决策报告，并引用数据报告或 CLI 输出的原始数字。
- 缺失数据写“未获取”，真实 0 写 0。

### 模型负责的判断

模型读取允许输入后负责：

1. 市场环境、接力强弱与风险；
2. 题材阶段、扩散与延续性；
3. 龙头认定、带动性与健康度三检查；
4. 消息真伪、催化强度与实质性暴雷风险；
5. 当前报告全部当日涨停股的最终状态写为 `可打板 / 排除`。

模型可以形成自己的比较框架，并引用单日数据报告或 `compare-reports` 输出中的原始数字。

## 阶段三：报告

1. 按 [report-template.md](report-template.md) 写入 `report/涨停复盘/<data_date>.md`；
2. 写明实际引用的当前/历史数据报告、`compare-reports` 输入日期和消息核验记录；
3. 按 [mobile-summary.md](mobile-summary.md) 输出手机端摘要；
4. 所有报告与回复写“不构成投资建议”。

## 数据阶段输出字段（v2）

`hit-it-cli.exe prepare-candidates --json` 顶层包含：

- `schema`、`generated_at`、`data_date`、`quote_date`、`quote_time`；
- `report_path`、`data_report_path`、`data_json_path`、`run_window`、`run_context`；
- `data_scope`、`limitations`；
- `market_context`、`market`、`industry_dist`、`zb_rows`、`dt_rows`；
- `themes`：全部当日题材聚合；
- `stocks`：全部当日涨停股、指标、筹码与质量；
- `metric_quality_summary`。

`--compact` 保留全部题材与全部当日涨停股，同时返回 `data_report_path`、`data_json_path` 与 `report_path`。

## 数据质量与缺失处理

- `metric_quality`：`exact` 表示指标完整；`degraded` 表示关键字段缺失或使用近似口径；`unavailable` 表示未获取。
- 历史回补日（目标交易日早于最新行情日）：个股指标按目标日截止，一字板按目标日日K判断；目标日行情时间与题材板块行情写“未获取”，数据限制标明“历史回补”。
- `quote_date != data_date` 时，目标日行情口径不一致，标“数据未获取”。
- `09:25` 前 `open=0` 标“未撮合”，涨跌幅、涨跌家数与均值写“未获取”。
- 实时行情用于识别停牌；历史 K 线缺少目标日记录时标“行情缺失”。
- 盘中运行的数据为部分日数据，必须标“盘中部分量 / 截至 T 时点”。
- 真实 0 与缺失严格区分；不同口径字段分开展示，口径限制与缺失如实记录。
