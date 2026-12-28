# 阿里云 ECS

本供应商所有工作流最终输出均使用统一数据契约：根节点为 `data`，定义见 [contracts/data.yaml](../../../contracts/data.yaml)。ECS 规格、实例资源及操作结果均由 YAML 组织。

## 官方文档

- [DescribeInstanceTypes](https://www.alibabacloud.com/help/en/ecs/developer-reference/api-ecs-2014-05-26-describeinstancetypes)
- [RunInstances](https://www.alibabacloud.com/help/en/ecs/developer-reference/api-ecs-2014-05-26-runinstances)
- [DescribeInstanceAttribute](https://www.alibabacloud.com/help/en/ecs/developer-reference/api-ecs-2014-05-26-describeinstanceattribute)
- [DeleteInstance](https://www.alibabacloud.com/help/en/ecs/developer-reference/api-ecs-2014-05-26-deleteinstance)

## 已配置操作

- `discover`：按 `input.requirements.region` 调用 `DescribeInstanceTypes`，通过 NextToken/MaxResults 自动分页，输出 ECS 规格目录。当前接口没有采购价格，也不代表指定地域当前有可购买库存。
- `purchase`：调用 `RunInstances` 创建实例。输出保留首个实例 ID、全部实例 ID、请求 ID及可用的订单标识；`provisioning` 表示创建请求已受理，实例启动完成需继续查询状态。
- `resource_get`：调用 `DescribeInstanceAttribute` 查询实例基础属性，并通过通用响应增强查询操作系统和磁盘详情。
- `release`：调用 `DeleteInstance` 释放实例，输出资源 ID 和请求 ID。

## 目录边界

`DescribeInstanceTypes` 返回实例规格参数，不检查地域可售库存。若需要确认当前可购买资源，应另行接入官方 `DescribeAvailableResource`。目录结果不得被解释为实时库存承诺。

## 实例查询返回信息

`resource_get` 包括实例名称、状态、创建/到期时间、地域、可用区、规格、CPU、内存、镜像、网络、公网/私网 IP、VPC、交换机、EIP、安全组、宿主机信息、操作系统和磁盘明细。所有字段均由 YAML 映射到动态 attributes，Runtime 不硬编码 ECS 字段。

如果 RAM 账号没有 `ecs:DescribeDisks` 权限，资源查询会明确失败。实例属性接口不会返回创建时的登录密码。IP 字段按阿里云响应原样保留为数组或对象，不擅自挑选单个 IP。

## 凭证

在本地 `config/credentials.yaml` 中配置 `aliyun.main.access_key_id` 和 `access_key_secret`。使用权限最小化的 RAM 用户，真实凭证不得提交到 Git。
