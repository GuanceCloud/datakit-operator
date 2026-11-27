# DataKit Operator による Flameshot の注入

DataKit Operator は [:octicons-tag-24: v1.7.0](operator-changelog.md#cl-1.7.0) 以降、Flameshot Sidecar の注入をサポートします。Flameshot はスケジュールまたはリソースしきい値に基づいて Java、Python、および Go アプリケーションの Profiling データを収集し、旧方式の Profiler 注入を置き換えます。

## 前提条件 {#flameshot-prerequisites}

- [DataKit Operator をインストール](datakit-operator.md#install)し、クラスターに [DataKit](https://docs.<<<custom_key.brand_main_domain>>>/datakit/datakit-daemonset-deploy/){:target="_blank"} をデプロイします。
- DataKit で [Profile コレクター](https://docs.<<<custom_key.brand_main_domain>>>/datakit/datakit-daemonset-deploy/#using-k8-env){:target="_blank"} が有効になっていること。
- 対象 Pod のセキュリティポリシーで、Sidecar への `SYS_PTRACE` capability の追加が許可されていること。

## Operator の設定 {#flameshot-usage}

Operator の `admission_inject_v2.flameshots` で、`namespace_selectors` と `label_selectors` に注入対象の Pod、`processes` にサンプリングするプロセスを指定します。配布テンプレートのルールは `default` のみを対象とし、`processes` は空です。そこで有効にするには、このルールを編集するか、より具体的なルールを前に置きます。

```json
{
    "admission_inject_v2": {
        "flameshots": [
            {
                "name": "flameshot-java",
                "namespace_selectors": ["^production$"],
                "label_selectors": ["app=java-demo"],
                "image": "{{.FlameshotImage}}",
                "envs": {
                    "FLAMESHOT_DATAKIT_ADDR": "http://datakit-service.datakit:9529/profiling/v1/input",
                    "FLAMESHOT_PROFILING_PATH": "/flameshot-data",
                    "FLAMESHOT_HTTP_LOCAL_IP": "{fieldRef:status.podIP}",
                    "FLAMESHOT_HTTP_LOCAL_PORT": "8089"
                },
                "processes": "[{\"service\":\"java-demo\",\"language\":\"java\",\"command\":\"^java\\\\b.*app\\\\.jar$\",\"events\":\"cpu\",\"duration\":\"30s\",\"cpu_usage_percent\":80}]",
                "enable_prometheus_annotations": true
            }
        ]
    }
}
```

この例は `production` 名前空間で既存の `app=java-demo` ラベルを持つ Pod を選びます。両方の条件に一致する必要があります。ワークロードに専用ラベルやバージョンアノテーションを追加する必要はありません。

| フィールド | 説明 |
| --- | --- |
| `name` | ルール名。ログでの特定に使用するため、設定を推奨します |
| `namespace_selectors` | Namespace の正規表現配列 |
| `label_selectors` | Pod Label Selector の配列 |
| `image` | Flameshot Sidecar のイメージ |
| `envs` | Sidecar の環境変数 |
| `processes` | **必須**かつ空にできません。プロセスのマッチングと収集ポリシーを指定する JSON 配列文字列 |
| `enable_prometheus_annotations` | Flameshot のメトリクス収集用 Annotation を自動追加するかどうか。デフォルトは `false` |
| `resources` | Sidecar のリソース設定。未指定または無効な場合はデフォルト値を使用します |

`FLAMESHOT_PROFILING_PATH` と有効な `FLAMESHOT_HTTP_LOCAL_PORT` は、注入に必須です。いずれかがない場合や `processes` が空の場合、Operator は注入をスキップして warning を記録します。

Flameshot は最初に一致するルールを使います。個別に対象から外すには、Pod テンプレートに `admission.datakit/flameshot.enabled: "false"` を指定します。

## 注入結果 {#flameshot-injection-result}

新しい Pod には `datakit-flameshot` サイドカーが追加され、プロセス名前空間が共有されます。サイドカーは `SYS_PTRACE` で対象プロセスにアクセスし、共有する `FLAMESHOT_PROFILING_PATH` ディレクトリからサンプリングファイルを読み取ります。Pod の `restartPolicy` は `Always` になります。

## 収集設定 {#envs}

この例は Java プロセスの CPU 使用率が 80% に達すると 30 秒間サンプリングし、サービス名を `java-demo` とします。定期実行する場合は `envs` の `FLAMESHOT_AUTO_PROFILING` に `5m` などを指定します。`processes` のコマンドの正規表現とサービス名はアプリに合わせて変更してください。

| 環境変数 | 説明 |
| --- | --- |
| `FLAMESHOT_DATAKIT_ADDR` | DataKit の Profiling 受信アドレス |
| `FLAMESHOT_MONITOR_INTERVAL` | プロセスとリソースの監視間隔 |
| `FLAMESHOT_LOG_LEVEL` | Flameshot のログレベル |
| `FLAMESHOT_PROFILING_PATH` | Profiling 一時ファイルの共有ディレクトリ。注入に必須 |
| `FLAMESHOT_HTTP_LOCAL_IP` | Flameshot HTTP のリッスン IP |
| `FLAMESHOT_HTTP_LOCAL_PORT` | Flameshot HTTP とメトリクスのポート。注入に必須 |
| `FLAMESHOT_SERVICE` | すべてのプロセスルールの service を上書き |
| `FLAMESHOT_TAGS` | グローバル Profiling タグ |
| `FLAMESHOT_POD_CPU_LIMIT` | Pod の CPU limit。CPU コアの 1/1000 単位 |
| `FLAMESHOT_POD_MEM_LIMIT` | Pod のメモリー limit。単位は MiB |

言語別のプロセスの選択、イベント、しきい値は [Flameshot ガイド](../integrations/flameshot.md)を参照してください。

### Prometheus Annotation {#prom-anno}

Flameshot 自身のメトリクスも収集する場合は、DataKit の KubernetesPrometheus で Pod アノテーションの自動検出を有効にし、ルールに `enable_prometheus_annotations: true` を指定します。Operator が次のアノテーションを Pod に追加します。プロファイリング自体には不要です。

```yaml
prometheus.io/scrape: "true"
prometheus.io/port: "8089"
prometheus.io/scheme: "http"
prometheus.io/path: "/metrics"
prometheus.io/param_measurement: "flameshot"
```

ポートには `FLAMESHOT_HTTP_LOCAL_PORT` の値が使用されます。Pod に `prometheus.io/` で始まる Annotation が1つでも存在する場合、Operator はユーザー設定を維持し、前述の Annotation を追加しません。

## Deployment の例 {#flameshot-example}

`production` 名前空間を用意します。この例は `java -jar /app/app.jar` で起動するアプリを想定しています。実際のイメージと起動コマンドを使い、Operator ルールの `command` の正規表現も合わせてください。

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: java-demo
  namespace: production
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
          command: ["java", "-jar", "/app/app.jar"]
```

Operator の ConfigMap を直接変更した場合は、Operator を再起動して対象の Pod を作成または再作成します。サイドカーが注入されたことを確認します。

```shell
kubectl -n production get pod -l app=java-demo -o jsonpath='{.items[0].spec.containers[*].name}'
kubectl -n production logs -l app=java-demo -c datakit-flameshot
```

コンテナ一覧に `datakit-flameshot` があることを確認します。CPU しきい値に達してサンプリングが完了したら、<<<custom_key.brand_name>>> の Profiling 画面でサービス `java-demo` を検索します。データがなければ、対象コマンド、しきい値、サイドカーから DataKit への接続を確認します。
