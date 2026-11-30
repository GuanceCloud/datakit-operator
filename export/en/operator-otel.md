# Injecting OpenTelemetry with DataKit Operator

Starting with [:octicons-tag-24: v1.9.0](operator-changelog.md#cl-1.9.0), DataKit Operator uses the official OpenTelemetry images to instrument Java, Python, and Node.js applications.

## Before You Start {#otel-prerequisites}

[Install DataKit Operator](datakit-operator.md#install) and check that application Pods can reach the DataKit endpoints below.

### Enable the DataKit OpenTelemetry Input {#enable-datakit-otel}

The `opentelemetry` input must be enabled in DataKit. For example, add `opentelemetry` to the default enabled input list in the DataKit DaemonSet:

```yaml
- name: ENV_DEFAULT_ENABLED_INPUTS
  value: statsd,dk,cpu,ddtrace,opentelemetry
```

OTLP Traces, Metrics, and Logs use the same DataKit Service and port `9529`, but different request paths:

```text
Trace:  http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/traces
Metric: http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/metrics
Log:    http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/logs
```

The example rules on this page enable only Traces. To collect Metrics or Logs, change the corresponding `OTEL_METRICS_EXPORTER` or `OTEL_LOGS_EXPORTER` from `none` to `otlp`; no new DataKit address is required. The application and automatic instrumentation must also be able to produce the corresponding signals.

## Choose an injection mode {#otel-injection-modes}

Set the selectors in `admission_inject_v2.otels` in the Operator YAML. `namespace_selectors` matches the namespace and `label_selectors` matches existing Pod labels. Configure at least one list. The Pod must match an entry in each configured list. See [selector syntax](datakit-operator.md#selectors-injection).

| Scenario | Operator rule | Application workload |
| --- | --- | --- |
| [Centrally managed injection](operator-otel.md#otel-config) | Use `check_annotation: false` (the field default) and set the version in `image`. | Leave the workload YAML unchanged. The rule’s image is used even if the Pod has a version annotation. |
| [Opt in per workload](operator-otel.md#otel-annotations) | Keep the selectors and set `check_annotation: true` on the same rule. | Add or retain the language-specific version annotation under `spec.template.metadata.annotations` on the target Deployment. Pods outside the selector scope cannot match this rule even with the annotation. |

## Supported Runtimes and Images {#otel-language-support}

These examples use the injection images below. Other versions are listed on GHCR. [Java](https://github.com/open-telemetry/opentelemetry-operator/pkgs/container/opentelemetry-operator%2Fautoinstrumentation-java){:target="_blank"} · [Node.js](https://github.com/open-telemetry/opentelemetry-operator/pkgs/container/opentelemetry-operator%2Fautoinstrumentation-nodejs){:target="_blank"} · [Python](https://github.com/open-telemetry/opentelemetry-operator/pkgs/container/opentelemetry-operator%2Fautoinstrumentation-python){:target="_blank"}

| Language | Application runtime | Injection image |
| --- | --- | --- |
| Java | [Java 8 or later](https://opentelemetry.io/docs/zero-code/java/agent/){:target="_blank"} | `{{.OTelJavaImage}}` |
| Python | Python 3.10 to 3.14; glibc Linux only | `{{.OTelPythonImage}}` |
| Node.js | Node.js 22.15.0 or later, CommonJS; glibc or Alpine/musl | `{{.OTelNodeJSImage}}` |

Node.js support excludes ESM, bundlers, and custom loaders. The Operator does not detect runtimes. Select Pods that meet the requirements for each language.

## Configure Injection Rules {#otel-config}

Add a rule to `admission_inject_v2.otels` in the Operator, keeping existing rules in order. The default is `[]`. This Java rule exports traces for Pods in `production` that already have `app=order-service`.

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

These tags match DDTrace. Use `pod_name` and `pod_namespace` to find a Pod and `host` to find its Kubernetes node.

For Python or Node.js, copy the rule, update `name` and the selectors, set `language` to `python` or `nodejs`, and choose the corresponding `image` from the [image table](operator-otel.md#otel-language-support). All three use the same exporter settings. Keep variables referenced by `OTEL_RESOURCE_ATTRIBUTES` before it.

### Rule Fields {#otel-rule-fields}

| Field | Description |
| --- | --- |
| `name` | Rule name, recommended for locating relevant logs |
| `language` | Required; one of `java`, `python`, or `nodejs` |
| `namespace_selectors` | Array of Namespace regular expressions |
| `label_selectors` | Array of Pod Label Selectors |
| `check_annotation` | Whether the Pod must provide a version Annotation for the corresponding language; defaults to `false` |
| `image` | Required; official OpenTelemetry image or a copy in a private registry |
| `image_pull_policy` | Optional; `Always`, `IfNotPresent`, or `Never`. Missing or invalid values use `Always`. See [Image Pull Policy](datakit-operator.md#image-pull-policy) |
| `envs` | Environment variables injected into all regular application containers |
| `resources` | Resource configuration for the init Container; defaults are used when missing or invalid |

For each probe, the Operator uses the first rule in configuration order whose selectors and annotation requirements the Pod meets.

## Control Injection with Annotations {#otel-annotations}

To disable OTel for one workload, set `admission.datakit/otel.enabled: "false"` on its Pod template. With `"true"`, the Pod must still meet the rule’s selector and version annotation requirements. To disable all tracing probes, set `admission.datakit/tracing.enabled: "false"`.

When a rule sets `check_annotation: true`, the Pod must also provide the version Annotation for the corresponding language:

| Language | Version Annotation |
| --- | --- |
| Java | `admission.datakit/otel-java-lib.version` |
| Python | `admission.datakit/otel-python-lib.version` |
| Node.js | `admission.datakit/otel-nodejs-lib.version` |

The version value replaces only the tag in the rule's `image`; it does not change the image registry or name. When the platform manages versions centrally, keeping `check_annotation: false` is recommended.

To let Java workloads with `app=order-service` in `production` opt in and choose a version, change `check_annotation` to `true` in the example rule and set the tag in the Deployment’s Pod template.

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/otel-java-lib.version: "2.34.0-1"
```

### Relationship with Beacon and DDTrace {#otel-ddtrace-conflict}

Each Pod receives at most one tracing probe. The Operator checks Beacon → OTel → DDTrace, moving to the next probe only if the current one has no eligible rule. If the target Pods also qualify for Beacon, narrow the Beacon rule or disable it on their Pod template as shown below. When OTel is selected, DDTrace is skipped automatically.

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/beacon.enabled: "false"
```

## Deployment Example {#otel-example}

This Deployment matches the Java rule above. Replace `example/order-service:1.0.0` with your Java application image before applying it.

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

## Verify Injection and Traces {#otel-verify}

If you edited the ConfigMap directly, restart the Operator first. Recreate the application Pods, then list the init containers for each new Pod.

```shell
kubectl -n production get pods -l app=order-service \
  -o custom-columns='POD:.metadata.name,INIT:.spec.initContainers[*].name'
```

Look for `datakit-otel-lib-init` in the `INIT` column to confirm injection. Send a request to the application, then filter the trace list in APM by the service name `order-service`.

For missing injection or init container failures, see [General troubleshooting](datakit-operator.md#debug).

- Injection succeeded but no data appears: confirm that the `opentelemetry` input is enabled in DataKit, the OTLP address is reachable, the application framework is supported by automatic instrumentation, and an actual request has been sent.
- Rollback is required: remove or disable the OTel rule, then recreate Pods that were already injected.

### `runAsNonRoot` Safeguard {#otel-run-as-non-root}

If the Operator logs `reason=run_as_non_root_without_run_as_user`, set `runAsUser` on the Pod or its first application container to a nonzero UID compatible with the OTel image. Then recreate the Pod.

## FAQ {#otel-faq}

### What changes in each application container? {#otel-injection}

When a Pod is created, the Operator adds the `datakit-otel-lib-init` init container and the `datakit-otel-auto-instrument` EmptyDir. The init container copies the agent. Application containers mount the volume, receive the rule’s `envs`, and load the agent at startup.

| Language | init Container copy method | Mount and startup environment |
| --- | --- | --- |
| Java | Copies `/javaagent.jar` from the image to the shared volume | Mounts `/otel-auto-instrumentation-java` and appends to `JAVA_TOOL_OPTIONS` the value `-javaagent:/otel-auto-instrumentation-java/javaagent.jar` |
| Python | Copies `/autoinstrumentation/` from the image to the shared volume | Mounts `/otel-auto-instrumentation-python`, adds the automatic initialization and instrumentation directories to the beginning and end of `PYTHONPATH`, and loads through `sitecustomize.py` |
| Node.js | Copies `/autoinstrumentation/` from the image to the shared volume | Mounts `/otel-auto-instrumentation-nodejs` and appends to `NODE_OPTIONS` the value `--require /otel-auto-instrumentation-nodejs/autoinstrumentation.js` |

If conflicting startup options prevent injection, check the Operator log for the reason.

:material-bullhorn-outline: DDTrace is a tracing project initiated and open-sourced by Datadog. Copyright belongs to Datadog and other contributors. <<<custom_key.brand_name>>> supports DDTrace data ingestion. Use of DDTrace is subject to the applicable project's open-source license.
