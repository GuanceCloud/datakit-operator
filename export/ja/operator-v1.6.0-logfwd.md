# v1.6.x 以前の logfwd の使用方法

このページは旧方式の `instances` アノテーションを使う環境向けです。現行版では [logfwd の導入手順](operator-logfwd.md)を参照してください。

DataKit の `logfwdserver` を有効にし、Pod から `datakit_addr` の `9533` ポートに接続できることを確認します。Deployment の `spec.template.metadata.annotations` に `admission.datakit/logfwd.instances` を設定します。このアノテーションでサイドカーを有効にし、収集タスクを JSON 配列の文字列として渡します。

```json
[
    {
        "datakit_addr": "datakit-service.datakit.svc:9533",
        "loggings": [
            {
                "logfiles": ["/var/log/app/*.log"],
                "ignore": [],
                "source": "app",
                "service": "checkout",
                "pipeline": "app.p",
                "character_encoding": "",
                "multiline_match": "^\\d{4}-\\d{2}-\\d{2}",
                "tags": {
                    "env": "production"
                }
            }
        ]
    }
]
```

主なフィールドは次のとおりです。

| フィールド | 説明 |
| --- | --- |
| `datakit_addr` | DataKit `logfwdserver` のアドレス |
| `logfiles` | ファイルの絶対パスの配列。glob を使用できます |
| `ignore` | 除外するファイルパスの配列。glob を使用できます |
| `source` | ログのソース |
| `service` | サービス名。空の場合は `source` を使用します |
| `pipeline` | DataKit 側の Pipeline ファイル名 |
| `character_encoding` | 文字エンコーディング。通常は空にして自動検出します |
| `multiline_match` | 複数行ログの先頭行を判定する正規表現。JSON 内ではバックスラッシュをエスケープする必要があります |
| `tags` | ログに追加するタグ |

## Deployment の例 {#datakit-operator-inject-logfwd-example}

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: logging-demo
spec:
  replicas: 1
  selector:
    matchLabels:
      app: logging-demo
  template:
    metadata:
      labels:
        app: logging-demo
      annotations:
        admission.datakit/logfwd.instances: '[{"datakit_addr":"datakit-service.datakit.svc:9533","loggings":[{"logfiles":["/var/log/app/*.log"],"source":"app"}]}]'
    spec:
      containers:
        - name: app
          image: busybox:1.36
          command: ["sh", "-c"]
          args:
            - mkdir -p /var/log/app; while true; do date >> /var/log/app/app.log; sleep 1; done
```

作成後、次のコマンドを実行します。

```shell
kubectl get pod -l app=logging-demo -o jsonpath='{.items[0].spec.containers[*].name}'
```

コンテナ一覧に `datakit-logfwd` があることを確認し、ログ画面で `source=app` を検索します。アノテーションを変更したら Pod を再作成します。
