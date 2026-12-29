# 阿里云域名

本供应商工作流最终输出使用统一数据契约：根节点为 `data`，定义见 [统一输出契约示例](../../../contracts/data.yaml)，规则见[契约规范](../../../docs/OUTPUT_CONTRACT_TEMPLATES.md)。域名注册、续费、任务状态和域名详情均由 YAML 声明。

## 官方文档

- [SaveSingleTaskForCreatingOrderActivate](https://www.alibabacloud.com/help/zh/dws/developer-reference/api-savesingletaskforcreatingorderactivate)
- [SaveSingleTaskForCreatingOrderRenew](https://www.alibabacloud.com/help/en/dws/developer-reference/api-savesingletaskforcreatingorderrenew)
- [QueryTaskDetailList](https://www.alibabacloud.com/help/en/dws/developer-reference/api-querytaskdetaillist)
- [QueryDomainByDomainName](https://www.alibabacloud.com/help/en/dws/developer-reference/api-querydomainbydomainname)
- [域名服务 API 操作列表](https://www.alibabacloud.com/help/en/dws/developer-reference/list-of-operations-by-function)

## 已配置操作

- `purchase`：提交单个域名注册任务，输出 TaskNo 和 RequestId。
- `renew`：提交域名续费任务，输出 TaskNo 和 RequestId。
- `task_get`：按 TaskNo 查询任务明细，使用 PageNum/PageSize 自动分页，并输出状态、错误信息和失败原因。
- `resource_get`：按域名查询实例编号、注册/到期时间、实名认证、DNS、隐私保护和转移锁等信息。

当前没有配置域名删除/转出操作；未提供工作流即表示不支持，不会用注册或续费操作冒充释放。

## 任务语义

注册和续费接口均为异步任务提交。返回 TaskNo 只表示供应商已受理，不代表注册或续费已完成。调用方必须使用 `task_get` 查询任务明细并确认最终状态。续费所需的 `current_expiration_date` 使用 Unix 毫秒时间戳，可从 `resource_get` 返回的 `expiration_date_unix_ms` 获取。

阿里云要求域名注册使用已完成实名认证的域名信息模板编号。当前 `registrant_profile_id` 为必填，不使用直接传入持有人信息的旧方式。

## 凭证

在本地 `config/credentials.yaml` 中配置 `aliyun-domain.main.access_key_id` 和 `access_key_secret`。建议使用权限最小化的 RAM 用户。域名注册和续费可能产生实际费用；静态配置校验不会调用真实购买 API。
