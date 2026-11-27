# DataKit Operator 注入日志采集配置

要由节点上的 DataKit 直接采集日志，可让 Operator 为新建 Pod 写入 `datakit/logs` Annotation。文件日志会按规则挂载目录；标准输出日志只需 Annotation。

先[安装 Operator](datakit-operator.md#install)，并确认 DataKit 已启用[容器日志采集](../integrations/container-log.md)。要通过 Sidecar 转发文件日志，请使用 [logfwd](operator-logfwd.md)。

## Operator 配置 {#logging-config}

在 Operator 的 `admission_mutate.loggings` 中配置规则，命名空间和标签都要匹配。下面的规则复用 `middleware` 命名空间中 Pod 已有的 `app=direct-logs` 标签。业务 YAML 无需添加标签或 Annotation。

```json
{
    "admission_mutate": {
        "loggings": [
            {
                "namespace_selectors": ["^middleware$"],
                "label_selectors": ["app=direct-logs"],
                "config": "[{\"disable\":false,\"type\":\"file\",\"path\":\"/var/log/app/*.log\",\"source\":\"logging-demo\"}]"
            }
        ]
    }
}
```

| 字段 | 说明 |
| --- | --- |
| `namespace_selectors` | Namespace 正则数组，必须至少配置一个可匹配项 |
| `label_selectors` | Pod Label Selector 数组，必须至少配置一个可匹配项 |
| `config` | 写入 `datakit/logs` 的 JSON 数组字符串 |

同一数组中任一项匹配即可。多条规则匹配时，使用配置顺序中的第一条。

`config` 是写入 Pod 的 JSON 数组字符串。示例采集 `/var/log/app/*.log`，日志来源为 `logging-demo`。

## 注入结果 {#logging-injection-result}

对于匹配上例的 Pod，Operator 会添加：

```yaml
metadata:
  annotations:
    datakit/logs: '[{"disable":false,"type":"file","path":"/var/log/app/*.log","source":"logging-demo"}]'
spec:
  containers:
    - name: app
      volumeMounts:
        - name: datakit-logs-volume-0
          mountPath: /var/log/app
  volumes:
    - name: datakit-logs-volume-0
      emptyDir: {}
```

Operator 在普通业务容器中复用或创建 `emptyDir` 挂载。若 Pod 已有 `datakit/logs`，则保留已有配置和挂载。

## Deployment 示例 {#logging-example}

在 `middleware` 命名空间运行以下 Deployment。容器每 5 秒写入 `/var/log/app/app.log`，Operator 按上面的规则添加采集配置和挂载。

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: direct-logs
  namespace: middleware
spec:
  replicas: 1
  selector:
    matchLabels:
      app: direct-logs
  template:
    metadata:
      labels:
        app: direct-logs
    spec:
      containers:
        - name: app
          image: busybox:1.36
          command: ["sh", "-c"]
          args:
            - mkdir -p /var/log/app; while true; do date -u '+%Y-%m-%dT%H:%M:%SZ sample log' >> /var/log/app/app.log; sleep 5; done
```

直接修改 Operator ConfigMap 后，重启 Operator，再创建或重建目标 Pod。检查新 Pod 的 Annotation 和应用实际写入的文件。

```shell
kubectl -n middleware get pod -l app=direct-logs -o yaml
kubectl -n middleware exec deployment/direct-logs -c app -- tail -n 1 /var/log/app/app.log
```

新 Pod 中应有 `datakit/logs` 和 `/var/log/app` 挂载。到日志页面按 `source=logging-demo` 查询，应能看到文件中的 `sample log`。
