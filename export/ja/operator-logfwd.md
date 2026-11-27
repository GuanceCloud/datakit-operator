# DataKit Operator による logfwd の注入

logfwd はサイドカー経由でアプリのログファイルを転送します。Operator が注入した `datakit-logfwd` が共有ディレクトリを読み、DataKit の `logfwdserver` に送信します。ノード上の DataKit で直接収集するには[ログ設定の注入](operator-logging.md)を参照してください。

Operator のルールでサイドカーを注入する Pod を選び、`ClusterLoggingConfig` で収集するファイルを指定します。以下の動的設定の例は Operator v1.7.2 以降で利用できます。

```mermaid
sequenceDiagram
    participant App as アプリケーションコンテナ
    participant Sidecar as logfwd Sidecar
    participant Operator as DataKit Operator
    participant CRD as ClusterLoggingConfig
    participant DataKit as DataKit logfwdserver

    Operator->>Sidecar: Pod 作成時に注入
    Operator->>CRD: 設定を監視してキャッシュ
    Sidecar->>Operator: 一致する設定を定期取得
    Sidecar->>App: 共有ディレクトリのログを読み取り
    Sidecar->>DataKit: ログを送信
```

## 前提条件 {#prerequisites}

- [DataKit Operator をインストール](datakit-operator.md#install)し、DataKit で `logfwdserver` を有効にします。
- DataKit Service で `9533` が公開され、アプリケーション Pod から DataKit へアクセスできること。
- 動的設定を使用する場合は、クラスターに `logging.datakits.io/v1alpha1 ClusterLoggingConfig` CRD がインストールされ、Operator の ServiceAccount に `get`、`list`、`watch` 権限があること。

旧環境については [v1.6.x 以前の logfwd](operator-v1.6.0-logfwd.md) を参照してください。

## Operator の設定 {#datakit-operator-inject-logfwd-instructions}

Operator の `admission_inject_v2.logfwds` にルールを設定します。デフォルトルールの対象は `default` 名前空間です。その中の一部のアプリだけに注入するには、デフォルトルールにラベル条件を追加します。以下の例は `middleware` 名前空間で既存ラベル `app=logging` を持つ Pod を選び、`/var/log/app` を共有します。アプリに合わせてルールの名前空間、ラベル、ログディレクトリを変更してください。

```json
{
    "admission_inject_v2": {
        "logfwds": [
            {
                "name": "logfwd-app",
                "namespace_selectors": ["^middleware$"],
                "label_selectors": ["app=logging"],
                "check_annotation": false,
                "image": "{{.LogfwdImage}}",
                "envs": {
                    "LOGFWD_DATAKIT_HOST": "datakit-service.datakit.svc",
                    "LOGFWD_DATAKIT_PORT": "9533",
                    "LOGFWD_DATAKIT_OPERATOR_ENDPOINT": "datakit-operator.datakit.svc:443",
                    "LOGFWD_GLOBAL_SERVICE": "{fieldRef:metadata.labels['app']}",
                    "LOGFWD_POD_NAME": "{fieldRef:metadata.name}",
                    "LOGFWD_POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "LOGFWD_POD_IP": "{fieldRef:status.podIP}"
                },
                "log_configs": "",
                "log_volume_paths": ["/var/log/app"]
            }
        ]
    }
}
```

| フィールド | 説明 |
| --- | --- |
| `name` | ルール名。ログでの特定に使用するため、設定を推奨します |
| `namespace_selectors` | Namespace の正規表現配列 |
| `label_selectors` | Pod Label Selector の配列 |
| `check_annotation` | 旧方式との互換性を保つスイッチ。`true` の場合は `admission.datakit/logfwd.instances` も必要です |
| `image` | logfwd Sidecar のイメージ |
| `envs` | Sidecar の環境変数 |
| `log_configs` | 省略可能な静的ログ設定の JSON 文字列 |
| `log_volume_paths` | アプリケーションコンテナと Sidecar の間で共有するログディレクトリ |
| `resources` | Sidecar のリソース設定。未指定または無効な場合はデフォルト値を使用します |

Operator は名前空間とラベルの条件を満たす最初のルールを選びます。`check_annotation: false` ならワークロードの YAML を変更せずに自動注入できます。`true` なら Pod テンプレートに `admission.datakit/logfwd.instances` も必要で、なければ注入をスキップします。個別に無効にするには Pod テンプレートに `admission.datakit/logfwd.enabled: "false"` を設定します。

### 環境変数 {#envs}

| 環境変数 | 説明 |
| --- | --- |
| `LOGFWD_DATAKIT_HOST` | アプリの Pod から接続できる DataKit のホスト名または IP。例では Service の DNS 名を使用 |
| `LOGFWD_DATAKIT_PORT` | DataKit の `logfwdserver` ポート。デフォルトは `9533` |
| `LOGFWD_DATAKIT_OPERATOR_ENDPOINT` | CRD 設定を動的に取得するための Operator アドレス。プロトコルを省略すると `https://` が自動的に使用されます |
| `LOGFWD_GLOBAL_SOURCE` | すべてのログ設定の `source` を上書き |
| `LOGFWD_GLOBAL_SERVICE` | 個別設定に `service` がない場合に使用するグローバル値 |
| `LOGFWD_GLOBAL_STORAGE_INDEX` | すべてのログ設定の `storage_index` を上書き |
| `LOGFWD_GLOBAL_FROM_BEGINNING_THRESHOLD_SIZE` | ファイル先頭からの収集に使用するグローバルしきい値。単位はバイト |
| `LOGFWD_POD_NAME` | `pod_name` タグへ書き込み |
| `LOGFWD_POD_NAMESPACE` | `namespace` タグへ書き込み |
| `LOGFWD_POD_IP` | `pod_ip` タグへ書き込み |

### 設定ソース {#log-configs}

収集タスクの管理場所を選びます。

- **一元管理（推奨）**。[`ClusterLoggingConfig` の例](operator-logfwd.md#crd-config)のようにファイルパスとソースを指定します。`LOGFWD_DATAKIT_OPERATOR_ENDPOINT` を設定し、`log_configs` は空にします。サイドカーは 60 秒ごとに設定を取得します。
- **固定タスク**。Operator ルールの `log_configs` に JSON 配列を文字列として指定します。静的設定のみを使う場合は動的設定の取得先を省略します。
- **旧環境との互換性**。Pod テンプレートの `admission.datakit/logfwd.instances` で引き続きタスクを指定できます。空でない `log_configs` があれば、静的タスクにはそちらが優先されます。

静的な `log_configs` の例：

```json
{
    "log_configs": "[{\"type\":\"file\",\"path\":\"/var/log/app/*.log\",\"source\":\"app\",\"service\":\"checkout\"}]"
}
```

### ログディレクトリ {#volume-paths}

`log_volume_paths` には Sidecar が読み取るディレクトリを指定します。例：

```json
{
    "log_volume_paths": ["/var/log/app", "/data/log"]
}
```

- アプリケーションコンテナで対象パスに EmptyDir がすでにマウントされている場合、Operator は同じボリュームを Sidecar に読み取り専用でマウントします。
- 対応するマウントがない場合、Operator は EmptyDir を作成し、すべての通常のアプリケーションコンテナと Sidecar にマウントします。
- 同じパスで EmptyDir 以外が使用されている場合、Operator は競合を記録し、そのパスをスキップします。
- マウントの競合を避けるため、親ディレクトリと子ディレクトリを同時に指定しないでください。

すでに共有しているディレクトリの収集設定は CRD の更新で反映されます。新しいディレクトリを収集する場合は `log_volume_paths` に追加し、Pod を再作成してサイドカーから読み取れるようにします。

## ClusterLoggingConfig {#crd-config}

以下を `app-logs.yaml` に保存し、`kubectl apply -f app-logs.yaml` を実行します。Operator のルールはサイドカーを注入する Pod を選びます。このリソースは同じ名前空間とラベルで Pod を選び、サイドカーが読むファイルを指定します。

```yaml
apiVersion: logging.datakits.io/v1alpha1
kind: ClusterLoggingConfig
metadata:
  name: app-logs
spec:
  selector:
    namespaceRegex: "^middleware$"
    podLabelSelector: "app=logging"
  podTargetLabels:
    - app
  configs:
    - type: file
      source: app
      service: checkout
      path: /var/log/app/*.log
```

Operator リポジトリは、この CRD をインストールしません。全フィールドと CRD のインストール方法については、[Kubernetes コンテナログの CRD 設定](../integrations/container-log-for-k8s-crd.md)を参照してください。

### ログの出力カテゴリ {#output-categories}

Operator v1.10.1 以降では、`spec.configs[].output_categories` で logfwd の出力カテゴリを指定できます。このフィールドを使う前に、新しい CRD を適用し、logfwd サイドカーと受信側の DataKit を `2.20.0` に更新してください。カスタム注入ルールを使っている場合は、ルール内の logfwd イメージを更新してからアプリケーションの Pod を再作成します。

- フィールドを省略するか `["logging"]` を指定すると、通常ログだけに出力します。
- `["security_logging"]` を指定すると、セキュリティログだけに出力します。
- `["logging", "security_logging"]` を指定すると、両方のカテゴリに出力します。
- 空の配列 `[]` を明示すると、新しい CRD の検証で拒否されます。

## Deployment の例 {#inject-logfwd-example}

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: logging-demo
  namespace: middleware
spec:
  replicas: 1
  selector:
    matchLabels:
      app: logging
  template:
    metadata:
      labels:
        app: logging
    spec:
      containers:
        - name: app
          image: busybox:1.36
          command: ["sh", "-c"]
          args:
            - mkdir -p /var/log/app; while true; do date -u '+%Y-%m-%dT%H:%M:%SZ sample log' >> /var/log/app/app.log; sleep 5; done
```

例で使う `middleware` 名前空間を用意します。Operator の ConfigMap を直接変更した場合は Operator を再起動してからアプリの Pod を作成または再作成します。例では 5 秒ごとに `/var/log/app/app.log` に 1 行書き込みます。

```shell
kubectl -n middleware get pods -l app=logging -o custom-columns='POD:.metadata.name,CONTAINERS:.spec.containers[*].name'
kubectl -n middleware exec deployment/logging-demo -c app -- tail -n 1 /var/log/app/app.log
kubectl -n middleware logs deployment/logging-demo -c datakit-logfwd
```

新しい Pod に `datakit-logfwd` があり、アプリのファイルに `sample log` があることを確認します。ログ画面で `source=app` に絞り込んで該当行を探してください。表示されない場合は DataKit の `9533` ポートへの接続と `ClusterLoggingConfig` の条件を確認します。
