# OnesProxy 配置

静态和动态住宅代理分别配置在 `config/providers/OnesProxy静态住宅` 与 `config/providers/OnesProxy动态住宅`。通过 `ust providers list` 查看实际 ID 和操作。使用 `provider.schema` 获取声明的输入 Schema；未声明时参考对应 YAML 和 JSON 模板。

采购、列表、续费等名称仅为供应商配置中的操作名，执行入口由 effect 决定。真实账户操作应由调用方确认参数、费用与结果。
