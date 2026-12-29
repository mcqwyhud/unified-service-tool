# 阿里云 ECS

本供应商工作流最终输出使用统一数据契约：根节点为 `data`，定义见 [统一输出契约示例](../../../contracts/data.yaml)，规则见[契约规范](../../../docs/reference/OUTPUT_CONTRACT.md)。ECS 规格、地域库存、实例资源及操作结果均由 YAML 组织。

## 官方文档

- [DescribeInstanceTypes](https://www.alibabacloud.com/help/en/ecs/developer-reference/api-ecs-2014-05-26-describeinstancetypes)
- [DescribeAvailableResource](https://www.alibabacloud.com/help/en/ecs/developer-reference/api-ecs-2014-05-26-describeavailableresource)
- [RunInstances](https://www.alibabacloud.com/help/en/ecs/developer-reference/api-ecs-2014-05-26-runinstances)
- [DescribeInstanceAttribute](https://www.alibabacloud.com/help/en/ecs/developer-reference/api-ecs-2014-05-26-describeinstanceattribute)
- [DeleteInstance](https://www.alibabacloud.com/help/en/ecs/developer-reference/api-ecs-2014-05-26-deleteinstance)

## 已配置操作

- `discover`：调用 `DescribeInstanceTypes`，通过 NextToken/MaxResults 自动分页，输出全局 ECS 实例规格目录，包括 CPU、内存、规格族、CPU 架构、GPU 数量、GPU 显存/型号、实例类别、规格族级别和最大可挂载磁盘数。
- `availability`：调用 `DescribeAvailableResource`，按地域、实例规格和 I/O 优化类型查询各可用区库存，保留每个可用区的 SupportedResources 明细。
- GPU 型号和显存按 `DescribeInstanceTypes` 原始字段保留；部分规格即使 `GPUAmount=0` 也可能返回 GPU 型号/显存字段，消费方应以 `GPUAmount` 判断是否实际配置 GPU。
- `purchase`：调用 `RunInstances` 创建实例。输出首个实例 ID、全部实例 ID 和请求 ID；`provisioning` 表示请求已受理，实例启动完成需继续查询状态。
- `resource_get`：调用 `DescribeInstanceAttribute` 查询实例基础属性，并通过通用响应增强查询操作系统和磁盘详情。
- `release`：调用 `DeleteInstance` 释放实例，输出资源 ID 和请求 ID。

## 目录与库存语义

`DescribeInstanceTypes` 不接受 RegionId，只返回规格目录。因此 `discover` 不附加虚假的地域维度。要确认某个实例规格在指定地域是否可用，调用 `availability`；其输入包括 region_id、instance_type、destination_resource=InstanceType 和 io_optimized。

注意：可用区的 `Status=Available` 只表示至少有一种资源可用，不代表指定实例规格一定有库存。应检查 `resources[].SupportedResources.SupportedResource[].Status` 和 `StatusCategory` 才能判断目标实例规格状态。

当前这些 ECS API 不提供统一的实时采购价格，目录输出不伪造价格，也不将规格目录等同于库存承诺。

## 实例查询返回信息

`resource_get` 包括实例名称、状态、创建/到期时间、地域、可用区、规格、CPU、内存、镜像、网络、公网/私网 IP、VPC、交换机、EIP、安全组、宿主机信息、操作系统和磁盘明细。所有字段均由 YAML 映射到动态 attributes，Runtime 不硬编码 ECS 字段。

如果 RAM 账号没有 `ecs:DescribeDisks` 权限，资源查询会明确失败。实例属性接口不会返回创建时的登录密码。IP 字段按阿里云响应原样保留为数组或对象，不擅自挑选单个 IP。

## 凭证

在本地 `config/credentials.yaml` 中配置 `aliyun.main.access_key_id` 和 `access_key_secret`。使用权限最小化的 RAM 用户，真实凭证不得提交到 Git。
