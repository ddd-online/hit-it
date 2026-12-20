# 项目代理说明

本目录维护一个独立的涨停复盘技能：

- `limit-report`：按“数据 -> 决策 -> 报告”生成盘中与收盘涨停复盘。

## 开始工作前

1. 先读唯一入口：`limit-report/SKILL.md`。
2. 按任务读取对应的 `limit-report/references/*.md`，不要一次加载全部参考文档。
3. 修改代码前在 `hit-it-cli/` 目录运行 `go test ./...` 获取基线。
4. 运行复盘前确认当前工作目录是目标工作区；CLI 使用当前目录读取和写入 `report/`，并生成 `report_path`。

## 项目结构

```text
hit-it/
├── hit-it-cli/
│   ├── main.go
│   ├── go.mod
│   ├── go.sum
│   └── internal/
│       ├── cli/
│       ├── httpc/
│       ├── market/
│       ├── sector/
│       ├── limitup/
│       └── prepare/
├── limit-report/
│   ├── SKILL.md
│   ├── agents/openai.yaml
│   ├── references/
│   └── scripts/hit-it-cli.exe
└── ...
```

- `limit-report/SKILL.md` 是唯一业务入口。
- `references/` 存放数据报告模板、决策参考、生命周期观察框架、运行边界和固定主报告模板。
- `limit-report/scripts/hit-it-cli.exe` 是 Windows amd64 运行期程序。
- 根目录 Go 包实现 Cobra 命令入口、直连网络层、行情取数、报告渲染和测试。

## 核心边界

- CLI 只负责取数、聚合、派生计算、来源限制和数据质量标注，不内置阈值、评分、情绪定级、候选过滤或自动否决。
- 数据阶段必须生成固定模板的单日数据报告：`report/涨停复盘/数据/<data_date>.md`（供 SKILL）和 `report/涨停复盘/数据/JSON/<data_date>.json`（供 CLI）。
- 单日数据报告只包含 `data_date` 当日涨停、炸板、跌停、最高板≥2的题材聚合、板块行情和个股数据，不包含其他交易日数据或历史报告清单。
- 数据报告必须包含全部当日涨停股、最高板≥2的题材聚合和题材板块行情；除题材聚合按最高板过滤外，不按板块、ST、停牌、一字板、换手、涨幅、晋级率或其他指标筛选个股。
- 决策阶段只能读取当前单日 Markdown 数据报告、当前日向前最多 5 个交易日的 Markdown 数据报告、`compare-reports --date ...` 的多报告对比输出和模型自行检索的消息面；不得直接调用其他行情子命令或直接读取 `数据/JSON/*.json`。
- 模型基于这三类允许输入决定市场情绪、生命周期、龙头、健康度与每只股票的最终状态。
- 最终状态只能是“可打板 / 排除”，不创建观察池。
- 不输出推荐板块或板块内候选股票；生命周期只保留阶段、龙头与健康度。
- 不依赖外部状态文件，也不读取未在本技能中定义的文件。
- 所有报告和最终回复必须写“不构成投资建议”。

## 命令与工作目录

代码测试在 `hit-it-cli/` 模块目录运行：

```powershell
Push-Location hit-it-cli
go test ./...
Pop-Location
```

每个交易日先生成目标日的单日数据报告：

```powershell
limit-report\scripts\hit-it-cli.exe prepare-candidates --write-data-report
limit-report\scripts\hit-it-cli.exe prepare-candidates --date YYYYMMDD --write-data-report
```

`save-limit-pool` 仅用于独立保存某日涨停池，不是生成单日数据报告的前置步骤。

需要跨日比较时，在决策阶段显式调用：

```powershell
limit-report\scripts\hit-it-cli.exe compare-reports `
  --date YYYY-MM-DD `
  --date YYYY-MM-DD `
  --theme 题材
```

不要假设报告应写入代码项目根目录。数据报告与决策报告路径都以当前工作目录为基准。

## 运行期数据规则

### limit-report

- 当日涨停必须由 `hit-it-cli.exe fetch-limit-up --current-only --json` 现场获取，不能用旧报告冒充当日。
- 数据阶段运行 `hit-it-cli.exe prepare-candidates --write-data-report`，同时写入 `report/涨停复盘/数据/<data_date>.md` 与 `report/涨停复盘/数据/JSON/<data_date>.json`，Markdown 必须符合 `references/data-report-template.md`。
- `prepare-candidates --write-data-report` 只采集目标日当日数据，同时采集当前全部题材对应的概念板块行情并写入数据报告；未匹配或未获取写明限制。
- 单日数据报告不读取、不要求、不输出前一交易日数据、历史报告列表或昨日开盘/晋级反馈。
- `--compact` / `--json` 仅供数据阶段审计，不是决策输入；`--compact` 必须包含全部题材与全部当日涨停股。
- 决策阶段不得直接读取 `report/涨停复盘/数据/JSON/*.json`、`report/涨停池/*.json`、`--json` 输出、旧复盘报告结论，也不得直接调用除 `compare-reports` 与 `fetch-news` 外的行情子命令补充数字。
- `compare-reports` 只接受 2 至 6 个 `--date`（当前交易日+向前最多 5 个交易日），超过 6 个日期必须报错；CLI 按日期读取 `数据/JSON/<date>.json`，不解析 Markdown；默认输出市场/题材/板块多日序列与相邻日接力反馈；`--no-fetch` 只计算 JSON 内序列。
- `data_date` 是行情实际日期，`generated_at` 是执行时间，`quote_date`/`quote_time` 来自行情响应，三者不得混用。
- `quote_date != data_date` 时，本轮接力反馈不是当日口径，标“数据未获取”，不得据此给当日结论。
- `quote_time` 必须来自行情响应；`09:25` 前 `open=0` 标“未撮合”，不得计算涨跌幅、涨跌家数或均值，不得出现 `-100%`。
- 不设置自动退潮时点或自动情绪定级；由模型结合原始数字和行情时间判断并写明理由。
- 行情取数失败时 `quote_date` 必须为 `null`，不得回填 `data_date`。
- 数据阶段固定写入 `report/涨停复盘/数据/<data_date>.md` 和 `report/涨停复盘/数据/JSON/<data_date>.json`；决策报告固定写入 `report/涨停复盘/<data_date>.md`；同一数据日重跑覆盖更新。
- 数据报告生成不读取 `report/涨停池/<previous_date>.json`，昨日池文件不再是数据阶段前置依赖。
- `save-limit-pool` 独立保存指定交易日涨停池；已有文件不得覆盖。
- 同花顺历史池的“几天几板”是窗口涨停次数，不是当前连板数；只有东财 `lbc`、天数等于板数的等价窗口或连续交易日池回算值可作为连续板数。
- 盘后保存由 `hit-it-cli.exe save-limit-pool` 单独负责，默认保存最近已完成交易日，并用 `--date YYYYMMDD` 支持指定日期。
- 主流程的数据报告只使用数据阶段采集的 `fetch-sector-boards` 等价结果；`fetch-sector-leaders` 等扩展子命令不作为决策阶段输入。
- `fetch-sector-boards`、`fetch-sector-leaders` 不提供按换手、涨幅、市值、上涨家数或 ST 的自动过滤参数。
- `fetch-sector-boards` 输出必须在取数层检查 `source_board_code`、`downstream_supported` 与字段质量并失败关闭；数据报告只写口径限制与缺失，不展示行情供应方或来源字段。
- `hit-it-cli.exe fetch-news` 只可作为决策阶段的消息检索工具，不能替代行情数据或题材级网页搜索。
- 最新催化必须记录标题、原始来源、发布时间和链接；二手转述必须回溯原始来源。
- 筹码字段必须标“日K+换手率推演值”。
- `metric_quality` 标记数据质量，不自动决定股票状态：原始指标完整可为 `exact`（包括字段完整的腾讯日K），`degraded` 的筹码与换手只能作降级证据，`unavailable` 必须明确写出缺失。

## 数据与网络

- Go 程序只使用 Go 标准库与已锁定的 Cobra、`golang.org/x/text` 依赖。
- 真实数据由 `hit-it-cli.exe` 获取，不新增外部项目路径依赖。
- 网络请求统一走 `internal/httpc`，强制直连并绕过系统代理。
- 主数据源和备用源必须保留，不得因主接口暂时可用而删除回退逻辑。
- 东方财富日K节点按顺序尝试 `push2his.eastmoney.com`、`push2.eastmoney.com`、`push2delay.eastmoney.com`；单个节点失败不得熔断整轮，应继续下一个节点。
- `push2test` 的日K路径可能返回空数据、过期日期、周末记录或与涨停池冲突的数据，不得作为生产日K源；生产日K必须保留腾讯回退。
- 腾讯日K响应中的原始换手率与成交额字段必须直接保留；只有这些字段缺失时才按当前流通股本近似，并将换手率标 `≈`、质量标 `degraded`。使用原始字段的腾讯日K可标 `exact`，但来源仍须写“腾讯日K”。
- 东财板块 `f160` 与 `f109` 可能逐行同值，10 日涨幅不可直接信任；需要时使用腾讯日K回算。
- 东财部分节点的 `f109/f160/f10` 可能整列为 `-`，输出必须标“未获取”。
- 东财 `f109` 与 `f160` 整批同值时，`change10_pct` 必须为 `null`，不能保留同值充当 10 日涨幅。
- 不同口径数值不可混算；CLI 内部保留 `source`、`source_name` 用于取数校验和排障，但单日数据报告、`compare-reports` 输出和 SKILL 不要求模型关注或展示行情来源。
- 接口无数据时使用 `None` 或 `-`，并标“未获取”；不得填 0，不得用本机日期或最近K线冒充目标日期。
- 接口返回真实 0 与“未获取”必须区分。

## 模型判断边界

- 决策阶段允许的输入：当前单日 Markdown 数据报告、当前日向前最多 5 个交易日的 Markdown 数据报告、`compare-reports --date ...` 多报告对比结果、模型自行检索的消息面；禁止直接读取 `数据/JSON/*.json` 或窗口外更早报告。
- 决策阶段不得调用 `fetch-limit-up`、`fetch-sector-boards`、`fetch-sector-leaders`、`fetch-stock-metrics`、`fetch-stock-structure`、`fetch-capital-flow` 等行情子命令；跨日比较统一调用 `compare-reports`，消息检索可用 `fetch-news`。
- 题材优先使用精确概念代码聚合，不用名称模糊匹配代替。
- CLI 不计算题材强度分或个股结构分，不自动判定可打板；模型可自行比较数据，并在报告中引用原始数字。
- 一字板只保留 `one_word`、`board_amount_yi`、`seal_fund_yi`、`seal_fund_ratio_pct`、`seal_fund_over_float_pct` 等原始字段，不再输出概率分档或自动可执行结论。
- 停牌最高板的行业、概念与相关股票作为上下文输出，不自动排除其他股票。
- 基本面与风险信息由模型查看公告与新闻后判断，不设固定评分表。
- 最终状态只能是“可打板 / 排除”；“可打板”必须写支持依据与失效条件，“排除”必须写可核验原因。

## 报告与回复

- 报告使用中文，不使用表情符号。
- 数字进入表格，趋势用箭头，状态使用固定标记。
- 决策报告必须列出使用的当前与历史单日数据报告、`compare-reports` 实际输入日期和消息来源。
- `可打板名单`表头不得修改。
- 报告必须保留“上游复用”“昨日涨停今日集体开盘”“次日 9:25 开盘退出复核”三节。
- `09:25` 前“昨日涨停今日集体开盘”整节写“开盘价未撮合”，所有涨跌家数与均值写“未获取”。
- 盘中未收盘时，次日竞价分母标“待收盘确认”。
- 所有报告和最终回复必须写“不构成投资建议”。

## 修改与验证

- Go 代码使用 `gofmt` 格式化，文件编码为 UTF-8。
- 文档与注释使用中文。
- 不新增未锁定依赖，不新增密钥，不写缓存数据。
- 修改取数接口、字段或口径时，同步检查根目录 Go 实现、相关 reference、报告模板和 Go 测试。
- 新解析器、筛选无关逻辑或金额计算应有最小单测或自检。
- 单日报告隔离历史数据、多报告对比与向前 5 个交易日窗口、相邻日反馈、历史板数、日K降级、多题材板块定位、数据质量标记和北京时间收盘判断必须有离线回归测试。
- 修改后至少运行：

```powershell
Push-Location hit-it-cli
go test ./...
go vet ./...
go build -trimpath -ldflags "-s -w" -o ..\limit-report\scripts\hit-it-cli.exe .
Pop-Location
```

- 修改取数命令后，还要用真实标的验证文本和 `--json` 两条分支。
- 修改 `SKILL.md` 后，运行 skill 结构校验：

```powershell
python -X utf8 C:\Users\ljw\.codex\skills\.system\skill-creator\scripts\quick_validate.py D:\github\hit-it\limit-report
```

- 仅支持 Windows amd64 二进制，编译目标为 `limit-report/scripts/hit-it-cli.exe`。
- 不提交临时输出、测试缓存或未使用的旧脚本。
