# 开发验证

```sh
go test ./...
go vet ./...
go run ./cmd/ust --config ust.example.yaml providers validate
python tools/validate_contracts.py
```

CI 在 Linux 和 Windows 上执行测试、配置验证和静态分析，并检查统一输出契约示例及供应商 YAML 语法。真实供应商调用需单独使用测试账户验证；配置加载成功不代表端到端成功。

## 配置更新

- `ust config update` 从 GitHub 最新正式 Release 获取官方供应商配置，并在替换前执行完整配置校验。
- 更新按官方供应商目录整体替换；本地自定义供应商目录（使用独立目录名）保留。不要在官方供应商目录中长期保存本地定制。
- 配置更新不修改 UST 二进制、运行配置、凭证、数据库或缓存。

## 持续维护

- 供应商 API 发生变化时，核对官方文档并同步更新对应 YAML 与供应商 README。
- 定期使用供应商测试账户验证真实响应、分页和异步状态；静态配置校验不能替代真实 API 验证。
- 扩展通用映射、编排和回归测试；不得将供应商专用采购或资源模型放入 UST 核心。
