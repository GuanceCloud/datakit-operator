# 旧版 Profiler 注入

???+ warning "Profiler 注入仅用于兼容旧版部署"
    新接入请使用 [Flameshot](operator-flameshot.md)。Flameshot 支持按进程配置采集时长，也可以定时采集，或在 CPU、内存达到阈值时触发采集。

旧版 `datakit-profiler` Sidecar 使用 async-profiler 对 Java 应用采样，使用 py-spy 对 Python 应用采样。

## 前置条件 {#async-profiler-prerequisites}

- DataKit 已开启 Profile 采集器。
- Pod 安全策略允许 Sidecar 增加 `SYS_PTRACE` 和 `SYS_ADMIN` capability。

## Operator 配置 {#annotation-injection}

在 Operator 的 `admission_inject_v2.profilers` 中按语言配置规则。示例使用 `check_annotation: false`，只要 Pod 位于 `production` 且已有 `app=movies-java` 标签，就会自动注入 Java Profiler。请把选择条件改成业务已有的命名空间和标签。

```json
{
    "admission_inject_v2": {
        "profilers": [
            {
                "name": "legacy-java-profiler",
                "language": "java",
                "namespace_selectors": [
                    "^production$"
                ],
                "label_selectors": [
                    "app=movies-java"
                ],
                "check_annotation": false,
                "image": "{{.K8sProfilersAsyncProfileImage}}",
                "envs": {
                    "DK_AGENT_HOST": "datakit-service.datakit.svc.cluster.local",
                    "DK_AGENT_PORT": "9529",
                    "DK_PROFILE_DURATION": "240",
                    "DK_PROFILE_SCHEDULE": "0 * * * *"
                }
            }
        ]
    }
}
```

要让业务方逐个启用，将规则设为 `check_annotation: true`。在选择条件匹配的 Deployment 的 `spec.template.metadata.annotations` 中设置 `admission.datakit/java-profiler.version` 或 `admission.datakit/python-profiler.version`，值为对应镜像的 tag。要单独停用，设置 `admission.datakit/profiler.enabled: "false"`。

匹配后，Operator 会添加 `datakit-profiler` Sidecar、共享进程命名空间以及工作目录、`/tmp` 和 `/etc/localtime` 挂载，并将 Pod `restartPolicy` 设置为 `Always`。上线前应确认这些变更符合 Pod 安全策略。

## Java (async-profiler) {#async-profiler-example}

节点允许 `perf_events`，通常要求 `kernel.perf_event_paranoid` 不大于 `2`。

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: movies-java
  namespace: production
spec:
  replicas: 1
  selector:
    matchLabels:
      app: movies-java
  template:
    metadata:
      labels:
        app: movies-java
    spec:
      containers:
        - name: app
          image: example/movies-java:1.2.3
          securityContext:
            seccompProfile:
              type: Unconfined
```

## Python (py-spy) {#pyspy-example}

py-spy 只支持 CPython。复制上面的规则，修改 `name`，将 `language` 设为 `python`、`image` 设为 `{{.K8sProfilersPySpyImage}}`，选择条件改为 Python 工作负载已有的标签，例如 `app=movies-python`。

## 验证注入 {#profiler-verify}

直接修改 ConfigMap 后，重启 Operator 并重建目标 Pod。检查新 Pod 中是否有 `datakit-profiler` 容器。

```shell
kubectl get pods -n production -l 'app in (movies-java,movies-python)' -o custom-columns='POD:.metadata.name,CONTAINERS:.spec.containers[*].name'
```

没有采样数据时，先查 Sidecar 日志、capability 和 DataKit Profile 接收地址。Java 还需检查节点的 `perf_events` 设置，Python 需确认目标进程使用 CPython。
