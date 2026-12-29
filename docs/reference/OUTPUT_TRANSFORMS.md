# 通用输出变换语法

本文定义 UST workflow 的通用输出表达式。目标是让 Go 只实现通用数据运算，不认识任何统一契约的字段名、业务类型或输出布局。

## 单次操作的最终输出

单次 HTTP 操作可在其 workflow YAML 中声明 `output`。输出表达式根作用域提供：

- `input`：调用者提交的输入对象。
- `response`：完成 `response_mapping`、集合映射、默认值、值转换和响应增强后的中间响应对象。

`output` 的表达式语法与 composed workflow 的 `output` 完全相同，包括 `$let`、`$map`、`$flat_map`、`$unique`、`$index`、`$get` 和 `$lookup`。它只在公开的单次操作调用/执行边界应用；composed workflow 内部调用仍返回中间响应，避免提前包装破坏跨步骤关联和聚合。

因此供应商 YAML 决定最终数据集合、属性、规格维度、数据列定义及数据行；Runtime 只负责通用表达式求值，不预设业务字段或数据类型。
## 原则

- workflow 的 `output` 是普通 YAML 数据结构，可包含常量、对象、数组和表达式。
- 表达式只负责数据变换；输出字段名、嵌套关系、行布局和元数据位置由 YAML 决定。
- 表达式可以嵌套组合；新增业务字段或改变输出契约结构不需要新增 Go 类型。
- 所有值保留 JSON 原生类型。
- 变换只处理已有数据，不自动生成不存在的业务记录或维度组合。

## 表达式

### 路径引用

```yaml
value: "{{steps.lookup.items}}"
```

路径引用读取 workflow 上下文中的值。数组映射时可通过局部变量访问当前元素，例如 `{{record.attributes.region.value}}`。

### 局部绑定：$let

`$let` 对一个表达式求值一次，将结果绑定到局部变量，再在 `in` 表达式中复用。绑定只在该表达式及其嵌套表达式中有效，不会写入 workflow 上下文，也不会泄漏到其他表达式。

```yaml
output:
  $let:
    as: records
    value:
      $flat_map:
        from: "{{steps.catalog.products}}"
        as: product
        value:
          $map:
            from: "{{product.variants}}"
            as: variant
            value:
              product_id: "{{product.id}}"
              variant_id: "{{variant.id}}"
    in:
      data:
        $map:
          from: "{{records}}"
          as: record
          value:
            - "{{record.product_id}}"
            - "{{record.variant_id}}"
      count:
        $unique:
          from: "{{records}}"
          select: product_id
```

- `as` 是合法的局部变量名。
- `value` 在当前作用域中计算一次。
- `in` 可以在多个位置引用绑定值；嵌套的 `$map`、`$flat_map`、`$unique`、`$index`、`$get` 和 `$lookup` 均可读取该变量。
- 内层绑定可遮蔽同名外层绑定；绑定不会修改原始数据或 workflow 上下文。
### 数组映射：$map

```yaml
$map:
  from: "{{steps.lookup.items}}"
  as: record
  value:
    id: "{{record.id}}"
    name: "{{record.name}}"
```

- `from` 是数组表达式。
- `as` 是当前元素的局部变量名。
- `value` 是对每个元素求值的任意表达式。
- 输出顺序与输入数组一致。

### 嵌套数组展开：$flat_map

```yaml
$flat_map:
  from: "{{steps.products}}"
  as: product
  value:
    $map:
      from: "{{product.variants}}"
      as: variant
      value:
        product_id: "{{product.id}}"
        variant_id: "{{variant.id}}"
```

对外层数组逐项计算表达式，并将每次得到的数组按顺序平铺为一个数组。适用于父记录与子记录展开；不会生成输入中不存在的记录。

### 去重投影：$unique

```yaml
$unique:
  from: "{{steps.lookup.items}}"
  select: attributes.region.value
```

按 `select` 路径提取值，保留首次出现顺序并按 JSON 类型去重。输出为原生值数组，不改变原始记录。

### 索引查询：$index

```yaml
$index:
  values:
    $unique:
      from: "{{steps.lookup.items}}"
      select: attributes.region.value
  value: "{{record.attributes.region.value}}"
```

返回 `value` 在 `values` 中的从零开始的位置。值比较区分字符串、数字和布尔值；找不到时执行失败，不会静默写入错误索引。

### 安全取值：$get

```yaml
value:
  $get:
    from: "{{record}}"
    path: attributes.optional_field.value
    default: null
```

读取对象中的字段路径。路径不存在时，返回显式声明的 `default`；未声明默认值时则报错。默认值可以是字符串、数字、布尔值、数组、对象或 null。

### 字典映射：$lookup

```yaml
value:
  $lookup:
    from:
      US: 美国
      DE: 德国
    key: "{{record.region_code}}"
    default: "{{record.region_code}}"
```

按字符串或数字、布尔值等标量键从 YAML 字典读取映射值（数字和布尔值会转换为对应的文本键）。未命中时可提供默认值；没有默认值则报错。适用于明确的展示名称或标准化映射，不能猜测供应商枚举的含义。

#### 将重复字符串枚举编码为整数

`$lookup` 也可用于数据行编码。数据列定义保留原始值、整数编码和展示名称；数据行通过 `$lookup` 输出整数编码：

```yaml
数据列定义:
  - 编号: purchase_unit
    名称: 采购计价单位
    选项:
      - 值: per_proxy_per_selected_term
        编码: 0
        名称: 代理／周期
      - 值: per_proxy
        编码: 1
        名称: 代理

数据:
  $map:
    from: "{{records}}"
    as: record
    value:
      - $lookup:
          from:
            per_proxy_per_selected_term: 0
            per_proxy: 1
          key: "{{record.purchase_unit}}"
          default: "{{record.purchase_unit}}"
```

`$lookup` 返回值的原生类型会保留，因此上例数据行存储的是 JSON 整数，而不是字符串数字。映射表必须与数据列定义中的 `值`／`编码` 一致。只对已确认且范围完整的字符串枚举使用这种方式；未知值通过 default 保留原始值，不能分配到相近编码。编码由配置作者显式维护，UST 不自动生成编码，也不自动根据数据列元数据改写数据行。

### 数组与对象

普通 YAML 数组和对象就是数组/对象构造器，可以嵌套表达式：

```yaml
output:
  data:
    - 编号: records
      数据:
        $map:
          from: "{{steps.lookup.items}}"
          as: record
          value:
            - "{{record.id}}"
            - "{{record.name}}"
```

## 组合示例：稀疏行

下面的示例只是展示通用表达式如何组合，不是 Runtime 固定的输出协议：

```yaml
output:
  data:
    - 编号: sample
      规格定义:
        - 编号: region
          名称: 地区
          选项:
            $map:
              from:
                $unique:
                  from: "{{steps.lookup.items}}"
                  select: region
              as: option
              value:
                值: "{{option}}"
                名称: "{{option}}"
      数据列定义:
        - 编号: id
          名称: 记录编号
        - 编号: price
          名称: 价格
      数据:
        $map:
          from: "{{steps.lookup.items}}"
          as: record
          value:
            - $index:
                values:
                  $unique:
                    from: "{{steps.lookup.items}}"
                    select: region
                value: "{{record.region}}"
            - "{{record.id}}"
            - "{{record.price}}"
```

该表达式没有定义 `data`、`规格定义`、`数据列定义` 或 `数据` 的特殊含义。它们只是 YAML 自行选择的键。相同的变换能力也可用于支付记录、爬虫结果、实例列表或任何其他数据。

## 限制与错误

- `$map.from` 必须解析为数组。
- `$flat_map.from` 必须解析为数组，且每次 `value` 必须解析为数组；输出最多 10000 项。
- `$unique.from` 必须解析为数组；`select` 必须在每条记录上解析成功。
- `$index.values` 必须为数组，且必须找到目标值。
- `$get.from` 必须是对象或数组；`path` 是点分隔路径。
- `$lookup.from` 必须是对象，`key` 必须解析为标量值。
- 局部变量只在其映射表达式内部有效，不泄漏到其他元素或 workflow 步骤。
- 表达式不执行脚本、不访问网络、不调用任意函数，也不支持动态代码。
- 变换结果仍受 workflow 的输入大小、请求数量和运行时资源限制。
