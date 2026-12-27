# 安全边界

凭证保存在本地 credentials.yaml，限制文件权限并避免提交。供应商配置定义 API 地址、允许主机、认证和操作 effect；配置文件属于管理员信任边界。远程适配器应自行认证授权，尤其是写入和破坏性操作。

写操作使用持久化幂等记录。网络中断或结果未知时不自动重放；先向供应商核对。多步骤写入可能部分成功，调用方负责对账。响应与缓存可能包含敏感数据，应限制数据库及缓存目录访问。


## 认证配置安全

- 真实凭证只写入本地 credentials.yaml；provider.yaml 中的 `fields`、`parameters` 和签名模板只能描述字段与注入规则，不得包含密钥值。
- 优先将 API Key 放在 HTTPS Header；Query 参数可能进入代理访问日志、诊断记录或缓存键，只有供应商协议要求时才使用。
- 自定义认证仅允许将声明的 credential fields 注入明确配置的 Header、Query 或 Form 参数；禁止注入 Host、Cookie、Content-Length 等受保护 Header。
- HMAC 模板只用于构造签名原文，UST 不记录凭证值、签名密钥或完整认证请求。签名原文必须依据供应商官方协议配置；不要将秘密字段直接放入输出头或 Query。
- OAuth2 仅支持标准 client_credentials grant 的 Token 获取与 Runtime 内存缓存；Authorization Code/PKCE、Refresh Token grant、mTLS 和 JWT client assertion 尚未实现。不能将客户端密钥或长期凭证直接伪装成访问 Token。
- API Base URL、允许主机校验和重定向主机校验继续生效；自定义认证不会放宽网络目标安全边界。
