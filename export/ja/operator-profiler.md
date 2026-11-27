# 旧方式の Profiler 注入

???+ warning "Profiler 注入は旧バージョンとの互換性を保つための機能です"
    新規導入には [Flameshot](operator-flameshot.md) を使用してください。Flameshot ではプロセスごとに計測時間を設定でき、スケジュールに従って、または CPU やメモリの使用量がしきい値に達したときに計測を開始できます。

旧方式の `datakit-profiler` Sidecar は、Java アプリケーションを async-profiler で、Python アプリケーションを py-spy でサンプリングします。

## 前提条件 {#async-profiler-prerequisites}

- DataKit で Profile コレクターが有効になっていること。
- Pod のセキュリティポリシーで、Sidecar への `SYS_PTRACE` および `SYS_ADMIN` capability の追加が許可されていること。

## Operator の設定 {#annotation-injection}

Operator の `admission_inject_v2.profilers` に言語別のルールを設定します。例は `check_annotation: false` で、`production` 名前空間にあり、既存ラベルが `app=movies-java` の Pod に Java Profiler を自動注入します。実際の名前空間とラベルに合わせて設定してください。

```json
{
    "admission_inject_v2": {
        "profilers": [
            {
                "name": "legacy-java-profiler",
                "language": "java",
                "namespace_selectors": [
                    "^production$"
                ],
                "label_selectors": [
                    "app=movies-java"
                ],
                "check_annotation": false,
                "image": "{{.K8sProfilersAsyncProfileImage}}",
                "envs": {
                    "DK_AGENT_HOST": "datakit-service.datakit.svc.cluster.local",
                    "DK_AGENT_PORT": "9529",
                    "DK_PROFILE_DURATION": "240",
                    "DK_PROFILE_SCHEDULE": "0 * * * *"
                }
            }
        ]
    }
}
```

個別に有効にするにはルールに `check_annotation: true` を指定します。条件に一致する Deployment の `spec.template.metadata.annotations` に `admission.datakit/java-profiler.version` または `admission.datakit/python-profiler.version` を追加し、値に対応するイメージのタグを指定します。個別に無効にするには `admission.datakit/profiler.enabled: "false"` を指定します。

ルールに一致すると、Operator は `datakit-profiler` Sidecar、共有プロセス名前空間、作業ディレクトリ、`/tmp` および `/etc/localtime` のマウントを追加し、Pod の `restartPolicy` を `Always` に設定します。本番導入前に、これらの変更が Pod のセキュリティポリシーに適合することを確認してください。

## Java (async-profiler) {#async-profiler-example}

ノードで `perf_events` が許可されていること。通常は `kernel.perf_event_paranoid` が `2` 以下である必要があります。

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: movies-java
  namespace: production
spec:
  replicas: 1
  selector:
    matchLabels:
      app: movies-java
  template:
    metadata:
      labels:
        app: movies-java
    spec:
      containers:
        - name: app
          image: example/movies-java:1.2.3
          securityContext:
            seccompProfile:
              type: Unconfined
```

## Python (py-spy) {#pyspy-example}

py-spy は CPython のみをサポートします。上のルールをコピーして `name` を変更し、`language` に `python`、`image` に `{{.K8sProfilersPySpyImage}}` を指定します。セレクターには `app=movies-python` など、Python ワークロードの既存ラベルを指定します。

## 注入を確認する {#profiler-verify}

ConfigMap を直接編集した場合は Operator を再起動し、対象の Pod を再作成します。新しい Pod に `datakit-profiler` コンテナがあることを確認します。

```shell
kubectl get pods -n production -l 'app in (movies-java,movies-python)' -o custom-columns='POD:.metadata.name,CONTAINERS:.spec.containers[*].name'
```

サンプルが届かない場合は、サイドカーのログ、ケイパビリティ、DataKit の Profile 受信先を確認します。Java ではノードの `perf_events` 設定、Python では対象プロセスが CPython で動いていることも確認してください。
