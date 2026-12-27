# 供应商统一目录模板

本文是目录模板索引。**具体字段、类型、单位和约束以各模板文件为准**；新增或修改模板时，只需维护对应模板文件，并在本页更新索引。

## 模板选择

根据供应商实际提供的资源类型选择模板：

- [VPS](catalog-templates/vps.md)（`vps`）：云服务器、虚拟机实例和 VPS 套餐。
- [域名](catalog-templates/domain.md)（`domain`）：域名注册、续费、转入及相关服务。
- [住宅 IP](catalog-templates/residential-ip.md)（`residential_ip`）：动态住宅代理、静态住宅代理和住宅 IP 资源池。
- [通用资源](catalog-templates/generic.md)（`generic`）：暂时没有专用模板的其他资源类型。

没有合适的专用模板时使用 `generic`。当某类资源形成稳定且可复用的字段约定时，再新增独立模板。

## 使用原则

- 标准目录优先使用 `products` 数组：一个商品可包含多个 `skus`，每个 SKU 表示一个可独立报价或采购的规格组合；旧供应商仍可使用 `offers` 数组。
- 商品 `id` 与 SKU `id` 均由供应商 YAML 的稳定维度映射/组合生成；不得依赖查询顺序或临时序号。
- UST Runtime 提供通用分组和 SKU 收敛能力，但不内置任何商品模板、字段名或业务规则。
- 模板是目录数据的字段约定，不是 UST 运行时加载或执行的模板引擎。
- 供应商通过现有 workflow 响应映射输出符合所选模板的 JSON。
- 采购成本、可用状态及属性必须依据供应商真实响应和已确认的语义，不得猜测或伪造。

## 当前供应商映射状态

| 供应商 | 模板 | 当前目录覆盖 |
|---|---|---|
| Vultr | vps | CPU、内存、磁盘、流量、地区和月采购成本 |
| UpCloud | vps | CPU、内存、存储、地区和小时采购成本 |
| 阿里云 ECS | vps | CPU、内存、实例族；当前 discover 响应未提供采购价格 |
| OnesProxy 动态住宅 | residential_ip | 流量、使用天数、代理类型和采购成本 |
| OnesProxy 静态住宅 | residential_ip | 国家、代理格式、安装费和采购成本 |
| Rainproxy | residential_ip | 资源池、ISP、国家、ASN、城市和可用天数；当前 discover 响应未提供采购价格 |
| example | generic | 示例动态属性，不代表真实供应商能力 |

域名模板目前仅定义规范；当前上述供应商 discover workflow 中没有域名目录映射。
