# 工具协议

UST 的协议无关工具清单由 `ust tools list` 输出，包含工具 ID、effect 和 inputSchema。外部总控或 MCP 适配器应读取清单并按工具输入调用 CLI 或 Go SDK。

使用 `ust tools list` 获取工具 ID、effect 和输入 Schema。CLI、Go SDK 和外部适配器使用同一处理器。

| 工具 | 用途 |
|---|---|
| provider.schema | 读取单次操作的输入 Schema |
| provider.call | 执行 read 操作，可指定缓存模式 |
| provider.execute | 幂等执行 write 操作 |
| provider.destroy | 幂等执行 destructive 操作 |
| provider.execute.get | 查询单次操作的持久化状态 |
| provider.workflow.schema | 读取组合工作流输入 Schema |
| provider.workflow | 执行只读组合工作流 |
| provider.workflow.execute | 幂等执行含 write、不含 destructive 的组合工作流 |
| provider.workflow.destroy | 幂等执行含 destructive 的组合工作流 |
| provider.workflow.get | 查询组合工作流的持久化状态 |

单次操作使用 `provider_id`、`operation`；组合流程使用 `provider_id`、`workflow`。写入和破坏性调用必须提供稳定的 `idempotency_key`。同一键和同一请求返回已保存结果；不同请求复用同一键会报冲突。正在执行或结果未知时不自动重新提交。

单次操作的公开结果由该操作 YAML 的 `output` 表达式组织为统一 `data` 契约；若同名 composed workflow 接管调用，则由 composed workflow 的 `output` 组织最终结果。组合步骤内部仍使用未包装的中间响应。缓存只用于单次只读调用：prefer、refresh、bypass；无 TTL。业务含义和响应结构由供应商配置决定。调用方应自行负责授权、用户确认、跨供应商选择、业务规则与结果对账。

