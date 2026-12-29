# UST · Unified Service Tool

UST 是通用的数据接入、处理与标准化引擎。它通过 YAML 配置 HTTP 请求、认证、响应映射、分页、数据关联、循环和聚合，将不同数据源的数据转换为调用方定义的输出契约。数据源可以是商品供应商 API、爬虫、物流、支付、云资源或其他服务；UST 核心不内置特定业务对象。

**所有业务共用一套通用数据输出结构。** UST 的统一输出入口为 `data`，通过数据集合、属性定义和值、可选规格定义、字段定义及稀疏数组行表达不同业务数据。商品、VPS、住宅 IP、域名、支付交易、爬虫任务和未来新增的数据类型不需要各自建立独立输出根结构。具体业务字段由调用方和供应商 YAML 定义；统一契约供人和 AI 参考，不由 Runtime 加载或执行。

UST 面向任意业务场景下可由当前 HTTP Runtime 表达的 API 请求，不限于商品发现、购买或续费。可为供应商任意 API 端点定义 operation，例如账户查询、余额查询、创建/修改/删除资源、启动/停止任务、订单与状态查询、批量操作及异步任务轮询；具体可用操作取决于供应商 API、权限和当前 Runtime 能力。

UST 的通用能力包括可编辑认证、请求与响应字段映射（支持根字段与集合同时映射）、响应补充查询、通用分页、跨响应数组 Join、循环、可配置分组与子记录组装（可独立保留一致的根级元数据）、通用 YAML 输出变换（包括数组映射、展开、去重、索引查询和字典映射）。上述能力按 YAML 需要组合，不要求每个供应商或工作流都使用全部能力。业务字段、输出根节点、层级和类型均由工作流配置决定。

CLI、Go SDK 和协议无关的工具处理器共用同一套执行逻辑。UST 不运行 MCP 服务端；总控和 sui-mcp 可以通过 CLI 或 SDK 调用。

## 安装

Linux / macOS（需要 curl 和 Python 3）：

    curl --retry 3 --retry-delay 2 -fsSL "https://api.github.com/repos/mcqwyhud/unified-service-tool/contents/install.sh?ref=main" | python3 -c 'import sys,json,base64; print(base64.b64decode(json.load(sys.stdin)["content"]).decode(),end="")' | sh

Windows（在 PowerShell 5.1 或更新版本中执行）：

    irm https://raw.githubusercontent.com/mcqwyhud/unified-service-tool/main/install.ps1 | iex

安装程序会通过 GitHub API 匿名获取最新正式 Release 和对应平台安装包，校验 SHA-256，并保留已有配置、凭证和运行数据；无需登录或配置 GitHub Token。

### 官方供应商配置同步

每次安装或更新时，安装器都会用当前 UST Release 中的版本同步同名官方供应商目录（config/providers/{official-provider}/）。本地新增的自定义供应商目录会保留；凭证、运行配置、SQLite 数据库及其他运行数据不会被覆盖。

官方供应商目录属于随 UST 发布维护的配置。如果需要长期维护自己的供应商配置，请使用独立的供应商目录名称，不要直接修改官方供应商目录；更新时同名官方目录会被新版覆盖。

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

缓存模式为 prefer（有缓存则读取）、refresh（重新请求并覆盖）、bypass（不读写缓存，默认）；缓存不设过期时间。

任意业务操作按 effect 分类：只读请求使用 provider.call，普通写入使用 provider.execute，不可逆或破坏性操作使用 provider.destroy。两者要求 provider_id、operation、idempotency_key 和可选 input。多步骤工作流使用 provider.workflow（只读）、provider.workflow.execute（写入）、provider.workflow.destroy（包含破坏性操作）。写入不会自动重试；结果未知时先核对供应商状态。

## 配置

    config/
      credentials.yaml
      providers/
        <provider>/
          provider.yaml
          workflows/
            <operation>.yaml
            templates/*.json
          composed_workflows/
            <workflow>.yaml

运行配置为 ust.yaml，路径以该文件所在目录为基准。凭证从供应商配置目录中的 credentials.yaml 读取。不要将凭证写入命令行历史。

Go SDK：

    client, err := ust.New(ust.Options{ConfigDir: "./config", DatabasePath: "./data/state.db"})
    if err != nil { return err }
    defer client.Close()
    result, err := client.Call(ctx, "provider.call", json.RawMessage("{\"provider_id\":\"vultr\",\"operation\":\"discover\",\"input\":{}}"))

CLI、SDK 和外部适配器应共享同一 SQLite 数据库以保持幂等状态。缓存与幂等记录是不同的数据。

## 文档

- [配置格式](docs/PROVIDER_FORMAT.md)
- [统一输出契约](docs/OUTPUT_CONTRACT_TEMPLATES.md)
- [AI 供应商配置生成指南](docs/AI_PROVIDER_BUILDER.md)
- [AI 开发协作](docs/AI_DEVELOPMENT.md)
- [工具契约](docs/TOOL_CONTRACT.md)
- [供应商清单](docs/SUPPORTED_PROVIDERS.md)
- [架构](docs/ARCHITECTURE.md)
- [安全边界](docs/SECURITY.md)
- [开发验证](docs/DEVELOPMENT.md)

## 统一输出结构

完整字段规则与示例见 [统一输出契约](docs/OUTPUT_CONTRACT_TEMPLATES.md)。所有业务都通过 `data` 表达；稀疏数组只保存真实记录和真实组合。住宅 IP 的维度、VPS 的规格、域名对象、支付交易和爬虫任务只是该通用结构的不同数据定义，不是不同的输出协议。

## 许可

Apache License 2.0，详见 LICENSE。
