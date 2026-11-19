# DataKit Operator

---

:material-kubernetes:

---

DataKit Operator uses a Kubernetes Admission Webhook to inject tracing, log collection, and profiling components into newly created Pods. It also provides in-cluster Pod query and DataKit central election coordination APIs.

## Overview {#overview}

Injection occurs during the Pod `CREATE` phase and does not modify running Pods. After changing the Operator configuration, an injection image, or workload Annotations, recreate the Pod for the change to take effect.

Admission is fail-open: if injection fails, the Operator logs the error but does not block creation of the application Pod. The webhook in the deployment manifest also uses `failurePolicy: Ignore`.

### Features and Guides {#supported-operator}

| Feature | Description |
| --- | --- |
| [Beacon automatic injection](operator-beacon.md) | Java, Node.js, and Python |
| [OpenTelemetry automatic injection](operator-otel.md) | Java, Node.js, and Python |
| [DDTrace automatic injection](operator-ddtrace.md) | Java, Node.js, Python, and PHP |
| [logfwd injection](operator-logfwd.md) | Collects file logs not written to container standard output through a Sidecar |
| [Flameshot injection](operator-flameshot.md) | Dynamically collects application Profiling data |
| [Profiler injection](operator-asyncprofile.md) | Supports legacy injection methods such as async-profiler and [py-spy](operator-pyspy.md) |
| [Logging configuration injection](operator-logging.md) | Adds the `datakit/logs` Annotation and corresponding file volume mounts |
| [Cluster API](datakit-operator.md#cluster-api) | Proxies queries for Pod data in the cluster, reducing direct access to the API Server from DataKit |
| [Central election coordination](datakit-operator.md#central-election) | Uses Kubernetes Leases to select the Collection Leader among DataKit instances in the cluster |

## Prerequisites {#prerequisites}

- Kubernetes must support `admissionregistration.k8s.io/v1`; Kubernetes v1.24 or later is recommended.
- The `MutatingAdmissionWebhook` Admission Controller must be enabled in the cluster.
- Cluster nodes must be able to pull the configured images. In offline environments, synchronize the images to a private registry in advance.

## Installation {#install}

<!-- markdownlint-disable MD046 -->
=== "Deployment"

    Download [*datakit-operator.yaml*](https://static.<<<custom_key.brand_main_domain>>>/datakit-operator/datakit-operator.yaml){:target="_blank"} and install it:

    ```shell
    kubectl create namespace datakit
    wget https://static.<<<custom_key.brand_main_domain>>>/datakit-operator/datakit-operator.yaml
    kubectl apply -f datakit-operator.yaml
    kubectl get pod -n datakit
    ```

    After the Pod starts successfully, its status should be `Running`:

    ```text
    NAME                                READY   STATUS    RESTARTS   AGE
    datakit-operator-f948897fb-5w5nm    1/1     Running   0          15s
    ```

=== "Helm"

    Helm 3.0 or later is required.

    ```shell
    helm install datakit-operator datakit-operator \
        <<<% if custom_key.brand_key == 'guance' -%>>>
        --repo https://pubrepo.<<<custom_key.brand_main_domain>>>/chartrepo/datakit-operator \
        <<<% else -%>>>
        --repo https://pubrepo.<<<custom_key.brand_main_domain>>>/chartrepo/truewatch \
        <<<% endif -%>>>
        -n datakit --create-namespace
    ```

    Check the deployment status:

    ```shell
    helm -n datakit list
    ```

    Upgrade:

    Export your custom values.

    ```shell
    helm -n datakit get values datakit-operator -o yaml > values.yaml
    ```

    To use the image version from the new chart, remove any old pinned `image.tag`. A custom `configmap.jsonconfig` replaces the new chart’s default rules. By default, `helm get values` exports only user-supplied values. If you rely on the old chart’s default DDTrace Java rule, back up the active `jsonconfig` before upgrading and include that rule in the new configuration.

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

    Uninstall:

    ```shell
    helm uninstall datakit-operator -n datakit
    ```

???+ attention

    - The Operator binary and deployment manifest must be used together. When upgrading the Operator, update the YAML or Helm Chart at the same time. To enable only central election, you can also add permissions using the [incremental upgrade instructions](#central-election-upgrade).
    - If `InvalidImageName` occurs or an image cannot be pulled, check the image address, registry permissions, and node network.
<!-- markdownlint-enable MD046 -->

### Configuration {#jsonconfig}

The Operator uses JSON configuration. Deployment manifests generally store the configuration in a ConfigMap and load it through the `ENV_JSON_CONFIG` environment variable.

`admission_inject_v2` is used starting with v1.8.0:

```json
{
    "server_listen": "0.0.0.0:9543",
    "log_level": "info",
    "admission_inject_v2": {
        "beacons": [],
        "otels": [],
        "ddtraces": [],
        "logfwds": [],
        "flameshots": [],
        "profilers": []
    },
    "admission_mutate": {
        "loggings": []
    }
}
```

The preceding example shows the configuration structure. The shipped Java Beacon rule matches only Pods labeled `admission.datakit/beacon-language=java` in the `default` namespace. The default `otels` and `ddtraces` are empty.

The Operator does not detect container languages. Choose an agent from [Features and guides](datakit-operator.md#supported-operator).

Back up your existing `jsonconfig` before upgrading. To keep DDTrace, carry its `ddtraces` rules into the new configuration and disable Beacon for those workloads. To keep OTel, retain its existing rules as well. To switch to Beacon, enable and verify the DataKit `opentelemetry` input before adding the language label and recreating Pods.

The legacy `admission_inject` configuration remains supported. A valid `ddtrace`, `logfwd`, or `profiler` entry in the legacy configuration overrides the corresponding v2 rules. Do not maintain two valid configurations for the same feature during an upgrade.

## Cluster API {#cluster-api}

DataKit Operator [:octicons-tag-24: v1.8.1](operator-changelog.md#cl-1.8.1) and later provide the Cluster API. This API uses the Operator's Pod informer cache to proxy Pod data queries, reducing direct access to the API Server from each DataKit instance.

The Cluster API is enabled by default. At startup, the Operator checks whether its ServiceAccount has permission to read Pods. If permission is insufficient, the related routes are not registered. Before the Pod cache is synchronized, or if synchronization fails, the API returns `503`, while other features continue to run. The minimum required permissions are:

```yaml
- apiGroups: [""]
  resources: ["pods"]
  verbs: ["get", "list", "watch"]
```

The API uses the Operator Service. Its default address is `https://datakit-operator.datakit.svc:443`:

| Endpoint | Description |
| --- | --- |
| `/v1/cluster/api/v1/pods` | Queries all Pods |
| `/v1/cluster/api/v1/namespaces/{namespace}/pods` | Queries Pods in a specified Namespace |
| `/v1/cluster/api/v1/namespaces/{namespace}/pods/{name}` | Queries a specified Pod |

Starting with [:octicons-tag-24: v1.8.9](operator-changelog.md#cl-1.8.9), use `view=ebpf-v1` to obtain a reduced Pod representation for eBPF:

```shell
curl -k "https://datakit-operator.datakit.svc:443/v1/cluster/api/v1/pods?view=ebpf-v1"
```

## DataKit Central Election {#central-election}

Starting with DataKit Operator v1.9.1, DataKit Operator can replace DataWay/Kodo as the central election service for DataKit. This replaces only the election service; collected data is still uploaded through DataWay.

This feature is available only in Kubernetes. DataKit Operator and DataKit must run in the same Kubernetes cluster.

Before enabling the feature, note:

1. **Compatible versions**: DataKit Operator v1.9.1 or later and DataKit 2.12.0 or later are required. Configure the environment variables manually.
1. **Lease and RBAC permissions**: DataKit Operator stores election state in Kubernetes Leases and requires the corresponding read/write permissions. Lease is a native Kubernetes resource. No CRD installation or manual Lease creation is needed; DataKit Operator creates Leases on demand.

### Enable Central Election {#central-election-config}

First upgrade DataKit Operator and grant the required permissions. Then configure the following environment variables consistently on every DataKit in the same election group and restart DataKit:

```yaml
- name: ENV_ENABLE_ELECTION
  value: "true"
- name: ENV_ELECTION_OPERATOR_URL
  value: "https://datakit-operator.datakit.svc:443"
```

The example uses the default Service and namespace. Adjust the address for a custom deployment.

DataKit decides whether to use DataKit Operator only at startup. If the address is unset, the version is unsupported, permissions are missing, or the service is temporarily unavailable, DataKit continues to use DataWay/Kodo election. It does not switch services at runtime. Restart DataKit to reassess after changing the configuration or restoring DataKit Operator.

Before switching election services, confirm that DataKit Operator's election feature is available. Stop all DataKits in the same election group, apply the same configuration, and then start them again. Check their startup logs to confirm that they all use the same election service, avoiding duplicate collection caused by mixing services during a normal rolling update.

### Add Permissions to an Existing Deployment {#central-election-upgrade}

The new default YAML and Helm Chart include the Lease Role/RoleBinding. Existing deployments do not need to replace the entire YAML: after upgrading DataKit Operator, apply the following RBAC separately. Save it as `datakit-operator-election-rbac.yaml`. For a custom namespace or ServiceAccount, adjust `metadata.namespace`, `subjects.namespace`, and `subjects.name`. Leases are created in the Kubernetes namespace where DataKit Operator runs.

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

After granting the permissions, configure and restart DataKit as described above. A missing Lease object is not an error. Missing Lease permissions make central election unavailable but do not affect other DataKit Operator services.

## Injection Rules {#datakit-operator-inject}

Every injection configuration must first match a Pod through selectors. An Annotation can reject injection or, when `check_annotation` is enabled, further restrict injection. It cannot trigger injection independently of selectors.

### Selector Configuration {#selectors-injection}

`namespace_selectors` and `label_selectors` are both arrays:

- Multiple selectors in the same array are matched with OR.
- When both arrays are configured, both the Namespace and Label dimensions must match.
- When an injection rule configures only one dimension, only that dimension is used. If neither dimension is configured, the current rule is disabled and evaluation continues with subsequent rules.
- Logging mutation rules require both dimensions. If either dimension is missing, the current rule is disabled.

`namespace_selectors` uses Go regular expressions. The string `"*"` is shorthand for matching all Namespaces; use `^` and `$` for exact matches. `label_selectors` uses Kubernetes Label Selector syntax and extends `=`, `==`, and `!=` with glob matching.

Empty strings, whitespace-only values, invalid Namespace regular expressions, and invalid or empty-constraint Label selectors are invalid entries. At startup, the Operator logs a warning and ignores each invalid entry. If a configured dimension has no valid entries left, the current rule is disabled and evaluation continues with subsequent rules. Use `"*"` to explicitly match all Namespaces.

The following rule matches only Pods in the `production` Namespace that have the `admission.datakit/beacon-language=java` label:

```json
{
    "namespace_selectors": ["^production$"],
    "label_selectors": ["admission.datakit/beacon-language=java"]
}
```

The Operator selects the first matching agent in the order Beacon → OpenTelemetry → DDTrace. For each agent, it uses the first rule that matches the selectors and annotations. A failed injection does not fall back. If the Operator detects an existing tracing agent in the Pod spec, it skips tracing injection. Use distinct labels for each language.

### Annotation Configuration {#annotation-injection}

Add Annotations to the Pod or to `.spec.template.metadata.annotations` in a controller such as a Deployment.

| Annotation | Purpose |
| --- | --- |
| `admission.datakit/enabled` | Controls all Operator changes to the Pod; has the highest priority |
| `admission.datakit/tracing.enabled` | Controls Beacon, OTel, and DDTrace together. Setting it to `false` still allows features such as logfwd |
| `admission.datakit/beacon.enabled` | Controls Beacon injection |
| `admission.datakit/otel.enabled` | Controls OTel injection |
| `admission.datakit/ddtrace.enabled` | Controls DDTrace injection |
| `admission.datakit/logfwd.enabled` | Controls logfwd injection |
| `admission.datakit/flameshot.enabled` | Controls Flameshot injection |
| `admission.datakit/profiler.enabled` | Controls legacy Profiler injection |

These switch Annotations use permissive semantics: only a value that can be parsed as `false` disables the corresponding feature. A missing or unparseable Annotation is treated as `true`. Even when explicitly set to `true`, the Pod must still match the corresponding configuration rule.

### `check_annotation` {#check-annotation-config}

Beacon, OTel, DDTrace, logfwd, and legacy Profiler rules support `check_annotation`:

| Value | Behavior |
| --- | --- |
| `false` | Default. No version or legacy configuration Annotation is required after the selectors match |
| `true` | After the selectors match, the Annotation corresponding to the rule must also be present |

The mappings are:

| Feature | Annotation required when `check_annotation: true` |
| --- | --- |
| Beacon | `admission.datakit/beacon-<language>-lib.version` |
| OTel | `admission.datakit/otel-<language>-lib.version` |
| DDTrace | `admission.datakit/<language>-lib.version` |
| Profiler | `admission.datakit/<language>-profiler.version` |
| logfwd | `admission.datakit/logfwd.instances` |

When `check_annotation: true` and the Pod provides the corresponding version Annotation, Beacon, OTel, DDTrace, and Profiler replace the tag in the rule's `image` without changing the image registry or name. Feature switch Annotations always apply, regardless of `check_annotation`.

### Image Pull Policy {#image-pull-policy}

Beacon, OTel, DDTrace, logfwd, Flameshot, and Profiler rules under `admission_inject_v2` support `image_pull_policy` alongside `image`. Valid values are `Always`, `IfNotPresent`, and `Never`, with exact casing. Missing, empty, or invalid values (including incorrect JSON value types) fall back to `Always`; invalid values produce a warning.

For example, configure the corresponding rule in `admission_inject_v2.beacons` as follows:

```json
{
    "name": "beacon-java",
    "language": "java",
    "namespace_selectors": ["^default$"],
    "label_selectors": ["admission.datakit/beacon-language=java"],
    "image": "{{.BeaconJavaImage}}",
    "image_pull_policy": "IfNotPresent"
}
```

`IfNotPresent` reuses the local image when it is already present on the node; `Never` requires the image to be available on the node in advance. Use fixed versions to avoid reusing an old cached image with a mutable tag. This setting controls newly injected containers only. Helm's `image.pullPolicy` still controls only the Operator's own image.

After changing the configuration, restart the Operator and recreate the application Pods. Existing containers keep their pull policies. The deprecated `admission_inject` retains the default `Always`; to use the new setting, remove any active legacy configuration that overrides the corresponding v2 rules.

## Environment Variable Value References {#downwardapi}

The `envs` field in an injection rule supports literal values and placeholders that are converted to native Kubernetes `fieldRef`, `resourceFieldRef`, and `secretKeyRef` references.

| Format | Description |
| --- | --- |
| `{fieldRef:metadata.name}` | Pod name |
| `{fieldRef:metadata.namespace}` | Pod Namespace |
| `{fieldRef:metadata.uid}` | Pod UID |
| `{fieldRef:metadata.annotations['<KEY>']}` | Specified Pod Annotation |
| `{fieldRef:metadata.labels['<KEY>']}` | Specified Pod Label |
| `{fieldRef:spec.serviceAccountName}` | ServiceAccount name |
| `{fieldRef:spec.nodeName}` | Node name |
| `{fieldRef:status.hostIP}` | Primary node IP |
| `{fieldRef:status.hostIPs}` | Dual-stack node IPs |
| `{fieldRef:status.podIP}` | Primary Pod IP |
| `{resourceFieldRef:limits.cpu}` | CPU limit of the first application container, in thousandths of a CPU core |
| `{resourceFieldRef:limits.memory}` | Memory limit of the first application container, in MiB |
| `{resourceFieldRef:requests.cpu}` | CPU request of the first application container, in thousandths of a CPU core |
| `{resourceFieldRef:requests.memory}` | Memory request of the first application container, in MiB |
| `{secretKeyRef:<SECRET_NAME>.<KEY>}` | Secret key in the Pod's Namespace |

Environment variables preserve configuration order. Later values can reference earlier variables using Kubernetes `$(VAR)` syntax:

```json
{
    "envs": {
        "POD_NAME": "{fieldRef:metadata.name}",
        "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
        "RESOURCE_TAGS": "pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE)"
    }
}
```

Unrecognized placeholders are injected as ordinary strings. `resourceFieldRef` references only the first application container. If that container does not declare the corresponding request or limit, the environment variable is not injected.

### `{secretKeyRef:*}` {#secretkeyref}

The Secret reference format is:

```text
{secretKeyRef:<secret-name>.<key>}
```

For example:

```json
{
    "envs": {
        "ACCESS_KEY_ID": "{secretKeyRef:flameshot-oss.access_key_id}",
        "ACCESS_KEY_SECRET": "{secretKeyRef:flameshot-oss.access_key_secret}"
    }
}
```

The Operator does not read the Secret; Kubernetes resolves the reference when the container starts. The Secret must be in the same Namespace as the application Pod. If the Secret or key does not exist, the Pod enters `CreateContainerConfigError`. Because `.` separates the Secret name from the key, the Secret name in this format cannot contain `.`.

## FAQ {#faq}

### Disable Pod Changes {#disable-inject}

Add the following to the Pod template:

```yaml
admission.datakit/enabled: "false"
```

### Why Did Injection Not Take Effect? {#debug}

Check the following in order:

1. Whether the Pod was recreated after the configuration update.
1. Whether its Namespace and Label match the same rule.
1. Check whether the global `admission.datakit/enabled` switch or the feature switch is `false`. For Beacon, OpenTelemetry, or DDTrace, also check `admission.datakit/tracing.enabled`.
1. When `check_annotation: true`, whether the correct version or configuration Annotation is present.
1. Whether the Operator logs contain warnings about selectors, images, environment variables, or security context conflicts.

If the Pod is stuck in initialization, inspect the init container events and logs. For an image pull failure, check the image address, node connectivity, and registry credentials.

### What Should I Consider on AWS EKS? {#aws-eks}

The EKS control plane must be able to access port `9543` on the Operator webhook. If injection does not take effect, check whether the cluster security groups and network policies allow traffic in that direction.

:material-bullhorn-outline: DDTrace is a tracing project initiated and open-sourced by Datadog. Copyright belongs to Datadog and other contributors. <<<custom_key.brand_name>>> supports DDTrace data ingestion. Use of DDTrace is subject to the applicable project's open-source license.
