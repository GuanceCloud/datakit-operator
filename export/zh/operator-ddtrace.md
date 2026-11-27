# DataKit Operator 注入 DDTrace

DataKit Operator 在 Pod 创建时注入 DDTrace 自动探针，支持 Java、Python、PHP 和 Node.js。Operator 会为 Pod 添加 `datakit-lib-init` init Container 和共享卷 `/datadog-lib`，并修改所有普通业务容器的启动环境。已有 Pod 不会被修改，需要重新创建后才能生效。

## 使用说明 {#datakit-operator-inject-lib-usage}

[安装 DataKit Operator](datakit-operator.md#install)，在 DataKit 上启用 [DDTrace 采集器](../integrations/ddtrace.md)，并确认业务 Pod 可以访问 DataKit 的 HTTP 端口（默认 `9529`）。

### 选择接入方式 {#ddtrace-injection-modes}

在 Operator YAML 的 `admission_inject_v2.ddtraces` 中设置选择条件。`namespace_selectors` 匹配命名空间，`label_selectors` 匹配 Pod 已有的标签。可以只配置其中一项。两项都配置时，两个数组各至少匹配一项。详见[选择条件的写法](datakit-operator.md#selectors-injection)。

| 场景 | Operator 规则 | 业务工作负载 |
| --- | --- | --- |
| [平台统一注入](operator-ddtrace.md#ddtrace-config) | `check_annotation: false`（字段默认值），在 `image` 中指定版本。 | 业务 YAML 无需改动。即使 Pod 有版本 Annotation，也使用规则的镜像。 |
| [业务方逐个启用](operator-ddtrace.md#check-annotation-config) | 保留选择条件，将同一条规则设为 `check_annotation: true`。 | 在目标 Deployment 的 `spec.template.metadata.annotations` 中设置该语言的版本 Annotation，已有的可沿用。选择条件不匹配时，添加 Annotation 也不会命中这条规则。 |

### 支持范围与镜像 {#ddtrace-lib-image-selection}

| 语言 | 业务运行时 | 默认镜像 |
| --- | --- | --- |
| Java | 支持 DDTrace Java Agent 的 JVM | `{{.DDTraceJavaImage}}` |
| Python | Python 3.7 | `{{.DDTracePython37Image}}` |
| Python | Python 3.8 | `{{.DDTracePython38Image}}` |
| Python | Python 3.9 到 3.14 | `{{.DDTracePythonImage}}` |
| PHP | Linux GNU 或 musl | `{{.DDTracePHPImage}}` |
| Node.js | Node.js 16 | `{{.DDTraceNodeJS16Image}}` |
| Node.js | Node.js 18 到 25 | `{{.DDTraceNodeJSImage}}` |

镜像版本必须与业务容器中的语言运行时兼容。离线环境可以将镜像同步到私有仓库，并在规则的 `image` 中填写完整地址。

PHP 业务镜像使用 glibc 时，将 `php_loader_flavor` 设为 `linux-gnu`；使用 musl（如 Alpine）时设为 `linux-musl`。Operator 不检测 libc，省略或填错时使用 `linux-gnu`。

### 配置规则 {#ddtrace-config}

在 Operator 的 `admission_inject_v2.ddtraces` 中添加规则，保留已有规则的顺序。此 Java 规则匹配 `default` 中已有 `app=java-demo` 标签的 Pod。

发布模板的 `ddtraces` 默认为 `[]`。使用默认配置时需要先添加规则，单独给 Pod 添加 Annotation 不会启用 DDTrace。

```json
{
    "admission_inject_v2": {
        "ddtraces": [
            {
                "name": "ddtrace-java",
                "language": "java",
                "namespace_selectors": ["^default$"],
                "label_selectors": ["app=java-demo"],
                "check_annotation": false,
                "image": "{{.DDTraceJavaImage}}",
                "envs": {
                    "DD_AGENT_HOST": "datakit-service.datakit.svc.cluster.local",
                    "DD_TRACE_AGENT_PORT": "9529",
                    "DD_JMXFETCH_STATSD_HOST": "datakit-service.datakit.svc.cluster.local",
                    "DD_JMXFETCH_STATSD_PORT": "8125",
                    "DD_SERVICE": "{fieldRef:metadata.labels['app']}",
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "DD_TAGS": "pod_name:$(POD_NAME),pod_namespace:$(POD_NAMESPACE),host:$(NODE_NAME)"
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

接入其他语言时，复制规则并修改 `name`、`language`、选择条件和 `image`。从[镜像表](operator-ddtrace.md#ddtrace-lib-image-selection)按运行时选择镜像，删除 Java 专用的 `DD_JMXFETCH_STATSD_HOST` 和 `DD_JMXFETCH_STATSD_PORT`。PHP 还需按 libc 设置 `php_loader_flavor`。

| 字段 | 说明 |
| --- | --- |
| `name` | 规则名称，用于日志定位，建议配置 |
| `language` | 必填；可选 `java`、`python`、`php` 或 `nodejs` |
| `namespace_selectors` | Namespace 正则数组 |
| `label_selectors` | Pod Label Selector 数组 |
| `check_annotation` | 是否要求 Pod 提供对应语言的版本注解，默认 `false` |
| `image` | 必填；语言库 init Container 镜像 |
| `envs` | 注入所有普通业务容器的环境变量 |
| `resources` | init Container 的资源配置；缺失或非法时使用默认值 |
| `php_loader_flavor` | 仅 PHP 使用，可选 `linux-gnu` 或 `linux-musl` |

## 注入方式 {#ddtrace-injection}

| 语言 | Operator 对业务容器的修改 |
| --- | --- |
| Java | 挂载 `/datadog-lib`，向 `JAVA_TOOL_OPTIONS` 追加 `-javaagent:/datadog-lib/dd-java-agent.jar` |
| Python | 挂载 `/datadog-lib`，将 `/datadog-lib/` 添加到 `PYTHONPATH` 开头 |
| PHP | 挂载 `/datadog-lib`，配置 `DD_LOADER_PACKAGE_PATH` 和 `PHP_INI_SCAN_DIR`，加载 `dd_library_loader.ini` |
| Node.js | 挂载 `/datadog-lib`，向 `NODE_OPTIONS` 追加 `--require=/datadog-lib/node_modules/dd-trace/init` |

Operator 保留已有的启动参数。如果启动参数冲突导致注入被跳过，请查看 Operator 日志。

规则中的普通环境变量不会覆盖业务容器已有的同名变量。`DD_TAGS` 是例外：当两边都是普通字符串时，Operator 会合并标签。

## Annotation 与版本 {#check-annotation-config}

要让单个工作负载停用 DDTrace，在 Pod 模板上设置 `admission.datakit/ddtrace.enabled: "false"`。即使将开关设为 `"true"`，Pod 仍须满足规则的选择条件和该规则要求的 Annotation。要停用所有链路探针，设置 `admission.datakit/tracing.enabled: "false"`。

当规则设置 `check_annotation: true` 时，Pod 还必须提供对应语言的版本注解：

| 语言 | 版本 Annotation |
| --- | --- |
| Java | `admission.datakit/java-lib.version` |
| Python | `admission.datakit/python-lib.version` |
| PHP | `admission.datakit/php-lib.version` |
| Node.js | `admission.datakit/nodejs-lib.version` |

非空版本值仅替换 `image` 的 tag，保留镜像仓库和名称。

要让 `default` 中带有 `app=java-demo` 的 Java 工作负载逐个启用，将上例规则的 `check_annotation` 改为 `true`，再在目标 Deployment 的 Pod 模板上指定版本。

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/java-lib.version: "v1.60.4-ext"
```

### 与 Beacon、OTel 的关系 {#ddtrace-probe-selection}

同一 Pod 最多注入一种链路探针，依次检查 Beacon → OTel → DDTrace。当前探针没有符合条件的规则时，才检查下一种。要在同时匹配多种探针的应用上使用 DDTrace，请缩小所有会选中它的 Beacon 和 OTel 规则。也可以在 Pod 模板上按需设置 `admission.datakit/beacon.enabled: "false"` 和 `admission.datakit/otel.enabled: "false"`。

同一种探针有多条规则时，Operator 按配置顺序使用第一条满足选择条件和 Annotation 要求的规则。

## Deployment 示例 {#anno-demo}

这个 Deployment 匹配前面的 Java 规则。应用前，将 `example/java-demo:1.0.0` 换成自己的 Java 应用镜像。

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: java-demo
  namespace: default
spec:
  replicas: 1
  selector:
    matchLabels:
      app: java-demo
  template:
    metadata:
      labels:
        app: java-demo
    spec:
      containers:
        - name: app
          image: example/java-demo:1.0.0
```

要单独关闭此工作负载的 DDTrace 注入，在 Pod 模板中添加以下 Annotation。

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/ddtrace.enabled: "false"
```

## 验证与排查 {#ddtrace-verify}

如果直接改了 ConfigMap，先重启 Operator。重新创建业务 Pod 后，查看每个新 Pod 的 init 容器。

```shell
kubectl -n default get pods -l app=java-demo \
  -o custom-columns='POD:.metadata.name,INIT:.spec.initContainers[*].name'
```

`datakit-lib-init` 出现在 `INIT` 列中，说明探针已注入。向应用发起一次请求，然后在 APM 的链路列表中按服务名 `java-demo` 筛选。

未注入或 init 容器失败时，见[通用排查](datakit-operator.md#debug)。

- init Container 成功但没有 Trace：检查业务进程是否保留注入的启动环境，以及 `DD_AGENT_HOST`、`DD_TRACE_AGENT_PORT` 是否可达。
- PHP 启动失败：确认业务镜像使用 glibc 还是 musl，并设置正确的 `php_loader_flavor`。

:material-bullhorn-outline: DDTrace 是由 Datadog 发起并开源的链路追踪项目，相关著作权归 Datadog 及其他贡献者所有。<<<custom_key.brand_name>>>支持 DDTrace 的数据上报，具体使用遵循相应项目的开源许可证。
