# Datakit-Operator

*[English](./README.en_us.md) | 中文*

## 概述

Datakit Operator 是 Datakit 在 Kubernetes 编排的联动项目，旨在协助 Datakit 更方便的部署，以及其他诸如验证、注入的功能。

详情请参考[文档](https://docs.guance.com/datakit/datakit-operator/)。

目前 Datakit-Operator 提供以下功能：

- [x] 注入 Beacon Java、Node.js 和 Python 探针及对应环境变量。
- [x] 注入 OpenTelemetry Java/Python/Node.js Agent 以及对应环境变量信息。
- [x] 注入 DDTrace Java/Python/PHP/Node.js Agent 以及对应环境变量信息。
- [x] 注入 Sidecar logfwd 服务以采集容器内日志。
- [x] 注入 Flameshot 以及对应环境变量信息。
- [x] 使用 Kubernetes Lease 为 DataKit 提供集群内中心选举协调。

探针推荐与首次选择顺序为 **Beacon → OpenTelemetry → DDTrace**。发布模板仅对 `default` 命名空间中带有 `admission.datakit/beacon-language=java` 标签的 Pod 启用 Java Beacon。部署前先开启 DataKit 的 `opentelemetry` 采集器。

配置与使用方法依次参见 [Beacon](export/zh/operator-beacon.md)、[OpenTelemetry](export/zh/operator-otel.md)、[DDTrace](export/zh/operator-ddtrace.md)，配置与 Deployment 样例参见 [samples](samples/README.md)。已有 Pod 需要重新创建才能切换探针；webhook 重复调用不会替换已注入的探针。

先决条件：

- 推荐 Kubernetes v1.24.1 及以上版本，且能够访问互联网（载 yaml 文件并拉取对应镜像）。
- 确保启用 `MutatingAdmissionWebhook` 和 `ValidatingAdmissionWebhook` [控制器](https://kubernetes.io/zh-cn/docs/reference/access-authn-authz/extensible-admission-controllers/#prerequisites)。
- 确保启用了 admissionregistration.k8s.io/v1 API。

下载 [*datakit-operator.yaml*](https://static.guance.com/datakit-operator/datakit-operator.yaml)，步骤如下：

```
$ kubectl create namespace datakit
$ wget https://static.guance.com/datakit-operator/datakit-operator.yaml
$ kubectl apply -f datakit-operator.yaml
$ kubectl get pod -n datakit
NAME                               READY   STATUS    RESTARTS   AGE
datakit-operator-f948897fb-5w5nm   1/1     Running   0          15s
```

DDTrace 是由 Datadog 发起并开源的链路追踪项目，相关著作权归 Datadog 及其他贡献者所有。观测云支持 DDTrace 的数据上报，具体使用遵循相应项目的开源许可证。
