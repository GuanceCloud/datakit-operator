# DataKit Operator による Beacon の注入

DataKit Operator は Pod の作成時に Java、Node.js、Python アプリへ Beacon を注入できます。配布テンプレートに含まれるデフォルトルールは Java 用です。

## 使用前の準備 {#beacon-prerequisites}

[DataKit Operator をインストール](datakit-operator.md#install)し、[DataKit の OpenTelemetry コレクターを有効化](operator-otel.md#enable-datakit-otel)します。アプリの Pod から DataKit Service に接続できることを確認してください。

## 注入方式を選ぶ {#beacon-injection-modes}

Operator の YAML の `admission_inject_v2.beacons` で対象を選びます。`namespace_selectors` は名前空間、`label_selectors` は Pod の既存ラベルを照合します。少なくとも一方を指定します。指定した各リストで 1 件以上の一致が必要です。詳細は[セレクターの書き方](datakit-operator.md#selectors-injection)を参照してください。

| 用途 | Operator のルール | ワークロード側の設定 |
| --- | --- | --- |
| [運用側で一括注入](operator-beacon.md#beacon-config) | `check_annotation: false`（フィールドのデフォルト）とし、`image` でバージョンを指定します。 | ワークロードの YAML は変更不要です。Pod にバージョンアノテーションがあっても、ルールのイメージが使われます。 |
| [ワークロードごとに有効化](operator-beacon.md#beacon-options) | 同じルールでセレクターを維持し、`check_annotation: true` にします。 | 対象 Deployment の `spec.template.metadata.annotations` に言語別のバージョンアノテーションを設定します。既存の値もそのまま使えます。セレクターの対象外の Pod は、アノテーションを追加してもこのルールに一致しません。 |

## バージョンアノテーションで Beacon を有効にする {#beacon-options}

配布テンプレートの Java ルールは `namespace_selectors: ["^default$"]` と `check_annotation: true` を指定し、ラベル条件はありません。`default` で Beacon を有効にする Java Deployment の Pod テンプレートに次の設定を追加し、Pod を再作成します。

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/beacon-java-lib.version: "1.3.4"
```

カスタムルールでも言語別のキーは同じです。空でないバージョン値は `image` のタグを置き換え、元のダイジェストを削除します。ダイジェストを固定するには `check_annotation: false` を使います。

| 言語 | バージョン Annotation |
| --- | --- |
| Java | `admission.datakit/beacon-java-lib.version` |
| Node.js | `admission.datakit/beacon-nodejs-lib.version` |
| Python | `admission.datakit/beacon-python-lib.version` |

特定のワークロードで Beacon を無効にするには、Pod テンプレートに `admission.datakit/beacon.enabled: "false"` を設定します。`"true"` でもセレクターとルールが要求するバージョンアノテーションの条件は適用されます。すべてのトレーシングプローブを無効にするには `admission.datakit/tracing.enabled: "false"` を設定します。

## 対応ランタイムとイメージ {#beacon-language-support}

以下は設定例で使用する注入イメージです。各言語のバージョン一覧は GHCR を参照してください。 [Java](https://github.com/beacon-observability/beacon-java/pkgs/container/beacon-java){:target="_blank"} · [Node.js](https://github.com/beacon-observability/beacon-nodejs/pkgs/container/beacon-nodejs){:target="_blank"} · [Python](https://github.com/beacon-observability/beacon-python/pkgs/container/beacon-python){:target="_blank"}

| 言語 | アプリケーションのランタイム | 注入イメージ |
| --- | --- | --- |
| Java | JDK 8、11、17、21、25、26 · Linux amd64/arm64 | `{{.BeaconJavaImage}}` |
| Node.js | Node.js 24 · Debian Bookworm (glibc) · Linux amd64/arm64 | `{{.BeaconNodeJSImage}}` |
| Python | GIL を有効にした標準の CPython 3.13 · Debian Bookworm (glibc) · Linux amd64/arm64 | `{{.BeaconPythonImage}}` |

検証済みの JDK バージョンとイメージのアーキテクチャは [Beacon Java 1.3.4 のリリースノート](https://github.com/beacon-observability/beacon-java/releases/tag/v1.3.4){:target="_blank"}を参照してください。

配布テンプレートの Java イメージはダイジェストで固定され、プルポリシーは `IfNotPresent` です。ノードから `ghcr.io` に接続できない場合は、イメージを事前に読み込むか、利用可能なレジストリに複製してルールの `image` を更新します。

## 既存のラベルで自動注入する {#beacon-config}

Operator の `admission_inject_v2.beacons` に既存の順序を維持して言語別のルールを追加します。次の例は `default` 名前空間と既存の `app` ラベルで Pod を選びます。実際のワークロードに合わせて条件を変更してください。ConfigMap を直接編集した場合は Operator を再起動し、対象の Pod を再作成します。

```json
{
    "admission_inject_v2": {
        "beacons": [
            {
                "name": "beacon-java",
                "language": "java",
                "namespace_selectors": ["^default$"],
                "label_selectors": ["app=beacon-java-demo"],
                "check_annotation": false,
                "image": "{{.BeaconJavaImage}}",
                "image_pull_policy": "IfNotPresent",
                "envs": {
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "OTEL_SERVICE_NAME": "{fieldRef:metadata.labels['app']}",
                    "OTEL_RESOURCE_ATTRIBUTES": "pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE),host=$(NODE_NAME)",
                    "OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf",
                    "OTEL_EXPORTER_OTLP_ENDPOINT": "http://datakit-service.datakit.svc.cluster.local:9529/otel",
                    "OTEL_TRACES_EXPORTER": "otlp",
                    "OTEL_METRICS_EXPORTER": "none",
                    "OTEL_LOGS_EXPORTER": "none",
                    "OTEL_PROFILING_ENABLED": "false",
                    "BEACON_SECURITY_ENABLED": "false"
                }
            },
            {
                "name": "beacon-nodejs",
                "language": "nodejs",
                "namespace_selectors": ["^default$"],
                "label_selectors": ["app=beacon-nodejs-demo"],
                "image": "{{.BeaconNodeJSImage}}",
                "image_pull_policy": "IfNotPresent",
                "envs": {
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "OTEL_SERVICE_NAME": "{fieldRef:metadata.labels['app']}",
                    "OTEL_RESOURCE_ATTRIBUTES": "pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE),host=$(NODE_NAME)",
                    "OTEL_EXPORTER_OTLP_ENDPOINT": "http://datakit-service.datakit.svc.cluster.local:9529/otel",
                    "OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf"
                }
            },
            {
                "name": "beacon-python",
                "language": "python",
                "namespace_selectors": ["^default$"],
                "label_selectors": ["app=beacon-python-demo"],
                "image": "{{.BeaconPythonImage}}",
                "image_pull_policy": "IfNotPresent",
                "envs": {
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "OTEL_SERVICE_NAME": "{fieldRef:metadata.labels['app']}",
                    "OTEL_RESOURCE_ATTRIBUTES": "pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE),host=$(NODE_NAME)",
                    "OTEL_EXPORTER_OTLP_ENDPOINT": "http://datakit-service.datakit.svc.cluster.local:9529/otel",
                    "OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf"
                }
            }
        ]
    }
}
```

これらのタグは DDTrace と共通です。`pod_name` と `pod_namespace` で Pod を、`host` でその Pod が稼働する Kubernetes ノードを検索できます。

`http/protobuf` では、エージェントが `/otel` にシグナルごとのパスを追加します。`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` を個別に設定する場合は、末尾が `/otel/v1/traces` の完全な URL を指定します。

アプリケーションの Pod から DataKit の gRPC ポートに接続できる場合、Java エージェントでは `OTEL_EXPORTER_OTLP_PROTOCOL=grpc` と `OTEL_EXPORTER_OTLP_ENDPOINT=http://datakit-service.datakit.svc.cluster.local:4317` を指定できます。

### ルールのフィールド {#beacon-rule-fields}

| フィールド | 説明 |
| --- | --- |
| `name` | ルール名。ログでの特定に使用するため、設定を推奨します |
| `language` | 必須。`java`、`python`、または `nodejs` を指定できます |
| `namespace_selectors` | Namespace の正規表現配列 |
| `label_selectors` | Pod Label Selector の配列 |
| `check_annotation` | 対応する言語のバージョン Annotation を Pod に要求するかどうか。デフォルトは `false` |
| `image` | 必須。アプリケーションのランタイムと互換性のある Beacon 注入イメージを指定します。 |
| `image_pull_policy` | 任意。`Always`、`IfNotPresent`、`Never`。未指定または不正な値は `Always` を使用します。[イメージの pull ポリシー](datakit-operator.md#image-pull-policy)を参照してください |
| `envs` | すべての通常のアプリケーションコンテナに注入する環境変数 |
| `resources` | init Container のリソース設定。未指定または無効な場合はデフォルト値を使用します |

### OTel、DDTrace との関係 {#beacon-probe-selection}

1 つの Pod に注入するトレーシングプローブは最大 1 種類で、Beacon → OTel → DDTrace の順に確認します。条件を満たすルールがない場合にのみ次のプローブに進みます。一部のアプリで OTel や DDTrace を使う場合は、Beacon ルールの範囲を絞るか、それらの Pod テンプレートで Beacon を無効にします。

同じプローブに複数のルールがある場合、Pod がセレクターとアノテーションの条件を満たす最初のルールを設定順に使います。

### Java のオプション機能 {#beacon-signals}

デフォルトではトレースのみを送信します。メトリクス、ログ、プロファイル、セキュリティ機能を有効にするには [Beacon Java ガイド](../beacon/java.md)を参照してください。DataKit にプロファイルを送るには、DataKit の Profile コレクターを有効にし、`OTEL_PROFILING_EXPORTER=datakit` と `OTEL_PROFILING_ENDPOINT` を設定します。

## Deployment の例 {#beacon-deployment}

この Deployment は `app=beacon-java-demo` で先ほどの Java ルールに一致します。実行時は自分の Java アプリのイメージを指定してください。

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: beacon-java-demo
  namespace: default
spec:
  replicas: 1
  selector:
    matchLabels:
      app: beacon-java-demo
  template:
    metadata:
      labels:
        app: beacon-java-demo
    spec:
      containers:
        - name: app
          image: registry.example.com/apps/java-demo:1.0.0
```

## 注入とトレースの確認 {#beacon-verify}

サンプルの Deployment が準備できたら、init コンテナの終了コードと JVM オプションを確認します。終了コードは `0` で、元の JVM オプションに `-javaagent:/beacon-auto-instrumentation-java/javaagent.jar` が 1 回だけ追加されます。

```shell
kubectl -n default rollout status deployment/beacon-java-demo
pod=$(kubectl -n default get pods -l app=beacon-java-demo -o jsonpath='{.items[0].metadata.name}')
kubectl -n default get pod "$pod" -o jsonpath='{.status.initContainerStatuses[?(@.name=="datakit-beacon-lib-init")].state.terminated.exitCode}{"\n"}'
kubectl -n default get pod "$pod" -o jsonpath='{.spec.containers[?(@.name=="app")].env[?(@.name=="JAVA_TOOL_OPTIONS")].value}{"\n"}'
kubectl -n default logs "$pod" -c app
```

Node.js ではアプリケーションコンテナの `NODE_OPTIONS` に `register.mjs` のプリロード指定があることを確認します。Python では `PYTHONPATH` のエージェントディレクトリと `OTEL_PYTHON_DISTRO=beacon` を確認します。計装対象のリクエストを送り、`app` ラベルの値をサービス名としてトレースを検索してください。Java の例では `beacon-java-demo` です。

注入されない場合や init コンテナが失敗する場合は[共通のトラブルシューティング](datakit-operator.md#debug)を参照してください。 注入済みでもトレースが届かない場合は、DataKit コレクター、OTLP アドレス、既存の `OTEL_*` または JVM の `-D` 引数を確認してください。ロールバックする場合は Beacon ルールを無効にするか `admission.datakit/beacon.enabled: "false"` を設定し、Pod を再作成します。

### init コンテナの権限 {#beacon-init-permissions}

Beacon の init コンテナは非 root ユーザー（デフォルトの UID/GID は `65532`）で動作します。カスタムイメージでは、そのユーザーにプローブファイルの読み取り権限が必要です。

### 読み取り専用のルートファイルシステム {#beacon-writable-tmp}

読み取り専用のルートファイルシステムで Beacon Java 1.3.4 が `Failed to open embedded extensions` を出す場合は、Java コンテナに書き込み可能な一時ディレクトリを用意します。たとえば `/tmp` に `emptyDir` をマウントします。

## よくある質問（FAQ） {#beacon-faq}

### Pod 作成時にどのように注入されますか？ {#beacon-injection}

Operator は init コンテナ `datakit-beacon-lib-init` を追加し、選択した言語のエージェントを `datakit-beacon-auto-instrument` EmptyDir にコピーします。アプリケーションコンテナはこのボリュームを読み取り専用でマウントし、プロセスの起動時にエージェントをロードします。

ルールの `language` と `envs` は Pod 内のすべての通常のアプリコンテナに適用されます。アプリコンテナで明示した同名の環境変数が優先されます。コンテナとルールの両方が `OTEL_RESOURCE_ATTRIBUTES` を文字列で指定した場合、Operator はコンテナ側の属性を保持し、不足しているキーをルールの定義順に追加します。既存のプローブや起動オプションが原因で注入がスキップされた場合は、Operator のログで理由を確認します。

### Java コンテナにはどのような変更がありますか？ {#beacon-java-startup}

Java コンテナは `/beacon-auto-instrumentation-java` にボリュームをマウントします。Operator はイメージ内の `/javaagent.jar` をボリュームにコピーし、`JAVA_TOOL_OPTIONS` に `-javaagent:/beacon-auto-instrumentation-java/javaagent.jar` を追加します。

アプリがすでに APM エージェントを手動で読み込んでいる場合は、Pod テンプレートに `admission.datakit/tracing.enabled: "false"` を設定してトレーシングの自動注入を無効にします。

### Node.js コンテナにはどのような変更がありますか？ {#beacon-nodejs}

Node.js コンテナは `/beacon-auto-instrumentation-nodejs` に共有ボリュームをマウントします。Operator は `NODE_OPTIONS` に次のプリロードオプションを追加します。

```text
--import=/beacon-auto-instrumentation-nodejs/node_modules/@beacon-observability/nodejs/register.mjs
```

[Beacon Node.js ガイド](../beacon/nodejs.md)

### Python コンテナにはどのような変更がありますか？ {#beacon-python}

Operator は `PYTHONPATH` 経由で `sitecustomize.py` を読み込み、`OTEL_PYTHON_DISTRO` と `OTEL_PYTHON_CONFIGURATOR` に `beacon` を設定します。起動時に Python が `site` モジュールと環境変数を読み込めるようにしてください。

[Beacon Python ガイド](../beacon/python.md)

:material-bullhorn-outline: DDTrace は Datadog が開始し、オープンソースとして公開したトレーシングプロジェクトです。著作権は Datadog およびその他の貢献者に帰属します。<<<custom_key.brand_name>>> は DDTrace のデータ受信をサポートしています。DDTrace の使用には、該当プロジェクトのオープンソースライセンスが適用されます。
