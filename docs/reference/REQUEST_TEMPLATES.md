# 请求模板变换

请求模板使用 JSON 文件声明供应商原生请求体。普通字符串占位符直接读取调用输入，并保留原生 JSON 类型：

```json
{
  "region": "{{input.parameters.region}}",
  "enabled": "{{input.parameters.enabled}}"
}
```
