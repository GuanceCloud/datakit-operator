# v1.6.x 及以前的 logfwd 用法

本页面向仍用旧版 `instances` Annotation 的部署。维护当前版本时请参见 [logfwd 接入](operator-logfwd.md)。

先开启 DataKit 的 `logfwdserver`，确认 Pod 能访问 `datakit_addr` 的 `9533` 端口。业务方在 Deployment 的 `spec.template.metadata.annotations` 中设置 `admission.datakit/logfwd.instances`，用同一个 Annotation 启用 Sidecar 并传入采集任务。其值为以下 JSON 数组字符串。

```json
[
    {
        "datakit_addr": "datakit-service.datakit.svc:9533",
        "loggings": [
            {
                "logfiles": ["/var/log/app/*.log"],
                "ignore": [],
                "source": "app",
                "service": "checkout",
                "pipeline": "app.p",
                "character_encoding": "",
                "multiline_match": "^\\d{4}-\\d{2}-\\d{2}",
                "tags": {
                    "env": "production"
                }
            }
        ]
    }
]
```

常用字段：

| 字段 | 说明 |
| --- | --- |
| `datakit_addr` | DataKit `logfwdserver` 地址 |
| `logfiles` | 文件绝对路径数组，支持 glob |
| `ignore` | 需要排除的文件路径数组，支持 glob |
| `source` | 日志来源 |
| `service` | 服务名；为空时使用 `source` |
| `pipeline` | DataKit 端的 Pipeline 文件名 |
| `character_encoding` | 字符编码；通常留空自动检测 |
| `multiline_match` | 多行首行正则；JSON 中的反斜线需要转义 |
| `tags` | 附加到日志的标签 |

## Deployment 示例 {#datakit-operator-inject-logfwd-example}

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: logging-demo
spec:
  replicas: 1
  selector:
    matchLabels:
      app: logging-demo
  template:
    metadata:
      labels:
        app: logging-demo
      annotations:
        admission.datakit/logfwd.instances: '[{"datakit_addr":"datakit-service.datakit.svc:9533","loggings":[{"logfiles":["/var/log/app/*.log"],"source":"app"}]}]'
    spec:
      containers:
        - name: app
          image: busybox:1.36
          command: ["sh", "-c"]
          args:
            - mkdir -p /var/log/app; while true; do date >> /var/log/app/app.log; sleep 1; done
```

创建后执行：

```shell
kubectl get pod -l app=logging-demo -o jsonpath='{.items[0].spec.containers[*].name}'
```

容器列表中应有 `datakit-logfwd`。到日志页面按 `source=app` 查询示例写入的记录。修改 Annotation 后，重建 Pod 使配置生效。
