# 探针注入示例

推荐顺序为 **Beacon → OpenTelemetry → DDTrace**。

1. **Beacon**
    - Java 使用发布模板中预置的规则，匹配 `default` 中带有 `admission.datakit/beacon-language=java` 标签的 Pod。[规则](injection-config.json) · [Deployment](beacon-java.yaml) · [接入说明](../export/zh/operator-beacon.md#beacon-deployment)
    - Node.js 将规则加入 `admission_inject_v2.beacons`，然后应用对应的 Deployment。[规则](beacon-nodejs.json) · [Deployment](beacon-nodejs.yaml) · [接入说明](../export/zh/operator-beacon.md#beacon-nodejs)
    - Python 将规则加入 `admission_inject_v2.beacons`，然后应用对应的 Deployment。[规则](beacon-python.json) · [Deployment](beacon-python.yaml) · [接入说明](../export/zh/operator-beacon.md#beacon-python)
2. [OpenTelemetry](../export/zh/operator-otel.md)
3. [DDTrace](../export/zh/operator-ddtrace.md)

先开启 DataKit 的 `opentelemetry` 采集器，确认业务 Pod 能访问 DataKit Service。合并 JSON 时保留其他功能配置。修改规则后重启 Operator。将 Deployment 中的占位镜像换成对应语言的应用镜像，再创建或重建 Pod。如果现有 Java 规则仅按命名空间匹配，请给它加上 Java 标签条件，避免选错探针。

在链路页面按应用的 `app` 标签对应的服务名查看数据。Java 容器使用只读根文件系统时，参见[临时目录配置](../export/zh/operator-beacon.md#beacon-writable-tmp)。

DDTrace 是由 Datadog 发起并开源的链路追踪项目，相关著作权归 Datadog 及其他贡献者所有。观测云支持 DDTrace 的数据上报，具体使用遵循相应项目的开源许可证。
