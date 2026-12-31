# 架构

CLI 与 Go SDK 共用 toolhandler；operations 服务负责操作分派和持久化幂等；providerhttp 执行 YAML 定义的 HTTP 操作和响应映射；workflow 引擎编排步骤；providerruntime 负责 HTTP、认证和编解码；providerconfig 加载并验证配置。

UST 是通用的数据接入、处理与标准化引擎。Runtime 执行通用请求、认证、映射、分页、Join、循环、聚合及声明式输出变换能力，不理解商品、爬虫、物流、支付等具体业务语义，也不在 Go 核心中固定业务字段、业务类型或输出编码结构。

所有业务共用一套统一数据输出契约，根节点为 `data`。数据集合通过开放类型标记、属性定义和值、可选规格定义、数据列定义及稀疏数组行表达。输出结构由调用方/使用者通过供应商 YAML 组织；正式字段的编号和语义由统一字段注册表唯一维护，供应商 YAML 负责将原始 API 字段映射到标准字段；单次操作和 composed workflow 的公开 output 均由 YAML 表达式生成；单次操作表达式使用 input 与 response，组合步骤内部保留中间响应。$let、$map、$flat_map、$unique、$index、$get、$lookup 是通用数据变换原语。Go 只执行这些原语，不解释 data、属性、规格、数据列等契约键。契约结构规则见 [统一输出契约规范](../reference/OUTPUT_CONTRACT.md)，完整 YAML 示例见 [统一输出契约示例](../../contracts/data.yaml)，字段标准见 [统一字段注册入口](../../contracts/fields/registry.yaml)。这些资料供 AI 配置生成和维护时参考，不是 Runtime 加载的模板引擎。

外部适配器负责调用方认证、授权和业务决策。供应商认证凭证和请求注入规则由 provider YAML 声明，Runtime 执行受支持的通用认证策略。UST 不运行常驻服务，不实现 MCP 服务端。
