# UST · Unified Service Tool

通过 YAML 配置 HTTP 请求、响应映射、组合查询、目录分组、SKU 收敛及字段元数据（中文标签、类型、单位、枚举/地区标准化和展示值）的通用服务工具。供应商 API、模板字段、聚合键和输出结构均由 YAML 决定；所有 discover 最终统一输出 `products` 商品目录；商品可按需包含 `skus`，没有可独立区分的采购规格时可直接输出商品；`_display` 展示元数据同样是可选增强信息。原始 `offers` 仅可作为工作流内部收集变量；采购、查询、续费、释放只是可配置的场景，不是 Go 业务模型。 字段元数据统一输出在商品的 `_display.attributes` 和 SKU 的 `_display.specs`，原始采购值保持不变。

CLI、Go SDK 和协议无关的工具处理器共用同一套执行逻辑。UST 不运行 MCP 服务端；总控和 sui-mcp 可以通过 CLI 或 SDK 调用。

## 安装

Linux / macOS（需要 curl 和 Python 3）：

    curl --retry 3 --retry-delay 2 -fsSL "https://api.github.com/repos/mcqwyhud/unified-service-tool/contents/install.sh?ref=main" | python3 -c 'import sys,json,base64; print(base64.b64decode(json.load(sys.stdin)["content"]).decode(),end="")' | sh

Windows（在 PowerShell 5.1 或更新版本中执行）：

    irm https://raw.githubusercontent.com/mcqwyhud/unified-service-tool/main/install.ps1 | iex

安装程序会通过 GitHub API 匿名获取最新正式 Release 和对应平台安装包，校验 SHA-256，并保留已有配置、凭证和运行数据；无需登录或配置 GitHub Token。

### 官方供应商配置同步

每次安装或更新时，安装器都会用当前 UST Release 中的版本同步同名官方供应商目录（`config/providers/<official-provider>/`）。本地新增的自定义供应商目录（名称不属于该 Release 的官方供应商）会保留；`config/credentials.yaml`、`ust.yaml`、SQLite 数据库及其他运行数据不会被覆盖。

官方供应商目录属于随 UST 发布维护的配置。如果需要长期维护自己的供应商配置，请使用独立的供应商目录名称，不要直接修改官方供应商目录；更新时同名官方目录会被新版覆盖。配置同步采用临时目录替换，失败时恢复原目录。

## 使用

    ust init
    ust config show --json
    ust providers list
    ust providers validate
    ust tools list
    ust tool provider.schema schema.json
    ust tool provider.call call.json

工具输入为 JSON 文件，或使用 - 从标准输入读取。通过 ust tools list 获取当前工具清单与输入 Schema。

    {
      "provider_id": "vultr",
      "operation": "discover",
      "cache": { "mode": "prefer" },
      "input": {}
    }

以上作为 provider.call 输入。缓存模式为 prefer（有缓存则读取）、refresh（重新请求并覆盖）、bypass（不读写缓存，默认）；缓存不设过期时间。

写入使用 provider.execute，破坏性操作使用 provider.destroy。两者要求 provider_id、operation、idempotency_key 和可选 input。使用 provider.execute.get 查询记录。多步骤工作流使用 provider.workflow（只读）、provider.workflow.execute（写入）、provider.workflow.destroy（包含破坏性操作），并用 provider.workflow.get 查询记录。写入不会自动重试；结果未知时先核对供应商状态。

## 配置

    config/
      credentials.yaml             # 正式凭证配置，默认值全部为空
      providers/
        <provider>/
          provider.yaml
          workflows/
            <operation>.yaml       # 单次 HTTP 操作
            templates/*.json      # 可选请求体模板
          composed_workflows/
            <workflow>.yaml        # 可选组合流程

运行配置为 ust.yaml，路径以该文件所在目录为基准。凭证从供应商配置目录中的 credentials.yaml 读取；可用 ust providers configure <provider-id> <profile> - 从标准输入配置。不要将凭证写入命令行历史。

Go SDK：

    client, err := ust.New(ust.Options{ConfigDir: "./config", DatabasePath: "./data/state.db"})
    if err != nil { return err }
    defer client.Close()
    result, err := client.Call(ctx, "provider.call", json.RawMessage(`{"provider_id":"vultr","operation":"discover","input":{}}`))

CLI、SDK 和外部适配器应共享同一 SQLite 数据库以保持幂等状态。缓存与幂等记录是不同的数据。

## 文档

- [配置格式](docs/PROVIDER_FORMAT.md)
- [供应商统一目录模板](docs/CATALOG_TEMPLATES.md)
- [AI 供应商配置生成指南](docs/AI_PROVIDER_BUILDER.md)：官方 API 网站/文档调查、AI 生成配置和验证流程
- [AI 开发协作](docs/AI_DEVELOPMENT.md)
- [工具契约](docs/TOOL_CONTRACT.md)
- [供应商清单](docs/SUPPORTED_PROVIDERS.md)
- [架构](docs/ARCHITECTURE.md)
- [安全边界](docs/SECURITY.md)
- [开发验证](docs/DEVELOPMENT.md)

配置通过测试不等于真实供应商账户已完成端到端验证。具体操作以供应商配置为准。

## 许可

Apache License 2.0，详见 LICENSE。


### OnesProxy 静态住宅目录

静态住宅 discover 将不同地区归并到同一个供应商商品，地区作为 SKU 的单一 `region_code` 规格；规格值始终保留供应商原始地区代码，中文名称只通过字段元数据的 `values.<raw-code>.label` 提供。当前官方文档示例中的 `newyork`、`losangeles` 分别显示为“美国·纽约”“美国·洛杉矶”；未配置的地区代码保持原值，不猜测国家或城市。当前组合发现覆盖两种代理格式、30/90/180/360 天、UDP 开/关及默认 10 Mbps 带宽；带宽扩展需结合官方带宽查询接口另行接入。
