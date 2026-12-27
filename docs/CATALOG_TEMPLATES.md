# 供应商统一目录模板

本文定义 UST discover 输出给调用方的统一目录约定。模板是**字段与语义规范**，不是 UST 运行时加载的模板引擎；供应商仍通过自己的 workflows/discover.yaml 使用现有响应映射能力输出目录项目。

## 基本原则

- 一个目录项目代表一个可独立选择、报价或采购的供应商 offer。**不要求商品/SKU 聚合**。
- template 表示采用哪份字段规范；type 表示资源分类。当前两者通常相同，但语义不同。
- id 是供应商目录项目标识；product_id 保留供应商侧产品/资源标识。不得假定不同供应商的 ID 全局唯一。
- name 是供目录展示的名称。
- available 表示供应商目录当前是否可采购，不代表总控商品是否上架、启用或可售。
- attributes 保存资源规格；不属于模板的供应商独有属性可以保留。
- purchase_price 只表示供应商采购成本，不能当作 SUI 销售价。
- 供应商没有返回价格或库存状态时，不得伪造金额或状态；价格可省略，库存状态应按真实数据或已确认的供应商语义映射。

## 通用目录项目

    {
      "id": "provider-offer-id",
      "product_id": "provider-product-id",
      "name": "展示名称",
      "template": "vps",
      "type": "vps",
      "available": true,
      "attributes": {
        "cpu": {
          "label": "CPU 核心",
          "type": "number",
          "value": 2,
          "unit": "核"
        }
      },
      "configuration": {},
      "purchase_price": {
        "amount": 5,
        "currency": "USD",
        "unit": "month",
        "role": "supplier_purchase_cost"
      }
    }

### 字段规则

| 字段 | 要求 | 说明 |
|---|---|---|
| id | 必需 | 当前供应商目录项目唯一标识 |
| product_id | 推荐 | 供应商侧产品/资源标识；可与 id 相同 |
| name | 必需 | 展示名称 |
| template | 必需 | vps、domain、residential_ip 或 generic |
| type | 必需 | 资源分类标识 |
| available | 有可靠状态时必需 | 供应商可采购状态，不等于总控上架状态 |
| attributes | 可选 | 规格字典，见下文 |
| configuration | 可选 | 采购时需要用户提供或选择的参数；其输入语义由对应采购 workflow 定义 |
| purchase_price | 可选 | 真实供应商采购成本；不得以 0 代替未知价格 |
| fees | 可选 | 无法合并进基础报价的额外费用 |

每个标准化 attribute 使用以下结构：

    {
      "label": "CPU 核心",
      "type": "number",
      "value": 2,
      "unit": "核"
    }

label、type、value 应尽量提供；unit 在有单位时提供。对象的属性名就是稳定英文 key。扩展属性允许额外字段；通用渲染器遇到没有 label 的字段可回退显示英文 key。

purchase_price 结构为 amount、currency、unit、role。其中 role 固定为 supplier_purchase_cost。不同计费周期不能混为一谈；没有价格时整个字段省略。

## 模板清单

- [VPS](catalog-templates/vps.md)
- [域名](catalog-templates/domain.md)
- [住宅 IP](catalog-templates/residential-ip.md)
- [通用资源](catalog-templates/generic.md)

## 当前供应商映射状态

| 供应商 | 模板 | 说明 |
|---|---|---|
| Vultr | vps | CPU、内存、磁盘、流量、地区和月采购成本 |
| UpCloud | vps | CPU、内存、存储、地区和小时采购成本；价格来自补充查询 |
| 阿里云 ECS | vps | CPU、内存、实例族；当前 discover 响应未提供采购价格 |
| OnesProxy 动态住宅 | residential_ip | 流量、使用天数、代理类型和采购成本 |
| OnesProxy 静态住宅 | residential_ip | 国家、代理格式、安装费和采购成本 |
| Rainproxy | residential_ip | 资源池、ISP、国家、ASN、城市和可用天数；当前 discover 响应未提供采购价格 |
| example | generic | 示例动态属性，不代表真实供应商能力 |

域名模板先作为规范定义。当前这七份 discover workflow 中没有域名目录映射，因此不伪造域名供应商数据。

## 映射边界

当前 UST 映射能力支持字段映射、嵌套对象、集合项映射、静态默认值和响应增强查询。本规范只使用这些已有能力，不引入按商品 ID 分组、SKU 聚合、模板继承或运行时代码执行。

供应商响应若没有可确认的单位换算能力，映射必须保留真实单位并在 attribute 的 unit 中明确标注；不得只为统一字段名而改变数值含义。后续若要实现跨供应商数值比较，应在有明确转换依据后再增加转换配置或由调用方处理。
