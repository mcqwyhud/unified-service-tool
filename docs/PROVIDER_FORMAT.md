# 供应商配置格式

每个供应商目录包含 provider.yaml、workflows/<operation>.yaml，可选 composed_workflows/<name>.yaml 和 JSON 请求模板。配置严格解析，不接受旧业务专用字段。

## 单次 HTTP 操作

    effect: read
    method: GET
    path: /items
    auth_profile: main
    input_schema:
      type: object
      properties:
        zone: {type: string}
      required: [zone]
      additionalProperties: false
    query_mapping:
      zone: input.zone
    response_collection_path: data.items
    response_item_mapping:
      id: id
      label: name

effect 为 read、write 或 destructive；调用入口必须与声明匹配。输入路径统一从 input 开始。支持 path_parameters、query_mapping、header_mapping、request_mapping、optional_request_mapping、body_file、response_mapping、response_defaults、response_collection_path、response_item_mapping 和 response_collection_name。集合默认输出 items。只读操作可选配置 `pagination`，在单次操作内部按有界分页策略获取所有页面，再将集合合并后执行统一响应映射。

JSON 模板通过 {{input.field}} 引用输入；{{input.field?}} 在对象字段缺失时省略该字段。模板只做数据替换，不执行代码。

## 通用分页

只读 GET/POST 操作可在 provider workflow YAML 中声明分页；不配置时保持单次请求的旧行为。分页在 HTTP Runtime 内执行，不要求使用 composed workflow。

```yaml
pagination:
  strategy: next_token # next_token | cursor | page | offset
  request_parameter: NextToken
  next_token_path: NextToken
  page_size_parameter: MaxResults
  page_size: 100
  response_collection_path: data.items
  max_pages: 100
  max_items: 10000
  max_total_response_bytes: 33554432
```

- `next_token` / `cursor`：从 `next_token_path` 读取下一页令牌；缺失、null 或空字符串表示正常结束。
- `page`：从 `start`（从 1 开始）递增页码；`offset`：从 `start`（从 0 开始）按 `page_size` 递增偏移量。两者必须配置布尔型 `has_more_path`。
- `request_location` 默认为 `query`，也可设为 `body`（仅 POST + JSON/form）；`request_parameter` 和可选 `page_size_parameter` 注入到指定位置。query 参数不得同时出现在 `query_mapping`；body 参数不得与 `request_mapping` / `optional_request_mapping` 目标冲突。
- `response_collection_path` 必须与操作本身的 `response_collection_path` 完全一致；分页结束后合并所有页面的该数组，再执行一次统一响应映射。
- 必须设置 `max_pages`（1..1000）、`max_items`（1..100000）和 `max_total_response_bytes`（1..128 MiB）；`page_size` 为 1..1000。令牌重复、字段缺失、类型错误、请求失败或达到上限但仍有下一页时，整个操作失败，不返回部分目录。
- `page_size_parameter` 可省略；`start` 对 page/offset 必填且分别满足起始值约束。

## 响应补充查询

response_enrichments 可配置只读 HTTP 查询。查询参数可引用 input 或已映射的 result。有 for_each 时对结果数组中的对象映射字段，映射源可引用 response、input、item；skip_missing 可跳过缺少映射源的条目。没有 for_each 时，使用 response_collection_path、response_item_mapping 和 target_path 将查询结果写入目标路径。参见 UpCloud 和阿里云配置。

## 供应商统一目录映射

供应商 discover workflow 可以使用 response_item_mapping 将原始字段映射到统一目录字段，并通过 response_item_defaults 补充稳定的 label、type、unit、template 等静态元数据。需要额外请求才能获得的报价或地区信息，可使用 response_enrichments。`response_collection_name: offers` 仅用于组合工作流内部收集供应商原始报价，不代表 UST 对外目录协议。所有 discover 操作的最终输出统一为 `products`，组合工作流必须将收集结果包装为 `products`，每个商品包含 `id`、`name`、`template`、`type`、`attributes` 和 `skus`；采购成本应按报价粒度放在 SKU，而不是错误地放在商品共享属性。

目录字段规范、四种资源模板以及当前供应商映射情况见 [供应商统一目录模板](CATALOG_TEMPLATES.md)。模板目前是可由 YAML 维护的字段约定，不是 Runtime 内置的业务模型。Runtime 提供通用组合能力，支持按 `collect_group_by` 分组、按 `collect_group_id_from` 生成商品 ID、按 `collect_variant_id_from` 生成 SKU ID、通过 `collect_variant_fields` 将报价和规格写入 SKU，并可用 `collect_group_exclude_fields` 从商品共享属性中移除报价字段。所有路径、聚合键、输出字段和模板均由 YAML 声明。

## 字段展示标签

workflow 可选配置 `field_labels`，为标准化响应中的原始字段附加纯展示元数据。标签不会替换原始字段，也不会参与采购请求参数。

```yaml
field_labels:
  offers[].region:
    us-west-1: 美国西部
    us-east-1: 美国东部
  offers[].regions:
    eu-west-1: 欧洲西部
    ap-south-1: 亚太南部
  network.regions[].id:
    us-west-1: 美国西部
```

规则：

- 路径使用点分隔；`[]` 表示遍历该位置的数组，可组合使用以支持嵌套数组。
- 普通标量字段生成 `_display.<path>.label`。
- 末端为标量数组时生成与原数组顺序、长度对应的 `_display.<path>.labels`；未配置的数组值回退为原始值。
- 对象数组路径（例如 `offers[].region`）会生成与原数组元素一一对应的展示结构。
- 字符串、数字和布尔值均可作为映射键；对象、空值及其他复杂值不参与标签映射。
- 未配置的字段或未命中的值不报错、不修改原始数据；前端应在没有标签时显示原始值。
- UST 保留顶层 `_display` 字段用于展示元数据。采购和销毁工作流必须继续从原始字段读取参数，不得将 `_display` 作为供应商请求数据。
- 标签只在配置了 `field_labels` 的 workflow 中生成，不触发额外供应商请求。

## 通用字段元数据、标准化与展示值

workflow 可通过 `field_metadata` 为标准化后的结构化字段声明展示和归一化语义。该能力与旧版 `field_labels` 并存：`field_labels` 只生成兼容的 `_display` 展示树；`field_metadata` 将元数据附加到字段对象，不替换字段的原始 `value`。

```yaml
field_metadata:
  offers[].attributes.region:
    label: 地区
    type: string
    placement: sku_spec
    normalization: region
    values:
      us-east-1:
        label: 美国东部
        standard_value: US-EAST
      Tokyo:
        label: 日本东京
        standard_value: JP-13
  offers[].attributes.bandwidth:
    label: 带宽
    type: number
    unit: Mbps
    placement: sku_spec
```

- 路径支持点分隔和 `[]` 数组遍历；结构化字段（包含 `value`）的元数据附加在字段对象上；标量字段保持原类型，元数据单独放在所在对象的 `_field_metadata.<field>` 下。
- `label` 是字段中文名称；`type` 支持 string、number、integer、boolean、array、object；`unit` 是可选单位。
- `placement` 可设为 `product_attribute`、`sku_spec` 或 `resource_attribute`，明确字段语义归属。该声明不会自动改变商品/SKU 聚合；实际字段移动仍由 workflow 的 collect 映射决定。
- `normalization` 可声明 enum、region 或 boolean；具体归一化由 YAML 的 `values` 映射定义，不会猜测未知地区。
- 每个 `values` 项可配置 `label` 和 `standard_value`。命中时写入 `display_value`、`standard_value`；原始 `value` 保持不变。数组值对应生成 `display_values` 和 `standard_values`，保持原顺序。
- 未命中的值不报错、不丢弃，原始值仍可展示；不配置映射时也不会伪造标准值。
- 元数据在响应映射和补充查询完成后应用。字段缺失或不是结构化字段时跳过，不会阻断目录发现。
- 组合工作流也可在根级声明 `field_metadata`，路径直接指向最终输出（例如 `products[].skus[].specs.region`）。对于标量规格，元数据写入同一 `specs` 对象的 `_field_metadata.region`；对于 `{value: ...}` 结构化字段，元数据附加在字段对象上。这样无需在每个 `collect_variant_fields` 中重复搬运展示元数据。
- `placement` 是字段语义声明，不代表某字段必须存在多个取值。单值维度同样可以是 SKU 规格。

### 组合工作流最终 SKU 元数据

当字段由 `for_each`、`collect_item_fields` 或其他工作流步骤生成时，可在 composed workflow 根级声明元数据，直接作用于最终输出：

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

对于标量规格，UST 保持 `specs.region` 原值，并在同一 `specs` 对象下生成 `_field_metadata.region`。数组规格生成逐项对应的 `display_values` / `standard_values`。这样工作流动态生成的字段也能获得统一展示元数据，不必为每个循环步骤单独搬运元数据。

## 跨响应数组关联

组合工作流可使用纯数据 Join 步骤关联前序步骤产生的两个数组，不触发 HTTP 请求，也不要求指定供应商业务类型：

```yaml
  - id: attach_prices
    join:
      left: steps.catalog.isps
      right: steps.price_matrix.prices
      left_keys: [pool_id, term_days]
      right_keys: [pool_id, days]
      type: left          # left | inner
      cardinality: many   # one | many
      target: price_options
```

- `left`、`right` 是工作流上下文中的数组路径；每个数组元素必须是对象。
- `left_keys` / `right_keys` 是对应对象内的等长字段路径列表，按类型敏感的 JSON 标量值组成复合键；缺失、null 或对象/数组键会报错。
- `type: left` 保留没有匹配项的左侧记录；`inner` 只保留有匹配项的记录。
- `cardinality: one` 要求每条左侧记录最多匹配一条右侧记录；多条匹配会报错。 `many` 将全部匹配项作为数组写入 `target`，无匹配时写入空数组。
- Join 结果是新的左侧记录数组，保留左侧原字段，并把右侧对象（或数组）写入目标字段。输入数据不会被原地修改。
- Join 步骤不需要 `operation`，不能与 for_each、collect、retry、poll、wait 或 on_error 混用。后续步骤可直接引用 `steps.<join_step_id>`，继续执行现有字段映射和商品/SKU 聚合。
- Join 失败会使整个工作流失败；不会静默覆盖重复匹配或生成缺失价格。

## 组合工作流

    version: "1"
    input_schema:
      type: object
      properties:
        id: {type: string}
      required: [id]
      additionalProperties: false
    steps:
      - id: detail
        operation: resource_get
        input:
          resource_id: "{{input.id}}"
    output:
      detail: "{{steps.detail}}"

步骤按顺序执行，引用 input 和 steps。支持条件、只读 for_each、有界重试和轮询；写入与破坏性步骤不得重试、轮询、循环或忽略错误。多写入流程可能部分完成，失败后必须核对状态，不会自动重放。

只读步骤支持两种声明式遍历来源：
- `for_each: input.items`：遍历工作流输入或前序步骤中的数组。
- `for_each_values: [...] `：直接在供应商 YAML 中声明固定参数组合，最多 1000 项；不能与 `for_each` 同时使用。

遍历步骤的 `input` 可引用 `{{item}}`、`{{item.field}}` 和 `{{index}}`。可选 `collect: offers` 从每次调用的响应中提取指定数组并平铺合并，最多 10000 条；缺少该数组或类型不符时整个工作流失败，避免静默生成不完整目录。未配置 collect 时保留原行为，将每次完整响应收集为数组。若组合工作流与单次操作使用相同名称，`provider.schema` 和 `provider.call` 优先使用组合工作流；调用方仍只需使用原来的操作名称和工具入口。可选 `collect_item_fields` 将当前循环上下文中的值补充到每个 offer。需要关联不同步骤返回的数组时先使用纯数据 `join`；需要将多次查询中相同商品的报价合并时，再配置 `collect_group_by`、`collect_group_id_from`、`collect_variant_path`、`collect_variant_id_from` 和 `collect_variant_fields`；同一商品按分组键只输出一次，不同组合进入其 SKU 数组。重复 SKU ID 若内容一致会去重，内容冲突则让工作流失败，避免静默覆盖报价。

input_schema 可选，使用 UST 支持的 JSON Schema 子集；未声明时 schema 工具返回 null。定义及输入在执行前验证。配置的具体字段和类型由供应商维护者声明，不由工具自动推断。


## Provider-defined credential fields

An auth profile may declare a `fields` array to describe its configuration form. Each field supports `name`, `label`, `type` (`string` or `secret`) and `required`. For `headers` auth profiles, `name` is the exact HTTP header key; the saved credential payload remains `headers: { <name>: <value> }`. The `ust providers list` output returns this metadata together with a dynamically calculated `configured` flag. Providers without an explicit field list retain the built-in field metadata for their existing auth type.

The auth profile name and `credential_ref` are separate identifiers: `providers configure <provider-id> <profile-name> -` stores values under the profile's declared `credential_ref`, which is the key used when loading credentials. Never assume these names are equal.

Credential updates are incremental. A configure request may contain only the fields being changed; omitted fields retain their saved values. This applies to header-based, Basic and other multi-field auth profiles. Required fields affect the provider's `config_status` (for example, `partial` or `not_configured`) but do not prevent saving the first field of a multi-field credential. Blank fields are omitted by the client and must not erase existing values.


## 可配置认证

传统认证类型继续兼容：`bearer`、`api_key`、`basic`、`headers` 和专用的 `alibaba_rpc`。其中 API Key 可放在 Header、Query 或 Form Body。需要多个自定义凭证字段或不同注入位置时，使用 `custom`；需要 HMAC 请求签名时，使用 `hmac`。

### Custom：凭证字段与请求位置完全由 YAML 声明

```yaml
auth_profiles:
  main:
    type: custom
    credential_ref: main
    fields:
      - name: api_key
        label: API Key
        type: secret
        required: true
      - name: tenant_id
        label: Tenant ID
        type: string
        required: true
    parameters:
      - field: api_key
        location: header
        name: X-API-Key
      - field: tenant_id
        location: query
        name: tenant_id
```

`parameters` 支持 `header`、`query`、`form`、`body`；每项可以设置 `prefix`、`suffix`。例如将 Authorization Header 设置为 `Bearer ` 前缀，或把多个凭证放入不同请求头。Form 注入要求该操作使用非 GET 的 `request_format: form`；JSON Body 注入要求非 GET 的 `request_format: json`。凭证值保存在本地 credentials.yaml 的 `values` 对象中，字段名来自 `fields`；增量保存时保留未提交字段。不要把密钥写进 provider.yaml 或 workflow YAML。

### HMAC：声明式签名

```yaml
auth_profiles:
  main:
    type: hmac
    credential_ref: main
    fields:
      - name: client_id
        label: Client ID
        type: string
        required: true
      - name: client_secret
        label: Client Secret
        type: secret
        required: true
    parameters:
      - field: client_id
        location: header
        name: X-Client-ID
    signature:
      algorithm: hmac-sha256
      secret_field: client_secret
      message_template: "{{.method}}|{{.path}}|{{.query}}|{{.unix_timestamp}}|{{.nonce}}|{{.body}}"
      output_location: header
      output_name: Authorization
      prefix: "HMAC "
      encoding: hex
```

支持 `hmac-sha1`、`hmac-sha256`、`hmac-sha512`；输出位置支持 Header 或 Query；编码支持 hex 或 base64。模板可引用 `.method`、`.scheme`、`.host`、`.path`、`.query`、`.body`、`.timestamp`、`.unix_timestamp`、`.nonce` 和 `.credentials.<field>`。签名原文必须按供应商官方文档精确配置；UST 不会猜测 canonical request 规则。

OAuth2 `client_credentials` grant 支持通过 `oauth2` 配置声明 Token URL、Client ID/Secret 字段、client_secret_post/basic、Scope、额外请求参数、Token 响应路径和过期时间路径；Token 会在 Runtime 实例内按供应商和认证 Profile 缓存，并在到期前重新获取。Token URL 主机必须列入 `api.allowed_hosts`。Authorization Code/PKCE、Refresh Token grant、mTLS、JWT client assertion 和复杂挑战响应认证目前不属于该配置能力；遇到这些协议必须先明确记录能力缺口，不得伪装成普通 API Key 或 client_credentials。

### OAuth2 Client Credentials

```yaml
auth_profiles:
  main:
    type: oauth2_client_credentials
    credential_ref: main
    fields:
      - name: client_id
        label: Client ID
        type: string
        required: true
      - name: client_secret
        label: Client Secret
        type: secret
        required: true
      - name: scope
        label: Scope
        type: string
        required: false
      - name: audience
        label: Audience
        type: string
        required: true
    oauth2:
      token_url: https://api.example.com/oauth/token
      client_id_field: client_id
      client_secret_field: client_secret
      token_auth_method: client_secret_post # or client_secret_basic
      scope_field: scope
      access_token_path: access_token
      expires_in_path: expires_in
      request_parameters:
        audience: audience
```

`request_parameters` 将其他必需的凭证字段映射到 Token 请求参数。Token endpoint 的 Host 必须包含在 `api.allowed_hosts`；默认使用 client_secret_post，Token 默认缓存一小时，若响应提供 expires_in 则按其值并提前少量时间刷新。

## 通用分页

分页配置属于单次只读操作，分页数据在进入响应映射前聚合。支持 `next_token`、`cursor`、`page` 和 `offset`，并强制设置 `max_pages`、`max_items` 上限，防止异常响应导致无限请求或内存增长。

```yaml
pagination:
  strategy: next_token
  request_location: query # 默认 query；POST JSON/Form 可使用 body
  request_value_type: string # body 可选 integer
  request_parameter: NextToken
  next_token_path: NextToken
  page_size_parameter: MaxResults
  page_size: 100
  response_collection_path: InstanceTypes.InstanceType
  max_pages: 100
  max_items: 10000
```

当分页参数由 POST 请求体承载时，设置 `request_location: body`，操作必须使用 POST 和 JSON/Form 编码；UST 会保留原始请求体字段，并在每页请求中覆盖分页字段。响应集合路径必须与操作的 `response_collection_path` 一致。

## 跨响应数组关联

组合工作流支持纯数据 Join 步骤，不需要新增供应商 API 操作：

```yaml
# workflows/discover_catalog.yaml
effect: read
method: GET
path: /catalog
response_mapping:
  pools: data.pools
  prices: data.prices
```

```yaml
# composed_workflows/discover.yaml
steps:
  - id: catalog
    operation: discover_catalog
  - id: attach_prices
    join:
      left: steps.catalog.pools
      right: steps.catalog.prices
      left_keys: [pool_id]
      right_keys: [pool_id]
      type: left
      cardinality: many
      target: price_options
output:
  products: "{{steps.attach_prices}}"
```

同一 API 响应包含多个数组时，先用普通 `response_mapping` 同时保留这些数组，再 Join；如果数组来自不同 API 响应，则让不同 operation 步骤分别读取后再 Join。无需为同一个响应重复请求 API。

Join 仅对两个已收集的对象数组做内存关联；关联键支持多个标量字段，按声明顺序组成复合键。类型支持 `left` 和 `inner`，基数支持 `one` 和 `many`。一对一遇到多个匹配会失败；缺失或 null 关联键会失败；一对多会将匹配数组写入 target。Join 不发起网络请求、不修改源数组，也不允许与操作、循环、重试、轮询或条件步骤混用。

## 目录边界：供应商商品与平台商品

UST 的 `products` 表示**当前供应商提供的商品目录**，不是下游平台面向用户销售的 Product。UST 只负责供应商 API 接入、字段标准化、供应商商品/SKU/报价整理；不决定商品是否上架、是否展示、平台售价或是否允许用户购买。总控可以选择、关联、组合或忽略任何供应商商品；一个供应商商品不必然对应一个平台销售商品，也不因 UST discover 返回结果而自动创建或公开平台商品。
