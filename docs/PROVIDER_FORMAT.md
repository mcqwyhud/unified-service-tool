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

effect 为 read、write 或 destructive；调用入口必须与声明匹配。输入路径统一从 input 开始。支持 path_parameters、query_mapping、header_mapping、request_mapping、optional_request_mapping、body_file、response_mapping、response_defaults、response_collection_path、response_item_mapping 和 response_collection_name。集合默认输出 items。

JSON 模板通过 {{input.field}} 引用输入；{{input.field?}} 在对象字段缺失时省略该字段。模板只做数据替换，不执行代码。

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

遍历步骤的 `input` 可引用 `{{item}}`、`{{item.field}}` 和 `{{index}}`。可选 `collect: offers` 从每次调用的响应中提取指定数组并平铺合并，最多 10000 条；缺少该数组或类型不符时整个工作流失败，避免静默生成不完整目录。未配置 collect 时保留原行为，将每次完整响应收集为数组。若组合工作流与单次操作使用相同名称，`provider.schema` 和 `provider.call` 优先使用组合工作流；调用方仍只需使用原来的操作名称和工具入口。可选 `collect_item_fields` 将当前循环上下文中的值补充到每个 offer。需要将多次查询中相同商品的报价合并时，配置 `collect_group_by`、`collect_group_id_from`、`collect_variant_path`、`collect_variant_id_from` 和 `collect_variant_fields`；同一商品按分组键只输出一次，不同组合进入其 SKU 数组。重复 SKU ID 若内容一致会去重，内容冲突则让工作流失败，避免静默覆盖报价。

input_schema 可选，使用 UST 支持的 JSON Schema 子集；未声明时 schema 工具返回 null。定义及输入在执行前验证。配置的具体字段和类型由供应商维护者声明，不由工具自动推断。


## Provider-defined credential fields

An auth profile may declare a `fields` array to describe its configuration form. Each field supports `name`, `label`, `type` (`string` or `secret`) and `required`. For `headers` auth profiles, `name` is the exact HTTP header key; the saved credential payload remains `headers: { <name>: <value> }`. The `ust providers list` output returns this metadata together with a dynamically calculated `configured` flag. Providers without an explicit field list retain the built-in field metadata for their existing auth type.

The auth profile name and `credential_ref` are separate identifiers: `providers configure <provider-id> <profile-name> -` stores values under the profile's declared `credential_ref`, which is the key used when loading credentials. Never assume these names are equal.

Credential updates are incremental. A configure request may contain only the fields being changed; omitted fields retain their saved values. This applies to header-based, Basic and other multi-field auth profiles. Required fields affect the provider's `config_status` (for example, `partial` or `not_configured`) but do not prevent saving the first field of a multi-field credential. Blank fields are omitted by the client and must not erase existing values.
