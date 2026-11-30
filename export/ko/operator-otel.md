# DataKit Operator OpenTelemetry 주입

[:octicons-tag-24: v1.9.0](operator-changelog.md#cl-1.9.0)부터 DataKit Operator는 공식 OpenTelemetry 이미지로 Java, Python, Node.js 앱에 프로브를 자동 주입할 수 있습니다.

## 시작 전 준비 {#otel-prerequisites}

[DataKit Operator를 설치](datakit-operator.md#install)하고 앱 Pod에서 아래 DataKit 수신 주소에 연결할 수 있는지 확인합니다.

### DataKit OpenTelemetry 수집기 활성화 {#enable-datakit-otel}

DataKit에서 `opentelemetry` input을 활성화해야 합니다. 예를 들어 DataKit DaemonSet의 기본 수집기 목록에 `opentelemetry`를 추가합니다.

```yaml
- name: ENV_DEFAULT_ENABLED_INPUTS
  value: statsd,dk,cpu,ddtrace,opentelemetry
```

OTLP Trace, Metric 및 Log는 동일한 DataKit Service와 `9529` 포트를 사용하지만 요청 경로는 서로 다릅니다.

```text
Trace:  http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/traces
Metric: http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/metrics
Log:    http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/logs
```

이 페이지의 예시 규칙은 Trace만 활성화합니다. Metric 또는 Log를 수집하려면 해당 `OTEL_METRICS_EXPORTER` 또는 `OTEL_LOGS_EXPORTER`를 `none`에서 `otlp`로 변경하십시오. 새 DataKit 주소를 구성할 필요는 없습니다. 애플리케이션과 자동 계측 에이전트 자체도 해당 신호를 생성할 수 있어야 합니다.

## 주입 방식 선택 {#otel-injection-modes}

Operator YAML의 `admission_inject_v2.otels`에서 대상을 선택합니다. `namespace_selectors`는 네임스페이스를, `label_selectors`는 Pod의 기존 레이블을 확인합니다. 하나 이상의 목록을 설정합니다. 설정한 각 목록에서 하나 이상 일치해야 합니다. 자세한 내용은 [선택 조건 문법](datakit-operator.md#selectors-injection)을 참조하세요.

| 사용 방식 | Operator 규칙 | 워크로드 설정 |
| --- | --- | --- |
| [플랫폼에서 일괄 주입](operator-otel.md#otel-config) | `check_annotation: false`(필드 기본값)로 두고 `image`에 버전을 지정합니다. | 워크로드 YAML은 그대로 둡니다. Pod에 버전 어노테이션이 있어도 규칙의 이미지를 사용합니다. |
| [워크로드별로 활성화](operator-otel.md#otel-annotations) | 같은 규칙에서 선택 조건을 유지하고 `check_annotation: true`로 설정합니다. | 대상 Deployment의 `spec.template.metadata.annotations`에 언어별 버전 어노테이션을 설정합니다. 기존 값은 그대로 사용할 수 있습니다. 선택 범위 밖의 Pod는 어노테이션을 추가해도 이 규칙과 일치하지 않습니다. |

## 지원 런타임 및 이미지 {#otel-language-support}

아래 표는 예시에 사용한 주입 이미지입니다. 언어별 다른 버전은 GHCR에서 확인하세요. [Java](https://github.com/open-telemetry/opentelemetry-operator/pkgs/container/opentelemetry-operator%2Fautoinstrumentation-java){:target="_blank"} · [Node.js](https://github.com/open-telemetry/opentelemetry-operator/pkgs/container/opentelemetry-operator%2Fautoinstrumentation-nodejs){:target="_blank"} · [Python](https://github.com/open-telemetry/opentelemetry-operator/pkgs/container/opentelemetry-operator%2Fautoinstrumentation-python){:target="_blank"}

| 언어 | 애플리케이션 런타임 | 주입 이미지 |
| --- | --- | --- |
| Java | [Java 8 이상](https://opentelemetry.io/docs/zero-code/java/agent/){:target="_blank"} | `{{.OTelJavaImage}}` |
| Python | Python 3.10~3.14, glibc Linux만 지원 | `{{.OTelPythonImage}}` |
| Node.js | Node.js 22.15.0 이상, CommonJS, glibc 또는 Alpine/musl | `{{.OTelNodeJSImage}}` |

Node.js의 ESM, 번들러, 사용자 지정 로더는 지원하지 않습니다. Operator는 런타임을 감지하지 않으므로 언어별 요건을 충족하는 Pod를 선택하세요.

## 주입 규칙 설정 {#otel-config}

Operator의 `admission_inject_v2.otels`에 기존 순서를 유지하며 규칙을 추가합니다. 기본값은 `[]`입니다. 아래 Java 규칙은 `production`에서 기존 레이블이 `app=order-service`인 Pod의 트레이스만 내보냅니다.

```json
{
    "admission_inject_v2": {
        "otels": [
            {
                "name": "otel-java",
                "language": "java",
                "namespace_selectors": ["^production$"],
                "label_selectors": ["app=order-service"],
                "check_annotation": false,
                "image": "{{.OTelJavaImage}}",
                "envs": {
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "OTEL_SERVICE_NAME": "{fieldRef:metadata.labels['app']}",
                    "OTEL_RESOURCE_ATTRIBUTES": "pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE),host=$(NODE_NAME)",
                    "OTEL_TRACES_EXPORTER": "otlp",
                    "OTEL_LOGS_EXPORTER": "none",
                    "OTEL_METRICS_EXPORTER": "none",
                    "OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf",
                    "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/traces",
                    "OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": "http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/logs",
                    "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": "http://datakit-service.datakit.svc.cluster.local:9529/otel/v1/metrics"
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

이 태그는 DDTrace와 같습니다. `pod_name`과 `pod_namespace`로 Pod를 찾고, `host`로 해당 Pod가 실행되는 Kubernetes 노드를 찾을 수 있습니다.

Python이나 Node.js에는 이 규칙을 복사하여 `name`과 선택 조건을 바꾸고 `language`를 `python` 또는 `nodejs`로 설정한 뒤 [이미지 표](operator-otel.md#otel-language-support)에서 해당 `image`를 선택합니다. 내보내기 설정은 세 언어가 같습니다. `OTEL_RESOURCE_ATTRIBUTES`가 참조하는 변수는 먼저 정의합니다.

### 규칙 필드 {#otel-rule-fields}

| 필드 | 설명 |
| --- | --- |
| `name` | 로그에서 규칙을 식별하는 이름. 구성을 권장합니다. |
| `language` | 필수. `java`, `python` 또는 `nodejs`를 사용할 수 있습니다. |
| `namespace_selectors` | Namespace 정규식 배열 |
| `label_selectors` | Pod Label Selector 배열 |
| `check_annotation` | Pod에 해당 언어의 버전 Annotation을 요구할지 여부. 기본값은 `false`입니다. |
| `image` | 필수. OpenTelemetry 공식 이미지 또는 프라이빗 레지스트리 복사본 |
| `image_pull_policy` | 선택 사항. `Always`, `IfNotPresent`, `Never`를 지원하며 값이 없거나 잘못되면 `Always`를 사용합니다. [이미지 가져오기 정책](datakit-operator.md#image-pull-policy)을 참조하십시오 |
| `envs` | 모든 일반 애플리케이션 컨테이너에 주입할 환경 변수 |
| `resources` | init Container 리소스 구성. 없거나 잘못된 경우 기본값을 사용합니다. |

같은 프로브에 규칙이 여러 개면 Pod가 선택 조건과 어노테이션 요건을 모두 충족하는 첫 번째 규칙을 설정 순서대로 적용합니다.

## Annotation으로 주입 제어 {#otel-annotations}

한 워크로드에서 OTel 주입을 끄려면 Pod 템플릿에 `admission.datakit/otel.enabled: "false"`를 설정합니다. 이 스위치가 `"true"`여도 규칙의 선택 조건과 버전 어노테이션 요건을 충족해야 합니다. 모든 트레이싱 프로브를 끄려면 `admission.datakit/tracing.enabled: "false"`를 설정합니다.

규칙에서 `check_annotation: true`를 설정하면 Pod에 해당 언어의 버전 Annotation도 있어야 합니다.

| 언어 | 버전 Annotation |
| --- | --- |
| Java | `admission.datakit/otel-java-lib.version` |
| Python | `admission.datakit/otel-python-lib.version` |
| Node.js | `admission.datakit/otel-nodejs-lib.version` |

버전 값은 규칙 `image`의 태그만 대체하며 이미지 레지스트리나 이름은 변경하지 않습니다. 플랫폼에서 버전을 중앙 관리한다면 `check_annotation: false`를 유지하는 것이 좋습니다.

`production`에서 `app=order-service`가 있는 Java 워크로드가 주입 여부와 버전을 선택하게 하려면 위 규칙의 `check_annotation`을 `true`로 바꾸고 Deployment의 Pod 템플릿에 태그를 지정합니다.

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/otel-java-lib.version: "2.34.0-1"
```

### Beacon, DDTrace와의 관계 {#otel-ddtrace-conflict}

한 Pod에는 트레이싱 프로브를 최대 하나만 주입하며, Beacon → OTel → DDTrace 순서로 확인합니다. 조건을 충족하는 규칙이 없을 때만 다음 프로브를 확인합니다. 대상 Pod가 Beacon 규칙까지 충족한다면 Beacon 규칙의 범위를 좁히거나 아래와 같이 Pod 템플릿에서 Beacon을 끕니다. OTel이 선택되면 DDTrace는 자동으로 건너뜁니다.

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/beacon.enabled: "false"
```

## Deployment 예시 {#otel-example}

이 Deployment는 앞의 Java 규칙과 일치합니다. 적용하기 전에 `example/order-service:1.0.0`를 사용할 Java 애플리케이션 이미지로 바꾸세요.

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: order-service
  namespace: production
spec:
  replicas: 1
  selector:
    matchLabels:
      app: order-service
  template:
    metadata:
      labels:
        app: order-service
    spec:
      containers:
        - name: app
          image: example/order-service:1.0.0
          ports:
            - name: http
              containerPort: 8080
```

## 주입 및 트레이스 확인 {#otel-verify}

ConfigMap을 직접 수정했다면 먼저 Operator를 재시작합니다. 애플리케이션 Pod를 다시 생성한 후 각 Pod의 init 컨테이너를 확인합니다.

```shell
kubectl -n production get pods -l app=order-service \
  -o custom-columns='POD:.metadata.name,INIT:.spec.initContainers[*].name'
```

`INIT` 열에 `datakit-otel-lib-init`이 있으면 에이전트가 주입된 것입니다. 애플리케이션에 요청을 보낸 후 APM의 트레이스 목록에서 서비스 이름 `order-service`로 필터링합니다.

주입되지 않거나 init 컨테이너에 실패하면 [공통 문제 해결](datakit-operator.md#debug)을 참조하세요.

- 주입되었지만 데이터가 없음: DataKit에서 `opentelemetry` input을 활성화했는지, OTLP 주소에 접근할 수 있는지, 애플리케이션 프레임워크가 자동 계측 에이전트에서 지원되는지 확인하고 실제 요청을 한 번 보내십시오.
- 롤백 필요: OTel 규칙을 삭제하거나 비활성화한 후 이미 주입된 Pod를 다시 생성하십시오.

### `runAsNonRoot` 보호 {#otel-run-as-non-root}

Operator 로그에 `reason=run_as_non_root_without_run_as_user`가 보이면 Pod 또는 첫 번째 앱 컨테이너의 `runAsUser`에 OTel 이미지와 호환되는 0이 아닌 UID를 지정한 뒤 Pod를 다시 만듭니다.

## 자주 묻는 질문(FAQ) {#otel-faq}

### 언어별 애플리케이션 컨테이너에는 어떤 변경이 적용되나요? {#otel-injection}

Pod를 생성할 때 Operator는 `datakit-otel-lib-init` init 컨테이너와 `datakit-otel-auto-instrument` EmptyDir를 추가합니다. init 컨테이너가 에이전트를 복사하면 애플리케이션 컨테이너가 볼륨을 마운트합니다. 규칙의 `envs`가 일반 컨테이너에 추가되고 프로세스가 시작될 때 에이전트를 로드합니다.

| 언어 | init Container 복사 방식 | 마운트 및 시작 환경 |
| --- | --- | --- |
| Java | 이미지의 `/javaagent.jar`를 공유 볼륨으로 복사 | `/otel-auto-instrumentation-java`를 마운트하고 `JAVA_TOOL_OPTIONS`에 `-javaagent:/otel-auto-instrumentation-java/javaagent.jar` 추가 |
| Python | 이미지의 `/autoinstrumentation/`을 공유 볼륨으로 복사 | `/otel-auto-instrumentation-python`을 마운트하고 `PYTHONPATH`의 앞뒤에 자동 초기화 디렉터리와 에이전트 디렉터리를 추가한 후 `sitecustomize.py`로 로드 |
| Node.js | 이미지의 `/autoinstrumentation/`을 공유 볼륨으로 복사 | `/otel-auto-instrumentation-nodejs`를 마운트하고 `NODE_OPTIONS`에 `--require /otel-auto-instrumentation-nodejs/autoinstrumentation.js` 추가 |

시작 옵션 충돌로 주입을 건너뛴 경우 Operator 로그에서 이유를 확인하세요.

:material-bullhorn-outline: DDTrace는 Datadog이 시작하고 오픈 소스로 공개한 트레이싱 프로젝트이며, 관련 저작권은 Datadog 및 기타 기여자에게 있습니다. <<<custom_key.brand_name>>>는 DDTrace 데이터 수신을 지원하며, DDTrace 사용 시 해당 프로젝트의 오픈 소스 라이선스를 따라야 합니다.
