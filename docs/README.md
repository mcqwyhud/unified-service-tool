# UST 文档索引

按使用目的选择文档。规范类文档是对应主题的唯一正式说明；其他文档应链接到规范，而不是复制其规则。

## AI 工作入口

- [AI 供应商配置生成指南](ai/PROVIDER_BUILDER.md)：接入新供应商的主要入口。指导 AI 调查官方 API、设计 YAML、生成配置并验证。
- [AI 开发协作](ai/DEVELOPMENT.md)：AI 修改 UST 通用代码、配置和文档时遵循的开发约定。

## 开发文档

- [架构](development/ARCHITECTURE.md)：模块边界、Runtime 职责及统一输出契约的执行边界。
- [开发验证](development/DEVELOPMENT.md)：本地测试、静态分析和验证边界。
- [安全边界](development/SECURITY.md)：凭证、认证、网络目标、幂等及调用方责任。
- [统一输出契约压力检查](development/UNIFIED_CONTRACT_FUTURE_STRESS_TEST.md)：用未来数据场景检查统一结构的通用性；不是 API 端到端测试。

## 技术参考

- [供应商配置格式](reference/PROVIDER_FORMAT.md)：provider.yaml、workflow、认证、分页、Join、组合流程和 output 语法。
- [统一输出契约规范](reference/OUTPUT_CONTRACT.md)：统一 data 输出结构的正式定义。
- [统一输出契约 YAML 示例](../contracts/data.yaml)：可直接查看完整示例。
- [统一字段注册入口](../contracts/fields/registry.yaml)：所有正式字段的唯一注册清单。
- [字段注册规则](../contracts/fields/README.md)：字段语义、编号、冲突处理和扩展规则。
- [通用输出变换语法](reference/OUTPUT_TRANSFORMS.md)：$let、$map、$flat_map、$unique、$index、$get、$lookup。
- [工具契约](reference/TOOL_CONTRACT.md)：CLI、SDK 和外部适配器使用的工具入口与行为。
- [供应商清单](reference/SUPPORTED_PROVIDERS.md)：仓库内供应商配置目录及其验证边界。

## 日常运维

- 使用 `ust config update` 同步最新正式 Release 中的官方供应商 YAML；该操作不更新 UST 程序，也不会覆盖凭证和运行数据。

## 配置目录说明

- [config 目录说明](../config/README.md)：凭证、供应商目录及配置组织方式。
- 每个供应商目录内的 README 记录官方文档来源、已配置端点、关键语义和未验证边界。

## 维护原则

- 新增文档前，先判断是否应补充现有规范，避免同一规则出现多个来源。
- 文档迁移或重命名后，必须同步更新所有引用链接。
- 删除文档前，检查全文引用；供应商特定说明应放在对应供应商目录，不在通用 docs 中另建目录入口。
