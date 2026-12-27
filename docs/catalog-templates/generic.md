# 通用资源模板

模板标识：generic

适用于尚无专用模板的资源类型，以及用于演示动态属性映射的示例供应商。

## 字段元数据与展示

通用资源同样可以通过供应商 workflow 的 `field_metadata` 声明中文 label、type、unit、placement 和枚举/地区值映射。原始值保留在 `value`，标准化值与展示值分别放在 `standard_value`、`display_value`；SKU 的字段元数据通过 `specs._field_metadata` 与规格 key 对应。未知值回退原始值。

## 约定

- 保留稳定的英文属性 key。
- 已知字段尽量使用 {label, type, value, unit?} 描述对象。
- 对无法预先枚举的供应商扩展字段，允许保留原始 JSON 值；通用渲染端应能降级显示。
- 不得因为使用通用模板而省略目录项目的 id、name、template 和 type。
- 供应商采购成本只有在供应商返回真实价格时才输出，统一使用 `attributes.purchase_price`、`attributes.purchase_currency`、`attributes.purchase_unit` 三个字段对象；每个对象使用 `{label, type, value}`，不得将采购成本放在目录项目顶层，也不得与总控 SKU 售价混用。

当某种资源类型逐渐形成稳定字段约定时，应新增专用模板，而不是持续向通用模板添加大量类型专属字段。
