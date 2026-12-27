# AI 供应商配置生成指南

本文面向使用 AI 接入新供应商或维护现有供应商配置的场景。目标是让 AI 根据**供应商官方 API 网站、官方 API 文档和 UST 配置规范**生成可验证的配置，而不是凭经验猜测接口。

核心流程：

供应商官方 API 网站与文档 → API 能力调查 → UST 配置设计 → 生成 YAML/JSON → 静态验证 → 测试账户验证 → 更新供应商说明文档。

## 1. 信息来源与可信度

开始生成配置前，必须先定位供应商官方资料：

1. 供应商官方开发者网站、API Reference、OpenAPI/Swagger 文档。
2. 官方认证指南、错误码说明、计费说明、异步任务说明和产品目录说明。
3. 官方提供的 OpenAPI JSON/YAML、SDK 示例或官方 Postman collection（如果存在）。
4. 供应商官方控制台说明，仅用于补充 API 文档未说明的账户配置步骤。

搜索引擎摘要、第三方博客、论坛和非官方 SDK 只能作为线索，不能单独作为接口行为依据。若官方文档与示例冲突，应记录冲突并优先核对最新官方 API Reference；无法确认时不要猜测。

为每项关键配置记录来源 URL，尤其是认证方式、HTTP method、path、参数位置、必填字段、数据类型、响应路径、分页、价格单位、异步状态和破坏性操作语义。

## 2. 先调查 API，不要立即写 YAML

先建立供应商 API 能力清单：

| 调查项 | 必须确认的内容 |
|---|---|
| API 基础信息 | Base URL、版本、区域/数据中心要求 |
| 认证 | Bearer、Basic、API Key、多个自定义凭证字段、HMAC 签名、OAuth2 或其他方式；凭证字段、注入位置、签名原文和 Token 生命周期 |
| 目录发现 | 产品/套餐列表、筛选条件、分页、地区、库存 |
| 价格 | 金额字段、币种来源、计费周期、附加费用 |
| 采购 | 创建请求、必填参数、返回值、是否异步 |
| 资源查询 | 查询标识、状态、详情接口 |
| 续费 | 是否真正延长同一资源、扣费规则 |
| 释放/取消 | 是否立即终止、是否退款、资源是否仍可使用 |
| 错误处理 | HTTP 状态、业务错误码、限流和重试语义 |

不要因为其他供应商提供某项能力，就推断当前供应商也提供。没有官方依据的操作不应配置。

## 3. 先阅读 UST 规范

生成配置前，至少阅读：

- [供应商配置格式](PROVIDER_FORMAT.md)
- [工具契约](TOOL_CONTRACT.md)
- [供应商统一目录模板索引](CATALOG_TEMPLATES.md)
- [安全边界](SECURITY.md)

还应检查仓库中现有供应商的相似配置，优先复用已经验证的配置模式，但不能照搬其他供应商的 API 路径、认证或字段语义。

## 4. 生成供应商目录映射

如果供应商提供可发现的产品或套餐目录，按以下步骤处理：

1. 阅读 [目录模板索引](CATALOG_TEMPLATES.md)，根据供应商实际资源类型选择模板。
2. **必须打开并完整阅读所选模板文件**，以该文件中的字段、类型、单位和约束为准；不能只看索引或凭模板名称推断字段。
3. 根据供应商商品语义确定商品分组键和 SKU 规格键：同一商品下存在多个可购买组合时，使用 YAML 聚合为一个商品及多个 SKU；如果每条方案本身就是独立商品，则配置为一商品一 SKU。字段是否属于 SKU 规格不取决于当前取值数量；地区、期限或带宽即使只有一个值，也可以明确归类为 SKU 规格。
4. 所有 discover 的最终结果必须统一输出 `products` 数组，每个商品包含 `id`、`name`、`template`、`type`、`attributes` 和 `skus`。组合工作流内部可以用 `collect: offers` 收集供应商原始报价；`offers` 只是内部变量，不是最终输出协议。采购成本、币种和计价单位按 SKU 粒度放入 SKU 的 `purchase_price`、`purchase_currency`、`purchase_unit` 字段。
5. 如果现有模板无法准确表达供应商资源，先说明差异；不要自行发明模板字段或擅自改变已有字段语义。

目录模板是文档定义的数据规范，不是 UST 运行时加载的模板引擎。供应商 workflow 通过现有 mapping、defaults 和 enrichments 配置输出规范化 JSON。价格、可用状态及属性均须依据供应商真实响应和已确认的语义，不得伪造。

## 5. 按 UST 现有能力生成配置

每个供应商通常包含：

- `provider.yaml`：供应商标识、API 基础地址、允许主机和认证配置。
- `workflows/<operation>.yaml`：单次 HTTP 操作及响应映射。
- `workflows/templates/*.json`：需要动态填充的 JSON 请求体模板。
- `composed_workflows/*.yaml`：确实需要多个步骤组合时才使用。
- `README.md`：官方文档来源、认证方式、已配置操作、参数说明和未实现边界。

优先使用 UST 已有能力：请求映射、响应映射、集合映射、默认值、响应增强、分页、跨响应数组 Join、组合工作流和 provider-defined authentication。严格遵守当前 `PROVIDER_FORMAT.md`，不得臆造配置字段。

当前目录映射边界：

- 支持将响应字段映射为统一字段、嵌套对象和集合项。
- 支持静态 defaults 和只读响应增强查询。
- 支持通过组合工作流和 YAML 声明 `collect_group_by`、`collect_group_id_from`、`collect_group_exclude_fields`、`collect_variant_path`、`collect_variant_id_from`、`collect_variant_fields`，通用地将多个原始报价聚合为供应商商品和 SKU。
- 支持分页策略 `next_token`、`cursor`、`page`、`offset`，分页请求参数可按规范放入 Query 或 POST JSON/Form Body，并必须配置最大页数和最大记录数。
- 支持跨响应数组 Join：按多个标量键进行 left/inner 关联，支持 one/many 基数；重复的一对一匹配会失败，不得随意取第一条。
- 支持 Bearer、Basic、API Key、静态自定义请求头、YAML 自定义凭证字段注入、声明式 HMAC-SHA1/SHA256/SHA512 签名，以及 OAuth2 Client Credentials grant 的 Token 获取与缓存。Authorization Code/PKCE、Refresh Token grant、mTLS、JWT client assertion 和非 HMAC 专用签名协议当前仍需能力扩展；不得假装已经支持。
- 不支持在映射中任意执行代码或假设存在未声明的表达式/计算能力。
- 不具备可靠单位转换依据时，保留原始数值及真实单位。

UST `products` 仅表示供应商商品目录，不代表平台必须创建、展示或销售对应商品。总控负责选择和关联供应商商品，并独立决定是否创建面向用户的 Product。

如果目标认证或数据转换超出现有配置能力，先说明缺口和最小通用能力建议；未经授权不得写供应商专属 Go 分支，也不能通过伪造数据绕过限制。

### 字段元数据、枚举标准化与中文展示

优先使用 UST 的通用 `field_metadata`，不要只依赖旧版 `field_labels`。它支持字段 label、type、unit、placement、normalization 和 values 映射。

- `label`：字段中文名称；`type`：string、number、integer、boolean、array、object；`unit`：真实单位。
- `placement`：明确字段属于 `product_attribute`、`sku_spec` 或 `resource_attribute`。这是语义声明，不会自动改变聚合；实际 SKU 生成仍由 collect 配置决定。
- `normalization`：可声明 enum、region 或 boolean；具体映射由 `values` 提供，不得根据字符串形态猜测。
- `values.<raw>` 可同时声明 `label` 和 `standard_value`。原始 `value` 永远保留；标准值用于跨供应商归一化，展示值用于中文界面。
- 未知代码或枚举值必须保留原始值并回退显示，不能让目录发现失败。
- operation 的 `field_metadata` 处理 API 响应和补充查询产生的结构化字段；composed workflow 根级 `field_metadata` 可直接声明最终路径，例如 `products[].skus[].specs.region`，覆盖循环和 collect 动态生成的 SKU 字段。
- 对象字段的元数据附加在字段对象上；标量字段保持原类型，元数据写入同级 `_field_metadata.<field>`。数组字段按原顺序生成逐项展示值和标准值。
- SKU 原始规格放在 `skus[].specs`；不要把展示中文值覆盖原始规格或用于 SKU ID。展示元数据变化不得改变 SKU 身份。
- 旧版 `field_labels` 仍兼容，用于生成 `_display` 展示树；新配置优先采用 `field_metadata`。

示例（组合工作流根级）：

```yaml
field_metadata:
  products[].skus[].specs.region:
    label: 地区
    type: string
    placement: sku_spec
    normalization: region
    values:
      us-chi1:
        label: 美国芝加哥
        standard_value: US-CHI
  products[].skus[].specs.duration_days:
    label: 使用期限
    type: integer
    unit: 天
    placement: sku_spec
```

地区映射必须区分供应商自定义区域 ID、ISO 国家代码和城市/数据中心代码。只有官方资料或真实响应能够确认的映射才可写入 YAML；不能确认时只保留原始值，不伪造标准值。展示元数据由 UST 输出，总控及 MCP 只需透传并按通用规则渲染，不应维护供应商专属翻译字典。

## 6. 安全与操作语义

- 真实凭证只能放在本地 credentials 文件，不写入仓库、示例、日志或命令行参数。
- 认证配置遵循最小权限原则。
- 只读操作声明 `effect: read`，普通写入声明 `effect: write`，不可逆或破坏性操作声明 `effect: destructive`。
- 不得将取消订阅、停止自动续费、关闭订单等行为自动解释为立即释放资源。
- 不得把异步任务受理当成采购成功；必须确认任务查询和最终状态语义。
- 写入结果未知时先向供应商查询，不自动重放。
- 生成配置和运行静态验证不等于完成真实账户端到端验证。

## 7. 验证步骤

生成后按顺序验证：

1. 检查 YAML/JSON 语法、路径、引用和字段类型。
2. 执行 `ust providers validate`。
3. 执行 `go test ./...`；若修改了通用代码，还应执行 `go vet ./...`。
4. 使用 `ust tool provider.schema` 检查操作输入 Schema。
5. 使用只读接口和测试账户核对真实响应字段、分页、价格和状态。
6. 检查 discover 最终输出是否为 `products` 数组，并核对商品 ID、SKU ID、规格、采购报价和模板字段是否符合所选目录规范。
7. 对写入/破坏性操作，只在获得明确授权并具备安全测试条件时验证；不要用真实付费账户做未经授权的下单测试。

## 8. 完成时的交付清单

AI 完成供应商接入后，必须报告：

- 官方文档 URL 和核对过的 API 版本。
- 新增/修改的文件清单。
- 已配置操作及每项操作的 effect。
- discover 使用的模板文件及字段映射。
- 价格、币种、计费周期和库存语义的来源。
- 未实现的操作及原因。
- 静态验证、测试和真实 API 验证分别是否完成。
- 任何依赖账户权限、区域、余额或控制台手动设置的事项。

不要把“配置文件已生成”“配置校验通过”和“真实供应商 API 已验证”混为一谈。


## Credential form metadata

Define provider-specific credential fields in each provider's `provider.yaml` under `auth_profiles.<profile>.fields`. UST owns the field names, labels, input types and required flags, and returns their current configuration status from `ust providers list`. The management application must consume this JSON metadata generically; it must not maintain provider IDs, credential field mappings or provider-specific form branches. For header-based profiles, the UI submits values under the existing `headers` object using the configured field names.

The auth profile name and its `credential_ref` are independent: save and load credentials using `credential_ref`, never by assuming it equals the profile name. Credential updates are partial/merge operations: submit only non-empty fields, preserve omitted values, and allow multi-field credentials to be completed over multiple saves. Required fields should appear as missing in `config_status` until completed; they must not cause the first partial save to fail.
