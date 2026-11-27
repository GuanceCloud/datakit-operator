# DataKit Operator

---

:material-kubernetes:

---

DataKit Operator は Kubernetes Admission Webhook を介して、新規 Pod にトレース、ログ収集、およびパフォーマンス分析コンポーネントを注入し、クラスター内の Pod 照会 API と DataKit 中央選挙調整 API も提供します。

## 概要 {#overview}

注入は Pod の `CREATE` 時に行われ、実行中の Pod は変更されません。Operator の設定、注入イメージ、またはワークロードの Annotation を変更した場合は、Pod を再作成すると反映されます。

Admission は fail-open 方式です。注入に失敗すると Operator はログを記録しますが、アプリケーション Pod の作成は妨げません。デプロイマニフェストの webhook でも `failurePolicy: Ignore` を使用します。

### 機能とガイド {#supported-operator}

| 機能 | 説明 |
| --- | --- |
| [Beacon 自動注入](operator-beacon.md) | Java、Node.js、Python に対応 |
| [OpenTelemetry 自動注入](operator-otel.md) | Java、Node.js、Python に対応 |
| [DDTrace 自動注入](operator-ddtrace.md) | Java、Node.js、Python、PHP に対応 |
| [logfwd の注入](operator-logfwd.md) | Pod のサイドカーからアプリのログファイルを DataKit に転送 |
| [Flameshot の注入](operator-flameshot.md) | 定期的に、または CPU・メモリのしきい値に応じて Java、Python、Go プロセスをサンプリング |
| [旧方式の Profiler 注入](operator-profiler.md) | Java は async-profiler、CPython は py-spy でサンプリング |
| [ログ設定の注入](operator-logging.md) | ノードの DataKit が直接収集。Operator は `datakit/logs` の設定とファイルログ用のマウントを追加 |
| [Cluster API](datakit-operator.md#cluster-api) | クラスター内の Pod データをプロキシ経由で照会し、DataKit から API Server への直接アクセスによる負荷を軽減 |
| [中央選挙の調整](datakit-operator.md#central-election) | Kubernetes Lease を使用して、クラスター内の DataKit から Collection Leader を選出 |

## 前提条件 {#prerequisites}

- Kubernetes が `admissionregistration.k8s.io/v1` をサポートしていること。Kubernetes v1.24 以降を推奨します。
- クラスターで `MutatingAdmissionWebhook` Admission Controller が有効になっていること。
- クラスターノードから設定済みイメージを pull できること。オフライン環境では、事前にイメージをプライベートレジストリへ同期してください。

## インストール {#install}

<!-- markdownlint-disable MD046 -->
=== "Deployment"

    `datakit` 名前空間がまだない場合は、`kubectl create namespace datakit` で作成します。続いて[*datakit-operator.yaml*](https://static.<<<custom_key.brand_main_domain>>>/datakit-operator/datakit-operator.yaml){:target="_blank"}をダウンロードして適用します。

    ```shell
    wget https://static.<<<custom_key.brand_main_domain>>>/datakit-operator/datakit-operator.yaml
    kubectl apply -f datakit-operator.yaml
    ```

=== "Helm"

    Helm 3.0 以降が必要です。

    ```shell
    helm install datakit-operator datakit-operator \
        <<<% if custom_key.brand_key == 'guance' -%>>>
        --repo https://pubrepo.<<<custom_key.brand_main_domain>>>/chartrepo/datakit-operator \
        <<<% else -%>>>
        --repo https://pubrepo.<<<custom_key.brand_main_domain>>>/chartrepo/truewatch \
        <<<% endif -%>>>
        -n datakit --create-namespace
    ```

    ??? note "Helm リリースのアップグレード"

        アップグレード前にカスタム値をエクスポートします。

        ```shell
        helm -n datakit get values datakit-operator -o yaml > values.yaml
        ```

        新しいチャートのイメージバージョンを使用するには、以前固定した `image.tag` を削除します。カスタムの `configmap.jsonconfig` は新しいチャートのデフォルトルールを置き換えます。`helm get values` がデフォルトで出力するのはユーザーが指定した値だけです。旧チャートのデフォルトの DDTrace Java ルールを使用している場合は、アップグレード前に使用中の `jsonconfig` をバックアップし、そのルールを新しい設定に含めてください。

        ```shell
        helm upgrade datakit-operator datakit-operator --reset-values \
            <<<% if custom_key.brand_key == 'guance' -%>>>
            --repo https://pubrepo.<<<custom_key.brand_main_domain>>>/chartrepo/datakit-operator \
            <<<% else -%>>>
            --repo https://pubrepo.<<<custom_key.brand_main_domain>>>/chartrepo/truewatch \
            <<<% endif -%>>>
            -n datakit \
            -f values.yaml
        ```

    ??? note "Helm リリースのアンインストール"

        ```shell
        helm uninstall datakit-operator -n datakit
        ```

???+ attention

    - Operator 本体とデプロイマニフェストは、対応する組み合わせで使用する必要があります。Operator のアップグレード時には、YAML または Helm Chart も同時に更新してください。中央選挙のみを有効にする場合は、[差分アップグレード手順](#central-election-upgrade)に従って権限を追加することもできます。
    - `InvalidImageName` が表示される場合やイメージの pull に失敗する場合は、イメージアドレス、レジストリ権限、およびノードのネットワークを確認してください。
<!-- markdownlint-enable MD046 -->

### インストールの確認 {#verify-install}

Operator の準備が整ったら、デフォルトの Java Beacon ルールで注入を確認します。サーバー側の dry-run はクラスターの Webhook を通ります。Pod の保存やイメージのプルは行われません。

```shell
kubectl -n datakit rollout status deployment/datakit-operator --timeout=2m
kubectl -n default run datakit-injection-check \
  --image=eclipse-temurin:17-jre \
  --annotations='admission.datakit/beacon-java-lib.version=1.3.4' \
  --dry-run=server -o jsonpath='{.spec.initContainers[*].name}{"\n"}'
```

出力に `datakit-beacon-lib-init` があれば、このリクエストに対して Webhook が Beacon を注入しています。ルールを変更している場合は、名前空間、ラベル、Annotation をその条件に合わせます。期待する init コンテナが表示されない場合は、[注入のトラブルシューティング](datakit-operator.md#debug)を参照してください。

### 設定について {#jsonconfig}

まずクラスターに設定されているルールを確認します。機能を追加するときは、他の機能の設定を残したまま、該当するガイドのルールを既存の設定に追加します。

```shell
kubectl -n datakit get configmap datakit-operator-config -o jsonpath='{.data.jsonconfig}{"\n"}'
```

単一 YAML でデプロイした場合は `datakit-operator-config` ConfigMap の `data.jsonconfig` を編集します。Helm では values の `configmap.jsonconfig` を編集し、リリースをアップグレードします。ConfigMap を直接変更した場合は Operator を再起動してから、新しいルールを適用するアプリの Pod を再作成します。

v1.7.0 以降、注入ルールは `admission_inject_v2` に設定します。配布テンプレートには[デフォルトの Java Beacon ルール](operator-beacon.md#beacon-options)が含まれます。`otels` と `ddtraces` の初期値は空です。

#### 既存の設定をアップグレードする {#upgrade-rules}

アップグレード前に現在の `jsonconfig` をバックアップします。そのまま使えば既存のルールが適用されます。新しいデフォルト設定に切り替える場合は、ワークロードごとに次の点を確認してください。

- **Beacon**：`admission.datakit/beacon-language=java` を使っていたアプリには、デフォルトルールが要求するバージョンアノテーションを追加するか、既存のラベルに一致するルールを Operator に設定します。
- **DDTrace と OTel**：継続利用する場合は既存のルールを引き継ぎ、Beacon が先に対象アプリを選択しないようにします。Beacon に切り替える場合は、DataKit の `opentelemetry` コレクターを確認してから Beacon を設定し、Pod を再作成します。
- **logfwd と Flameshot**：デフォルトルールは `^default$` で名前空間を完全一致させます。`default-test` なども引き続き対象にする場合はセレクターを追加します。Flameshot には `processes` の設定も必要です。

旧方式の `admission_inject` 設定との互換性も維持されています。旧設定で有効な `ddtrace`、`logfwd`、または `profiler` は、対応する v2 ルールをそれぞれ上書きします。アップグレード時に、有効な設定を両方で管理しないでください。

## 注入ルール {#datakit-operator-inject}

Operator の YAML では `namespace_selectors` で Pod の名前空間を、`label_selectors` で既存のラベルを照合します。`check_annotation` 対応の機能では、一致した Pod にアノテーションも必要かどうかを次の設定で決めます。

| Operator のルール | ワークロード側の設定 |
| --- | --- |
| `check_annotation: false`（デフォルト） | 名前空間と `app=order-service` などの既存ラベルを使います。一致した Pod に自動で注入され、ワークロードの YAML を変更する必要はありません。 |
| `check_annotation: true` | 一致したワークロードのうち、注入するものの Pod テンプレートに[機能ごとに必要なアノテーション](datakit-operator.md#check-annotation-config)を追加します。 |

### Selector の設定 {#selectors-injection}

`namespace_selectors` と `label_selectors` は、どちらも配列です。

- 同じ配列内の複数の selector は OR 条件で評価されます。
- 両方の配列を設定した場合、namespace と label の両方が一致する必要があります。
- 注入ルールには少なくとも一方のセレクターリストを指定します。片方だけ指定した場合は、そのリストに一致すれば対象になります。
- ログ設定の注入（`admission_mutate.loggings`）には両方のセレクターリストが必要です。

`namespace_selectors` には Go の正規表現を使用します。文字列 `"*"` はすべての Namespace に一致する省略表記です。完全一致には `^` と `$` の使用を推奨します。`label_selectors` には Kubernetes Label Selector 構文を使用し、`=`、`==`、`!=` では glob マッチングも利用できます。

次のルールは、`production` Namespace 内で `app=order-service` ラベルを持つ Pod だけに一致します。

```json
{
    "namespace_selectors": ["^production$"],
    "label_selectors": ["app=order-service"]
}
```

Operator は Beacon、OpenTelemetry、DDTrace の順に確認し、各プローブでセレクターとアノテーションの条件を満たす最初のルールを選びます。アプリの言語は自動判定されないため、言語ごとに対象を分けてください。

### Annotation の設定 {#annotation-injection}

Annotation は Pod、または Deployment などのコントローラーの `.spec.template.metadata.annotations` に追加します。

| Annotation | 用途 |
| --- | --- |
| `admission.datakit/enabled` | Operator による Pod のすべての変更を制御。最優先 |
| `admission.datakit/tracing.enabled` | Beacon、OTel、DDTrace を一括で制御します。`false` にしても logfwd などの機能は利用できます |
| `admission.datakit/beacon.enabled` | Beacon の注入を制御 |
| `admission.datakit/otel.enabled` | OTel の注入を制御 |
| `admission.datakit/ddtrace.enabled` | DDTrace の注入を制御 |
| `admission.datakit/logfwd.enabled` | logfwd の注入を制御 |
| `admission.datakit/flameshot.enabled` | Flameshot の注入を制御 |
| `admission.datakit/profiler.enabled` | 旧方式の Profiler 注入を制御 |

`false` にすると該当機能が無効になります。未指定または解析できない値は `true` として扱います。`true` の Pod もルールのセレクターとアノテーションの条件を満たす必要があります。

### `check_annotation` {#check-annotation-config}

| 機能 | `check_annotation: true` の場合に必要な Annotation |
| --- | --- |
| Beacon | `admission.datakit/beacon-<language>-lib.version` |
| OTel | `admission.datakit/otel-<language>-lib.version` |
| DDTrace | `admission.datakit/<language>-lib.version` |
| Profiler | `admission.datakit/<language>-profiler.version` |
| logfwd | `admission.datakit/logfwd.instances` |

空でないバージョン値は `image` のタグを置き換えます。レジストリとイメージ名は変わりません。logfwd のアノテーションにはログ収集設定を指定します。

### イメージの pull ポリシー {#image-pull-policy}

`admission_inject_v2` のルールでは `image` と同じ階層に `image_pull_policy` を指定します。指定できる値は `Always`（デフォルト）、`IfNotPresent`、`Never` です。

例えば、`admission_inject_v2.beacons` 内の対象ルールを次のように設定します。

```json
{
    "name": "beacon-java",
    "language": "java",
    "namespace_selectors": ["^default$"],
    "label_selectors": ["app=order-service"],
    "image": "{{.BeaconJavaImage}}",
    "image_pull_policy": "IfNotPresent"
}
```

`IfNotPresent` はノードにイメージが存在する場合にローカルのイメージを再利用します。`Never` はノードに事前にイメージが存在する必要があります。変更可能な同名タグで古いキャッシュを使い続けないよう、固定バージョンの使用を推奨します。この設定は新しく注入するコンテナにのみ適用されます。Helm の `image.pullPolicy` は引き続き Operator 自身のイメージのみを制御します。

設定を変更したら Operator を再起動し、アプリケーション Pod を再作成してください。既存コンテナのポリシーは書き換えません。非推奨の `admission_inject` はデフォルトの `Always` を維持します。新しい設定を使用するには、対応する v2 ルールを上書きする有効な旧設定を削除してください。

## 環境変数値の参照 {#downwardapi}

注入ルールの `envs` にはリテラル値を指定できるほか、プレースホルダーを Kubernetes ネイティブの `fieldRef`、`resourceFieldRef`、および `secretKeyRef` に変換できます。

| 形式 | 説明 |
| --- | --- |
| `{fieldRef:metadata.name}` | Pod 名 |
| `{fieldRef:metadata.namespace}` | Pod の Namespace |
| `{fieldRef:metadata.uid}` | Pod UID |
| `{fieldRef:metadata.annotations['<KEY>']}` | 指定した Pod Annotation |
| `{fieldRef:metadata.labels['<KEY>']}` | 指定した Pod Label |
| `{fieldRef:spec.serviceAccountName}` | ServiceAccount 名 |
| `{fieldRef:spec.nodeName}` | ノード名 |
| `{fieldRef:status.hostIP}` | ノードのプライマリ IP |
| `{fieldRef:status.hostIPs}` | ノードのデュアルスタック IP |
| `{fieldRef:status.podIP}` | Pod のプライマリ IP |
| `{resourceFieldRef:limits.cpu}` | 最初のアプリケーションコンテナの CPU limit。CPU コアの 1/1000 単位 |
| `{resourceFieldRef:limits.memory}` | 最初のアプリケーションコンテナのメモリー limit。単位は MiB |
| `{resourceFieldRef:requests.cpu}` | 最初のアプリケーションコンテナの CPU request。CPU コアの 1/1000 単位 |
| `{resourceFieldRef:requests.memory}` | 最初のアプリケーションコンテナのメモリー request。単位は MiB |
| `{secretKeyRef:<SECRET_NAME>.<KEY>}` | Pod と同じ Namespace にある Secret の key |

環境変数は設定順を維持します。後続の値から Kubernetes の `$(VAR)` 構文を使用して、先に定義した変数を参照できます。

```json
{
    "envs": {
        "POD_NAME": "{fieldRef:metadata.name}",
        "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
        "RESOURCE_TAGS": "pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE)"
    }
}
```

認識できないプレースホルダーは、通常の文字列として注入されます。`resourceFieldRef` が参照するのは最初のアプリケーションコンテナだけです。そのコンテナに対応する request または limit が宣言されていない場合、環境変数は注入されません。

### `{secretKeyRef:*}` {#secretkeyref}

Secret 参照の形式は次のとおりです。

```text
{secretKeyRef:<secret-name>.<key>}
```

例：

```json
{
    "envs": {
        "ACCESS_KEY_ID": "{secretKeyRef:flameshot-oss.access_key_id}",
        "ACCESS_KEY_SECRET": "{secretKeyRef:flameshot-oss.access_key_secret}"
    }
}
```

Operator は Secret を読み取りません。参照はコンテナの起動時に Kubernetes が解決します。Secret はアプリケーション Pod と同じ Namespace に配置する必要があります。Secret または key が存在しない場合、Pod は `CreateContainerConfigError` になります。`.` は Secret 名と key の区切りに使用されるため、この形式では Secret 名に `.` を含めることはできません。

## Cluster API {#cluster-api}

DataKit Operator [:octicons-tag-24: v1.8.1](operator-changelog.md#cl-1.8.1) 以降では Cluster API を提供します。この API は Operator の Pod informer キャッシュを使用して Pod データをプロキシ経由で照会し、各 DataKit インスタンスから API Server への直接アクセスによる負荷を軽減します。

Cluster API はデフォルトで有効です。Operator は起動時に ServiceAccount の Pod 読み取り権限を確認します。権限が不足している場合、関連ルートは登録されません。Pod キャッシュの同期前、または同期に失敗した場合、API は `503` を返しますが、その他の機能は引き続き動作します。必要な最小権限は次のとおりです。

```yaml
- apiGroups: [""]
  resources: ["pods"]
  verbs: ["get", "list", "watch"]
```

この API は Operator Service を使用し、デフォルトのアドレスは `https://datakit-operator.datakit.svc:443` です。

| API | 説明 |
| --- | --- |
| `/v1/cluster/api/v1/pods` | すべての Pod を照会 |
| `/v1/cluster/api/v1/namespaces/{namespace}/pods` | 指定した Namespace 内の Pod を照会 |
| `/v1/cluster/api/v1/namespaces/{namespace}/pods/{name}` | 指定した Pod を照会 |

[:octicons-tag-24: v1.8.9](operator-changelog.md#cl-1.8.9) 以降では、`view=ebpf-v1` を使用して eBPF 向けに簡略化された Pod 構造を取得できます。

```shell
curl -k "https://datakit-operator.datakit.svc:443/v1/cluster/api/v1/pods?view=ebpf-v1"
```

## DataKit 中央選挙 {#central-election}

DataKit Operator v1.9.1 以降では、DataWay/Kodo に代わって DataKit の中央選挙サービスを提供できます。置き換わるのは選挙サービスのみで、収集したデータは引き続き DataWay 経由でアップロードされます。

この機能は Kubernetes 環境でのみ利用できます。DataKit Operator と DataKit は同じ Kubernetes クラスターにデプロイする必要があります。

利用前に、次の点に注意してください。

1. **対応バージョン**：DataKit Operator v1.9.1 以降と DataKit 2.12.0 以降が必要です。環境変数は手動で設定してください。
1. **Lease と RBAC 権限**：DataKit Operator は Kubernetes Lease に選挙状態を保存するため、対応する読み書き権限が必要です。Lease は Kubernetes の標準リソースです。CRD のインストールや Lease オブジェクトの手動作成は不要で、DataKit Operator が必要に応じて作成します。

### 有効化 {#central-election-config}

先に DataKit Operator をアップグレードして必要な権限を付与し、同じ選挙グループのすべての DataKit に次の環境変数を統一して設定してから、DataKit を再起動してください。

```yaml
- name: ENV_ENABLE_ELECTION
  value: "true"
- name: ENV_ELECTION_OPERATOR_URL
  value: "https://datakit-operator.datakit.svc:443"
```

例ではデフォルトの Service と namespace を使用しています。カスタムデプロイの場合はアドレスを調整してください。

DataKit は起動時にのみ DataKit Operator を使用するか判断します。アドレスが未設定、バージョンが未対応、権限が不足、または一時的に利用できない場合は、従来の DataWay/Kodo による選挙を使用します。実行中にサービスを切り替えることはありません。設定変更や DataKit Operator の復旧後に再判断させるには、DataKit を再起動してください。

選挙サービスを切り替える前に、DataKit Operator の選挙機能が利用可能であることを確認してください。同じ選挙グループのすべての DataKit を停止し、設定を統一してから再起動します。起動ログで全インスタンスが同じ選挙サービスを使用していることを確認し、通常のローリングアップデートでサービスが混在することによる重複収集を避けてください。

### 既存デプロイへの権限追加 {#central-election-upgrade}

新しいデフォルト YAML と Helm Chart には Lease 用の Role/RoleBinding が含まれています。既存デプロイで YAML 全体を置き換える必要はありません。DataKit Operator をアップグレードした後、以下の RBAC を個別に追加できます。`datakit-operator-election-rbac.yaml` として保存してください。カスタム namespace または ServiceAccount を使用する場合は、`metadata.namespace`、`subjects.namespace`、`subjects.name` を調整してください。Lease は DataKit Operator が動作する Kubernetes namespace に作成されます。

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: datakit-operator-election
  namespace: datakit
rules:
- apiGroups: ["coordination.k8s.io"]
  resources: ["leases"]
  verbs: ["get", "list", "watch", "create", "update", "patch"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: datakit-operator-election
  namespace: datakit
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: datakit-operator-election
subjects:
- kind: ServiceAccount
  name: datakit-operator
  namespace: datakit
```

```shell
kubectl apply -f datakit-operator-election-rbac.yaml
kubectl -n datakit rollout restart deployment/datakit-operator
kubectl -n datakit rollout status deployment/datakit-operator
```

権限を付与した後、上記の手順で DataKit を設定して再起動してください。Lease オブジェクトが存在しないこと自体はエラーではありません。Lease 権限が不足すると中央選挙を利用できませんが、DataKit Operator のほかのサービスには影響しません。

## FAQ {#faq}

### 特定の Pod に対するすべての変更を無効にするには {#disable-inject}

Pod テンプレートに次の設定を追加します。

```yaml
admission.datakit/enabled: "false"
```

### 注入が反映されない場合 {#debug}

次の順序で確認します。

1. 設定の更新後に再作成された新しい Pod であること。
1. Namespace と Label が同じルールに一致していること。
1. 全体のスイッチ `admission.datakit/enabled` と対象機能のスイッチが `false` になっていないか確認します。Beacon、OpenTelemetry、DDTrace の場合は `admission.datakit/tracing.enabled` も確認してください。
1. `check_annotation: true` の場合、正しいバージョンまたは設定 annotation が存在すること。
1. Operator のログに、selector、イメージ、環境変数、またはセキュリティコンテキストの競合に関する warning がないこと。

```shell
kubectl -n datakit logs deployment/datakit-operator --since=10m
```

Pod が初期化で止まる場合は init コンテナのイベントとログを確認してください。イメージの取得に失敗した場合は、イメージのアドレス、ノードの接続性、レジストリの認証情報を確認します。

### AWS EKS 環境での注意事項 {#aws-eks}

EKS コントロールプレーンから Operator webhook の `9543` ポートへアクセスできる必要があります。注入されない場合は、クラスターのセキュリティグループとネットワークポリシーで、この方向の通信が許可されていることを確認してください。

:material-bullhorn-outline: DDTrace は Datadog が開始し、オープンソースとして公開したトレーシングプロジェクトです。著作権は Datadog およびその他の貢献者に帰属します。<<<custom_key.brand_name>>> は DDTrace のデータ受信をサポートしています。DDTrace の使用には、該当プロジェクトのオープンソースライセンスが適用されます。
