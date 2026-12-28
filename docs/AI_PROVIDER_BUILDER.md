# AI 供应商配置生成指南

本文面向使用 AI 接入新供应商或维护现有数据源配置的场景。目标是让 AI 根据官方 API 网站、API 文档和 UST 配置规范生成可验证配置，而不是凭经验猜测接口。

核心流程：

官方 API 网站与文档 → API 能力调查 → 确定数据集合及统一输出契约 → UST 配置设计 → 生成 YAML/JSON → 静态验证 → 测试账户验证 → 更新数据源说明。

## 1. 信息来源与可信度

开始生成配置前，必须先定位官方资料：

1. 官方开发者网站、API Reference、OpenAPI/Swagger 文档。
2. 官方认证指南、错误码说明、计费说明、异步任务说明和产品目录说明。
3. 官方提供的 OpenAPI JSON/YAML、SDK 示例或 Postman collection。
4. 官方控制台说明，仅用于补充 API 文档未说明的账户配置步骤。

搜索摘要、第三方博客、论坛和非官方 SDK 只能作为线索，不能单独作为接口行为依据。若官方文档与示例冲突，应记录冲突并优先核对最新 API Reference；无法确认时不要猜测。

为关键配置记录来源 URL，尤其是认证方式、HTTP method、path、参数位置、必填字段、响应路径、分页、价格单位、异步状态和破坏性操作语义。

## 2. 先调查 API，不要立即写 YAML

先建立 API 能力清单：

| 调查项 | 必须确认的内容 |
|---|---|
| API 基础信息 | Base URL、版本、区域/数据中心要求 |
| 认证 | Bearer、Basic、API Key、自定义凭证、HMAC、OAuth2 或其他方式 |
| 数据发现 | 可查询对象、筛选条件、分页、地区、库存 |
| 价格/计费 | 金额字段、币种来源、计费周期、附加费用 |
| 写入操作 | 创建请求、必填参数、返回值、是否异步 |
| 状态查询 | 查询标识、状态、详情接口 |
| 续费/更新 | 是否改变同一资源、扣费规则 |
| 释放/取消 | 是否立即终止、是否退款、资源是否仍可使用 |
| 错误处理 | HTTP 状态、业务错误码、限流和重试语义 |

不要因为其他供应商提供某项能力，就推断当前供应商也提供。没有官方依据的操作不应配置。

## 3. 统一输出契约（所有业务共用）

UST 只有一套统一输出契约，入口为 `data`，定义见 [contracts/data.yaml](../contracts/data.yaml)。不再为 VPS、住宅 IP、域名、支付、爬虫等业务分别选择或创建独立契约。

每个 `data` 列表项表示一个数据集合，结构由以下部分组成：

- `编号`、`类型`、`名称`：标识数据集合。`类型` 是开放分类值，不是 Go 枚举。
- `属性定义` 与 `属性值`：按位置对应，表达集合级共享属性；随记录变化的值应放入数据字段。
- `规格定义`：可选，定义维度及其选项。定义顺序决定稀疏行中维度索引的顺序。
- `字段定义`：声明数据行中普通字段的顺序。
- `数据`：统一使用数组行，不混用对象记录。

稀疏行规则：

1. 有规格定义时，行首先按规格定义顺序写入各维度选项索引（从 0 开始）。
2. 后续列按字段定义顺序存放字段值。
3. 没有规格定义时，整行直接按字段定义解释，不添加虚构维度。
4. 只保存 API 实际返回或通过可靠关联得到的记录和组合；禁止根据维度选项生成笛卡尔积。
5. 字段值保留 JSON 原生类型；允许嵌套数组、对象和 null。部分记录缺少某字段时使用 null 保留列位置；若所有记录都没有该字段，则省略字段定义。
6. 稳定编号不得依赖数组下标、查询顺序或临时分页位置。

契约中的虚拟示例值只用于帮助 AI 理解结构，不是供应商实际值。生成供应商配置时必须根据官方文档、真实 API 响应和已确认语义映射，不能照搬示例值。不要在契约中重复声明 `type: string`、`required: true` 等 JSON Schema 式字段类型定义；最终输出必须保留正确的 JSON 原生类型。

## 4. 将 API 响应映射为统一数据结构

1. 先确认供应商响应中的真实字段和语义，再设计 response_mapping、response_item_mapping 和 defaults。
2. 将一个或多个 API 响应组织为 `data` 中的一个或多个数据集合；同一供应商可以同时输出目录、实例、交易、任务或其他数据集合。
3. 为每个集合定义稳定编号和开放类型标记。编号标识集合，不应使用临时查询顺序。
4. 仅当数据真实具有可选规格维度时才配置规格定义。维度选项保存真实选项，数据行保存其索引；不要把所有维度选项做笛卡尔积。
5. 字段定义的顺序必须与每条数据数组行完全一致。数组行长度应等于规格维度数量加字段定义数量。
6. 集合级属性只放所有记录共享的属性；逐记录变化的值必须作为字段输出。
7. 多个 API 返回互相关联的数组时，优先使用纯数据 Join；需要循环请求时使用 for_each；需要聚合时使用 collect 能力。
8. 采购成本、币种和计价单位必须来自同一笔真实报价，并与平台销售价格分离。
9. 未知字段、枚举和地区代码保留原始值；标准值只能在官方依据或明确映射存在时输出。

UST Runtime 提供通用数据处理能力，不内置业务模板、字段名或业务规则。供应商 workflow 通过 YAML 将原始响应映射为统一数据结构。价格、可用状态及属性均须依据真实响应和已确认语义，不得伪造。

## 5. 按 UST 现有能力生成配置

为调查到且需要接入的每个 API 端点分别定义 operation。operation 名称应表达动作或资源，例如 account_get、balance_get、instance_create、instance_update、instance_delete、task_submit、task_get；这些名称只是命名示例，不是保留字。不要因为某端点不是商品购买/续费而忽略它。

每个供应商通常包含：

- provider.yaml：供应商标识、API 基础地址、允许主机和认证配置。
- workflows/<operation>.yaml：单次 HTTP 操作及响应映射。
- workflows/templates/*.json：需要动态填充的 JSON 请求体模板。
- composed_workflows/*.yaml：确实需要多个步骤组合时才使用。
- README.md：官方文档来源、认证方式、已配置操作、参数说明和未实现边界。

优先使用 UST 已有能力：

- 请求映射、响应映射、集合映射、默认值和只读响应增强。
- 通用分页：next_token、cursor、page、offset；必须配置最大页数和最大记录数。
- 跨响应数组 Join：按多个标量键进行 left/inner 关联，支持 one/many 基数；重复的一对一匹配会失败。
- 组合工作流、只读 for_each、for_each_values、for_each_matrix、collect 和分组/变体聚合。
- 单次响应同时包含根级元数据和明细集合时，可同时配置 response_mapping 与 response_collection_path/response_item_mapping。循环收集时若根级元数据需要独立保留，使用 collect_root_fields；它会验证各次响应的根字段一致，并将其单独输出，不要把全局价格表复制到每条记录。
- 可选 output_encoding：当前支持 sparse_index_rows，将已经取得的记录按 YAML 声明的维度编码为稀疏索引行；它只改变输出组织方式，不会增加或减少 API 请求。
- Provider-defined authentication：Bearer、Basic、API Key、自定义凭证字段注入、声明式 HMAC-SHA1/SHA256/SHA512，以及 OAuth2 Client Credentials。
- 字段元数据：label、type、unit、normalization 和 options。options 使用对象数组，每项显式提供 value 与 label，可选 standard_value；不再使用旧的 placement/values 映射格式。

不要臆造配置字段。当前不支持的认证协议或任意代码转换能力必须明确报告缺口；不能写供应商专属 Go 分支来绕过通用配置边界，除非另行确认扩展范围。

不具备可靠单位转换依据时，保留原始数值及真实单位。写入与破坏性操作遵守 effect、幂等和错误处理规则。

## 6. 字段元数据、枚举标准化与展示值

普通 workflow 可在根级 field_metadata 中声明最终响应字段的元数据；稀疏输出编码可在 output_encoding.field_definitions 中声明编码后维度/字段的展示元数据。

示例：

```yaml
output_encoding:
  format: sparse_index_rows
  source_path: steps.collect_records
  target_path: result.records
  field_definitions:
    region_code:
      label: 地区
      options:
        - value: US
          label: 美国
          standard_value: US
  dimensions:
    - name: region_code
      path: region_code
  fields:
    - name: id
      path: id
```

- label：字段展示名称；type（仅在供应商配置的 field metadata 中需要时使用）：描述原始值类型；unit：真实单位。
- options 必须是对象数组，每个选项必须同时提供 value 和 label；可选 standard_value 仅在有明确标准化依据时使用。value 保留原始值，不得用 label 替代。
- normalization 是由配置者声明的描述性标记，不触发任何业务类型判断或隐式转换。
- field_metadata 的路径指向普通 workflow 的最终输出；field_definitions 的键对应稀疏编码中的维度或字段定义。两者作用位置不同，不要混用。
- field_definitions 属于输出中的展示元数据，不应复制进每条组合记录，也不应替代业务原始字段。
- 未命中的枚举、未知地区和未知字段保留原始值，不阻断数据发现，也不会猜测标准值。

地区映射必须区分供应商自定义区域 ID、ISO 国家代码和城市/数据中心代码。只有官方资料或真实响应能够确认的映射才可写入 YAML；不能确认时只保留原始值，不伪造标准值。

## 7. 安全与操作语义

- 真实凭证只能放在本地 credentials 文件，不写入仓库、示例、日志或命令行参数。
- 认证配置遵循最小权限原则。
- 只读操作声明 effect: read，普通写入声明 effect: write，不可逆或破坏性操作声明 effect: destructive。
- 不得将取消订阅、停止自动续费、关闭订单等行为自动解释为立即释放资源。
- 不得把异步任务受理当成采购成功；必须确认任务查询和最终状态语义。
- 写入结果未知时先向供应商查询，不自动重放。
- 生成配置和运行静态验证不等于完成真实账户端到端验证。

## 8. 验证步骤

1. 检查 YAML/JSON 语法、路径、引用和字段类型。
2. 执行 ust providers validate。
3. 执行 go test ./...；若修改了通用代码，还应执行 go vet ./...。
4. 使用 ust tool provider.schema 检查操作输入 Schema。
5. 使用只读接口和测试账户核对真实响应字段、分页、价格和状态。
6. 检查最终 JSON 是否符合统一数据契约：根节点为 data；集合编号稳定；属性定义和值对应；规格索引有效；每行长度与维度数量和字段定义数量一致；字段顺序、原生类型、单位、缺失值和报价语义正确。
7. 对同一数据集合的其他供应商配置做结构对比，确认其最终输出遵循相同的编号、字段语义和行布局；不要为单家供应商创建独立输出模型。
8. 对使用 output_encoding 的工作流，核对维度、选项、索引行、字段定义及默认/覆盖值；确认每条真实记录均保留、坐标不冲突，且解码后字段值无损。
9. 对写入/破坏性操作，只在获得明确授权并具备安全测试条件时验证。

## 9. 完成时的交付清单

AI 完成接入后，必须报告：

- 官方文档 URL 和核对过的 API 版本。
- 本次输出的数据集合及统一契约结构。
- 新增/修改的文件清单。
- 已配置操作清单（覆盖的 API 域/端点）及每项操作的 effect；同时列出未接入端点和原因。
- 关键字段映射、分页、Join 和聚合策略。
- 价格、币种、计费周期和库存语义的来源。
- 未实现的操作及原因。
- 静态验证、测试和真实 API 验证分别是否完成。
- 任何依赖账户权限、区域、余额或控制台手动设置的事项。

不要把配置文件已生成、配置校验通过和真实 API 已验证混为一谈。

## Credential form metadata

在 provider.yaml 的 auth_profiles.<profile>.fields 下定义供应商凭证字段。UST 管理字段名、标签、输入类型和 required 标记，并从 ust providers list 返回配置状态。管理应用应通用消费这些 JSON 元数据，不维护供应商 ID 或专用表单分支。

auth profile 名称与 credential_ref 独立。保存和加载凭证使用 credential_ref，不能假设它等于 profile 名称。凭证更新是部分合并操作：只提交非空字段，保留未提交值；多字段凭证允许分次完成。required 字段未完成时应体现在 config_status，不应阻止首次部分保存。
