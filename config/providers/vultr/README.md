# Vultr

本供应商所有工作流最终输出均使用统一数据契约：根节点为 `data`，定义见 [统一输出契约示例](../../../contracts/data.yaml)，规则见[契约规范](../../../docs/OUTPUT_CONTRACT_TEMPLATES.md)。输出字段与数据行由各 workflow YAML 声明。

## 官方文档

- [Vultr API Reference](https://docs.vultr.com/reference/)
- [Vultr API 产品文档](https://docs.vultr.com/)
- [Cloud Compute 创建实例示例](https://docs.vultr.com/how-to-deploy-a-vultr-server-with-cloudinit-userdata)
- [删除实例说明](https://docs.vultr.com/products/compute/instances/cloud-compute/management/destroy-instance)

认证使用 Bearer API Token。真实凭证只保存在本地 `config/credentials.yaml`。

## 已配置操作

- `discover`：GET `/plans` 读取套餐和规格，最终输出 `data` 稀疏目录；保留 CPU、内存、磁盘、流量、可用地区、基础月价（USD/月）和可用地区代码列表。Vultr Plans API 提供 monthly_cost 与 locations，不提供可确认的地区独立价格字段；因此不推算或伪造地区价格。
- `list`：GET `/instances` 查询实例列表，使用通用 `next_token` 分页，直接从 `meta.links.next` 读取 cursor，输出完整资源记录集合。
- `discover`、`os_list` 同样使用 `next_token` 自动分页，避免套餐、实例和操作系统目录只返回第一页。
- `resource_get`：GET `/instances/{instance_id}` 查询单个实例。
- `os_list`：GET `/os` 查询可用操作系统目录。
- `purchase`：POST `/instances` 创建实例，输出实例 ID 和 provisioning 状态；输入支持 OS、ISO、应用/Marketplace 镜像、快照、SSH 密钥、IPv6、User Data、标签、备份和 DDoS 等常用官方参数。
- `release`：DELETE `/instances/{instance_id}` 删除实例；这是 destructive 操作，可能永久删除文件系统和 IP 信息。

地区代码保留 Vultr API 原始 region ID；已知地区可在 YAML 中配置中文展示标签，未知代码不猜测或改写。

## 操作语义

采购结果中的 provisioning 表示实例正在创建，不等于实例已可用。调用方应继续通过 `resource_get` 或 `list` 查询实例状态。删除操作不可逆，调用前必须确认实例 ID、备份和授权；结果未知时先查询供应商，不自动重放。

本目录配置验证不等于真实 Vultr 账户端到端验证。
