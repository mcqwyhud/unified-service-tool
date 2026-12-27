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

供应商 discover workflow 可以使用 response_item_mapping 将原始字段映射到统一目录字段，并通过 response_item_defaults 补充稳定的 label、type、unit、template 等静态元数据。需要额外请求才能获得的报价或地区信息，可使用 response_enrichments。供 SUI-Master 使用的目录发现必须设置 `response_collection_name: offers`，使响应顶层集合名统一为 `offers`。采购成本统一映射到 `attributes.purchase_price`、`attributes.purchase_currency`、`attributes.purchase_unit`，不得放在目录项目顶层。

目录字段规范、四种资源模板以及当前供应商映射情况见 [供应商统一目录模板](CATALOG_TEMPLATES.md)。该模板目前是文档约定，不是运行时模板加载、继承或校验机制；不需要修改 UST 执行引擎。每个独立可采购 offer 对应一个目录项目，不要求按商品 ID 聚合 SKU。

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

input_schema 可选，使用 UST 支持的 JSON Schema 子集；未声明时 schema 工具返回 null。定义及输入在执行前验证。配置的具体字段和类型由供应商维护者声明，不由工具自动推断。
