# DataKit Operator 注入 Flameshot

DataKit Operator 从 [:octicons-tag-24: v1.7.0](operator-changelog.md#cl-1.7.0) 开始支持注入 Flameshot Sidecar。Flameshot 可以按计划或资源阈值采集 Java、Python 和 Go 应用的 Profiling 数据，用于替代旧版 Profiler 注入。

## 前置条件 {#flameshot-prerequisites}

- [安装 DataKit Operator](datakit-operator.md#install)，并在集群中部署 [DataKit](https://docs.<<<custom_key.brand_main_domain>>>/datakit/datakit-daemonset-deploy/){:target="_blank"}。
- DataKit 已开启 [Profile 采集器](https://docs.<<<custom_key.brand_main_domain>>>/datakit/datakit-daemonset-deploy/#using-k8-env){:target="_blank"}。
- 目标 Pod 的安全策略允许 Sidecar 增加 `SYS_PTRACE` capability。

## Operator 配置 {#flameshot-usage}

在 Operator 的 `admission_inject_v2.flameshots` 中设置两项：用 `namespace_selectors` 和 `label_selectors` 选择要注入的 Pod，用 `processes` 指定要采样的进程。发布模板只匹配 `default`，且预置规则的 `processes` 为空。要在该范围内启用采样，请编辑这条规则或将更具体的规则放在它前面。

```json
{
    "admission_inject_v2": {
        "flameshots": [
            {
                "name": "flameshot-java",
                "namespace_selectors": ["^production$"],
                "label_selectors": ["app=java-demo"],
                "image": "{{.FlameshotImage}}",
                "envs": {
                    "FLAMESHOT_DATAKIT_ADDR": "http://datakit-service.datakit:9529/profiling/v1/input",
                    "FLAMESHOT_PROFILING_PATH": "/flameshot-data",
                    "FLAMESHOT_HTTP_LOCAL_IP": "{fieldRef:status.podIP}",
                    "FLAMESHOT_HTTP_LOCAL_PORT": "8089"
                },
                "processes": "[{\"service\":\"java-demo\",\"language\":\"java\",\"command\":\"^java\\\\b.*app\\\\.jar$\",\"events\":\"cpu\",\"duration\":\"30s\",\"cpu_usage_percent\":80}]",
                "enable_prometheus_annotations": true
            }
        ]
    }
}
```

上例匹配 `production` 中已有 `app=java-demo` 标签的 Pod。两项选择条件都要匹配，业务 YAML 无需添加专用标签或版本 Annotation。

| 字段 | 说明 |
| --- | --- |
| `name` | 规则名称，用于日志定位，建议配置 |
| `namespace_selectors` | Namespace 正则数组 |
| `label_selectors` | Pod Label Selector 数组 |
| `image` | Flameshot Sidecar 镜像 |
| `envs` | Sidecar 环境变量 |
| `processes` | **必填**且不能为空；进程匹配和采集策略的 JSON 数组字符串 |
| `enable_prometheus_annotations` | 是否自动添加 Flameshot 指标采集 Annotation，默认 `false` |
| `resources` | Sidecar 资源配置；缺失或非法时使用默认值 |

`FLAMESHOT_PROFILING_PATH` 和有效的 `FLAMESHOT_HTTP_LOCAL_PORT` 是注入必需项。缺少其中任意一项，或 `processes` 为空时，Operator 会跳过注入并记录 warning。

Flameshot 使用首条匹配的规则。要单独排除某个工作负载，在其 Pod 模板中设置 `admission.datakit/flameshot.enabled: "false"`。

## 注入结果 {#flameshot-injection-result}

新 Pod 中会出现 `datakit-flameshot` Sidecar，并启用共享进程命名空间。Sidecar 使用 `SYS_PTRACE` 访问目标进程，通过共享的 `FLAMESHOT_PROFILING_PATH` 目录读取采样文件。Pod 的 `restartPolicy` 会设为 `Always`。

## 采集配置 {#envs}

上例在 Java 进程的 CPU 使用率达到 80% 时采样 30 秒，服务名为 `java-demo`。要按固定间隔采样，可在 `envs` 中设置 `FLAMESHOT_AUTO_PROFILING`，例如 `5m`。请按实际应用调整 `processes` 中的命令正则和服务名。

| 环境变量 | 说明 |
| --- | --- |
| `FLAMESHOT_DATAKIT_ADDR` | DataKit Profiling 接收地址 |
| `FLAMESHOT_MONITOR_INTERVAL` | 进程和资源监控间隔 |
| `FLAMESHOT_LOG_LEVEL` | Flameshot 日志级别 |
| `FLAMESHOT_PROFILING_PATH` | Profiling 临时文件共享目录，注入必需 |
| `FLAMESHOT_HTTP_LOCAL_IP` | Flameshot HTTP 监听 IP |
| `FLAMESHOT_HTTP_LOCAL_PORT` | Flameshot HTTP 和指标端口，注入必需 |
| `FLAMESHOT_SERVICE` | 覆盖所有进程规则中的 service |
| `FLAMESHOT_TAGS` | 全局 Profiling 标签 |
| `FLAMESHOT_POD_CPU_LIMIT` | Pod CPU limit，单位为 CPU 核的 1/1000 |
| `FLAMESHOT_POD_MEM_LIMIT` | Pod 内存 limit，单位为 MiB |

各语言的进程匹配、采样事件和阈值配置见 [Flameshot 文档](../integrations/flameshot.md)。

### Prometheus Annotation {#prom-anno}

要额外采集 Flameshot 自身的指标，在 DataKit 开启 KubernetesPrometheus 的 Pod Annotation 自动发现，并在 Operator 规则中设置 `enable_prometheus_annotations: true`。Operator 会为 Pod 添加以下 Annotation，Profiling 采样本身无需这些 Annotation。

```yaml
prometheus.io/scrape: "true"
prometheus.io/port: "8089"
prometheus.io/scheme: "http"
prometheus.io/path: "/metrics"
prometheus.io/param_measurement: "flameshot"
```

端口取自 `FLAMESHOT_HTTP_LOCAL_PORT`。如果 Pod 已存在任意 `prometheus.io/` 开头的 Annotation，Operator 会保留用户配置，不添加以上 Annotation。

## Deployment 示例 {#flameshot-example}

先准备 `production` 命名空间。示例假定应用以 `java -jar /app/app.jar` 启动。请将镜像和启动命令换成实际值，并同步调整 Operator 规则中的 `command` 正则。

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: java-demo
  namespace: production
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
          command: ["java", "-jar", "/app/app.jar"]
```

直接修改 Operator ConfigMap 后，重启 Operator，再创建或重建目标 Pod。检查 Sidecar 是否已注入。

```shell
kubectl -n production get pod -l app=java-demo -o jsonpath='{.items[0].spec.containers[*].name}'
kubectl -n production logs -l app=java-demo -c datakit-flameshot
```

容器列表中应有 `datakit-flameshot`。示例达到 CPU 阈值并完成采样后，在 <<<custom_key.brand_name>>> 的 Profiling 页面按服务 `java-demo` 查询。没有数据时，检查进程命令是否匹配、是否达到阈值，以及 Sidecar 能否访问 DataKit 接收地址。
