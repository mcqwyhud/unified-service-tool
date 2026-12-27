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

- 所有供应商 discover 的最终目录统一使用 `products` 数组。`skus` 是可选数组：商品存在可独立报价或采购的规格组合时才输出，每个 SKU 表示一个规格组合；没有 SKU 的商品同样合法，不应人为包装成单 SKU。这里的 Product 是供应商目录商品，不是下游平台面向用户销售的 Product；发现供应商商品不代表平台必须创建、展示或销售它。`offers` 只允许作为供应商原始响应的内部收集变量名，不得作为 UST 对外最终目录结构。
- 商品 `id` 必须由稳定业务维度映射/组合生成；只有输出 SKU 时，SKU `id` 才需要由稳定规格维度生成。两者均不得依赖查询顺序或临时序号。
- UST Runtime 提供通用分组、SKU 收敛、跨响应数组关联和有界分页能力，但不内置任何商品模板、字段名或业务规则。
- 模板是目录数据的字段约定，不是 UST 运行时加载或执行的模板引擎。
- 供应商通过现有 workflow 响应映射输出符合所选模板的 JSON。
- 采购成本、可用状态及属性必须依据供应商真实响应和已确认的语义，不得猜测或伪造。

## 字段语义与 SKU 归类

字段是否属于 SKU 规格，不取决于该字段当前有几个取值。某个商品当前只有一个地区、一个带宽或一个期限，仍然可以将其声明为 SKU 规格。字段归属由供应商 YAML 的字段元数据明确声明；SKU 的实际生成和聚合仍由 collect 配置决定。

- 原始值保留在 `value` 或 `skus[].specs`，用于稳定标识、筛选和供应商采购参数。
- 标准化值用于跨供应商归一化；只有明确映射时才输出。
- 展示值用于中文界面，不得覆盖原始值。
- 字段元数据由商品或 SKU 对象的 `_display.attributes` / `_display.specs` 输出，与原始字段一一对应，使展示层不需要维护供应商专属翻译字典。
- 未知字段、未知地区代码和未知枚举值必须保留原始数据，并回退显示原始值。
- 地区代码必须区分供应商自定义区域标识与 ISO 国家/地区代码，不得仅凭字符串形态推断。

### 字段元数据输出契约

供应商 YAML 在组合 workflow 根级声明 `field_metadata`，例如：

```yaml
field_metadata:
  products[].skus[].specs.region:
    label: 地区
    type: string
    placement: sku_spec
    normalization: region
    values:
      us-chi1:
        label: 美国芝加哥
        standard_value: US-CHI
```

UST 将展示元数据输出到对应 SKU 的 `_display.specs.region`，包括字段标签、类型、单位、展示值和标准值（仅在有明确映射时输出）。原始 `skus[].specs.region` 保持供应商原始值。商品属性使用 `_display.attributes`。总控只需读取统一元数据，不维护供应商名称或枚举翻译表。

## 当前供应商映射状态

| 供应商 | 模板 | 当前目录覆盖 |
|---|---|---|
| Vultr | vps | `products`：CPU、内存、磁盘、流量、地区和月采购成本；单个套餐映射为商品及 SKU |
| UpCloud | vps | `products`：CPU、内存、存储、地区和小时采购成本；SKU 标识包含套餐和地区 |
| 阿里云 ECS | vps | `products`：CPU、内存（GiB）、实例族；使用 NextToken/MaxResults 自动分页，仍只代表规格目录，不保证地域可售，也未提供采购价格 |
| OnesProxy 动态住宅 | residential_ip | `products`：按套餐聚合，流量、使用天数和采购成本进入 SKU |
| OnesProxy 静态住宅 | residential_ip | `products`：按地区聚合，代理格式、期限、带宽、UDP 组合成为 SKU |
| Rainproxy | residential_ip | `products`：按资源池聚合，1/7/30 天作为 SKU；Runtime 已支持跨响应数组 Join，但仍需真实价格矩阵样例确认关联键，当前不输出采购价格 |
| example | generic | 示例动态属性，不代表真实供应商能力 |

域名模板目前仅定义规范；当前上述供应商 discover workflow 中没有域名目录映射。
