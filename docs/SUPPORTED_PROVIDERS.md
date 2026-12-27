# 供应商配置清单

仓库包含 Vultr、UpCloud、阿里云 ECS、阿里云域名、OnesProxy 静态与动态住宅、Rainproxy 以及 example 配置。以各目录 workflows/ 文件为实际操作清单，ust providers list 可查看已安装配置。

## Discover 目录模板

当前已将以下 discover workflow 映射为统一目录结构：

| 供应商 | 模板 | 目录覆盖 |
|---|---|---|
| Vultr | vps | CPU、内存、磁盘、流量、地区、月采购成本 |
| UpCloud | vps | CPU、内存、存储、地区、小时采购成本 |
| 阿里云 ECS | vps | CPU、内存、实例规格族；当前 discover 无采购价格 |
| OnesProxy 动态住宅 | residential_ip | 流量、使用天数、代理类型、采购成本 |
| OnesProxy 静态住宅 | residential_ip | 国家、代理格式、安装费、采购成本 |
| Rainproxy | residential_ip | 资源池、ISP、国家、ASN、城市、可用天数；当前 discover 无采购价格 |
| example | generic | 动态示例属性 |

域名模板已定义，但当前上述 discover workflow 集合中没有域名目录映射。模板规范见 [CATALOG_TEMPLATES](CATALOG_TEMPLATES.md)。

配置存在不代表真实账户端到端验证通过。供应商 API 的响应、费用和异步状态以实际结果为准；example 使用示例地址。
