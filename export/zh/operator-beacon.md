# DataKit Operator 注入 Beacon

DataKit Operator 可以为新建 Pod 中的 Java、Node.js 和 Python 应用注入 Beacon。发布模板只预置 Java 规则。

## 使用前准备 {#beacon-prerequisites}

[安装 DataKit Operator](datakit-operator.md#install)，[开启 DataKit OpenTelemetry 采集器](operator-otel.md#enable-datakit-otel)，确认业务 Pod 能访问 DataKit Service。

## 选择接入方式 {#beacon-injection-modes}

在 Operator YAML 的 `admission_inject_v2.beacons` 中设置选择条件。`namespace_selectors` 匹配命名空间，`label_selectors` 匹配 Pod 已有的标签。可以只配置其中一项。两项都配置时，两个数组各至少匹配一项。详见[选择条件的写法](datakit-operator.md#selectors-injection)。

| 场景 | Operator 规则 | 业务工作负载 |
| --- | --- | --- |
| [平台统一注入](operator-beacon.md#beacon-config) | `check_annotation: false`（字段默认值），在 `image` 中指定版本。 | 业务 YAML 无需改动。即使 Pod 有版本 Annotation，也使用规则的镜像。 |
| [业务方逐个启用](operator-beacon.md#beacon-options) | 保留选择条件，将同一条规则设为 `check_annotation: true`。 | 在目标 Deployment 的 `spec.template.metadata.annotations` 中设置该语言的版本 Annotation，已有的可沿用。选择条件不匹配时，添加 Annotation 也不会命中这条规则。 |

## 用版本 Annotation 启用 Beacon {#beacon-options}

发布模板预置的 Java 规则使用 `namespace_selectors: ["^default$"]` 和 `check_annotation: true`，没有标签条件。在 `default` 中要启用 Beacon 的 Java Deployment 上设置以下 Pod 模板，然后重建 Pod。

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/beacon-java-lib.version: "1.3.4"
```

自定义规则使用下表中对应语言的版本 Annotation。非空版本值会替换 `image` 的 tag 并移除原 digest。要沿用固定的 digest，设置 `check_annotation: false`。

| 语言 | 版本 Annotation |
| --- | --- |
| Java | `admission.datakit/beacon-java-lib.version` |
| Node.js | `admission.datakit/beacon-nodejs-lib.version` |
| Python | `admission.datakit/beacon-python-lib.version` |

要让单个工作负载停用 Beacon，在 Pod 模板上设置 `admission.datakit/beacon.enabled: "false"`。即使将开关设为 `"true"`，Pod 仍须满足规则的选择条件和该规则要求的 Annotation。要停用所有链路探针，设置 `admission.datakit/tracing.enabled: "false"`。

## 支持范围与镜像 {#beacon-language-support}

当前示例使用下列注入镜像。各语言的其他版本见 GHCR。 [Java](https://github.com/beacon-observability/beacon-java/pkgs/container/beacon-java){:target="_blank"} · [Node.js](https://github.com/beacon-observability/beacon-nodejs/pkgs/container/beacon-nodejs){:target="_blank"} · [Python](https://github.com/beacon-observability/beacon-python/pkgs/container/beacon-python){:target="_blank"}

| 语言 | 业务运行时 | 注入镜像 |
| --- | --- | --- |
| Java | JDK 8、11、17、21、25、26 · Linux amd64/arm64 | `{{.BeaconJavaImage}}` |
| Node.js | Node.js 24 · Debian Bookworm (glibc) · Linux amd64/arm64 | `{{.BeaconNodeJSImage}}` |
| Python | 标准 GIL CPython 3.13 · Debian Bookworm (glibc) · Linux amd64/arm64 | `{{.BeaconPythonImage}}` |

Java 的 JDK 测试矩阵和镜像架构见 [Beacon Java 1.3.4 发布说明](https://github.com/beacon-observability/beacon-java/releases/tag/v1.3.4){:target="_blank"}。

发布模板中的 Java 镜像固定了 digest，拉取策略为 `IfNotPresent`。节点无法访问 `ghcr.io` 时，可预载镜像，或同步到可访问的仓库并更新规则中的 `image`。

## 按已有标签自动注入 {#beacon-config}

在 Operator 的 `admission_inject_v2.beacons` 中按语言添加规则，保留已有规则及其顺序。示例用 `default` 命名空间和业务已有的 `app` 标签选择 Pod。将选择条件换成实际值。直接修改 ConfigMap 后，重启 Operator 并重建目标 Pod。

```json
{
    "admission_inject_v2": {
        "beacons": [
            {
                "name": "beacon-java",
                "language": "java",
                "namespace_selectors": ["^default$"],
                "label_selectors": ["app=beacon-java-demo"],
                "check_annotation": false,
                "image": "{{.BeaconJavaImage}}",
                "image_pull_policy": "IfNotPresent",
                "envs": {
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "OTEL_SERVICE_NAME": "{fieldRef:metadata.labels['app']}",
                    "OTEL_RESOURCE_ATTRIBUTES": "pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE),host=$(NODE_NAME)",
                    "OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf",
                    "OTEL_EXPORTER_OTLP_ENDPOINT": "http://datakit-service.datakit.svc.cluster.local:9529/otel",
                    "OTEL_TRACES_EXPORTER": "otlp",
                    "OTEL_METRICS_EXPORTER": "none",
                    "OTEL_LOGS_EXPORTER": "none",
                    "OTEL_PROFILING_ENABLED": "false",
                    "BEACON_SECURITY_ENABLED": "false"
                }
            },
            {
                "name": "beacon-nodejs",
                "language": "nodejs",
                "namespace_selectors": ["^default$"],
                "label_selectors": ["app=beacon-nodejs-demo"],
                "image": "{{.BeaconNodeJSImage}}",
                "image_pull_policy": "IfNotPresent",
                "envs": {
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "OTEL_SERVICE_NAME": "{fieldRef:metadata.labels['app']}",
                    "OTEL_RESOURCE_ATTRIBUTES": "pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE),host=$(NODE_NAME)",
                    "OTEL_EXPORTER_OTLP_ENDPOINT": "http://datakit-service.datakit.svc.cluster.local:9529/otel",
                    "OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf"
                }
            },
            {
                "name": "beacon-python",
                "language": "python",
                "namespace_selectors": ["^default$"],
                "label_selectors": ["app=beacon-python-demo"],
                "image": "{{.BeaconPythonImage}}",
                "image_pull_policy": "IfNotPresent",
                "envs": {
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "OTEL_SERVICE_NAME": "{fieldRef:metadata.labels['app']}",
                    "OTEL_RESOURCE_ATTRIBUTES": "pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE),host=$(NODE_NAME)",
                    "OTEL_EXPORTER_OTLP_ENDPOINT": "http://datakit-service.datakit.svc.cluster.local:9529/otel",
                    "OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf"
                }
            }
        ]
    }
}
```

这三个标签与 DDTrace 一致。可以用 `pod_name` 和 `pod_namespace` 查找 Pod，用 `host` 查找它所在的 Kubernetes 节点。

使用 `http/protobuf` 时，探针会在 `/otel` 后追加各信号的路径。若单独设置 `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`，请填写以 `/otel/v1/traces` 结尾的完整地址。

业务 Pod 能访问 DataKit 的 gRPC 监听端口时，Java 探针可设置 `OTEL_EXPORTER_OTLP_PROTOCOL=grpc` 和 `OTEL_EXPORTER_OTLP_ENDPOINT=http://datakit-service.datakit.svc.cluster.local:4317`。

### 字段说明 {#beacon-rule-fields}

| 字段 | 说明 |
| --- | --- |
| `name` | 规则名称，用于日志定位，建议配置 |
| `language` | 必填；可选 `java`、`python` 或 `nodejs` |
| `namespace_selectors` | Namespace 正则数组 |
| `label_selectors` | Pod Label Selector 数组 |
| `check_annotation` | 是否要求 Pod 提供对应语言的版本注解，默认 `false` |
| `image` | 必填。使用与业务运行时兼容的 Beacon 注入镜像。 |
| `image_pull_policy` | 可选；`Always`、`IfNotPresent` 或 `Never`，缺失或错误时使用 `Always`。参见[镜像拉取策略](datakit-operator.md#image-pull-policy) |
| `envs` | 注入所有普通业务容器的环境变量 |
| `resources` | init Container 的资源配置；缺失或非法时使用默认值 |

### 与 OTel、DDTrace 的关系 {#beacon-probe-selection}

同一 Pod 最多注入一种链路探针，依次检查 Beacon → OTel → DDTrace。当前探针没有符合条件的规则时，才检查下一种。如果部分应用要使用 OTel 或 DDTrace，请缩小 Beacon 规则的选择范围，或在这些应用的 Pod 模板上单独关闭 Beacon。

同一种探针有多条规则时，Operator 按配置顺序使用第一条满足选择条件和 Annotation 要求的规则。

### Java 可选能力 {#beacon-signals}

默认只导出 Trace。要启用 Metric、Log、Profile 或 Security，请参见 [Beacon Java 接入文档](../beacon/java.md)。向 DataKit 发送 Profile 时需要启用 DataKit Profile 采集器，并设置 `OTEL_PROFILING_EXPORTER=datakit` 和 `OTEL_PROFILING_ENDPOINT`。

## Deployment 示例 {#beacon-deployment}

此 Deployment 的 `app=beacon-java-demo` 已匹配上面的 Java 规则。运行示例时，请换成自己的 Java 应用镜像。

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: beacon-java-demo
  namespace: default
spec:
  replicas: 1
  selector:
    matchLabels:
      app: beacon-java-demo
  template:
    metadata:
      labels:
        app: beacon-java-demo
    spec:
      containers:
        - name: app
          image: registry.example.com/apps/java-demo:1.0.0
```

## 验证注入与链路 {#beacon-verify}

在示例 Deployment 就绪后，查看 init Container 的退出码和 JVM 参数。预期退出码为 `0`，原有参数中仅追加一次 `-javaagent:/beacon-auto-instrumentation-java/javaagent.jar`。

```shell
kubectl -n default rollout status deployment/beacon-java-demo
pod=$(kubectl -n default get pods -l app=beacon-java-demo -o jsonpath='{.items[0].metadata.name}')
kubectl -n default get pod "$pod" -o jsonpath='{.status.initContainerStatuses[?(@.name=="datakit-beacon-lib-init")].state.terminated.exitCode}{"\n"}'
kubectl -n default get pod "$pod" -o jsonpath='{.spec.containers[?(@.name=="app")].env[?(@.name=="JAVA_TOOL_OPTIONS")].value}{"\n"}'
kubectl -n default logs "$pod" -c app
```

验证 Node.js 时，检查业务容器的 `NODE_OPTIONS` 中是否有 `register.mjs` 预加载参数。验证 Python 时，检查 `PYTHONPATH` 中的探针目录和 `OTEL_PYTHON_DISTRO=beacon`。向应用发起一次探针支持的请求，再用 `app` 标签对应的服务名查询链路；Java 示例的服务名为 `beacon-java-demo`。

未注入或 init 容器失败时，见[通用排查](datakit-operator.md#debug)。已注入但没有链路时，检查 DataKit 采集器、OTLP 地址及已有 `OTEL_*` 或 JVM `-D` 参数。回滚时关闭 Beacon 规则或设置 `admission.datakit/beacon.enabled: "false"`，然后重建 Pod。

### init Container 权限 {#beacon-init-permissions}

Beacon 的 init 容器默认以非 root 用户（UID/GID `65532`）运行。使用自定义镜像时，请确保该用户能读取探针文件。

### 只读根文件系统 {#beacon-writable-tmp}

使用只读根文件系统时，如果 Beacon Java 1.3.4 报 `Failed to open embedded extensions`，请为 Java 容器提供可写的临时目录，例如在 `/tmp` 挂载 `emptyDir`。

## 常见问题（FAQ） {#beacon-faq}

### Pod 创建时如何注入？ {#beacon-injection}

Operator 添加 `datakit-beacon-lib-init`，将选定语言的探针复制到 `datakit-beacon-auto-instrument` EmptyDir。业务容器以只读方式挂载该卷，探针随应用进程启动。

规则中的 `language` 和 `envs` 作用于 Pod 中所有普通业务容器。业务容器显式设置的同名环境变量优先。当容器和规则都以字符串设置 `OTEL_RESOURCE_ATTRIBUTES` 时，Operator 保留容器已有的属性，并按规则顺序追加缺少的键。如果已有探针或启动参数冲突，请查看 Operator 日志中的跳过原因。

### Java 容器会改什么？ {#beacon-java-startup}

Java 将共享卷挂载到 `/beacon-auto-instrumentation-java`。Operator 把镜像中的 `/javaagent.jar` 复制到卷中，并向 `JAVA_TOOL_OPTIONS` 追加 `-javaagent:/beacon-auto-instrumentation-java/javaagent.jar`。

应用已手动加载 APM 探针时，在 Pod 模板中设置 `admission.datakit/tracing.enabled: "false"`，即可关闭自动注入。

### Node.js 容器会改什么？ {#beacon-nodejs}

Node.js 将共享卷挂载到 `/beacon-auto-instrumentation-nodejs`。Operator 向 `NODE_OPTIONS` 追加以下预加载参数。

```text
--import=/beacon-auto-instrumentation-nodejs/node_modules/@beacon-observability/nodejs/register.mjs
```

[Beacon Node.js 接入](../beacon/nodejs.md)

### Python 容器会改什么？ {#beacon-python}

Operator 通过 `PYTHONPATH` 加载 `sitecustomize.py`，并将 `OTEL_PYTHON_DISTRO` 和 `OTEL_PYTHON_CONFIGURATOR` 设为 `beacon`。请确保 Python 启动时允许加载 `site` 模块和读取环境变量。

[Beacon Python 接入](../beacon/python.md)

:material-bullhorn-outline: DDTrace 是由 Datadog 发起并开源的链路追踪项目，相关著作权归 Datadog 及其他贡献者所有。<<<custom_key.brand_name>>>支持 DDTrace 的数据上报，具体使用遵循相应项目的开源许可证。
