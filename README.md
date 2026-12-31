# UST · Unified Service Tool

UST 是通用的数据接入、处理与标准化引擎。它通过 YAML 配置 HTTP 请求、认证、响应映射、分页、数据关联、循环和聚合，将不同数据源的数据转换为调用方定义的输出契约。数据源可以是商品供应商 API、爬虫、物流、支付、云资源或其他服务；UST 核心不内置特定业务对象。

**所有输出共用一套通用数据结构。** 统一入口为 `data`，通过数据集合、属性定义和值、可选规格定义、数据列定义及稀疏数组行表达数据。输出字段由 YAML 组织；正式字段的语义和格式由 [统一字段注册表](contracts/fields/registry.yaml) 唯一维护。契约和字段注册表供人和 AI 参考，不由 Runtime 加载或执行。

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

使用 `ust config update` 可从同一仓库的独立配置 Release 下载并校验官方供应商配置，再同步到当前 `paths.provider_config_dir/providers/`。配置 Release 使用 `config-v<CONFIG_VERSION>` Tag，并标记为 GitHub prerelease，因此不会改变程序安装器查询的最新正式 Release。修改官方供应商 YAML 后，只需递增仓库根目录的 `CONFIG_VERSION`；配置专属 GitHub Actions 会验证配置并发布配置包，不会编译或发布 UST 程序。

程序版本由 `VERSION` 管理，官方供应商配置版本由 `CONFIG_VERSION` 管理，两者独立。程序安装包仍包含一份随程序构建的配置初始副本；安装器初始化后会再执行 `ust config update`，同步最新独立配置。日常配置更新不需要重新构建或替换 UST 程序。

本地新增的自定义供应商目录会保留；凭证、运行配置、SQLite 数据库及其他运行数据不会被覆盖。更新以供应商目录为单位整体替换：与官方目录同名的本地修改会被覆盖，因此自定义供应商应使用独立目录名称。官方供应商目录由仓库中的 `config/` 维护，不要直接在本地修改官方目录并期待更新时保留。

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

- [文档总索引](docs/README.md)
- [AI 供应商配置生成入口](docs/ai/PROVIDER_BUILDER.md)
- [AI 开发协作](docs/ai/DEVELOPMENT.md)
- [开发文档](docs/development/DEVELOPMENT.md)
- [技术规范](docs/reference/PROVIDER_FORMAT.md)
- [统一输出契约规范](docs/reference/OUTPUT_CONTRACT.md)
- [统一输出契约 YAML 示例](contracts/data.yaml)
- [统一字段注册表](contracts/fields/registry.yaml)
- [字段注册规则](contracts/fields/README.md)
- [工具契约](docs/reference/TOOL_CONTRACT.md)

## 统一输出结构

完整字段规则见 [统一输出契约规范](docs/reference/OUTPUT_CONTRACT.md)，可直接查看 [统一输出契约 YAML 示例](contracts/data.yaml)。所有数据集合都通过 `data` 表达；稀疏数组只保存真实记录和真实组合。

## 许可

Apache License 2.0，详见 LICENSE。