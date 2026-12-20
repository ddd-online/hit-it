---
name: limit-report
description: 按“数据、决策、报告”三阶段生成 A 股涨停复盘；数据阶段输出目标交易日当日的 Markdown 与 JSON 数据文件，决策阶段基于当前及向前最多 5 个交易日的单日数据报告、CLI 多报告对比结果和检索到的消息面形成结论。
---

# 涨停复盘（limit-report）

按以下顺序完整执行：

1. **数据**：采集目标交易日当日数据，生成固定模板的单日 Markdown 数据报告和 JSON 数据文件。
2. **决策**：读取当前与历史单日 Markdown 数据报告，按日期调用 CLI 生成多日对比，并检索消息面，形成市场、题材、生命周期、龙头、健康度与个股结论。
3. **报告**：按固定模板写入决策报告和手机端摘要。

## 文件与输入

### 数据文件

- Markdown 数据报告：`report/涨停复盘/数据/<data_date>.md`，供 SKILL 阅读。
- JSON 数据文件：`report/涨停复盘/数据/JSON/<data_date>.json`，供 `hit-it-cli` 读取。
- 两份文件均只描述 `data_date` 当日的市场事实。

### 数据阶段输入

- 目标交易日当日的涨停、炸板、跌停、行情时间、题材与个股指标。
- 目标交易日当日全部精确题材对应的概念板块行情。

### 决策阶段输入

1. 当前单日数据报告：`report/涨停复盘/数据/<current_date>.md`。
2. 历史单日数据报告：`report/涨停复盘/数据/` 下当前日向前最多 5 个交易日的数据报告。
3. CLI 多报告对比结果：调用 `hit-it-cli compare-reports --date ...`，由 CLI 按日期读取 JSON 后输出。
4. 自行检索的消息面：新闻、公告、公司或行业信息；每条记录标题、原始来源、发布时间、链接和关联对象。

## 阶段一：生成数据报告

```bash
limit-report/scripts/hit-it-cli.exe prepare-candidates --write-data-report
limit-report/scripts/hit-it-cli.exe prepare-candidates --date YYYYMMDD --write-data-report
```

- 按 [references/data-report-template.md](references/data-report-template.md) 生成 Markdown 数据报告。
- 同一数据日同步生成 `report/涨停复盘/数据/JSON/<data_date>.json`。
- 数据报告包含市场概览、行业统计、最高板≥2的题材聚合、题材板块行情、全部当日涨停股、量价趋势、筹码推演、一字板原始字段和数据质量。
- 数据报告写当日事实、派生指标、口径限制与缺失状态。
- 指定早于最新行情日的交易日时，脚本按目标交易日截断个股指标、用目标日 K 线判断一字板；目标日行情时间与板块快照写“未获取”，并在数据限制中标明“历史回补”。
- 需要审计脚本输出时使用 `hit-it-cli.exe prepare-candidates --json` 或 `--compact`，结果用于数据阶段排查。

## 阶段二：多报告输入与决策

先完整读取当前单日数据报告，再读取当前日向前最多 5 个交易日的历史数据报告，随后调用 `compare-reports` 并补充消息面。

### 1. 多日比较

```bash
limit-report/scripts/hit-it-cli.exe compare-reports \
  --date <previous_date> \
  --date <current_date> \
  --theme <题材1> --theme <题材2>
```

- `--date` 传入 2 至 6 个日期，即当前交易日及向前最多 5 个交易日；支持 `YYYY-MM-DD` 或 `YYYYMMDD`。
- CLI 按日期读取 `report/涨停复盘/数据/JSON/<date>.json`。
- `--theme` 可重复传入，用于筛选相关题材；省略时输出输入日期的全部题材。
- 默认模式计算相邻日期之间的上一交易日涨停股表现、分模式反馈与最高板状态。
- `--no-fetch` 模式计算市场、题材和板块行情多日序列。
- 在决策报告中记录实际传入的日期、对比结果和消息核验记录。

### 2. 市场与接力判断

- 读取当前与历史数据报告中的涨停、跌停、炸板、封板、最高板、接力反馈和开盘分布。
- 对比当前与历史数据报告及 `compare-reports` 输出中的原始数字。
- 写明行情时间、输入日期、数据质量与口径限制。
- 市场定性由模型基于原始数字形成，并写出判断理由。

### 3. 题材、生命周期与龙头

- 从当前数据报告的“题材板块行情”和“当日涨停股清单”读取全部题材；从“题材聚合”读取最高板≥2的题材。
- 用多份数据报告或 `compare-reports` 输出比较涨停家数、最高板、板块涨幅、换手、成交额与主力净流入。
- 生命周期使用 `点火 / 扩散 / 加速 / 收缩` 四值，并结合多日数字写明理由。
- 龙头判断综合首封、末封、连板高度、换手、成交额、开板与回封、封单、板块跟随和健康度。
- 健康度三格使用 `正 / 弱 / 负 / 未知`；正、弱、负均附两个时点与具体数字，缺少可比数字时写“未知”。

### 4. 消息面核验

- 使用网页搜索、公告页面或 `hit-it-cli fetch-news` 重点检索题材与个股的催化消息和暴雷消息。
- 记录标题、原始来源、发布时间、链接、关联对象与消息类型。
- 消息分类为 `催化 / 暴雷 / 澄清 / 常规风险提示 / 无法核验`；二手转述回溯原始来源。
- 催化消息用于确认题材或个股驱动；暴雷消息重点核验财务造假、立案调查、退市风险、重大违规、重大违约、资金占用、业绩暴雷等实质性负面事实。
- 常规风险提示与澄清公告作为背景信息记录；排除依据采用可核验的数据原因或实质性暴雷事实。
- 行情数字以数据报告和 `compare-reports` 输出为准，消息面用于确认催化与识别暴雷风险。
- 缺失字段写“未获取”，真实 0 写 0。

### 5. 个股最终状态

- 考察当前数据报告中的全部当日涨停股。
- 每只股票的状态写为 `可打板` 或 `排除`。
- `可打板` 写明支持依据与失效条件；`排除` 写明可核验的数据原因。
- 结论写明依据来自当前/历史数据报告、`compare-reports` 输出或消息面。

详细规则见 [references/selection-rules.md](references/selection-rules.md) 与 [references/lifecycle-rules.md](references/lifecycle-rules.md)。

## 阶段三：生成决策报告

1. 读取 [references/report-template.md](references/report-template.md)，按模板逐节填写并保持小节顺序。
2. 写入 `report/涨停复盘/<data_date>.md`，同名重跑覆盖更新。
3. 按 [references/mobile-summary.md](references/mobile-summary.md) 输出手机端摘要。
4. 报告和最终回复写入“不构成投资建议”。

## 时间与数据质量

1. **盘中快照（in）**：`09:30–11:30`、`13:00–14:30` 标“盘中部分量 / 截至 T 时点”。
2. **午间与窗口外（off）**：`11:30–13:00`、`14:30–15:00` 及未收盘时标运行窗口；已有同日快照时跟踪更新，缺少同日快照时写“待合法窗口更新”。
3. **集中竞价**：`09:25` 前 `open=0` 写“未撮合”，涨跌家数和均值写“未获取”。
4. **日期一致性**：`generated_at` 记录执行时间，`data_date` 记录行情实际日期，`quote_date`/`quote_time` 取自行情响应；日期不一致时相关字段写“未获取”。
5. **停牌与行情缺失**：实时行情用于确认停牌；历史 K 线缺少目标日记录时写“行情缺失”。

## 输出分工

- 数据阶段写 `数据/<date>.md` 与 `数据/JSON/<date>.json`；Markdown 给 SKILL，JSON 给 CLI。
- 决策阶段写 `report/涨停复盘/<date>.md` 主报告。
- `compare-reports` 输出到终端，供决策使用。
- 所有报告和最终回复写“不构成投资建议”。

## 参考资料

- [references/data-report-template.md](references/data-report-template.md)：单日 Markdown 数据报告模板与字段。
- [references/runtime-context.md](references/runtime-context.md)：命令、脚本职责与三阶段边界。
- [references/selection-rules.md](references/selection-rules.md)：决策输入与判断参考。
- [references/lifecycle-rules.md](references/lifecycle-rules.md)：生命周期、龙头和健康度观察框架。
- [references/upstream-and-evaluation.md](references/upstream-and-evaluation.md)：数据文件复用、多报告对比与次日复核。
- [references/report-template.md](references/report-template.md)：决策报告固定骨架。
- [references/mobile-summary.md](references/mobile-summary.md)：手机端摘要固定格式。

本技能自带 Windows amd64 命令行程序 `scripts/hit-it-cli.exe`。
