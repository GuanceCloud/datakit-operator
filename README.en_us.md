# DataKit Operator

English | [中文](README.md)

DataKit Operator injects tracing agents, logging configuration, and profiling sidecars when Kubernetes creates a Pod. It also provides Pod queries and coordinates leader election for DataKit.

## Installation

The cluster must support `admissionregistration.k8s.io/v1` and enable `MutatingAdmissionWebhook`. Ensure the `datakit` namespace exists and nodes can pull the required images, then apply the release manifest.

```shell
kubectl apply -f https://static.guance.com/datakit-operator/datakit-operator.yaml
kubectl -n datakit rollout status deployment/datakit-operator
```

For Helm installation and upgrades, see the [installation guide](https://docs.guance.com/en/datakit/datakit-operator/#install).

## Guides

| Task | Guide |
| --- | --- |
| Inject tracing agents | [Beacon](https://docs.guance.com/en/datakit/operator-beacon/) · [OpenTelemetry](https://docs.guance.com/en/datakit/operator-otel/) · [DDTrace](https://docs.guance.com/en/datakit/operator-ddtrace/) · [Sample Deployments](samples/README.md) |
| Forward application log files | [Use a logfwd sidecar](https://docs.guance.com/en/datakit/operator-logfwd/) |
| Collect logs directly with DataKit on the node | [Inject logging configuration and mounts](https://docs.guance.com/en/datakit/operator-logging/) |
| Profile processes on a schedule or at resource thresholds | [Flameshot](https://docs.guance.com/en/datakit/operator-flameshot/) · [Legacy Profiler](https://docs.guance.com/en/datakit/operator-profiler/) |
| Query Pods or coordinate DataKit leader election | [Cluster API](https://docs.guance.com/en/datakit/datakit-operator/#cluster-api) · [Central election](https://docs.guance.com/en/datakit/datakit-operator/#central-election) |

The release includes a Java Beacon rule. Enable the DataKit `opentelemetry` input and set `admission.datakit/beacon-java-lib.version: "1.3.4"` on the target Deployment’s Pod template in the `default` namespace. To inject automatically using existing labels, configure [injection rules](https://docs.guance.com/en/datakit/datakit-operator/#datakit-operator-inject) in the Operator. Recreate application Pods to apply the new rules.

DDTrace is an open-source tracing project started by Datadog. Datadog and the other contributors hold the copyright. Guance supports DDTrace data ingestion under the terms of the applicable open-source license.
