# 供应商配置开发

先核对供应商官方 API 文档，再在独立供应商目录定义认证、操作、输入 Schema、请求模板和响应映射。不要在 Go 中按供应商或操作名称分支。

只读、写入、破坏性操作分别声明 effect。组合流程使用 input 和 steps 上下文。禁止在模板中执行代码。使用 `ust providers validate` 和测试验证，真实账户验证应单独进行。参见 [配置格式](PROVIDER_FORMAT.md)。
