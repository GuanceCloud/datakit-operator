# DataKit Operator による DDTrace の注入

DataKit Operator は Pod の作成時に DDTrace 自動計装を注入し、Java、Python、PHP、および Node.js をサポートします。Operator は Pod に `datakit-lib-init` init Container と共有ボリューム `/datadog-lib` を追加し、すべての通常のアプリケーションコンテナの起動環境を変更します。既存の Pod は変更されないため、反映するには再作成が必要です。

## 使用方法 {#datakit-operator-inject-lib-usage}

[DataKit Operator をインストール](datakit-operator.md#install)し、DataKit の [DDTrace コレクター](../integrations/ddtrace.md)を有効にします。アプリケーション Pod から DataKit の HTTP ポート（デフォルトは `9529`）に接続できることを確認してください。

### 注入方式を選ぶ {#ddtrace-injection-modes}

Operator の YAML の `admission_inject_v2.ddtraces` で対象を選びます。`namespace_selectors` は名前空間、`label_selectors` は Pod の既存ラベルを照合します。少なくとも一方を指定します。指定した各リストで 1 件以上の一致が必要です。詳細は[セレクターの書き方](datakit-operator.md#selectors-injection)を参照してください。

| 用途 | Operator のルール | ワークロード側の設定 |
| --- | --- | --- |
| [運用側で一括注入](operator-ddtrace.md#ddtrace-config) | `check_annotation: false`（フィールドのデフォルト）とし、`image` でバージョンを指定します。 | ワークロードの YAML は変更不要です。Pod にバージョンアノテーションがあっても、ルールのイメージが使われます。 |
| [ワークロードごとに有効化](operator-ddtrace.md#check-annotation-config) | 同じルールでセレクターを維持し、`check_annotation: true` にします。 | 対象 Deployment の `spec.template.metadata.annotations` に言語別のバージョンアノテーションを設定します。既存の値もそのまま使えます。セレクターの対象外の Pod は、アノテーションを追加してもこのルールに一致しません。 |

### サポート範囲とイメージ {#ddtrace-lib-image-selection}

| 言語 | アプリケーションランタイム | デフォルトイメージ |
| --- | --- | --- |
| Java | DDTrace Java Agent が対応する JVM | `{{.DDTraceJavaImage}}` |
| Python | Python 3.7 | `{{.DDTracePython37Image}}` |
| Python | Python 3.8 | `{{.DDTracePython38Image}}` |
| Python | Python 3.9～3.14 | `{{.DDTracePythonImage}}` |
| PHP | Linux GNU または musl | `{{.DDTracePHPImage}}` |
| Node.js | Node.js 16 | `{{.DDTraceNodeJS16Image}}` |
| Node.js | Node.js 18～25 | `{{.DDTraceNodeJSImage}}` |

イメージのバージョンは、アプリケーションコンテナの言語ランタイムと互換性がある必要があります。オフライン環境ではイメージをプライベートレジストリへ同期し、ルールの `image` に完全なアドレスを指定できます。

PHP アプリのイメージが glibc なら `php_loader_flavor` に `linux-gnu`、Alpine などの musl なら `linux-musl` を指定します。Operator は libc を検出せず、未指定または無効な値では `linux-gnu` を使います。

### ルールの設定 {#ddtrace-config}

Operator の `admission_inject_v2.ddtraces` に既存の順序を維持してルールを追加します。この Java ルールは `default` 名前空間の既存ラベル `app=java-demo` に一致する Pod を選びます。

配布テンプレートの `ddtraces` はデフォルトで `[]` です。デフォルト設定では先にルールを追加してください。Pod のアノテーションだけでは DDTrace は有効になりません。

```json
{
    "admission_inject_v2": {
        "ddtraces": [
            {
                "name": "ddtrace-java",
                "language": "java",
                "namespace_selectors": ["^default$"],
                "label_selectors": ["app=java-demo"],
                "check_annotation": false,
                "image": "{{.DDTraceJavaImage}}",
                "envs": {
                    "DD_AGENT_HOST": "datakit-service.datakit.svc.cluster.local",
                    "DD_TRACE_AGENT_PORT": "9529",
                    "DD_JMXFETCH_STATSD_HOST": "datakit-service.datakit.svc.cluster.local",
                    "DD_JMXFETCH_STATSD_PORT": "8125",
                    "DD_SERVICE": "{fieldRef:metadata.labels['app']}",
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "DD_TAGS": "pod_name:$(POD_NAME),pod_namespace:$(POD_NAMESPACE),host:$(NODE_NAME)"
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

他の言語ではルールをコピーし、`name`、`language`、セレクター、`image` を変更します。[イメージ表](operator-ddtrace.md#ddtrace-lib-image-selection)からランタイムに合うものを選び、Java 専用の `DD_JMXFETCH_STATSD_HOST` と `DD_JMXFETCH_STATSD_PORT` を削除します。PHP では libc に合わせて `php_loader_flavor` も設定します。

| フィールド | 説明 |
| --- | --- |
| `name` | ルール名。ログでの特定に使用するため、設定を推奨します |
| `language` | 必須。`java`、`python`、`php`、または `nodejs` を指定できます |
| `namespace_selectors` | Namespace の正規表現配列 |
| `label_selectors` | Pod Label Selector の配列 |
| `check_annotation` | 対応する言語のバージョン Annotation を Pod に要求するかどうか。デフォルトは `false` |
| `image` | 必須。言語ライブラリ用 init Container のイメージ |
| `envs` | すべての通常のアプリケーションコンテナに注入する環境変数 |
| `resources` | init Container のリソース設定。未指定または無効な場合はデフォルト値を使用します |
| `php_loader_flavor` | PHP だけで使用。`linux-gnu` または `linux-musl` を指定できます |

## 注入方法 {#ddtrace-injection}

| 言語 | Operator によるアプリケーションコンテナの変更 |
| --- | --- |
| Java | `/datadog-lib` をマウントし、`JAVA_TOOL_OPTIONS` に `-javaagent:/datadog-lib/dd-java-agent.jar` を追加 |
| Python | `/datadog-lib` をマウントし、`/datadog-lib/` を `PYTHONPATH` の先頭に追加 |
| PHP | `/datadog-lib` をマウントし、`DD_LOADER_PACKAGE_PATH` と `PHP_INI_SCAN_DIR` を設定して `dd_library_loader.ini` を読み込み |
| Node.js | `/datadog-lib` をマウントし、`NODE_OPTIONS` に `--require=/datadog-lib/node_modules/dd-trace/init` を追加 |

Operator は既存の起動オプションを保持します。競合によって注入がスキップされた場合は、Operator のログを確認してください。

ルール内の通常の環境変数は、アプリケーションコンテナにある同名の変数を上書きしません。`DD_TAGS` は例外で、両方が通常の文字列の場合は Operator がタグをマージします。

## Annotation とバージョン {#check-annotation-config}

特定のワークロードで DDTrace を無効にするには、Pod テンプレートに `admission.datakit/ddtrace.enabled: "false"` を設定します。`"true"` でもセレクターとルールが要求するバージョンアノテーションの条件は適用されます。すべてのトレーシングプローブを無効にするには `admission.datakit/tracing.enabled: "false"` を設定します。

ルールで `check_annotation: true` を設定した場合、Pod には対応する言語のバージョン Annotation も必要です。

| 言語 | バージョン Annotation |
| --- | --- |
| Java | `admission.datakit/java-lib.version` |
| Python | `admission.datakit/python-lib.version` |
| PHP | `admission.datakit/php-lib.version` |
| Node.js | `admission.datakit/nodejs-lib.version` |

空でないバージョン値は `image` のタグを置き換えます。レジストリとイメージ名は維持されます。

たとえば、`default` の `app=java-demo` を持つ Java ワークロードごとに有効にするには、上のルールの `check_annotation` を `true` にし、対象 Deployment の Pod テンプレートでバージョンを指定します。

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/java-lib.version: "v1.60.4-ext"
```

### Beacon、OTel との関係 {#ddtrace-probe-selection}

1 つの Pod に注入するトレーシングプローブは最大 1 種類で、Beacon → OTel → DDTrace の順に確認します。条件を満たすルールがない場合にのみ次のプローブに進みます。Beacon や OTel の対象でもあるアプリで DDTrace を使うには、対象が重なる上位ルールすべての範囲を絞ります。または Pod テンプレートで必要に応じて `admission.datakit/beacon.enabled: "false"` と `admission.datakit/otel.enabled: "false"` を設定します。

同じプローブに複数のルールがある場合、Pod がセレクターとアノテーションの条件を満たす最初のルールを設定順に使います。

## Deployment の例 {#anno-demo}

この Deployment は先ほどの Java ルールに一致します。適用する前に、`example/java-demo:1.0.0` を自分の Java アプリケーションイメージに置き換えてください。

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: java-demo
  namespace: default
spec:
  replicas: 1
  selector:
    matchLabels:
      app: java-demo
  template:
    metadata:
      labels:
        app: java-demo
    spec:
      containers:
        - name: app
          image: example/java-demo:1.0.0
```

このワークロードで DDTrace の注入を無効にするには、Pod テンプレートに次のアノテーションを追加します。

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/ddtrace.enabled: "false"
```

## 検証とトラブルシューティング {#ddtrace-verify}

ConfigMap を直接変更した場合は、先に Operator を再起動します。アプリケーション Pod を再作成してから、各 Pod の init コンテナを確認します。

```shell
kubectl -n default get pods -l app=java-demo \
  -o custom-columns='POD:.metadata.name,INIT:.spec.initContainers[*].name'
```

`INIT` 列に `datakit-lib-init` があれば、プローブが注入されています。アプリケーションにリクエストを送信し、APM のトレース一覧でサービス名 `java-demo` を指定して絞り込みます。

注入されない場合や init コンテナが失敗する場合は[共通のトラブルシューティング](datakit-operator.md#debug)を参照してください。

- init Container は成功するが Trace がない：アプリケーションプロセスが注入された起動環境を維持していることと、`DD_AGENT_HOST` および `DD_TRACE_AGENT_PORT` へ接続できることを確認してください。
- PHP の起動に失敗する：アプリケーションイメージが glibc と musl のどちらを使用しているかを確認し、正しい `php_loader_flavor` を設定してください。

:material-bullhorn-outline: DDTrace は Datadog が開始し、オープンソースとして公開したトレーシングプロジェクトです。著作権は Datadog およびその他の貢献者に帰属します。<<<custom_key.brand_name>>> は DDTrace のデータ受信をサポートしています。DDTrace の使用には、該当プロジェクトのオープンソースライセンスが適用されます。
