# 供应商配置格式

每个供应商目录包含 provider.yaml、workflows/<operation>.yaml，可选 composed_workflows/<name>.yaml 和 JSON 请求模板。配置严格解析，不接受旧业务专用字段。

## 核心原则：输出由契约决定

UST Runtime 不理解商品、文章、物流、支付等具体业务语义，也不强制业务字段或业务类型。UST 使用统一数据输出契约，最终输出以 data 为唯一入口；每个数据集合通过属性定义和值、可选规格定义、字段定义及稀疏数组行表达。workflow 的 output、response_mapping、response_item_mapping 和组合步骤负责将供应商响应映射、组织为该结构。契约仅供使用者和 AI 参考，不由 Runtime 加载或执行。

例如，商品、爬虫和物流数据都通过 data 数组中的不同数据集合表达；商品规格可以使用规格维度索引和稀疏数据行，文章或物流事件等无规格数据则直接按字段定义输出数组行。业务类型不同不意味着需要不同的输出根节点。详见 [统一输出契约](OUTPUT_CONTRACT_TEMPLATES.md)。

模板是文档规范，供 AI 生成和审查 YAML 时遵循；Runtime 不读取或加载模板。YAML 中的字段路径、输出根节点、聚合键和对象层级由使用者声明。

## 请求能力与业务操作范围

UST 的请求定义不绑定商品或任何固定业务动作。供应商目录可以为其官方 HTTP API 中需要接入的每个端点定义独立 operation；operation 名称由配置者命名，不是 UST 内置的购买/续费等枚举。只要请求能由当前 HTTP Runtime 的请求方法、参数位置、认证方式、请求体模板和响应处理能力表达，就可以接入。

常见场景包括查询账户/余额/订单/资源、创建订单或任务、开通/修改/升级资源、取消/删除/释放资源、启停/重启/重置、DNS 与账户设置、批量请求，以及提交异步任务后查询任务状态和最终结果。以上是场景举例，不是固定操作清单；实际支持情况以供应商 API、账户权限和 UST 已实现的通用能力为准。

每个操作通过 effect 声明风险类别：read、write 或 destructive。HTTP 请求定义与最终输出结构相互独立：同一供应商可有多个读写操作，各操作可返回不同数据集合，但需要按统一数据契约组织最终输出。

当前文档描述的是 UST 发起的 HTTP API 请求。入站 Webhook 接收服务、任意非 HTTP 协议，或当前认证/签名能力未覆盖的特殊协议，不应仅凭本节理解为已支持。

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

effect 为 read、write 或 destructive；调用入口必须与声明匹配。输入路径统一从 input 开始。支持 path_parameters、query_mapping、header_mapping、request_mapping、optional_request_mapping、body_file、response_mapping、response_defaults、response_collection_path、response_item_mapping 和 response_collection_name。`response_mapping` 与 `response_collection_path` 可以同时声明：前者映射原始响应根级字段，后者提取并映射集合；两者合并为同一个对象，集合放在 response_collection_name（默认 items）下，路径冲突会在配置校验时拒绝。未同时配置时保持原有行为。集合默认输出 items。只读操作可选配置 pagination，在单次操作内部按有界分页策略获取所有页面，再将集合合并后执行统一响应映射。

JSON 模板通过 {{input.field}} 引用输入；{{input.field?}} 在对象字段缺失时省略该字段。模板只做数据替换，不执行代码。

## 通用分页

只读 GET/POST 操作可在 provider workflow YAML 中声明分页；不配置时保持单次请求的旧行为。分页在 HTTP Runtime 内执行，不要求使用 composed workflow。

    pagination:
      strategy: next_token
      request_parameter: NextToken
      next_token_path: NextToken
      page_size_parameter: MaxResults
      page_size: 100
      response_collection_path: data.items
      max_pages: 100
      max_items: 10000
      max_total_response_bytes: 33554432

- next_token / cursor：从 next_token_path 读取下一页令牌；缺失、null 或空字符串表示正常结束。
- page：从 start（从 1 开始）递增页码；offset：从 start（从 0 开始）按 page_size 递增偏移量。两者必须配置布尔型 has_more_path。
- request_location 默认为 query，也可设为 body（仅 POST + JSON/form）；request_parameter 和可选 page_size_parameter 注入到指定位置。
- response_collection_path 必须与操作本身的 response_collection_path 完全一致；分页结束后合并所有页面的该数组，再执行一次统一响应映射。
- 必须设置 max_pages（1..1000）、max_items（1..100000）和 max_total_response_bytes（1..128 MiB）；page_size 为 1..1000。令牌重复、字段缺失、类型错误、请求失败或达到上限但仍有下一页时，整个操作失败，不返回部分结果。
- page_size_parameter 可省略；start 对 page/offset 必填且分别满足起始值约束。

## 响应补充查询

response_enrichments 可配置只读 HTTP 查询。查询参数可引用 input 或已映射的 result。有 for_each 时对结果数组中的对象映射字段，映射源可引用 response、input、item；skip_missing 可跳过缺少映射源的条目。没有 for_each 时，使用 response_collection_path、response_item_mapping 和 target_path 将查询结果写入目标路径。

## 响应映射与字段元数据

response_item_mapping 将集合响应中的字段映射到中间记录；response_item_defaults 可补充稳定的静态值。中间记录可使用对象便于映射，最终统一契约的数据行则按字段定义顺序编码为数组。字段名称、展示名称和数据类型由契约及供应商 YAML 决定，不要求固定业务字段。

field_metadata 在 workflow 根级声明字段展示和标准化语义，适用于普通 workflow 响应和组合 workflow 最终输出。路径使用点分隔，[] 表示遍历数组。

    field_metadata:
      articles[].published_at:
        label: 发布时间
        type: string
      articles[].tags:
        label: 标签
        type: array
      records[].region_code:
        label: 地区
        type: string
        normalization: region
        options:
          - value: newyork
            label: 美国·纽约

- label 是字段展示名称；type 支持 string、number、integer、boolean、array、object；unit 为可选单位。
- 字段路径本身决定元数据应用的位置；Runtime 不使用 product_attribute、sku_spec、resource_attribute 等业务位置标记。
- options 必须是对象数组，每个选项必须同时提供 value 和 label；可选 standard_value 仅在有明确标准化依据时使用。value 保留原始值，不得用 label 替代。
- normalization 是由配置者声明的描述性标记，不触发任何业务类型判断或隐式转换。
- _display 是可选展示元数据。只有配置 field_metadata 且目标原始字段存在时，UST 才输出相应元数据。未配置不影响结果有效性。
- 原始业务值始终保留，不会被中文展示值或标准值覆盖。采购请求、对象身份和供应商参数必须读取原始值。
- 未命中的枚举、未知地区和未知字段保留原始值，不阻断数据发现，也不会猜测标准值。
- 元数据路径必须指向工作流实际输出结构；最终统一输出根节点为 data，集合字段由统一契约定义。

## 跨响应数组关联

组合工作流可使用纯数据 Join 步骤关联前序步骤产生的两个数组，不触发 HTTP 请求，也不要求指定供应商业务类型：

    steps:
      - id: attach_prices
        join:
          left: steps.catalog.items
          right: steps.price_matrix.prices
          left_keys: [pool_id, term_days]
          right_keys: [pool_id, days]
          type: left
          cardinality: many
          target: price_options

- left、right 是工作流上下文中的数组路径；每个数组元素必须是对象。
- left_keys / right_keys 是对应对象内的等长字段路径列表，按类型敏感的 JSON 标量值组成复合键；缺失、null 或对象/数组键会报错。
- type: left 保留没有匹配项的左侧记录；inner 只保留有匹配项的记录。
- cardinality: one 要求每条左侧记录最多匹配一条右侧记录；many 将全部匹配项作为数组写入 target，无匹配时写入空数组。
- Join 结果是新的左侧记录数组，保留左侧原字段，并把右侧对象（或数组）写入目标字段。输入数据不会被原地修改。
- Join 不发请求、不修改源数组，也不允许与操作、循环、重试、轮询或条件步骤混用。后续步骤可继续映射或聚合。
- Join 失败会使整个工作流失败，不会静默覆盖重复匹配或生成缺失数据。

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
- for_each: input.items：遍历工作流输入或前序步骤中的数组。
- for_each_values: [...]：直接在供应商 YAML 中声明固定参数组合，最多 1000 项；不能与 for_each 同时使用。
- for_each_matrix: {dimension: [values, ...]}：声明多个参数维度，由 Runtime 按维度笛卡尔积生成请求项，最多 1000 个组合；不能与 for_each 或 for_each_values 同时使用。维度名按字典序展开，执行顺序稳定。它只减少手写组合配置，不会减少供应商 API 本身要求的请求次数，也不会根据其他组合推算价格。

遍历步骤的 input 可引用 item、item.field 和 index。可选 collect: offers 从每次调用的响应中提取指定数组并平铺合并，最多 10000 条；offers 只是一个可编辑的中间变量名，不是最终输出协议。未配置 collect 时保留原行为，将每次完整响应收集为数组。可选 collect_item_fields 将当前循环上下文中的值补充到每个收集项。若响应同时包含需要保留的根级元数据，可配置 collect_root_fields（目标字段名到响应根路径的映射）；循环收集结果将变为 `{items: [...], root_fields: {...}}`。同一根字段在每次响应中必须完全一致，否则工作流失败，避免静默选择某一次响应或把全局元数据重复复制到每条记录。未配置 collect_root_fields 时，collect 的旧数组输出保持不变。

当业务需要按稳定维度归并记录时，可使用 collect_group_by、collect_group_id_from、collect_variant_path、collect_variant_id_from 和 collect_variant_fields。它们是通用数据组织能力，不意味着 Runtime 理解商品或 SKU 语义；目标字段路径和对象含义完全由 YAML 输出契约决定。重复对象 ID 若内容一致会去重，内容冲突则让工作流失败，避免静默覆盖。

## 可选的稀疏索引输出编码

组合工作流可选择在最终输出阶段声明 output_encoding，将一个记录数组编码为稀疏索引行结构。该能力完全可选；不配置时输出保持原样。它与 for_each_matrix 不同：for_each_matrix 只负责生成 API 请求参数组合，output_encoding 只负责组织已经取得的输出数据，不会增加或减少 API 请求。

```yaml
output:
  result:
    records: "{{steps.collect_records}}"

output_encoding:
  format: sparse_index_rows
  source_path: steps.collect_records
  target_path: result.records
  field_definitions:
    region:
      label: 地区
      type: string
      options:
        - value: US
          label: 美国
    amount:
      label: 金额
      type: number
  dimensions:
    - name: region
      path: region_code
    - name: term
      path: term_days
  fields:
    - name: id
      path: id
    - name: amount
      path: amount
    - name: currency
      path: currency
  defaults:
    currency: USD
```

- dimensions 是可选机制；只有显式声明 output_encoding 时才编码维度。维度名称、数量和源字段路径全部由 YAML 决定。
- field_definitions 是可选字段定义表，描述字段标签、类型、单位和枚举选项；每个 option 必须显式提供 value 与 label。
- fields 声明每条记录需要保留的字段及其源路径。未配置默认值的字段进入 combination_fields，并按声明顺序写入每条组合行。
- defaults 声明记录之间共享的默认值。对应字段与默认值相同则不重复写入组合行；不同值写入 overrides，格式为 `[record_index, field_name, value]`。
- 输出包含 dimension_order、dimensions、combination_fields、combinations 和 overrides；配置 defaults 或 field_definitions 时才包含对应字段。每条组合行先写各维度索引，再写 combination_fields 对应的值。
- 维度值按首次出现顺序收集；重复坐标会报错，避免覆盖或丢失记录。维度值必须是 JSON 标量。
- 该编码不包含商品、SKU、地区、价格或其他业务判断。字段含义和默认值由 YAML 决定，调用方按同一 YAML 定义还原数据。

## 可配置认证

传统认证类型继续兼容：bearer、api_key、basic、headers 和专用的 alibaba_rpc。API Key 可放在 Header、Query 或 Form Body。需要多个自定义凭证字段或不同注入位置时使用 custom；需要 HMAC 请求签名时使用 hmac。

### Custom：凭证字段与请求位置由 YAML 声明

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

parameters 支持 header、query、form、body；每项可以设置 prefix、suffix。Form 注入要求非 GET 的 request_format: form；JSON Body 注入要求非 GET 的 request_format: json。凭证值保存在本地 credentials.yaml 的 values 对象中，字段名来自 fields；增量保存时保留未提交字段。不要把密钥写进 provider.yaml 或 workflow YAML。

### HMAC：声明式签名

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

支持 hmac-sha1、hmac-sha256、hmac-sha512；输出位置支持 Header 或 Query；编码支持 hex 或 base64。模板可引用 method、scheme、host、path、query、body、timestamp、unix_timestamp、nonce 和 credentials 字段。签名原文必须按供应商官方文档精确配置；UST 不猜测 canonical request 规则。

OAuth2 client_credentials grant 支持声明 Token URL、Client ID/Secret 字段、client_secret_post/basic、Scope、额外请求参数、Token 响应路径和过期时间路径；Token 在 Runtime 实例内按供应商和认证 Profile 缓存，并在到期前重新获取。Token URL 主机必须列入 api.allowed_hosts。Authorization Code/PKCE、Refresh Token grant、mTLS、JWT client assertion 和复杂挑战响应认证目前不属于该配置能力；遇到这些协议必须明确记录能力缺口。

### OAuth2 Client Credentials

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
          - name: audience
            label: Audience
            type: string
            required: true
        oauth2:
          token_url: https://api.example.com/oauth/token
          client_id_field: client_id
          client_secret_field: client_secret
          token_auth_method: client_secret_post
          access_token_path: access_token
          expires_in_path: expires_in
          request_parameters:
            audience: audience

Token endpoint 的 Host 必须包含在 api.allowed_hosts；默认使用 client_secret_post，Token 默认缓存一小时，若响应提供 expires_in 则按其值并提前少量时间刷新。

## Provider-defined credential fields

auth profile 可声明 fields 数组描述配置表单。每个 field 支持 name、label、type（string 或 secret）和 required。headers auth profile 中，name 是准确 HTTP Header key；保存的 credential payload 仍使用 headers 对象。ust providers list 返回这些元数据和动态计算的 configured 状态。没有显式 fields 的供应商继续使用现有认证类型的内置字段元数据。

auth profile 名称与 credential_ref 是两个独立标识。保存和加载凭证必须使用声明的 credential_ref，不能假设它等于 profile 名称。

凭证更新是增量合并：只提交变更字段，未提交字段保留；空字段不应清除已有值。多字段凭证可分多次完成；required 字段影响 config_status，但不能阻止首次保存部分字段。
