# 请求模板变换

请求模板使用 JSON 文件声明供应商原生请求体。普通字符串占位符直接读取调用输入，并保留原生 JSON 类型：

```json
{
  "region": "{{input.parameters.region}}",
  "enabled": "{{input.parameters.enabled}}"
}
```

## ISO 8601 固定天数转换

当供应商 API 只接受整数天数，而调用方按统一契约提交 ISO 8601 `duration` 时，可以使用 `$duration_days`：

```json
{
  "days": {
    "$duration_days": "{{input.parameters.duration}}"
  }
}
```

该变换只接受可精确表示为固定整天数的正时长：

- `P30D` → `30`
- `P2W` → `14`

包含日历月、年或时间部分的时长（例如 `P1M`、`P1Y`、`PT24H`、`P30DT1H`）无法无损转换为供应商固定天数，必须报错，不得猜测或按固定天数近似。

`$duration_days` 是通用请求模板变换，不是供应商专用业务分支。供应商工作流的 `input_schema` 应声明统一的 `duration`；模板负责转换成 API 所需的原生字段名和类型。
