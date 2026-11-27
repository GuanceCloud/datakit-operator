# DataKit Operator によるログ収集設定の注入

ノード上の DataKit でログを直接収集する場合は、Operator で新しい Pod に `datakit/logs` アノテーションを設定できます。ファイルログにはルールに応じたディレクトリをマウントし、標準出力にはアノテーションだけを設定します。

[Operator をインストール](datakit-operator.md#install)し、DataKit の[コンテナログ収集](../integrations/container-log.md)を有効にします。サイドカー経由でファイルログを転送する場合は [logfwd](operator-logfwd.md) を使います。

## Operator の設定 {#logging-config}

Operator の `admission_mutate.loggings` にルールを設定します。名前空間とラベルの両方の一致が必要です。以下の例は `middleware` 名前空間と Pod の既存ラベル `app=direct-logs` を使います。ワークロードの YAML にラベルやアノテーションを追加する必要はありません。

```json
{
    "admission_mutate": {
        "loggings": [
            {
                "namespace_selectors": ["^middleware$"],
                "label_selectors": ["app=direct-logs"],
                "config": "[{\"disable\":false,\"type\":\"file\",\"path\":\"/var/log/app/*.log\",\"source\":\"logging-demo\"}]"
            }
        ]
    }
}
```

| フィールド | 説明 |
| --- | --- |
| `namespace_selectors` | Namespace の正規表現配列。マッチ可能な項目を1つ以上指定する必要があります |
| `label_selectors` | Pod Label Selector の配列。マッチ可能な項目を1つ以上指定する必要があります |
| `config` | `datakit/logs` に書き込む JSON 配列文字列 |

各リストでは 1 件一致すれば対象になります。複数のルールに一致する場合は設定順で最初のものを使います。

`config` には JSON 配列を文字列として指定します。例では `/var/log/app/*.log` をソース `logging-demo` として収集します。

## 注入結果 {#logging-injection-result}

前述の例に一致する Pod には、Operator により次の内容が追加されます。

```yaml
metadata:
  annotations:
    datakit/logs: '[{"disable":false,"type":"file","path":"/var/log/app/*.log","source":"logging-demo"}]'
spec:
  containers:
    - name: app
      volumeMounts:
        - name: datakit-logs-volume-0
          mountPath: /var/log/app
  volumes:
    - name: datakit-logs-volume-0
      emptyDir: {}
```

Operator は通常のアプリコンテナで `emptyDir` マウントを再利用または作成します。Pod にすでに `datakit/logs` があれば、既存の設定とマウントを維持します。

## Deployment の例 {#logging-example}

`middleware` 名前空間で次の Deployment を実行します。コンテナは 5 秒ごとに `/var/log/app/app.log` に書き込み、上のルールに従って収集設定とマウントが追加されます。

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: direct-logs
  namespace: middleware
spec:
  replicas: 1
  selector:
    matchLabels:
      app: direct-logs
  template:
    metadata:
      labels:
        app: direct-logs
    spec:
      containers:
        - name: app
          image: busybox:1.36
          command: ["sh", "-c"]
          args:
            - mkdir -p /var/log/app; while true; do date -u '+%Y-%m-%dT%H:%M:%SZ sample log' >> /var/log/app/app.log; sleep 5; done
```

Operator の ConfigMap を直接変更した後は Operator を再起動し、対象の Pod を作成または再作成します。新しい Pod のアノテーションとアプリが書き込むファイルを確認します。

```shell
kubectl -n middleware get pod -l app=direct-logs -o yaml
kubectl -n middleware exec deployment/direct-logs -c app -- tail -n 1 /var/log/app/app.log
```

新しい Pod に `datakit/logs` と `/var/log/app` マウントがあることを確認します。ログ画面で `source=logging-demo` に絞り込むと、ファイルの `sample log` が表示されます。
