# 工具契约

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

单次操作使用 `provider_id`、`operation`；组合流程使用 `provider_id`、`workflow`。`operation` 是供应商 YAML 中自定义的操作标识，不是购买、续费等固定业务枚举；可以为任意已配置的 HTTP API 端点定义名称。写入和破坏性调用必须提供稳定的 `idempotency_key`。同一键和同一请求返回已保存结果；不同请求复用同一键会报冲突。正在执行或结果未知时不自动重新提交。

单次操作的公开结果由该操作 YAML 的 `output` 表达式组织为统一 `data` 契约；若同名 composed workflow 接管调用，则由 composed workflow 的 `output` 组织最终结果。组合步骤内部仍使用未包装的中间响应。缓存只用于单次只读调用：prefer、refresh、bypass；无 TTL。业务含义和响应结构由供应商配置决定。调用方应自行负责授权、用户确认、跨供应商选择、业务规则与结果对账。


## 发现结果数据列显示元数据

组合工作流输出的集合可通过 `数据列定义` 描述数据行中规格维度之后的数据列。每个数据列至少包含 `编号` 和 `名称`，可选包含 `选项`：

```yaml
数据列定义:
  - 编号: purchase_unit
    名称: 采购计价单位
    选项:
      - 值: per_proxy_per_selected_term
        名称: 代理／周期
      - 值: per_proxy
        名称: 代理
      - 值: per_gb
        名称: GB
```

`选项` 仅为数据列原始值提供显示名称，不改变数据行中的原始值，也不表示商品规格。只有 `规格定义` 中的维度及其选项用于构建可选择的商品规格；调用方不得将 `数据列定义.选项` 加入规格选择器。未配置匹配选项时，调用方应显示原始数据值。
