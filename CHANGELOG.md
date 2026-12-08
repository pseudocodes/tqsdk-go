# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- **v1alpha3 对齐 tqsdk-python 3.10.6**（3.10.2–3.10.6 中缺失的功能）
  - 上期所/能源中心组合合约代码转换（Python `translator`）：行情服务的 `SHFE.ad2701-ad2702` 在收发时与
    CTP 写法 `SHFE.SP ad2701&ad2702` 互转；`QueryQuotes` 的组合品种（如 `SP au&au`）同时查询行情写法
  - OTG 能力：`AccountHandle.Capabilities()` / `Capability(name)`，常量 `core.CapabilitySHFEINECombination`、
    `core.CapabilitySHFEINEMarketOrder`；`trade.Session` 同名方法
  - 组合指令：`OrderRequest.OffsetLeg2`（上期所/能源中心组合套利，需 `shfe_ine_combination` 能力）、
    `OrderRequest.IsSwapOrder`（郑商所/大商所组合移仓，本地不校验，同 Python）；`model.Order.IsSwapOrder`
  - 结算单查询：`AccountHandle.RequestSettlementInfo`、`core.SettlementInfo` / `SettlementInfoRequest`，
    `trade.Session.RequestSettlementInfo` / `QuerySettlementInfo`，`TradingChanges.SettlementInfoRequestIDs`、
    `tqapi.Pulse.SettlementInfoRequestIDs`；只支持券商实盘账户
  - 新包 `settlement`：`Parse` 解析结算单文本（对应 `tqsdk.lib.parse_settlement_info`），空结算单返回 `ErrEmpty`
  - 金融期权分档：`core.Market.RequestAllLevelFinanceOptions`、`market.Market.QueryAllLevelFinanceOptions`、
    `tqapi.MarketAPI.RequestAllLevelFinanceOptions`（对应 `query_all_level_finance_options`，含 SSE.588000、
    SSE.588080、SZSE.159901）
  - 示例：新增 `examples/v1alpha3/optionlevels`
- **v1alpha3 快期模拟账户** (`core.KQConfig`，对应 Python `TqKq`)
  - 天勤服务端模拟盘，线上账号与密码由天勤平台身份（JWT `sub`）和编号派生，无需填写
  - `Number` 为 0 时是主账户，1–99 是辅账户；辅账户需要 `tq_ma` 功能权限
  - 同一编号在一个 Trading 内只能声明一次
  - 断线重连前重新登录并核对平台身份，身份变化时停止重连
  - 不支持沪深现货报单和远端风控设置，返回 `core.ErrUnsupported`
  - `trade` 包新增 `KQConfig`、`AccountSpec` 类型别名
- **v1alpha3 auth**: 新增 `auth.Identity` 服务、`TradeKind`（`BrokerAccount` / `KQAccount`）、
  `Request.Kind` / `Request.AuthID`、`Access.AuthID`、`ErrIdentityChanged`；`Grants` 解析 JWT `sub`
- **v1alpha3 core**: 新增 `ErrPermissionDenied`、`AccountHandle.Local()`
- **v1alpha3 config**: 账户新增 `kind`（`broker` / `kq` / `sim`）、`number`、`init_balance` 字段，
  `Load` 校验字段组合，`Account.Spec()` 按 `kind` 返回账户声明
- **v1alpha3 示例**: 新增 `examples/v1alpha3/kq`；`paper`、`targetpos` 新增 `-account sim|kq|kq1..kq99`

### Changed

- **v1alpha3 core**: 上期所/能源中心组合合约对外统一为 CTP 写法 `SHFE.SP xx&yy`，此前报价、合约资料与回报中
  是行情服务写法 `SHFE.xx-yy`；按旧写法订阅的代码需要改写
- **v1alpha3 core**: 快期模拟账户查询结算单返回 `core.ErrUnsupported`（同 Python）
- **v1alpha3 账户声明统一为 Config 字面量**: 实盘 `core.AccountConfig`、快期模拟 `core.KQConfig`、
  本地模拟 `sim.Config` 都直接实现 `core.AccountSpec`
- **v1alpha3 core**: 账户类型差异集中到内部 `accountPolicy`，通用交易路径不再判断账户类型
- **Breaking** `trade.Client`、`tqapi.TradeAPI` 的 `PrepareAccount` / `OpenAccount` 和 `core.Trading.OpenAccount`
  改为接收 `core.AccountSpec`；`trade` 与 `tqapi.TradeAPI` 传入 `sim.Config` 时返回 `core.ErrUnsupported`。
  传入 `core.AccountConfig` 的现有代码不受影响
- **Breaking** 移除 `sim.Account`；`sim.New` 改为返回 `sim.Config` 并标记 Deprecated，新增 `Config.WithDefaults()`
- **Breaking** `config.Account.AccountConfig()` 改名为 `Spec()`，返回 `core.AccountSpec`
- `AccountHandle.UserName()` 返回交易报文中的线上账号；快期模拟账户在 `Start` 成功后才有值
- `paper` 示例只平掉本次开仓的手数；快期模拟账户没有本地日结报告，示例跳过报告输出

### Fixed

- **v1alpha3 auth**: 网络错误不再携带完整请求 URL，避免交易发现请求中的 `account_id` 进入日志

### Documentation

- README 补充三类账户声明、快期模拟账户与配置文件 `kind` 说明
- README 补充金融期权分档、组合合约写法、组合指令、OTG 能力与结算单查询/解析，更新当前边界

## [d480c74] - 2026-11-09

未打 tag 的提交，引入 v1alpha3。

### Added

- **v1alpha3 SDK** (`shinny/v1alpha3`): 独立的新版 API，与 v1alpha1 / v1alpha2 不是直接替换关系
  - `market` — 后台推进的行情客户端：报价、Tick、单合约与多合约对齐 K 线订阅；合约列表、合约资料、
    期权与 GraphQL 查询；K 线、Tick、对齐 K 线历史分页
  - `trade` — 后台推进的交易客户端与 `Session`，通过 `Events`、`RunEvents` 或 `Serve` 消费交易事件
  - `tqapi` — `WaitUpdate` / `Pulse` / `IsChanging` 显式推进的策略循环、账户装配与协作式任务调度
    （`RegisterTask`，实时模式用本机时钟，回测用虚拟时钟）
  - `core` — Runtime、连接重连、diff 合并、窗口、查询、交易和变化追踪
  - `sim` — 本地模拟账户与实时模拟交易（paper trade），支持按合约覆盖保证金和手续费，提供日结报告
  - `backtest` — 离线数据集与在线历史行情（`Prefetch` / `Rolling`）回测、虚拟时间，
    报告包含收益率、年化收益、最大回撤、夏普率和索提诺比率
  - `targetpos` — 目标净仓任务：平今、平昨、开仓与追价，支持拆单、目标替换策略和撤单收尾
  - `risk` — 本地报撤单规则：`OpenCountLimit`、`OpenVolumeLimit`、`OrderRateLimit`
  - `config` — 基于 Viper 读取 YAML / TOML / JSON 配置并装配组件，未知键报错
  - `auth` — 天勤鉴权 Provider、名称服务路由发现与功能权限查询
- **v1alpha3 示例** (`examples/v1alpha3/`): `quote`、`kline`、`tick`、`multikline`、`download`、
  `strategy`、`paper`、`backtest`、`targetpos`；在线示例统一从 `TQ_AUTH_USER` / `TQ_AUTH_PASS` 读取天勤凭证，
  `backtest` 和 `targetpos` 默认离线运行
- **新增依赖**: `spf13/viper`

### Changed

- **Breaking** 模块最低 Go 版本由 1.21 提升至 1.27；v1alpha3 使用 `encoding/json/v2`，
  不支持 `GOEXPERIMENT=nojsonv2`。三个版本共用根目录 `go.mod`，要求作用于整个模块
- **依赖升级**: `coder/websocket` 1.8.12 → 1.8.14，`go.uber.org/zap` 1.27.0 → 1.28.0
- **完善 `.gitignore`**: 补齐 v1alpha1、v1alpha2、v1alpha3 示例二进制的忽略规则

### Documentation

- 按 v1alpha3 重写 README：运行要求、使用方式选择、行情与历史查询、账户与交易、
  模拟交易与回测、目标持仓与任务调度、配置文件、示例与当前边界

## [0.3.0] - 2026-03-21

### Added

- **v1alpha2 架构**: 全新设计的 v1alpha2 版本，采用分层架构
  - `api/` — 核心接口定义层：`Client`、`MarketService`、`TradeService`、`AuthService` 等接口及类型
  - `domain/` — 业务实现层：认证 (`AuthService`)、行情 (`MarketService`)、交易 (`TradeService`)、风控 (`RiskManager`)
  - `infra/` — 基础设施层：WebSocket 连接管理 (`WSManager`)、JSON 编解码 (`codec`)、GraphQL 查询构建器 (`graphqlx`)
  - `store/` — 数据存储层：行情存储 (`MarketStore`)、交易存储 (`TradeStore`)、交易状态存储 (`TradingStatusStore`)
  - `app/` — 应用组装层：`NewWiring` / `NewDefaultClient` 一键构建完整客户端

- **回测引擎** (`backtest/`): 完整的本地回测框架
  - `runtime/` — 事件驱动内核 (`EventKernel`)、模拟时钟 (`Clock`)
  - `data/` — 历史数据下载器、内存数据提供者 (`MemoryProvider`)、LRU 缓存
  - `market/` — 模拟行情服务 (`SimMarketService`)，支持懒加载数据下载
  - `trade/` — 模拟交易服务 (`SimTradeService`)、期货/期权撮合与结算
  - `report/` — 回测报告：收益率、最大回撤、夏普率、索提诺比率、卡玛比率、胜率、盈亏比等指标计算与图表生成
  - 支持 `app.NewBacktestWiring` 一键构建回测环境

- **SyncApi** (`syncapi/`): 同步编程模型，对标 Python tqsdk 的 `wait_update` / `is_changing` 模式
  - `QuoteRef` / `KlineRef` / `AccountRef` / `PositionRef` 等引用类型
  - `WaitUpdate()` 阻塞等待数据更新
  - `IsChanging()` 检测数据变化，支持字段级粒度

- **WebAdapter** (`webadapter/`): 浏览器可视化适配层
  - `Adapter` — 将 Client 事件转换为 tqsdk web UI 协议
  - `Gateway` — HTTP/WebSocket 网关，提供 `/ws`、`/snapshot`、`/url` 端点
  - `IndicatorOverlay` — 自定义指标叠加层，支持在 K 线图上绘制 MA 等指标

- **v1alpha2 示例程序** (`examples/v1alpha2/`):
  - `backtest_demo` — MA 均线交叉回测策略
  - `indicator_demo` — 回测 + 自定义指标 Web 可视化
  - `market_demo` — 行情订阅、Tick/K线下载器
  - `market_query_demo` — GraphQL 查询、合约信息、期权链、历史主力合约、结算价、排名等
  - `syncapi_demo` — 同步编程模型演示
  - `webadapter_demo` — 回测 + Web UI 可视化
  - 所有示例统一使用环境变量 `SHINNYTECH_ID` / `SHINNYTECH_PW` 进行认证

- **新增依赖**: `bytedance/sonic` (高性能 JSON)、`tidwall/gjson` (JSON 路径查询)

- **合约信息缓存机制**: 支持本地缓存合约信息，提高启动速度
  - 新增三种缓存策略：`CacheStrategyAlwaysNetwork`、`CacheStrategyPreferLocal`、`CacheStrategyAutoRefresh`（默认）
  - 缓存目录可配置，默认为 `$HOME/.tqsdk/latest.json`
  - 缓存有效期可配置，默认为 1 天（86400 秒）
  - 自动检测缓存过期并刷新
  - 新增配置选项：`WithSymbolsCacheDir()`、`WithSymbolsCacheStrategy()`、`WithSymbolsCacheMaxAge()`
  - 添加详细文档和示例程序 `examples/symbols_cache/`

- **延迟启动模式**: Series API 订阅支持延迟启动，避免竞态条件
  - 默认接口（`Kline()`, `Tick()` 等）采用延迟启动模式
  - 新增 `Start()` 方法手动启动监听
  - 新增 `AndStart` 后缀接口（`KlineAndStart()` 等）提供向后兼容
  - 确保所有回调注册完成后再接收数据，不会错过早期数据

### Changed

- **完善 `.gitignore`**: 添加 Go 构建产物、IDE 配置、OS 临时文件及 v1alpha2 示例二进制文件的忽略规则

- **重构 Series API**: 改进订阅对象的创建和启动机制
  - `NewSeriesSubscription()` 不再自动启动监听
  - 初始状态 `running = false`
  - 用户需要显式调用 `Start()` 启动监听
  
- **优化数据获取流程**: 改进 `GetKlinesData()` 性能
  - 减少重复的数据查找操作
  - 提前传递 `rightID` 避免重复查询

- **文档更新**: 移除所有 README 文档中的 emoji 符号，使文档更加专业简洁

### Fixed

- **修复订阅时机问题**: 解决 `OnNewBar` 和 `OnBarUpdate` 回调的竞态条件
  - 修改 `detectNewBars()` 逻辑，移除 `lastID != -1` 的检查
  - 确保首次数据也能正确触发回调

- **修复 K线更新时机**: 改进 `OnBarUpdate` 的触发条件
  - 调整更新检测逻辑，确保实时更新正确触发

### Documentation

- 新增 `SYMBOLS_CACHE.md` 文档，详细说明缓存机制
- 新增 `examples/symbols_cache/` 示例程序和文档
- 更新主 README，添加缓存配置说明
- 更新所有示例文档，展示延迟启动模式的最佳实践

## [0.1.0] - 2024-11-24

### Added

- **V2 版本发布**: 全新重构的 TQSDK-GO V2
  - 强类型 API 设计，消除 `map[string]interface{}` 的使用
  - 完善的并发安全保护
  - 支持 Context、Channel、Callback 多种编程模式
  - 优化的数据管理和内存使用

- **Series API**: 序列数据订阅功能
  - 单合约 K线订阅：`Kline()`
  - 多合约 K线订阅（自动对齐）：`KlineMulti()`
  - Tick 数据订阅：`Tick()`
  - 历史数据订阅：`KlineHistory()`, `KlineHistoryWithFocus()`, `TickHistory()`
  - ViewWidth 控制，优化内存使用
  - 支持 `OnUpdate()`, `OnNewBar()`, `OnBarUpdate()` 多种回调

- **Quote 订阅**: 实时行情订阅
  - Channel 模式：`QuoteChannel()`
  - Callback 模式：`OnQuote()`
  - 动态添加/移除合约：`AddSymbols()`, `RemoveSymbols()`

- **TradeSession**: 交易会话管理
  - 多账户支持
  - 下单、撤单操作
  - 账户、持仓、订单查询
  - 实时监听（Callback 和 Channel 模式）

- **DataManager**: 数据管理器
  - 路径监听：`Watch()`, `UnWatch()`
  - 动态配置管理
  - 自动清理过期数据

- **WebSocket 连接**: 优化的 WebSocket 实现
  - 自动重连机制
  - 心跳保活
  - 全局事件发射器

### Changed

- **项目结构重组**: 优化代码组织
  - 核心代码移至 `shinny/` 目录
  - 示例代码移至 `examples/` 目录
  - 清晰的模块划分

### Fixed

- 修复认证相关问题
- 修复交易示例代码

### Documentation

- 完整的 README 文档
- 详细的 API 参考文档
- 多个示例程序：
  - `examples/quote/` - 行情订阅示例
  - `examples/trade/` - 交易操作示例
  - `examples/history/` - 历史数据示例
  - `examples/datamanager/` - DataManager 高级功能示例

## [0.0.1] - Earlier versions

### Note

Earlier versions (prior to v0.1.0) were experimental and are not documented in this changelog.
For historical reference, see the git commit history.

---

## Version Naming Convention

- **Major version** (X.0.0): Incompatible API changes
- **Minor version** (0.X.0): New features in a backwards-compatible manner
- **Patch version** (0.0.X): Backwards-compatible bug fixes

## Links

- [GitHub Repository](https://github.com/pseudocodes/tqsdk-go)
- [Documentation](README.md)
- [Issues](https://github.com/pseudocodes/tqsdk-go/issues)


