# DataKit Operator による OpenTelemetry の注入

DataKit Operator は [:octicons-tag-24: v1.9.0](operator-changelog.md#cl-1.9.0) 以降、OpenTelemetry の公式イメージを使って Java、Python、Node.js アプリにプローブを自動注入できます。

## 使用前の準備 {#otel-prerequisites}

[DataKit Operator をインストール](datakit-operator.md#install)し、アプリの Pod から以下の DataKit エンドポイントに接続できることを確認します。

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

## 注入方式を選ぶ {#otel-injection-modes}

Operator の YAML の `admission_inject_v2.otels` で対象を選びます。`namespace_selectors` は名前空間、`label_selectors` は Pod の既存ラベルを照合します。少なくとも一方を指定します。指定した各リストで 1 件以上の一致が必要です。詳細は[セレクターの書き方](datakit-operator.md#selectors-injection)を参照してください。

| 用途 | Operator のルール | ワークロード側の設定 |
| --- | --- | --- |
| [運用側で一括注入](operator-otel.md#otel-config) | `check_annotation: false`（フィールドのデフォルト）とし、`image` でバージョンを指定します。 | ワークロードの YAML は変更不要です。Pod にバージョンアノテーションがあっても、ルールのイメージが使われます。 |
| [ワークロードごとに有効化](operator-otel.md#otel-annotations) | 同じルールでセレクターを維持し、`check_annotation: true` にします。 | 対象 Deployment の `spec.template.metadata.annotations` に言語別のバージョンアノテーションを設定します。既存の値もそのまま使えます。セレクターの対象外の Pod は、アノテーションを追加してもこのルールに一致しません。 |

## 対応ランタイムとイメージ {#otel-language-support}

以下は設定例で使用する注入イメージです。各言語のバージョン一覧は GHCR を参照してください。 [Java](https://github.com/open-telemetry/opentelemetry-operator/pkgs/container/opentelemetry-operator%2Fautoinstrumentation-java){:target="_blank"} · [Node.js](https://github.com/open-telemetry/opentelemetry-operator/pkgs/container/opentelemetry-operator%2Fautoinstrumentation-nodejs){:target="_blank"} · [Python](https://github.com/open-telemetry/opentelemetry-operator/pkgs/container/opentelemetry-operator%2Fautoinstrumentation-python){:target="_blank"}

| 言語 | アプリケーションのランタイム | 注入イメージ |
| --- | --- | --- |
| Java | [Java 8 以降](https://opentelemetry.io/docs/zero-code/java/agent/){:target="_blank"} | `{{.OTelJavaImage}}` |
| Python | Python 3.10～3.14。glibc Linux のみ | `{{.OTelPythonImage}}` |
| Node.js | Node.js 22.15.0 以上、CommonJS、glibc または Alpine/musl | `{{.OTelNodeJSImage}}` |

Node.js の ESM、バンドラー、カスタムローダーはサポート対象外です。Operator はランタイムを検出しないため、言語ごとに表の要件を満たす Pod を選んでください。

## 注入ルールの設定 {#otel-config}

Operator の `admission_inject_v2.otels` に既存の順序を維持してルールを追加します。デフォルトは `[]` です。この Java ルールは `production` の既存ラベル `app=order-service` に一致する Pod からトレースのみをエクスポートします。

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

これらのタグは DDTrace と共通です。`pod_name` と `pod_namespace` で Pod を、`host` でその Pod が稼働する Kubernetes ノードを検索できます。

Python または Node.js では、このルールをコピーして `name` とセレクターを変更し、`language` に `python` または `nodejs`、`image` に[表の対応イメージ](operator-otel.md#otel-language-support)を指定します。エクスポート設定は共通です。`OTEL_RESOURCE_ATTRIBUTES` が参照する変数は先に定義します。

### ルールのフィールド {#otel-rule-fields}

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

同じプローブに複数のルールがある場合、Pod がセレクターとアノテーションの条件を満たす最初のルールを設定順に使います。

## Annotation による注入の制御 {#otel-annotations}

特定のワークロードで OTel を無効にするには、Pod テンプレートに `admission.datakit/otel.enabled: "false"` を設定します。`"true"` でもセレクターとルールが要求するバージョンアノテーションの条件は適用されます。すべてのトレーシングプローブを無効にするには `admission.datakit/tracing.enabled: "false"` を設定します。

ルールで `check_annotation: true` を設定した場合、Pod には対応する言語のバージョン Annotation も必要です。

| 言語 | バージョン Annotation |
| --- | --- |
| Java | `admission.datakit/otel-java-lib.version` |
| Python | `admission.datakit/otel-python-lib.version` |
| Node.js | `admission.datakit/otel-nodejs-lib.version` |

バージョン値で置き換わるのは、ルール内の `image` の tag だけです。イメージのレジストリや名前は変更されません。プラットフォーム側でバージョンを一元管理する場合は、`check_annotation: false` のままにすることを推奨します。

`production` の `app=order-service` を持つ Java ワークロードごとにバージョンを選ぶには、上のルールの `check_annotation` を `true` にし、Deployment の Pod テンプレートでタグを指定します。

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/otel-java-lib.version: "2.34.0-1"
```

### Beacon、DDTrace との関係 {#otel-ddtrace-conflict}

1 つの Pod に注入するトレーシングプローブは最大 1 種類で、Beacon → OTel → DDTrace の順に確認します。条件を満たすルールがない場合にのみ次のプローブに進みます。対象の Pod が Beacon の条件も満たす場合は、Beacon のルールの範囲を絞るか、次のように Pod テンプレートで無効にします。OTel が選ばれると DDTrace は自動的にスキップされます。

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/beacon.enabled: "false"
```

## Deployment の例 {#otel-example}

この Deployment は先ほどの Java ルールに一致します。適用する前に、`example/order-service:1.0.0` を自分の Java アプリケーションイメージに置き換えてください。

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

## 注入とトレースの確認 {#otel-verify}

ConfigMap を直接変更した場合は、先に Operator を再起動します。アプリケーション Pod を再作成してから、各 Pod の init コンテナを確認します。

```shell
kubectl -n production get pods -l app=order-service \
  -o custom-columns='POD:.metadata.name,INIT:.spec.initContainers[*].name'
```

`INIT` 列に `datakit-otel-lib-init` があれば、プローブが注入されています。アプリケーションにリクエストを送信し、APM のトレース一覧でサービス名 `order-service` を指定して絞り込みます。

注入されない場合や init コンテナが失敗する場合は[共通のトラブルシューティング](datakit-operator.md#debug)を参照してください。

- 注入されているがデータがない：DataKit で `opentelemetry` input が有効であること、OTLP アドレスへ接続できること、アプリケーションフレームワークが自動計装に対応していることを確認し、実際のリクエストを送信してください。
- ロールバックする：OTel ルールを削除または無効にしてから、注入済みの Pod を再作成してください。

### `runAsNonRoot` の保護 {#otel-run-as-non-root}

Operator のログに `reason=run_as_non_root_without_run_as_user` が出たら、Pod または最初のアプリコンテナの `runAsUser` に OTel イメージで使えるゼロ以外の UID を指定し、Pod を再作成します。

## よくある質問（FAQ） {#otel-faq}

### 言語ごとにアプリケーションコンテナはどう変わりますか？ {#otel-injection}

Pod 作成時に Operator は init コンテナ `datakit-otel-lib-init` と EmptyDir `datakit-otel-auto-instrument` を追加します。init コンテナがエージェントをコピーし、アプリケーションコンテナがボリュームをマウントします。ルールの `envs` が通常のコンテナに追加され、起動時にエージェントがロードされます。

| 言語 | init Container でのコピー方法 | マウントと起動環境 |
| --- | --- | --- |
| Java | イメージ内の `/javaagent.jar` を共有ボリュームへコピー | `/otel-auto-instrumentation-java` をマウントし、`JAVA_TOOL_OPTIONS` に `-javaagent:/otel-auto-instrumentation-java/javaagent.jar` を追加 |
| Python | イメージ内の `/autoinstrumentation/` を共有ボリュームへコピー | `/otel-auto-instrumentation-python` をマウントし、`PYTHONPATH` の先頭と末尾に自動初期化ディレクトリとプローブディレクトリを追加して、`sitecustomize.py` から読み込み |
| Node.js | イメージ内の `/autoinstrumentation/` を共有ボリュームへコピー | `/otel-auto-instrumentation-nodejs` をマウントし、`NODE_OPTIONS` に `--require /otel-auto-instrumentation-nodejs/autoinstrumentation.js` を追加 |

起動オプションの競合で注入がスキップされた場合は、Operator のログで理由を確認してください。

:material-bullhorn-outline: DDTrace は Datadog が開始し、オープンソースとして公開したトレーシングプロジェクトです。著作権は Datadog およびその他の貢献者に帰属します。<<<custom_key.brand_name>>> は DDTrace のデータ受信をサポートしています。DDTrace の使用には、該当プロジェクトのオープンソースライセンスが適用されます。
