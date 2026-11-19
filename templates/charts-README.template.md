# DataKit Operator Helm Chart

## Requirements

Use Helm 3 and a cluster that supports `admissionregistration.k8s.io/v1`. See the [Kubernetes requirements](https://docs.(@BRAND_DOMAIN)/datakit/datakit-operator/#prerequisites).

## Installing

```shell
helm install datakit-operator (@CHART_SOURCE) -n datakit --create-namespace
```

For existing installations, follow the [Helm upgrade instructions](https://docs.(@BRAND_DOMAIN)/datakit/datakit-operator/#install).

## Uninstalling

```shell
helm uninstall datakit-operator -n datakit
```

## Tracing injection

The chart includes a Java Beacon rule for Pods labeled `admission.datakit/beacon-language=java` in the `default` namespace. See the guides for [Beacon](https://docs.(@BRAND_DOMAIN)/datakit/operator-beacon/), [OpenTelemetry](https://docs.(@BRAND_DOMAIN)/datakit/operator-otel/), and [DDTrace](https://docs.(@BRAND_DOMAIN)/datakit/operator-ddtrace/).

## Central election

The chart includes Kubernetes Lease permissions. See [central election setup](https://docs.(@BRAND_DOMAIN)/datakit/datakit-operator/#central-election).

## Configuration

Set injection rules in `configmap.jsonconfig`. Use the following command to view the chart defaults.

```shell
helm show values (@CHART_SOURCE)
```

DDTrace is an open-source tracing project started by Datadog. Datadog and the other contributors hold the copyright. DataKit Operator supports DDTrace data ingestion. Use of DDTrace is subject to the applicable open-source license.
