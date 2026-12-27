# 通用资源模板

模板标识：generic

适用于尚无专用模板的资源类型，以及用于演示动态属性映射的示例供应商。

## 约定

- 保留稳定的英文属性 key。
- 已知字段尽量使用 {label, type, value, unit?} 描述对象。
- 对无法预先枚举的供应商扩展字段，允许保留原始 JSON 值；通用渲染端应能降级显示。
- 不得因为使用通用模板而省略目录项目的 id、name、template 和 type。
- 供应商采购成本只有在供应商返回真实价格时才输出，统一使用 `attributes.purchase_price`、`attributes.purchase_currency`、`attributes.purchase_unit` 三个字段对象；每个对象使用 `{label, type, value}`，不得将采购成本放在目录项目顶层，也不得与总控 SKU 售价混用。

当某种资源类型逐渐形成稳定字段约定时，应新增专用模板，而不是持续向通用模板添加大量类型专属字段。
