# DataKit Operator

---

:material-kubernetes:

---

DataKit Operator 通过 Kubernetes Admission Webhook 为新建 Pod 注入链路追踪、日志采集和性能分析组件，并提供集群内 Pod 查询和 DataKit 中心选举协调接口。

## 概述 {#overview}

注入发生在 Pod `CREATE` 阶段，不会修改已经运行的 Pod。修改 Operator 配置、注入镜像或工作负载注解后，需要重新创建 Pod 才能生效。

Admission 采用 fail-open：注入失败时 Operator 会记录日志，但不会阻止业务 Pod 创建。部署清单中的 webhook 同时使用 `failurePolicy: Ignore`。

### 功能与文档 {#supported-operator}

| 功能 | 说明 |
| --- | --- |
| [Beacon 自动注入](operator-beacon.md) | 支持 Java、Node.js 和 Python |
| [OpenTelemetry 自动注入](operator-otel.md) | 支持 Java、Node.js 和 Python |
| [DDTrace 自动注入](operator-ddtrace.md) | 支持 Java、Node.js、Python 和 PHP |
| [logfwd 注入](operator-logfwd.md) | 由 Pod 内的 Sidecar 将业务文件日志转发到 DataKit |
| [Flameshot 注入](operator-flameshot.md) | 定时或按 CPU、内存阈值为 Java、Python 和 Go 进程采样 |
| [旧版 Profiler 注入](operator-profiler.md) | 使用 async-profiler 采样 Java 应用，使用 py-spy 采样 CPython 应用 |
| [日志配置注入](operator-logging.md) | 由节点上的 DataKit 直接采集，Operator 写入 `datakit/logs` 并挂载文件日志目录 |
| [Cluster API](datakit-operator.md#cluster-api) | 代理查询集群内 Pod 数据，降低 DataKit 直接访问 API Server 的压力 |
| [中心选举协调](datakit-operator.md#central-election) | 使用 Kubernetes Lease 为集群内 DataKit 裁决 Collection Leader |

## 先决条件 {#prerequisites}

- Kubernetes 需支持 `admissionregistration.k8s.io/v1`，推荐使用 Kubernetes v1.24 及以上版本。
- 集群需启用 `MutatingAdmissionWebhook` Admission Controller。
- 集群节点需能够拉取配置中的镜像；离线环境应提前将镜像同步到私有仓库。

## 安装 {#install}

<!-- markdownlint-disable MD046 -->
=== "Deployment"

    如果集群里还没有 `datakit` 命名空间，先执行 `kubectl create namespace datakit`。然后下载并应用[*datakit-operator.yaml*](https://static.<<<custom_key.brand_main_domain>>>/datakit-operator/datakit-operator.yaml){:target="_blank"}。

    ```shell
    wget https://static.<<<custom_key.brand_main_domain>>>/datakit-operator/datakit-operator.yaml
    kubectl apply -f datakit-operator.yaml
    ```

=== "Helm"

    Helm 版本需为 3.0 或以上。

    ```shell
    helm install datakit-operator datakit-operator \
        <<<% if custom_key.brand_key == 'guance' -%>>>
        --repo https://pubrepo.<<<custom_key.brand_main_domain>>>/chartrepo/datakit-operator \
        <<<% else -%>>>
        --repo https://pubrepo.<<<custom_key.brand_main_domain>>>/chartrepo/truewatch \
        <<<% endif -%>>>
        -n datakit --create-namespace
    ```

    ??? note "使用 Helm 升级"

        升级前，先导出自定义值。

        ```shell
        helm -n datakit get values datakit-operator -o yaml > values.yaml
        ```

        如需跟随新 Chart 的镜像版本，请移除旧的 `image.tag`。自定义 `configmap.jsonconfig` 会覆盖新 Chart 的默认规则。`helm get values` 默认只导出自定义值。若依赖旧 Chart 默认的 DDTrace Java 规则，请在升级前备份正在使用的 `jsonconfig`，并将该规则带入新配置。

        ```shell
        helm upgrade datakit-operator datakit-operator --reset-values \
            <<<% if custom_key.brand_key == 'guance' -%>>>
            --repo https://pubrepo.<<<custom_key.brand_main_domain>>>/chartrepo/datakit-operator \
            <<<% else -%>>>
            --repo https://pubrepo.<<<custom_key.brand_main_domain>>>/chartrepo/truewatch \
            <<<% endif -%>>>
            -n datakit \
            -f values.yaml
        ```

    ??? note "使用 Helm 卸载"

        ```shell
        helm uninstall datakit-operator -n datakit
        ```

???+ attention

    - Operator 程序与部署清单需要配套使用。升级 Operator 时，应同时更新 YAML 或 Helm Chart；仅启用中心选举时，也可按[增量升级说明](#central-election-upgrade)补充权限。
    - 出现 `InvalidImageName` 或镜像拉取失败时，请检查镜像地址、仓库权限和节点网络。
<!-- markdownlint-enable MD046 -->

### 验证安装 {#verify-install}

等待 Operator 就绪，再用默认 Java Beacon 规则验证注入。下面的服务端 dry-run 会经过集群的 Webhook，集群不会保存 Pod 或拉取镜像。

```shell
kubectl -n datakit rollout status deployment/datakit-operator --timeout=2m
kubectl -n default run datakit-injection-check \
  --image=eclipse-temurin:17-jre \
  --annotations='admission.datakit/beacon-java-lib.version=1.3.4' \
  --dry-run=server -o jsonpath='{.spec.initContainers[*].name}{"\n"}'
```

输出包含 `datakit-beacon-lib-init` 表示 Webhook 已为这次请求注入 Beacon。如果自定义过规则，请按实际规则调整命名空间、标签和 Annotation。预期的 init 容器未出现时，见[注入排查](datakit-operator.md#debug)。

### 配置说明 {#jsonconfig}

先查看集群中已配置的规则。接入新功能时，把对应指南中的规则加到现有配置里，保留其他功能的配置。

```shell
kubectl -n datakit get configmap datakit-operator-config -o jsonpath='{.data.jsonconfig}{"\n"}'
```

使用单文件 YAML 部署时，编辑 `datakit-operator-config` ConfigMap 的 `data.jsonconfig`。使用 Helm 时，编辑 values 中的 `configmap.jsonconfig` 并执行 Helm 升级。直接修改 ConfigMap 后，重启 Operator，再重建需要应用新规则的业务 Pod。

从 v1.7.0 起，注入规则位于 `admission_inject_v2`。发布模板包含[默认 Java Beacon 规则](operator-beacon.md#beacon-options)，`otels` 和 `ddtraces` 默认为空。

#### 升级已有配置 {#upgrade-rules}

升级前备份当前 `jsonconfig`。保留它即可沿用原规则。如果改用新版默认配置，请按工作负载检查以下几项。

- **Beacon**：原先靠 `admission.datakit/beacon-language=java` 标签接入的应用，可改用默认规则的版本注解，或在 Operator 中配置匹配已有标签的规则。
- **DDTrace 和 OTel**：继续使用时，将原规则带入新配置，并确保 Beacon 不会先选中这些应用。切换到 Beacon 时，先验证 DataKit 的 `opentelemetry` 采集器，再配置 Beacon 并重建 Pod。
- **logfwd 和 Flameshot**：默认规则用 `^default$` 精确匹配命名空间。要继续覆盖 `default-test` 等其他命名空间，请显式添加选择条件。Flameshot 还需要配置 `processes`。

旧版 `admission_inject` 配置仍然兼容。旧配置中有效的 `ddtrace`、`logfwd` 或 `profiler` 会分别覆盖对应的 v2 规则，升级时不要同时维护两套有效配置。

## 注入规则 {#datakit-operator-inject}

在 Operator YAML 中，`namespace_selectors` 匹配 Pod 所在的命名空间，`label_selectors` 匹配 Pod 已有的标签。对于支持 `check_annotation` 的功能，选中 Pod 后按下表决定是否还需 Annotation。

| Operator 规则 | 业务方需要做什么 |
| --- | --- |
| `check_annotation: false`（默认） | 沿用已有命名空间和标签，例如 `app=order-service`。匹配后自动注入，业务 YAML 无需改动。 |
| `check_annotation: true` | 在匹配的工作负载上，为 Pod 模板添加[该功能要求的 Annotation](datakit-operator.md#check-annotation-config)。 |

### Selector 配置 {#selectors-injection}

`namespace_selectors` 和 `label_selectors` 都是数组：

- 同一数组中的多个 selector 按“或”匹配。
- 两个数组同时配置时，namespace 和 label 两个维度都必须匹配。
- 注入规则至少配置一组 selector。只配置一组时，匹配该组即可。
- 日志配置注入（`admission_mutate.loggings`）需要同时配置两组 selector。

`namespace_selectors` 使用 Go 正则表达式。字符串 `"*"` 是匹配全部命名空间的简写；精确匹配建议使用 `^` 和 `$`。`label_selectors` 使用 Kubernetes Label Selector 语法，并为 `=`、`==` 和 `!=` 扩展了 glob 匹配。

下面的规则只匹配 `production` 命名空间中带有 `app=order-service` 标签的 Pod：

```json
{
    "namespace_selectors": ["^production$"],
    "label_selectors": ["app=order-service"]
}
```

链路探针按 Beacon → OpenTelemetry → DDTrace 的顺序选择。每种探针取第一条满足选择条件和 Annotation 要求的规则。Operator 不检测应用语言，请用选择条件区分不同语言的工作负载。

### Annotation 配置 {#annotation-injection}

Annotation 需要添加到 Pod，或 Deployment 等控制器的 `.spec.template.metadata.annotations` 中。

| Annotation | 作用 |
| --- | --- |
| `admission.datakit/enabled` | 控制 Operator 的全部 Pod 变更，优先级最高 |
| `admission.datakit/tracing.enabled` | 同时控制 Beacon、OTel 和 DDTrace。设为 `false` 时仍可注入 logfwd 等其他功能 |
| `admission.datakit/beacon.enabled` | 控制 Beacon 注入 |
| `admission.datakit/otel.enabled` | 控制 OTel 注入 |
| `admission.datakit/ddtrace.enabled` | 控制 DDTrace 注入 |
| `admission.datakit/logfwd.enabled` | 控制 logfwd 注入 |
| `admission.datakit/flameshot.enabled` | 控制 Flameshot 注入 |
| `admission.datakit/profiler.enabled` | 控制旧版 Profiler 注入 |

开关设为 `false` 会禁用对应功能。缺失或无法解析时按 `true` 处理。设为 `true` 的 Pod 仍须满足规则的选择条件和 Annotation 要求。

### `check_annotation` {#check-annotation-config}

| 功能 | `check_annotation: true` 时要求的 Annotation |
| --- | --- |
| Beacon | `admission.datakit/beacon-<language>-lib.version` |
| OTel | `admission.datakit/otel-<language>-lib.version` |
| DDTrace | `admission.datakit/<language>-lib.version` |
| Profiler | `admission.datakit/<language>-profiler.version` |
| logfwd | `admission.datakit/logfwd.instances` |

非空版本值替换规则 `image` 的 tag，保留镜像仓库和名称。logfwd 的 Annotation 提供的是采集配置。

### 镜像拉取策略 {#image-pull-policy}

在 `admission_inject_v2` 的注入规则中，`image_pull_policy` 与 `image` 同级，可选 `Always`（默认）、`IfNotPresent` 或 `Never`。

例如，将 `admission_inject_v2.beacons` 中对应的规则配置为：

```json
{
    "name": "beacon-java",
    "language": "java",
    "namespace_selectors": ["^default$"],
    "label_selectors": ["app=order-service"],
    "image": "{{.BeaconJavaImage}}",
    "image_pull_policy": "IfNotPresent"
}
```

`IfNotPresent` 在节点已有镜像时复用本地镜像；`Never` 要求节点预先拥有镜像。建议使用固定版本，避免同名可变标签继续使用缓存中的旧镜像。该配置仅控制新注入的容器，Helm 的 `image.pullPolicy` 仍只控制 Operator 自身的镜像。

修改配置后重启 Operator，再重建业务 Pod。已有容器的策略不会被改写。废弃的 `admission_inject` 保持默认 `Always`；使用新配置时，需要移除会覆盖对应 v2 规则的有效旧配置。

## 环境变量值引用 {#downwardapi}

注入规则的 `envs` 支持字面量，也支持将占位符转换为 Kubernetes 原生的 `fieldRef`、`resourceFieldRef` 和 `secretKeyRef`。

| 格式 | 说明 |
| --- | --- |
| `{fieldRef:metadata.name}` | Pod 名称 |
| `{fieldRef:metadata.namespace}` | Pod 命名空间 |
| `{fieldRef:metadata.uid}` | Pod UID |
| `{fieldRef:metadata.annotations['<KEY>']}` | 指定 Pod Annotation |
| `{fieldRef:metadata.labels['<KEY>']}` | 指定 Pod Label |
| `{fieldRef:spec.serviceAccountName}` | ServiceAccount 名称 |
| `{fieldRef:spec.nodeName}` | 节点名称 |
| `{fieldRef:status.hostIP}` | 节点主 IP |
| `{fieldRef:status.hostIPs}` | 节点双栈 IP |
| `{fieldRef:status.podIP}` | Pod 主 IP |
| `{resourceFieldRef:limits.cpu}` | 第一个业务容器的 CPU limit，单位为 CPU 核的 1/1000 |
| `{resourceFieldRef:limits.memory}` | 第一个业务容器的内存 limit，单位为 MiB |
| `{resourceFieldRef:requests.cpu}` | 第一个业务容器的 CPU request，单位为 CPU 核的 1/1000 |
| `{resourceFieldRef:requests.memory}` | 第一个业务容器的内存 request，单位为 MiB |
| `{secretKeyRef:<SECRET_NAME>.<KEY>}` | Pod 所在命名空间中的 Secret key |

环境变量保持配置顺序，后面的值可以通过 Kubernetes `$(VAR)` 语法引用前面定义的变量：

```json
{
    "envs": {
        "POD_NAME": "{fieldRef:metadata.name}",
        "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
        "RESOURCE_TAGS": "pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE)"
    }
}
```

无法识别的占位符会作为普通字符串注入。`resourceFieldRef` 只引用第一个业务容器；如果该容器没有声明对应的 request 或 limit，该环境变量不会注入。

### `{secretKeyRef:*}` {#secretkeyref}

Secret 引用格式如下：

```text
{secretKeyRef:<secret-name>.<key>}
```

例如：

```json
{
    "envs": {
        "ACCESS_KEY_ID": "{secretKeyRef:flameshot-oss.access_key_id}",
        "ACCESS_KEY_SECRET": "{secretKeyRef:flameshot-oss.access_key_secret}"
    }
}
```

Operator 不会读取 Secret，Kubernetes 会在容器启动时解析引用。Secret 必须和业务 Pod 位于同一个命名空间。Secret 或 key 不存在时，Pod 会进入 `CreateContainerConfigError`。由于 `.` 用作 Secret 名称与 key 的分隔符，此格式中的 Secret 名称不能包含 `.`。

## Cluster API {#cluster-api}

DataKit Operator [:octicons-tag-24: v1.8.1](operator-changelog.md#cl-1.8.1) 及以后版本提供 Cluster API。该接口使用 Operator 的 Pod informer 缓存代理查询 Pod 数据，减少各 DataKit 实例直接访问 API Server 的压力。

Cluster API 默认开启。Operator 启动时会检查 ServiceAccount 的 Pod 读取权限；权限不足时相关路由不会注册，Pod 缓存同步完成前或同步失败时接口返回 `503`，但其他功能可以继续运行。所需最小权限如下：

```yaml
- apiGroups: [""]
  resources: ["pods"]
  verbs: ["get", "list", "watch"]
```

接口复用 Operator Service，默认地址为 `https://datakit-operator.datakit.svc:443`：

| 接口 | 说明 |
| --- | --- |
| `/v1/cluster/api/v1/pods` | 查询所有 Pod |
| `/v1/cluster/api/v1/namespaces/{namespace}/pods` | 查询指定命名空间中的 Pod |
| `/v1/cluster/api/v1/namespaces/{namespace}/pods/{name}` | 查询指定 Pod |

从 [:octicons-tag-24: v1.8.9](operator-changelog.md#cl-1.8.9) 开始，可以使用 `view=ebpf-v1` 获取面向 eBPF 的精简 Pod 结构：

```shell
curl -k "https://datakit-operator.datakit.svc:443/v1/cluster/api/v1/pods?view=ebpf-v1"
```

## DataKit 中心选举 {#central-election}

从 DataKit Operator v1.9.1 开始，可以替代 DataWay/Kodo 为 DataKit 提供中心选举。该功能只替代选举服务，采集数据仍通过 DataWay 上传。

该功能仅适用于 Kubernetes 环境，DataKit Operator 必须与 DataKit 部署在同一个 Kubernetes 集群中。

使用前需要注意：

1. **版本配套**：DataKit Operator 需要 v1.9.1 及以上版本，DataKit 需要 2.12.0 及以上版本，并手动配置环境变量。
1. **Lease 与 RBAC 权限**：DataKit Operator 使用 Kubernetes Lease 保存选举状态，需要相应的读写权限。Lease 是 Kubernetes 原生资源，无需安装 CRD，也无需手动创建 Lease 对象，DataKit Operator 会按需创建。

### 开启方式 {#central-election-config}

先升级 DataKit Operator 并补齐权限，再为同组选举的所有 DataKit 统一配置以下环境变量，然后重启 DataKit：

```yaml
- name: ENV_ENABLE_ELECTION
  value: "true"
- name: ENV_ELECTION_OPERATOR_URL
  value: "https://datakit-operator.datakit.svc:443"
```

示例使用默认的 Service 和 namespace；自定义部署请相应调整地址。

DataKit 仅在启动时判断是否使用 DataKit Operator。未配置地址、版本不支持、权限不足或暂时不可用时，继续使用原有 DataWay/Kodo 选举。运行期间不会切换；修改配置或恢复 DataKit Operator 后，需要重启 DataKit 才会重新判断。

切换选举方式时，先确认 DataKit Operator 的选举功能可用，再停止同组选举的 DataKit，完成统一配置后再启动。启动后应从日志确认它们均使用同一选举服务，避免普通滚动更新时两种选举服务混用而重复采集。

### 已有部署补充权限 {#central-election-upgrade}

新版默认 YAML 和 Helm Chart 已包含 Lease 的 Role/RoleBinding。已有部署无需替换整份 YAML：升级 DataKit Operator 后，可单独补充以下 RBAC。保存为 `datakit-operator-election-rbac.yaml`；自定义 namespace 或 ServiceAccount 时，请调整 `metadata.namespace`、`subjects.namespace` 和 `subjects.name`。Lease 会创建在 DataKit Operator 所在的 Kubernetes namespace 中。

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: datakit-operator-election
  namespace: datakit
rules:
- apiGroups: ["coordination.k8s.io"]
  resources: ["leases"]
  verbs: ["get", "list", "watch", "create", "update", "patch"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: datakit-operator-election
  namespace: datakit
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: datakit-operator-election
subjects:
- kind: ServiceAccount
  name: datakit-operator
  namespace: datakit
```

```shell
kubectl apply -f datakit-operator-election-rbac.yaml
kubectl -n datakit rollout restart deployment/datakit-operator
kubectl -n datakit rollout status deployment/datakit-operator
```

补充权限后，按上文配置并重启 DataKit。缺少 Lease 对象不会报错；缺少 Lease 权限会使中心选举不可用，但不影响 DataKit Operator 的其他服务。

## FAQ {#faq}

### 如何禁用特定 Pod 的全部变更？ {#disable-inject}

在 Pod 模板中添加：

```yaml
admission.datakit/enabled: "false"
```

### 注入为什么没有生效？ {#debug}

按以下顺序检查：

1. Pod 是否为配置更新后重新创建的新 Pod。
1. Namespace 和 Label 是否匹配同一条规则。
1. 检查全局开关 `admission.datakit/enabled` 和对应功能开关是否为 `false`。排查 Beacon、OpenTelemetry 或 DDTrace 时，还要检查 `admission.datakit/tracing.enabled`。
1. `check_annotation: true` 时，是否存在正确的版本或配置 annotation。
1. Operator 日志中是否有 selector、镜像、环境变量或安全上下文冲突的 warning。

```shell
kubectl -n datakit logs deployment/datakit-operator --since=10m
```

如果 Pod 卡在 init 阶段，检查 init 容器的事件和日志。镜像拉取失败时，核对镜像地址、节点网络和仓库凭据。

### 在 AWS EKS 环境需要注意什么？ {#aws-eks}

EKS 控制平面需要能够访问 Operator webhook 的 `9543` 端口。注入不生效时，请检查集群安全组和网络策略是否允许该方向的流量。

:material-bullhorn-outline: DDTrace 是由 Datadog 发起并开源的链路追踪项目，相关著作权归 Datadog 及其他贡献者所有。<<<custom_key.brand_name>>>支持 DDTrace 的数据上报，具体使用遵循相应项目的开源许可证。
