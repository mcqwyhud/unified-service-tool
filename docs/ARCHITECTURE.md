# 架构

CLI 与 Go SDK 共用 toolhandler；operations 服务负责操作分派和持久化幂等；providerhttp 执行 YAML 定义的 HTTP 操作和响应映射；workflow 引擎编排步骤；providerruntime 负责 HTTP、认证和编解码；providerconfig 加载并验证配置。

UST 是通用的数据接入、处理与标准化引擎。Runtime 执行通用请求、认证、映射、分页、Join、循环和聚合能力，不理解商品、爬虫、物流等具体业务语义，也不强制固定输出根节点或字段模型。输出契约由调用方/使用者定义，并通过供应商 YAML 映射实现。

同一使用者接入多家供应商时，应为相同业务类型指定同一输出契约，保证字段语义、类型、层级和数组结构一致；不同业务类型可以采用不同契约。输出契约模板是 AI 配置生成和维护时的规范资料，不是 Runtime 加载的模板引擎。

外部适配器负责调用方认证、授权和业务决策。供应商认证凭证和请求注入规则由 provider YAML 声明，Runtime 执行受支持的通用认证策略。UST 不运行常驻服务，不实现 MCP 服务端。
