# 开发验证

```sh
go test ./...
go vet ./...
go run ./cmd/ust --config ust.example.yaml providers validate
```

CI 在 Linux 和 Windows 上执行测试、配置验证和静态分析。真实供应商调用需单独使用测试账户验证；配置加载成功不代表端到端成功。
