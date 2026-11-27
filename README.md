# DataKit Operator

[English](README.en_us.md) | 中文

DataKit Operator 在 Kubernetes 创建 Pod 时注入探针、日志采集配置或性能分析 Sidecar，也为 DataKit 提供 Pod 查询和中心选举服务。

## 安装

集群需要支持 `admissionregistration.k8s.io/v1` 并启用 `MutatingAdmissionWebhook`。准备好 `datakit` 命名空间，确保节点能拉取部署所需的镜像，再应用发布清单。

```shell
kubectl apply -f https://static.guance.com/datakit-operator/datakit-operator.yaml
kubectl -n datakit rollout status deployment/datakit-operator
```

使用 Helm 或升级已有部署时，请参见[安装文档](https://docs.guance.com/datakit/datakit-operator/#install)。

## 按场景接入

| 场景 | 指南 |
| --- | --- |
| 自动注入链路探针 | [Beacon](https://docs.guance.com/datakit/operator-beacon/) · [OpenTelemetry](https://docs.guance.com/datakit/operator-otel/) · [DDTrace](https://docs.guance.com/datakit/operator-ddtrace/) · [Deployment 示例](samples/README.md) |
| 转发容器内的文件日志 | [使用 logfwd Sidecar](https://docs.guance.com/datakit/operator-logfwd/) |
| 由节点上的 DataKit 直接采集日志 | [注入日志配置和挂载](https://docs.guance.com/datakit/operator-logging/) |
| 按计划或资源阈值采集 Profile | [Flameshot](https://docs.guance.com/datakit/operator-flameshot/) · [旧版 Profiler](https://docs.guance.com/datakit/operator-profiler/) |
| 查询 Pod 或协调 DataKit 选举 | [Cluster API](https://docs.guance.com/datakit/datakit-operator/#cluster-api) · [中心选举](https://docs.guance.com/datakit/datakit-operator/#central-election) |

发布模板预置 Java Beacon 规则。在 DataKit 开启 `opentelemetry` 采集器，再在 `default` 命名空间中目标 Deployment 的 Pod 模板上设置 `admission.datakit/beacon-java-lib.version: "1.3.4"`。需要按已有标签自动注入时，在 Operator 中配置[注入规则](https://docs.guance.com/datakit/datakit-operator/#datakit-operator-inject)。重建业务 Pod 后新规则生效。

DDTrace 是由 Datadog 发起并开源的链路追踪项目，相关著作权归 Datadog 及其他贡献者所有。观测云支持 DDTrace 的数据上报，具体使用遵循相应项目的开源许可证。
