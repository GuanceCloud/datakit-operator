# DataKit Operator logfwd 주입

logfwd는 사이드카로 앱의 파일 로그를 전달합니다. Operator가 주입한 `datakit-logfwd`가 공유 디렉터리를 읽어 DataKit의 `logfwdserver`로 보냅니다. 노드의 DataKit으로 직접 수집하려면 [로그 설정 주입](operator-logging.md)을 참조하세요.

Operator 규칙으로 사이드카를 주입할 Pod를 선택하고 `ClusterLoggingConfig`로 수집할 파일을 지정합니다. 아래 동적 설정 예시는 Operator v1.7.2 이상에서 사용할 수 있습니다.

```mermaid
sequenceDiagram
    participant App as 애플리케이션 컨테이너
    participant Sidecar as logfwd 사이드카
    participant Operator as DataKit Operator
    participant CRD as ClusterLoggingConfig
    participant DataKit as DataKit logfwdserver

    Operator->>Sidecar: Pod 생성 시 주입
    Operator->>CRD: 구성 감시 및 캐시
    Sidecar->>Operator: 일치하는 구성 주기적으로 조회
    Sidecar->>App: 공유 디렉터리의 로그 읽기
    Sidecar->>DataKit: 로그 전송
```

## 사전 요구 사항 {#prerequisites}

- [DataKit Operator를 설치](datakit-operator.md#install)하고 DataKit에서 `logfwdserver`를 활성화합니다.
- DataKit Service에서 `9533` 포트를 노출하고 애플리케이션 Pod에서 DataKit에 접근할 수 있어야 합니다.
- 동적 구성을 사용할 때는 클러스터에 `logging.datakits.io/v1alpha1 ClusterLoggingConfig` CRD가 설치되어 있고 Operator ServiceAccount에 `get`, `list`, `watch` 권한이 있어야 합니다.

이전 배포는 [v1.6.x 이하의 logfwd 사용법](operator-v1.6.0-logfwd.md)을 참조하세요.

## Operator 구성 {#datakit-operator-inject-logfwd-instructions}

Operator의 `admission_inject_v2.logfwds`에 규칙을 설정합니다. 기본 규칙은 `default` 네임스페이스를 선택합니다. 그중 일부 앱에만 주입하려면 기본 규칙에 레이블 조건을 추가합니다. 아래 예시는 `middleware`에서 기존 레이블이 `app=logging`인 Pod를 선택하고 `/var/log/app`을 공유합니다. 앱에 맞게 규칙의 네임스페이스, 레이블, 로그 디렉터리를 바꾸세요.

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

| 필드 | 설명 |
| --- | --- |
| `name` | 로그에서 규칙을 식별하는 이름. 구성을 권장합니다. |
| `namespace_selectors` | Namespace 정규식 배열 |
| `label_selectors` | Pod Label Selector 배열 |
| `check_annotation` | 레거시 호환 설정. `true`이면 `admission.datakit/logfwd.instances`도 있어야 합니다. |
| `image` | logfwd 사이드카 이미지 |
| `envs` | 사이드카 환경 변수 |
| `log_configs` | 선택 사항인 정적 로그 구성 JSON 문자열 |
| `log_volume_paths` | 애플리케이션 컨테이너와 사이드카가 공유할 로그 디렉터리 |
| `resources` | 사이드카 리소스 구성. 없거나 잘못된 경우 기본값을 사용합니다. |

Operator는 네임스페이스와 레이블 조건에 맞는 첫 규칙을 선택합니다. `check_annotation: false`이면 워크로드 YAML 수정 없이 자동으로 주입합니다. `true`이면 Pod 템플릿에 `admission.datakit/logfwd.instances`도 있어야 하며 없으면 주입을 건너뜁니다. 개별 워크로드에서 끄려면 Pod 템플릿에 `admission.datakit/logfwd.enabled: "false"`를 설정합니다.

### 환경 변수 {#envs}

| 환경 변수 | 설명 |
| --- | --- |
| `LOGFWD_DATAKIT_HOST` | 앱 Pod에서 연결할 수 있는 DataKit 호스트 이름 또는 IP. 예시는 Service DNS 사용 |
| `LOGFWD_DATAKIT_PORT` | DataKit `logfwdserver` 포트. 기본값은 `9533`입니다. |
| `LOGFWD_DATAKIT_OPERATOR_ENDPOINT` | CRD 구성을 동적으로 가져올 Operator 주소. 프로토콜을 생략하면 자동으로 `https://`를 사용합니다. |
| `LOGFWD_GLOBAL_SOURCE` | 모든 로그 구성의 `source` 덮어쓰기 |
| `LOGFWD_GLOBAL_SERVICE` | 개별 구성에 `service`가 없을 때 사용할 전역 값 |
| `LOGFWD_GLOBAL_STORAGE_INDEX` | 모든 로그 구성의 `storage_index` 덮어쓰기 |
| `LOGFWD_GLOBAL_FROM_BEGINNING_THRESHOLD_SIZE` | 전역 파일 시작 지점 수집 임계값. 단위는 바이트입니다. |
| `LOGFWD_POD_NAME` | `pod_name` 태그에 기록 |
| `LOGFWD_POD_NAMESPACE` | `namespace` 태그에 기록 |
| `LOGFWD_POD_IP` | `pod_ip` 태그에 기록 |

### 구성 소스 {#log-configs}

수집 작업을 관리할 위치를 선택합니다.

- **중앙 관리(권장)**. [`ClusterLoggingConfig` 예시](operator-logfwd.md#crd-config)에 파일 경로와 소스를 지정합니다. `LOGFWD_DATAKIT_OPERATOR_ENDPOINT`를 유지하고 `log_configs`를 비워 둡니다. 사이드카는 60초마다 설정을 가져옵니다.
- **고정 작업**. Operator 규칙의 `log_configs`에 JSON 배열을 문자열로 지정합니다. 정적 설정만 사용하면 동적 설정 주소는 생략합니다.
- **기존 배포**. Pod 템플릿의 `admission.datakit/logfwd.instances`로 작업을 계속 지정할 수 있습니다. `log_configs`가 비어 있지 않으면 정적 작업에는 이 값이 우선합니다.

정적 `log_configs` 예시:

```json
{
    "log_configs": "[{\"type\":\"file\",\"path\":\"/var/log/app/*.log\",\"source\":\"app\",\"service\":\"checkout\"}]"
}
```

### 로그 디렉터리 {#volume-paths}

`log_volume_paths`는 사이드카에서 읽을 디렉터리를 지정합니다. 예:

```json
{
    "log_volume_paths": ["/var/log/app", "/data/log"]
}
```

- 애플리케이션 컨테이너의 해당 경로에 EmptyDir가 이미 마운트되어 있으면 Operator는 같은 볼륨을 사이드카에 읽기 전용으로 마운트합니다.
- 해당 마운트가 없으면 Operator가 EmptyDir를 생성하고 모든 일반 애플리케이션 컨테이너와 사이드카에 마운트합니다.
- 같은 경로에 EmptyDir가 아닌 볼륨이 사용 중이면 Operator는 충돌을 기록하고 그 경로를 건너뜁니다.
- 마운트 충돌을 방지하려면 상위 디렉터리와 하위 디렉터리를 함께 구성하지 마십시오.

이미 공유한 디렉터리의 수집 작업은 CRD를 수정하면 자동으로 반영됩니다. 새 디렉터리를 수집하려면 `log_volume_paths`에 추가하고 Pod를 다시 만들어 사이드카에서 읽을 수 있게 합니다.

## ClusterLoggingConfig {#crd-config}

아래 리소스를 `app-logs.yaml`로 저장하고 `kubectl apply -f app-logs.yaml`을 실행합니다. Operator 규칙은 사이드카를 주입할 Pod를 선택합니다. 이 리소스는 같은 네임스페이스와 레이블로 Pod를 선택하고 사이드카가 읽을 파일을 지정합니다.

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

Operator 저장소에서는 이 CRD를 설치하지 않습니다. 전체 필드와 CRD 설치 방법은 [Kubernetes 컨테이너 로그 CRD 구성](../integrations/container-log-for-k8s-crd.md)을 참조하십시오.

### 로그 출력 카테고리 {#output-categories}

Operator v1.10.1부터 `spec.configs[].output_categories`로 logfwd의 출력 카테고리를 지정할 수 있습니다. 이 필드를 사용하려면 새 CRD를 적용하고 logfwd 사이드카와 수신 측 DataKit을 `2.20.0`으로 업그레이드하십시오. 사용자 지정 주입 규칙을 사용하는 경우 규칙에서 logfwd 이미지를 업데이트한 뒤 애플리케이션 Pod를 다시 만드십시오.

- 필드를 생략하거나 `["logging"]`으로 설정하면 일반 로그에만 기록합니다.
- `["security_logging"]`으로 설정하면 보안 로그에만 기록합니다.
- `["logging", "security_logging"]`으로 설정하면 두 카테고리 모두에 기록합니다.
- 빈 배열 `[]`을 명시하면 새 CRD의 검증에서 거부됩니다.

## Deployment 예시 {#inject-logfwd-example}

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

예시에 사용할 `middleware` 네임스페이스를 준비합니다. Operator ConfigMap을 직접 수정했다면 Operator를 재시작한 뒤 앱 Pod를 생성하거나 다시 만듭니다. 이 예시는 5초마다 `/var/log/app/app.log`에 로그 한 줄을 씁니다.

```shell
kubectl -n middleware get pods -l app=logging -o custom-columns='POD:.metadata.name,CONTAINERS:.spec.containers[*].name'
kubectl -n middleware exec deployment/logging-demo -c app -- tail -n 1 /var/log/app/app.log
kubectl -n middleware logs deployment/logging-demo -c datakit-logfwd
```

새 Pod에 `datakit-logfwd` 컨테이너가 있고 앱 파일에 `sample log`가 있는지 확인합니다. 로그 화면에서 `source=app`로 검색합니다. 기록이 없으면 DataKit의 `9533` 포트 연결과 `ClusterLoggingConfig` 선택 조건을 확인하세요.
