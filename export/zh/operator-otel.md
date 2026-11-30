# DataKit Operator 注入 OpenTelemetry

从 [:octicons-tag-24: v1.9.0](operator-changelog.md#cl-1.9.0) 起，DataKit Operator 可以通过 OpenTelemetry 官方镜像为 Java、Python 和 Node.js 应用注入自动探针。

## 使用前准备 {#otel-prerequisites}

[安装 DataKit Operator](datakit-operator.md#install)，并确保业务 Pod 可以访问下方的 DataKit 接收地址。

### 开启 DataKit OpenTelemetry 采集器 {#enable-datakit-otel}

DataKit 必须启用 `opentelemetry` input。例如，在 DataKit DaemonSet 的默认采集器列表中增加 `opentelemetry`：

```yaml
- name: ENV_DEFAULT_ENABLED_INPUTS
  value: statsd,dk,cpu,ddtrace,opentelemetry
```

OTLP Trace、Metric 和 Log 使用同一个 DataKit Service 和 `9529` 端口，但请求路径不同：

```text
Trace:  http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/traces
Metric: http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/metrics
Log:    http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/logs
```

本页的示例规则只开启 Trace。需要采集 Metric 或 Log 时，将对应的 `OTEL_METRICS_EXPORTER` 或 `OTEL_LOGS_EXPORTER` 从 `none` 改为 `otlp`，不需要配置新的 DataKit 地址。应用和自动探针本身还必须能够产生相应信号。

## 选择接入方式 {#otel-injection-modes}

在 Operator YAML 的 `admission_inject_v2.otels` 中设置选择条件。`namespace_selectors` 匹配命名空间，`label_selectors` 匹配 Pod 已有的标签。可以只配置其中一项。两项都配置时，两个数组各至少匹配一项。详见[选择条件的写法](datakit-operator.md#selectors-injection)。

| 场景 | Operator 规则 | 业务工作负载 |
| --- | --- | --- |
| [平台统一注入](operator-otel.md#otel-config) | `check_annotation: false`（字段默认值），在 `image` 中指定版本。 | 业务 YAML 无需改动。即使 Pod 有版本 Annotation，也使用规则的镜像。 |
| [业务方逐个启用](operator-otel.md#otel-annotations) | 保留选择条件，将同一条规则设为 `check_annotation: true`。 | 在目标 Deployment 的 `spec.template.metadata.annotations` 中设置该语言的版本 Annotation，已有的可沿用。选择条件不匹配时，添加 Annotation 也不会命中这条规则。 |

## 支持范围与镜像 {#otel-language-support}

当前示例使用下列注入镜像。各语言的其他版本见 GHCR。 [Java](https://github.com/open-telemetry/opentelemetry-operator/pkgs/container/opentelemetry-operator%2Fautoinstrumentation-java){:target="_blank"} · [Node.js](https://github.com/open-telemetry/opentelemetry-operator/pkgs/container/opentelemetry-operator%2Fautoinstrumentation-nodejs){:target="_blank"} · [Python](https://github.com/open-telemetry/opentelemetry-operator/pkgs/container/opentelemetry-operator%2Fautoinstrumentation-python){:target="_blank"}

| 语言 | 业务运行时 | 注入镜像 |
| --- | --- | --- |
| Java | [Java 8 及以上](https://opentelemetry.io/docs/zero-code/java/agent/){:target="_blank"} | `{{.OTelJavaImage}}` |
| Python | Python 3.10 到 3.14；仅 glibc Linux | `{{.OTelPythonImage}}` |
| Node.js | Node.js 22.15.0 及以上，CommonJS；glibc 或 Alpine/musl | `{{.OTelNodeJSImage}}` |

Node.js 不支持 ESM、bundler 或自定义 loader。Operator 不检测运行时，请为每种语言选择符合上表条件的 Pod。

## 配置注入规则 {#otel-config}

在 Operator 的 `admission_inject_v2.otels` 中添加规则，保留已有规则的顺序。默认值为 `[]`。以下 Java 规则只导出 Trace，匹配 `production` 中已有 `app=order-service` 标签的 Pod。

```json
{
    "admission_inject_v2": {
        "otels": [
            {
                "name": "otel-java",
                "language": "java",
                "namespace_selectors": ["^production$"],
                "label_selectors": ["app=order-service"],
                "check_annotation": false,
                "image": "{{.OTelJavaImage}}",
                "envs": {
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "OTEL_SERVICE_NAME": "{fieldRef:metadata.labels['app']}",
                    "OTEL_RESOURCE_ATTRIBUTES": "pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE),host=$(NODE_NAME)",
                    "OTEL_TRACES_EXPORTER": "otlp",
                    "OTEL_LOGS_EXPORTER": "none",
                    "OTEL_METRICS_EXPORTER": "none",
                    "OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf",
                    "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/traces",
                    "OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": "http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/logs",
                    "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": "http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/metrics"
                },
                "resources": {
                    "requests": {
                        "cpu": "100m",
                        "memory": "64Mi"
                    },
                    "limits": {
                        "cpu": "500m",
                        "memory": "512Mi"
                    }
                }
            }
        ]
    }
}
```

这三个标签与 DDTrace 一致。可以用 `pod_name` 和 `pod_namespace` 查找 Pod，用 `host` 查找它所在的 Kubernetes 节点。

接入 Python 或 Node.js 时，复制这条规则，修改 `name` 和选择条件，将 `language` 改为 `python` 或 `nodejs`，并从[镜像表](operator-otel.md#otel-language-support)选择对应的 `image`。三种语言共用相同的导出配置。保留环境变量顺序，`OTEL_RESOURCE_ATTRIBUTES` 引用的变量必须先定义。

### 字段说明 {#otel-rule-fields}

| 字段 | 说明 |
| --- | --- |
| `name` | 规则名称，用于日志定位，建议配置 |
| `language` | 必填；可选 `java`、`python` 或 `nodejs` |
| `namespace_selectors` | Namespace 正则数组 |
| `label_selectors` | Pod Label Selector 数组 |
| `check_annotation` | 是否要求 Pod 提供对应语言的版本注解，默认 `false` |
| `image` | 必填；OpenTelemetry 官方镜像或其私有仓库副本 |
| `image_pull_policy` | 可选；`Always`、`IfNotPresent` 或 `Never`，缺失或错误时使用 `Always`。参见[镜像拉取策略](datakit-operator.md#image-pull-policy) |
| `envs` | 注入所有普通业务容器的环境变量 |
| `resources` | init Container 的资源配置；缺失或非法时使用默认值 |

同一种探针有多条规则时，Operator 按配置顺序使用第一条满足选择条件和 Annotation 要求的规则。

## 通过 Annotation 控制注入 {#otel-annotations}

要让单个工作负载停用 OTel，在 Pod 模板上设置 `admission.datakit/otel.enabled: "false"`。即使将开关设为 `"true"`，Pod 仍须满足规则的选择条件和该规则要求的 Annotation。要停用所有链路探针，设置 `admission.datakit/tracing.enabled: "false"`。

当规则设置 `check_annotation: true` 时，Pod 还必须提供对应语言的版本注解：

| 语言 | 版本 Annotation |
| --- | --- |
| Java | `admission.datakit/otel-java-lib.version` |
| Python | `admission.datakit/otel-python-lib.version` |
| Node.js | `admission.datakit/otel-nodejs-lib.version` |

版本值只替换规则 `image` 的 tag，不会改变镜像仓库或名称。平台统一管理版本时建议保持 `check_annotation: false`。

要让 `production` 中带有 `app=order-service` 的 Java 工作负载自行选择版本，将上例规则的 `check_annotation` 改为 `true`，再在 Deployment 的 Pod 模板中指定 tag。

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/otel-java-lib.version: "2.34.0-1"
```

### 与 Beacon、DDTrace 的关系 {#otel-ddtrace-conflict}

同一 Pod 最多注入一种链路探针，依次检查 Beacon → OTel → DDTrace。当前探针没有符合条件的规则时，才检查下一种。如果目标 Pod 也符合 Beacon 规则，请缩小 Beacon 规则的范围，或在该 Pod 模板中设置以下开关。OTel 规则被选中后，Operator 会跳过 DDTrace。

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/beacon.enabled: "false"
```

## Deployment 示例 {#otel-example}

这个 Deployment 匹配前面的 Java 规则。应用前，将 `example/order-service:1.0.0` 换成自己的 Java 应用镜像。

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: order-service
  namespace: production
spec:
  replicas: 1
  selector:
    matchLabels:
      app: order-service
  template:
    metadata:
      labels:
        app: order-service
    spec:
      containers:
        - name: app
          image: example/order-service:1.0.0
          ports:
            - name: http
              containerPort: 8080
```

## 验证注入与链路 {#otel-verify}

如果直接改了 ConfigMap，先重启 Operator。重新创建业务 Pod 后，查看每个新 Pod 的 init 容器。

```shell
kubectl -n production get pods -l app=order-service \
  -o custom-columns='POD:.metadata.name,INIT:.spec.initContainers[*].name'
```

`datakit-otel-lib-init` 出现在 `INIT` 列中，说明探针已注入。向应用发起一次请求，然后在 APM 的链路列表中按服务名 `order-service` 筛选。

未注入或 init 容器失败时，见[通用排查](datakit-operator.md#debug)。

- 有注入但没有数据：确认 DataKit 已开启 `opentelemetry` input、OTLP 地址可达、业务框架受自动探针支持，并产生一次真实请求。
- 需要回滚：删除或禁用 OTel 规则，然后重新创建已经注入的 Pod。

### `runAsNonRoot` 保护 {#otel-run-as-non-root}

如果 Operator 日志出现 `reason=run_as_non_root_without_run_as_user`，请在 Pod 或第一个业务容器上将 `runAsUser` 设为与 OTel 镜像兼容的非零 UID，然后重建 Pod。

## 常见问题（FAQ） {#otel-faq}

### 不同语言的业务容器会改什么？ {#otel-injection}

Operator 在创建 Pod 时加入 `datakit-otel-lib-init` 和 `datakit-otel-auto-instrument` EmptyDir。init 容器复制探针，业务容器挂载该卷，并在启动时加载对应探针。规则中的 `envs` 会注入普通业务容器。

| 语言 | init Container 复制方式 | 挂载和启动环境 |
| --- | --- | --- |
| Java | 将镜像中的 `/javaagent.jar` 复制到共享卷 | 挂载 `/otel-auto-instrumentation-java`，向 `JAVA_TOOL_OPTIONS` 追加 `-javaagent:/otel-auto-instrumentation-java/javaagent.jar` |
| Python | 将镜像中的 `/autoinstrumentation/` 复制到共享卷 | 挂载 `/otel-auto-instrumentation-python`，在 `PYTHONPATH` 首尾加入自动初始化目录和探针目录，通过 `sitecustomize.py` 加载 |
| Node.js | 将镜像中的 `/autoinstrumentation/` 复制到共享卷 | 挂载 `/otel-auto-instrumentation-nodejs`，向 `NODE_OPTIONS` 追加 `--require /otel-auto-instrumentation-nodejs/autoinstrumentation.js` |

如果启动参数冲突导致注入被跳过，请在 Operator 日志中查看具体原因。

:material-bullhorn-outline: DDTrace 是由 Datadog 发起并开源的链路追踪项目，相关著作权归 Datadog 及其他贡献者所有。<<<custom_key.brand_name>>>支持 DDTrace 的数据上报，具体使用遵循相应项目的开源许可证。
