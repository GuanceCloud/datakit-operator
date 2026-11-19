# DataKit Operator による OpenTelemetry の注入

DataKit Operator は [:octicons-tag-24: v1.9.0](operator-changelog.md#cl-1.9.0) 以降、Java、Python、および Node.js アプリケーションへの OpenTelemetry 自動計装の注入をサポートします。この機能は OpenTelemetry 公式の自動計装イメージを使用し、そのプローブのコピー方法と起動環境の設定方法に従います。

`admission_inject_v2.otels` にルールを追加してください。Beacon にも一致する場合は[エージェントの選択](operator-otel.md#otel-ddtrace-conflict)を参照してください。

## 使用前の準備 {#otel-prerequisites}

### DataKit OpenTelemetry コレクターの有効化 {#enable-datakit-otel}

DataKit で `opentelemetry` input を有効にする必要があります。たとえば、DataKit DaemonSet のデフォルトコレクター一覧に `opentelemetry` を追加します。

```yaml
- name: ENV_DEFAULT_ENABLED_INPUTS
  value: statsd,dk,cpu,ddtrace,opentelemetry
```

OTLP Trace、Metric、および Log は同じ DataKit Service と `9529` ポートを使用しますが、リクエストパスが異なります。

```text
Trace:  http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/traces
Metric: http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/metrics
Log:    http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/logs
```

このページのサンプルルールでは Trace だけが有効です。Metric または Log を収集するには、対応する `OTEL_METRICS_EXPORTER` または `OTEL_LOGS_EXPORTER` を `none` から `otlp` に変更します。新しい DataKit アドレスを設定する必要はありません。アプリケーションと自動計装自体も、対応するシグナルを生成できる必要があります。

### 対応言語の範囲 {#otel-language-support}

| 言語 | サポート範囲 | デフォルトイメージ |
| --- | --- | --- |
| Java | OpenTelemetry Java Agent が対応する JVM | `{{.OTelJavaImage}}` |
| Python | Python 3.10～3.14。glibc Linux のみ | `{{.OTelPythonImage}}` |
| Node.js | Node.js 20.6 以降。glibc と Alpine/musl をサポート | `{{.OTelNodeJSImage}}` |

Python 2、Python 3.9 以前、および Alpine/musl の Python イメージはサポート対象外です。Node.js は現在、通常の CommonJS アプリケーションをサポートしますが、ESM、bundler、カスタム loader はサポートしません。OpenTelemetry 公式 Operator は現時点で PHP の自動注入を正式にはサポートしていません。公式の PHP 自動計装イメージは提供されていますが、対応する Instrumentation 設定と標準的な注入フローはまだ提供されていないため、DataKit Operator でも OTel PHP の注入はサポートしていません。

Operator はこれらの条件を自動判定しません。相互排他的な Namespace または Label Selector を使用し、条件を満たす Pod だけが対応するルールに一致するようにしてください。

## Operator の設定 {#otel-config}

`otels` は `beacons`、`ddtraces` と同じ階層にあり、配布テンプレートでのデフォルト値は `[]` です。次の設定には Java、Python、および Node.js のルールがすべて含まれています。既存の `jsonconfig` を編集する場合は、この `otels` 配列全体で `admission_inject_v2.otels` を置き換え、`admission_inject_v2` 配下のその他の設定は維持してください。

すべてのルールで `"namespace_selectors": ["*"]` を使用しますが、対応する言語ラベルを持つ Pod だけが一致します。そのため、ラベルのない Pod に自動注入することなく、Namespace をまたいで利用できます。3 つのルールはデフォルトで Trace だけをエクスポートします。

```json
{
    "admission_inject_v2": {
        "otels": [
            {
                "name": "otel-java",
                "language": "java",
                "namespace_selectors": ["*"],
                "label_selectors": ["admission.datakit/otel-language=java"],
                "check_annotation": false,
                "image": "{{.OTelJavaImage}}",
                "envs": {
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "OTEL_SERVICE_NAME": "{fieldRef:metadata.labels['app']}",
                    "OTEL_RESOURCE_ATTRIBUTES": "k8s.pod.name=$(POD_NAME),k8s.namespace.name=$(POD_NAMESPACE),k8s.node.name=$(NODE_NAME)",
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
            },
            {
                "name": "otel-python",
                "language": "python",
                "namespace_selectors": ["*"],
                "label_selectors": ["admission.datakit/otel-language=python"],
                "check_annotation": false,
                "image": "{{.OTelPythonImage}}",
                "envs": {
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "OTEL_SERVICE_NAME": "{fieldRef:metadata.labels['app']}",
                    "OTEL_RESOURCE_ATTRIBUTES": "k8s.pod.name=$(POD_NAME),k8s.namespace.name=$(POD_NAMESPACE),k8s.node.name=$(NODE_NAME)",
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
            },
            {
                "name": "otel-nodejs",
                "language": "nodejs",
                "namespace_selectors": ["*"],
                "label_selectors": ["admission.datakit/otel-language=nodejs"],
                "check_annotation": false,
                "image": "{{.OTelNodeJSImage}}",
                "envs": {
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "OTEL_SERVICE_NAME": "{fieldRef:metadata.labels['app']}",
                    "OTEL_RESOURCE_ATTRIBUTES": "k8s.pod.name=$(POD_NAME),k8s.namespace.name=$(POD_NAMESPACE),k8s.node.name=$(NODE_NAME)",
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

環境変数は設定順を維持します。すべてのルールで、`POD_NAME`、`POD_NAMESPACE`、および `NODE_NAME` を、それらを参照する `OTEL_RESOURCE_ATTRIBUTES` より前に配置する必要があります。

主なフィールドは次のとおりです。

| フィールド | 説明 |
| --- | --- |
| `name` | ルール名。ログでの特定に使用するため、設定を推奨します |
| `language` | 必須。`java`、`python`、または `nodejs` を指定できます |
| `namespace_selectors` | Namespace の正規表現配列 |
| `label_selectors` | Pod Label Selector の配列 |
| `check_annotation` | 対応する言語のバージョン Annotation を Pod に要求するかどうか。デフォルトは `false` |
| `image` | 必須。OpenTelemetry 公式イメージ、またはプライベートレジストリに複製したイメージ |
| `image_pull_policy` | 任意。`Always`、`IfNotPresent`、`Never`。未指定または不正な値は `Always` を使用します。[イメージの pull ポリシー](datakit-operator.md#image-pull-policy)を参照してください |
| `envs` | すべての通常のアプリケーションコンテナに注入する環境変数 |
| `resources` | init Container のリソース設定。未指定または無効な場合はデフォルト値を使用します |

3 つのルールで使用する言語ラベルとイメージは次のとおりです。

| 言語 | Label | イメージ |
| --- | --- | --- |
| Java | `admission.datakit/otel-language=java` | `{{.OTelJavaImage}}` |
| Python | `admission.datakit/otel-language=python` | `{{.OTelPythonImage}}` |
| Node.js | `admission.datakit/otel-language=nodejs` | `{{.OTelNodeJSImage}}` |

Pod に対応する OTel の言語ラベルを設定してください。同じ Pod が Beacon ルールにも一致する場合は `admission.datakit/beacon.enabled: "false"` を明示してください。完全な Deployment は後述の例を参照してください。

Selector と Annotation の共通ルールについては、[DataKit Operator の注入ルール](datakit-operator.md#datakit-operator-inject)を参照してください。同じ Pod が複数の OTel ルールに一致する場合、Operator は annotation 条件を満たす最初のルールだけを使用します。最初のルールの言語またはイメージ設定が正しくない場合も、後続ルールへはフォールバックしません。

## 言語別の注入方式 {#otel-injection}

すべての言語で、次の内容が追加されます。

- `datakit-otel-lib-init` init Container。
- `datakit-otel-auto-instrument` EmptyDir ボリューム。
- ルールで設定した `OTEL_*` などの環境変数。

言語ごとのプローブの読み込み方法は次のとおりです。

| 言語 | init Container でのコピー方法 | マウントと起動環境 |
| --- | --- | --- |
| Java | イメージ内の `/javaagent.jar` を共有ボリュームへコピー | `/otel-auto-instrumentation-java` をマウントし、`JAVA_TOOL_OPTIONS` に `-javaagent:/otel-auto-instrumentation-java/javaagent.jar` を追加 |
| Python | イメージ内の `/autoinstrumentation/` を共有ボリュームへコピー | `/otel-auto-instrumentation-python` をマウントし、`PYTHONPATH` の先頭と末尾に自動初期化ディレクトリとプローブディレクトリを追加して、`sitecustomize.py` から読み込み |
| Node.js | イメージ内の `/autoinstrumentation/` を共有ボリュームへコピー | `/otel-auto-instrumentation-nodejs` をマウントし、`NODE_OPTIONS` に `--require /otel-auto-instrumentation-nodejs/autoinstrumentation.js` を追加 |

Operator は既存の文字列の起動オプションを維持します。起動変数の値が `valueFrom` から取得される場合、項目が重複する場合、既存のエージェントと競合する場合は、OTel 注入をスキップして理由を記録します。

## Annotation とバージョン {#otel-annotations}

`admission.datakit/otel.enabled: "false"` を指定すると、Pod 単位で OTel を無効にできます。このスイッチは `check_annotation` に関係なく常に有効です。

ルールで `check_annotation: true` を設定した場合、Pod には対応する言語のバージョン Annotation も必要です。

| 言語 | バージョン Annotation |
| --- | --- |
| Java | `admission.datakit/otel-java-lib.version` |
| Python | `admission.datakit/otel-python-lib.version` |
| Node.js | `admission.datakit/otel-nodejs-lib.version` |

バージョン値で置き換わるのは、ルール内の `image` の tag だけです。イメージのレジストリや名前は変更されません。プラットフォーム側でバージョンを一元管理する場合は、`check_annotation: false` のままにすることを推奨します。

## Beacon、DDTrace との関係 {#otel-ddtrace-conflict}

優先順位、相互排他、スイッチは[注入ルール](datakit-operator.md#datakit-operator-inject)を参照してください。

OTel のワークロードでは Beacon と DDTrace を明示的に無効にしてください。

```yaml
admission.datakit/beacon.enabled: "false"
admission.datakit/ddtrace.enabled: "false"
```

既存の OpenTelemetry を維持する場合は、対応する `otels` ルールを保持してください。

## `runAsNonRoot` の保護 {#otel-run-as-non-root}

OpenTelemetry 公式の自動計装イメージで使用されるデフォルトユーザーは、アプリケーション Pod のセキュリティポリシーと一致しない場合があります。Operator は最初のアプリケーションコンテナの SecurityContext を引き継いで OTel init Container を作成します。

init Container の実効設定が `runAsNonRoot: true` で、ゼロ以外の `runAsUser` が明示されていない場合、イメージが非 root ユーザーで実行されることを確認できず、Kubernetes が起動を拒否する可能性があります。注入によってアプリケーション Pod が初期化段階で停止することを防ぐため、Operator は OTel の注入全体をスキップし、次の理由を含む warning を記録します。

```text
reason=run_as_non_root_without_run_as_user
```

このような Pod で OTel を有効にするには、最初のアプリケーションコンテナまたは Pod に、使用する OTel イメージと互換性のあるゼロ以外の `runAsUser` を明示してください。`runAsNonRoot: true` の場合、プライベートイメージが実際には非 root ユーザーを使用していても、`runAsUser` が明示されていなければ安全のためスキップされます。

## Deployment の例 {#otel-example}

次の Java Deployment は、前述の設定に一致します。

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
        admission.datakit/otel-language: java
      annotations:
        admission.datakit/beacon.enabled: "false"
        admission.datakit/otel.enabled: "true"
        admission.datakit/ddtrace.enabled: "false"
    spec:
      containers:
        - name: app
          image: example/order-service:1.0.0
          ports:
            - name: http
              containerPort: 8080
```

ラベルの値を `python` または `nodejs` に変更すると、対応する言語ルールに一致します。アプリケーションイメージは、前述のサポート範囲を満たす必要があります。

## 検証とトラブルシューティング {#otel-verify}

Pod の作成後、注入結果を確認します。

```shell
kubectl -n production get pod -l app=order-service -o yaml
kubectl logs -n datakit deployment/datakit-operator
```

最終的な Pod には、`datakit-otel-lib-init`、`datakit-otel-auto-instrument`、対応する言語のマウント、起動環境、および `OTEL_*` 環境変数が含まれている必要があります。その後、アプリケーションへ実際のリクエストを送信し、画面で次の条件を使用して検索します。

```text
service:order-service
source:opentelemetry
```

主な問題：

注入されない場合や init コンテナが失敗する場合は[共通のトラブルシューティング](datakit-operator.md#debug)を参照してください。

- 注入されているがデータがない：DataKit で `opentelemetry` input が有効であること、OTLP アドレスへ接続できること、アプリケーションフレームワークが自動計装に対応していることを確認し、実際のリクエストを送信してください。
- ロールバックする：OTel ルールを削除または無効にしてから、注入済みの Pod を再作成してください。

:material-bullhorn-outline: DDTrace は Datadog が開始し、オープンソースとして公開したトレーシングプロジェクトです。著作権は Datadog およびその他の貢献者に帰属します。<<<custom_key.brand_name>>> は DDTrace のデータ受信をサポートしています。DDTrace の使用には、該当プロジェクトのオープンソースライセンスが適用されます。
