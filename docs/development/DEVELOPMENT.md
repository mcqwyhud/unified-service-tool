# 开发验证

```sh
go test ./...
go vet ./...
go run ./cmd/ust --config ust.example.yaml providers validate
```

CI 在 Linux 和 Windows 上执行测试、配置验证和静态分析。真实供应商调用需单独使用测试账户验证；配置加载成功不代表端到端成功。

## 持续维护

- 供应商 API 发生变化时，核对官方文档并同步更新对应 YAML 与供应商 README。
- 定期使用供应商测试账户验证真实响应、分页和异步状态；静态配置校验不能替代真实 API 验证。
- 扩展通用映射、编排和回归测试；不得将供应商专用采购或资源模型放入 UST 核心。
