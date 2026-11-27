# 探针注入示例

同一 Pod 最多注入一种链路探针，Operator 的选择顺序为 **Beacon → OpenTelemetry → DDTrace**。

1. **Beacon**
    - Java：[规则](beacon-java.json) · [Deployment](beacon-java.yaml) · [接入说明](../export/zh/operator-beacon.md#beacon-deployment)
    - Node.js：[规则](beacon-nodejs.json) · [Deployment](beacon-nodejs.yaml) · [接入说明](../export/zh/operator-beacon.md#beacon-nodejs)
    - Python：[规则](beacon-python.json) · [Deployment](beacon-python.yaml) · [接入说明](../export/zh/operator-beacon.md#beacon-python)
2. [OpenTelemetry](../export/zh/operator-otel.md)
3. [DDTrace](../export/zh/operator-ddtrace.md)

先开启 DataKit 的 `opentelemetry` 采集器，确认业务 Pod 能访问 DataKit Service。将所需语言的规则合并到 Operator 的 `admission_inject_v2.beacons`，保留其他应用的规则及其顺序。每条示例规则都匹配 `default` 命名空间和对应 Deployment 已有的 `app` 标签。接入实际应用时，在 Operator 侧将选择条件改成业务已有的命名空间和 Pod 标签。

更新 ConfigMap 后重启 Operator。将示例 Deployment 的占位镜像换成对应语言的应用镜像，再创建或重建 Pod。也可以直接使用[发布模板自带的 Java 规则](injection-config.json)，在 `default` 中目标 Deployment 的 `spec.template.metadata.annotations` 上设置 `admission.datakit/beacon-java-lib.version: "1.3.4"`。

在链路页面按应用的 `app` 标签对应的服务名查看数据。Java 容器使用只读根文件系统时，参见[临时目录配置](../export/zh/operator-beacon.md#beacon-writable-tmp)。

DDTrace 是由 Datadog 发起并开源的链路追踪项目，相关著作权归 Datadog 及其他贡献者所有。观测云支持 DDTrace 的数据上报，具体使用遵循相应项目的开源许可证。
