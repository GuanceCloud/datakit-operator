# Datakit-Operator

## Overview and Installation

Datakit Operator is a collaborative project between Datakit and Kubernetes orchestration. Its purpose is to assist in deploying Datakit more conveniently, as well as other functions such as verification and injection.

The details refer to [document](https://docs.guance.com/en/datakit/datakit-operator/).

Currently, Datakit-Operator provides the following functions:

- [x] Inject Beacon Java, Node.js, and Python agents and their environment variables.
- [x] Inject OpenTelemetry Java/Python/Node.js agents and their environment variables.
- [x] Inject DDTrace Java/Python/PHP/Node.js agents and their environment variables.
- [x] Injection Sidecar logfwd to collect Pod logging.
- [x] Injection Flameshot and related environments.
- [x] Coordinate in-cluster DataKit central election with Kubernetes Leases.
   
The recommendation and initial selection order is **Beacon → OpenTelemetry → DDTrace**. The shipped Java Beacon rule applies only to Pods labeled `admission.datakit/beacon-language=java` in the `default` namespace. Enable the DataKit `opentelemetry` input first.

See the [Beacon](export/en/operator-beacon.md), [OpenTelemetry](export/en/operator-otel.md), and [DDTrace](export/en/operator-ddtrace.md) guides, followed by the [sample configuration and Deployment](samples/README.md). Recreate existing Pods to switch agents; repeated admission calls preserve an already injected agent.

Prerequisites:

- Recommended Kubernetes version 1.24.1 or above and internet access (to download yaml file and pull images).
- Ensure `MutatingAdmissionWebhook` and `ValidatingAdmissionWebhook` [controllers](https://kubernetes.io/docs/reference/access-authn-authz/extensible-admission-controllers/#prerequisites) are enabled.
- Ensure admissionregistration.k8s.io/v1 API is enabled.

Download [*datakit-operator.yaml*](https://static.guance.com/datakit-operator/datakit-operator.yaml), and follow these steps:

```
$ kubectl create namespace datakit
$ wget https://static.guance.com/datakit-operator/datakit-operator.yaml
$ kubectl apply -f datakit-operator.yaml
$ kubectl get pod -n datakit
NAME                               READY   STATUS    RESTARTS   AGE
datakit-operator-f948897fb-5w5nm   1/1     Running   0          15s
```

DDTrace is an open-source tracing project started by Datadog. Datadog and the other contributors hold the copyright. Guance supports DDTrace data ingestion under the terms of the applicable open-source license.
