# DataKit Operator 注入 logfwd

logfwd 适合由 Sidecar 转发业务容器写到文件的日志。Operator 注入 `datakit-logfwd`，Sidecar 从共享目录读取文件并发往 DataKit 的 `logfwdserver`。要由节点上的 DataKit 直接采集，请用[日志配置注入](operator-logging.md)。

推荐用 Operator 规则选择哪些 Pod 需要 Sidecar，并用 `ClusterLoggingConfig` 指定采集哪些文件。以下动态配置示例适用于 Operator v1.7.2 及以上版本。

```mermaid
sequenceDiagram
    participant App as 业务容器
    participant Sidecar as logfwd Sidecar
    participant Operator as DataKit Operator
    participant CRD as ClusterLoggingConfig
    participant DataKit as DataKit logfwdserver

    Operator->>Sidecar: 创建 Pod 时注入
    Operator->>CRD: 监听并缓存配置
    Sidecar->>Operator: 定期获取匹配配置
    Sidecar->>App: 读取共享目录中的日志
    Sidecar->>DataKit: 上报日志
```

## 前置条件 {#prerequisites}

- [安装 DataKit Operator](datakit-operator.md#install)，在 DataKit 上开启 `logfwdserver`。
- DataKit Service 已开放 `9533`，应用 Pod 能访问 DataKit。
- 使用动态配置时，集群中已安装 `logging.datakits.io/v1alpha1 ClusterLoggingConfig` CRD，Operator ServiceAccount 具有 `get`、`list`、`watch` 权限。

旧部署可参见 [v1.6.x 及更早版本的 logfwd 用法](operator-v1.6.0-logfwd.md)。

## Operator 配置 {#datakit-operator-inject-logfwd-instructions}

在 Operator 的 `admission_inject_v2.logfwds` 中配置规则。默认规则选择 `default` 命名空间。若只想接入其中部分应用，请直接为默认规则增加标签条件。下面的示例选择 `middleware` 命名空间中已有 `app=logging` 标签的 Pod，并共享 `/var/log/app`。接入其他应用时，改规则中的命名空间、标签和日志目录即可。

```json
{
    "admission_inject_v2": {
        "logfwds": [
            {
                "name": "logfwd-app",
                "namespace_selectors": ["^middleware$"],
                "label_selectors": ["app=logging"],
                "check_annotation": false,
                "image": "{{.LogfwdImage}}",
                "envs": {
                    "LOGFWD_DATAKIT_HOST": "datakit-service.datakit.svc",
                    "LOGFWD_DATAKIT_PORT": "9533",
                    "LOGFWD_DATAKIT_OPERATOR_ENDPOINT": "datakit-operator.datakit.svc:443",
                    "LOGFWD_GLOBAL_SERVICE": "{fieldRef:metadata.labels['app']}",
                    "LOGFWD_POD_NAME": "{fieldRef:metadata.name}",
                    "LOGFWD_POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "LOGFWD_POD_IP": "{fieldRef:status.podIP}"
                },
                "log_configs": "",
                "log_volume_paths": ["/var/log/app"]
            }
        ]
    }
}
```

| 字段 | 说明 |
| --- | --- |
| `name` | 规则名称，用于日志定位，建议配置 |
| `namespace_selectors` | Namespace 正则数组 |
| `label_selectors` | Pod Label Selector 数组 |
| `check_annotation` | 旧版兼容开关；设为 `true` 时还要求 `admission.datakit/logfwd.instances` |
| `image` | logfwd Sidecar 镜像 |
| `envs` | Sidecar 环境变量 |
| `log_configs` | 可选的静态日志配置 JSON 字符串 |
| `log_volume_paths` | 需要在业务容器和 Sidecar 间共享的日志目录 |
| `resources` | Sidecar 资源配置；缺失或非法时使用默认值 |

Operator 先按配置顺序选第一条匹配命名空间和标签条件的规则。`check_annotation: false` 时自动注入，无需改业务 YAML。设为 `true` 时，该规则还要求 Pod 模板有 `admission.datakit/logfwd.instances`；缺少时跳过注入。要对单个工作负载关闭 logfwd，在 Pod 模板中设置 `admission.datakit/logfwd.enabled: "false"`。

### 环境变量 {#envs}

| 环境变量 | 说明 |
| --- | --- |
| `LOGFWD_DATAKIT_HOST` | 业务 Pod 可访问的 DataKit 主机名或 IP，示例使用 Service DNS |
| `LOGFWD_DATAKIT_PORT` | DataKit `logfwdserver` 端口，默认 `9533` |
| `LOGFWD_DATAKIT_OPERATOR_ENDPOINT` | Operator 地址，用于动态获取 CRD 配置；省略协议时自动使用 `https://` |
| `LOGFWD_GLOBAL_SOURCE` | 覆盖所有日志配置的 `source` |
| `LOGFWD_GLOBAL_SERVICE` | 单条配置没有 `service` 时使用的全局值 |
| `LOGFWD_GLOBAL_STORAGE_INDEX` | 覆盖所有日志配置的 `storage_index` |
| `LOGFWD_GLOBAL_FROM_BEGINNING_THRESHOLD_SIZE` | 全局文件首部采集阈值，单位为字节 |
| `LOGFWD_POD_NAME` | 写入 `pod_name` 标签 |
| `LOGFWD_POD_NAMESPACE` | 写入 `namespace` 标签 |
| `LOGFWD_POD_IP` | 写入 `pod_ip` 标签 |

### 配置来源 {#log-configs}

根据日志任务的维护位置选择配置来源。

- **集中管理（推荐）**。在[下面的 `ClusterLoggingConfig`](operator-logfwd.md#crd-config) 中配置文件路径和来源。保留 `LOGFWD_DATAKIT_OPERATOR_ENDPOINT`，将 `log_configs` 留空。Sidecar 每 60 秒拉取配置。
- **固定任务**。在 Operator 规则的 `log_configs` 中填写 JSON 数组字符串。只用静态配置时，省略动态配置地址。
- **兼容旧部署**。已有的 `admission.datakit/logfwd.instances` 可继续在 Pod 模板中提供任务。若同时设置了非空 `log_configs`，静态任务使用 `log_configs`。

静态 `log_configs` 示例：

```json
{
    "log_configs": "[{\"type\":\"file\",\"path\":\"/var/log/app/*.log\",\"source\":\"app\",\"service\":\"checkout\"}]"
}
```

### 日志目录 {#volume-paths}

`log_volume_paths` 指定 Sidecar 需要读取的目录，例如：

```json
{
    "log_volume_paths": ["/var/log/app", "/data/log"]
}
```

- 如果业务容器已在该路径挂载 EmptyDir，Operator 会将同一个卷只读挂载到 Sidecar。
- 如果没有对应挂载，Operator 会创建 EmptyDir，并挂载到所有普通业务容器和 Sidecar。
- 如果同一路径使用的不是 EmptyDir，Operator 会记录冲突并跳过该路径。
- 避免同时配置父目录和子目录，以免产生挂载冲突。

CRD 更新已有共享目录中的采集任务后，Sidecar 会自动拉取。若新任务要读取另一个目录，先把该目录加入 `log_volume_paths`，让新 Pod 中的 Sidecar 也能读到它。

## ClusterLoggingConfig {#crd-config}

将下面的资源保存为 `app-logs.yaml`，执行 `kubectl apply -f app-logs.yaml`。Operator 规则决定是否注入 Sidecar，这个资源决定 Sidecar 读取哪些文件。例子使用相同的命名空间和标签选择目标 Pod。

```yaml
apiVersion: logging.datakits.io/v1alpha1
kind: ClusterLoggingConfig
metadata:
  name: app-logs
spec:
  selector:
    namespaceRegex: "^middleware$"
    podLabelSelector: "app=logging"
  podTargetLabels:
    - app
  configs:
    - type: file
      source: app
      service: checkout
      path: /var/log/app/*.log
```

Operator 仓库不负责安装该 CRD。完整字段和 CRD 安装方式参见 [Kubernetes 容器日志 CRD 配置](../integrations/container-log-for-k8s-crd.md)。

### 日志写入类别 {#output-categories}

从 Operator v1.10.1 起，可通过 `spec.configs[].output_categories` 指定 logfwd 的日志写入类别。启用前需应用新版 CRD，并将 logfwd Sidecar 和接收端 DataKit 升级到 `2.20.0`。使用自定义注入规则时，更新规则中的 logfwd 镜像后重建业务 Pod。

- 省略该字段或设为 `["logging"]` 时，只写入普通日志。
- 设为 `["security_logging"]` 时，只写入安全日志。
- 设为 `["logging", "security_logging"]` 时，同时写入两类日志。
- 显式空数组 `[]` 会被新版 CRD 拒绝。

## Deployment 示例 {#inject-logfwd-example}

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: logging-demo
  namespace: middleware
spec:
  replicas: 1
  selector:
    matchLabels:
      app: logging
  template:
    metadata:
      labels:
        app: logging
    spec:
      containers:
        - name: app
          image: busybox:1.36
          command: ["sh", "-c"]
          args:
            - mkdir -p /var/log/app; while true; do date -u '+%Y-%m-%dT%H:%M:%SZ sample log' >> /var/log/app/app.log; sleep 5; done
```

先创建示例使用的 `middleware` 命名空间。直接修改 Operator ConfigMap 后重启 Operator，再创建或重建业务 Pod。示例每 5 秒向 `/var/log/app/app.log` 写一条日志。

```shell
kubectl -n middleware get pods -l app=logging -o custom-columns='POD:.metadata.name,CONTAINERS:.spec.containers[*].name'
kubectl -n middleware exec deployment/logging-demo -c app -- tail -n 1 /var/log/app/app.log
kubectl -n middleware logs deployment/logging-demo -c datakit-logfwd
```

确认新 Pod 有 `datakit-logfwd` 容器、应用文件中有 `sample log`，然后在日志页面按 `source=app` 查询该记录。没有数据时，检查 Sidecar 能否连接 DataKit 的 `9533` 端口，以及 `ClusterLoggingConfig` 是否匹配目标 Pod。
