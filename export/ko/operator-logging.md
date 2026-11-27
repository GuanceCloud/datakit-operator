# DataKit Operator 로그 수집 구성 주입

노드의 DataKit으로 로그를 직접 수집하려면 Operator가 새 Pod에 `datakit/logs` 어노테이션을 쓰도록 설정합니다. 파일 로그에는 규칙에 따라 디렉터리를 마운트하고 표준 출력에는 어노테이션만 설정합니다.

[Operator를 설치](datakit-operator.md#install)하고 DataKit에서 [컨테이너 로그 수집](../integrations/container-log.md)을 활성화합니다. 사이드카로 파일 로그를 전달하려면 [logfwd](operator-logfwd.md)를 사용하세요.

## Operator 구성 {#logging-config}

Operator의 `admission_mutate.loggings`에 규칙을 설정합니다. 네임스페이스와 레이블이 모두 일치해야 합니다. 아래 규칙은 `middleware` 네임스페이스와 Pod의 기존 `app=direct-logs` 레이블을 사용합니다. 워크로드 YAML에 레이블이나 어노테이션을 추가할 필요가 없습니다.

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

| 필드 | 설명 |
| --- | --- |
| `namespace_selectors` | Namespace 정규식 배열. 일치 가능한 항목을 하나 이상 구성해야 합니다. |
| `label_selectors` | Pod Label Selector 배열. 일치 가능한 항목을 하나 이상 구성해야 합니다. |
| `config` | `datakit/logs`에 기록할 JSON 배열 문자열 |

각 목록에서는 하나 이상 일치하면 됩니다. 규칙이 여러 개 일치하면 설정 순서상 첫 번째 규칙을 사용합니다.

`config`에는 JSON 배열을 문자열로 지정합니다. 예시는 `/var/log/app/*.log`를 `logging-demo` 소스로 수집합니다.

## 주입 결과 {#logging-injection-result}

위 예시와 일치하는 Pod에는 다음 항목이 추가됩니다.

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

Operator는 일반 앱 컨테이너에서 `emptyDir` 마운트를 재사용하거나 새로 만듭니다. Pod에 이미 `datakit/logs`가 있다면 기존 설정과 마운트를 유지합니다.

## Deployment 예시 {#logging-example}

`middleware` 네임스페이스에서 다음 Deployment를 실행합니다. 컨테이너는 5초마다 `/var/log/app/app.log`에 쓰고 Operator는 위 규칙에 따라 수집 설정과 마운트를 추가합니다.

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

Operator ConfigMap을 직접 수정했다면 Operator를 재시작한 뒤 대상 Pod를 생성하거나 다시 만듭니다. 새 Pod의 어노테이션과 앱이 기록한 파일을 확인합니다.

```shell
kubectl -n middleware get pod -l app=direct-logs -o yaml
kubectl -n middleware exec deployment/direct-logs -c app -- tail -n 1 /var/log/app/app.log
```

새 Pod에 `datakit/logs`와 `/var/log/app` 마운트가 있는지 확인합니다. 로그 화면에서 `source=logging-demo`로 검색해 파일의 `sample log`를 확인합니다.
