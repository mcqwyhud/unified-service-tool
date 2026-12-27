# 架构

CLI 与 Go SDK 共用 toolhandler；operations 服务负责操作分派和持久化幂等；providerhttp 执行 YAML 定义的 HTTP 操作和响应映射；workflow 引擎编排步骤；providerruntime 负责 HTTP、认证和编解码。providerconfig 加载并验证配置。

UST 不运行常驻服务，不实现 MCP 服务端。外部适配器负责调用方认证、授权和业务决策。UST 的 `products` 是供应商商品目录标准化结果，不是平台销售商品；UST 不决定上架、展示、平台售价或面向用户的可售状态。供应商认证凭证和请求注入规则由 provider YAML 声明，Runtime 执行受支持的通用认证策略。
