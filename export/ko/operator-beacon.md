# DataKit Operator로 Beacon 주입

DataKit Operator는 Pod를 만들 때 Java, Node.js, Python 앱에 Beacon을 주입할 수 있습니다. 배포 템플릿에는 Java 기본 규칙만 포함됩니다.

## 시작 전 준비 {#beacon-prerequisites}

[DataKit Operator를 설치](datakit-operator.md#install)하고 [DataKit OpenTelemetry 수집기를 활성화](operator-otel.md#enable-datakit-otel)한 뒤 앱 Pod가 DataKit Service에 연결되는지 확인합니다.

## 주입 방식 선택 {#beacon-injection-modes}

Operator YAML의 `admission_inject_v2.beacons`에서 대상을 선택합니다. `namespace_selectors`는 네임스페이스를, `label_selectors`는 Pod의 기존 레이블을 확인합니다. 하나 이상의 목록을 설정합니다. 설정한 각 목록에서 하나 이상 일치해야 합니다. 자세한 내용은 [선택 조건 문법](datakit-operator.md#selectors-injection)을 참조하세요.

| 사용 방식 | Operator 규칙 | 워크로드 설정 |
| --- | --- | --- |
| [플랫폼에서 일괄 주입](operator-beacon.md#beacon-config) | `check_annotation: false`(필드 기본값)로 두고 `image`에 버전을 지정합니다. | 워크로드 YAML은 그대로 둡니다. Pod에 버전 어노테이션이 있어도 규칙의 이미지를 사용합니다. |
| [워크로드별로 활성화](operator-beacon.md#beacon-options) | 같은 규칙에서 선택 조건을 유지하고 `check_annotation: true`로 설정합니다. | 대상 Deployment의 `spec.template.metadata.annotations`에 언어별 버전 어노테이션을 설정합니다. 기존 값은 그대로 사용할 수 있습니다. 선택 범위 밖의 Pod는 어노테이션을 추가해도 이 규칙과 일치하지 않습니다. |

## 버전 어노테이션으로 Beacon 활성화 {#beacon-options}

기본 Java 규칙은 `namespace_selectors: ["^default$"]`와 `check_annotation: true`를 사용하며 레이블 조건은 없습니다. `default`에서 Beacon을 사용할 Java Deployment에 아래 Pod 템플릿 설정을 추가하고 Pod를 다시 만듭니다.

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/beacon-java-lib.version: "1.3.4"
```

사용자 지정 규칙도 같은 언어별 키를 사용합니다. 비어 있지 않은 버전 값은 `image`의 태그를 바꾸고 기존 다이제스트를 제거합니다. 고정 다이제스트를 유지하려면 `check_annotation: false`를 사용합니다.

| 언어 | 버전 Annotation |
| --- | --- |
| Java | `admission.datakit/beacon-java-lib.version` |
| Node.js | `admission.datakit/beacon-nodejs-lib.version` |
| Python | `admission.datakit/beacon-python-lib.version` |

한 워크로드에서 Beacon 주입을 끄려면 Pod 템플릿에 `admission.datakit/beacon.enabled: "false"`를 설정합니다. 이 스위치가 `"true"`여도 규칙의 선택 조건과 버전 어노테이션 요건을 충족해야 합니다. 모든 트레이싱 프로브를 끄려면 `admission.datakit/tracing.enabled: "false"`를 설정합니다.

## 지원 런타임 및 이미지 {#beacon-language-support}

아래 표는 예시에 사용한 주입 이미지입니다. 언어별 다른 버전은 GHCR에서 확인하세요. [Java](https://github.com/beacon-observability/beacon-java/pkgs/container/beacon-java){:target="_blank"} · [Node.js](https://github.com/beacon-observability/beacon-nodejs/pkgs/container/beacon-nodejs){:target="_blank"} · [Python](https://github.com/beacon-observability/beacon-python/pkgs/container/beacon-python){:target="_blank"}

| 언어 | 애플리케이션 런타임 | 주입 이미지 |
| --- | --- | --- |
| Java | JDK 8, 11, 17, 21, 25, 26 · Linux amd64/arm64 | `{{.BeaconJavaImage}}` |
| Node.js | Node.js 24 · Debian Bookworm (glibc) · Linux amd64/arm64 | `{{.BeaconNodeJSImage}}` |
| Python | 표준 GIL 빌드의 CPython 3.13 · Debian Bookworm (glibc) · Linux amd64/arm64 | `{{.BeaconPythonImage}}` |

검증된 JDK 버전과 이미지 아키텍처는 [Beacon Java 1.3.4 릴리스 노트](https://github.com/beacon-observability/beacon-java/releases/tag/v1.3.4){:target="_blank"}에서 확인하세요.

배포 템플릿은 Java 이미지를 다이제스트로 고정하고 `IfNotPresent` 정책을 사용합니다. 노드에서 `ghcr.io`에 접근할 수 없으면 이미지를 미리 로드하거나 접근 가능한 레지스트리에 복사하고 규칙의 `image`를 갱신합니다.

## 기존 레이블로 자동 주입 {#beacon-config}

Operator의 `admission_inject_v2.beacons`에 기존 규칙의 순서를 유지하며 언어별 규칙을 추가합니다. 예시는 `default` 네임스페이스와 기존 `app` 레이블로 Pod를 선택합니다. 실제 워크로드에 맞게 선택 조건을 바꿉니다. ConfigMap을 직접 수정한 후에는 Operator를 재시작하고 대상 Pod를 다시 만듭니다.

```json
{
    "admission_inject_v2": {
        "beacons": [
            {
                "name": "beacon-java",
                "language": "java",
                "namespace_selectors": ["^default$"],
                "label_selectors": ["app=beacon-java-demo"],
                "check_annotation": false,
                "image": "{{.BeaconJavaImage}}",
                "image_pull_policy": "IfNotPresent",
                "envs": {
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "OTEL_SERVICE_NAME": "{fieldRef:metadata.labels['app']}",
                    "OTEL_RESOURCE_ATTRIBUTES": "pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE),host=$(NODE_NAME)",
                    "OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf",
                    "OTEL_EXPORTER_OTLP_ENDPOINT": "http://datakit-service.datakit.svc.cluster.local:9529/otel",
                    "OTEL_TRACES_EXPORTER": "otlp",
                    "OTEL_METRICS_EXPORTER": "none",
                    "OTEL_LOGS_EXPORTER": "none",
                    "OTEL_PROFILING_ENABLED": "false",
                    "BEACON_SECURITY_ENABLED": "false"
                }
            },
            {
                "name": "beacon-nodejs",
                "language": "nodejs",
                "namespace_selectors": ["^default$"],
                "label_selectors": ["app=beacon-nodejs-demo"],
                "image": "{{.BeaconNodeJSImage}}",
                "image_pull_policy": "IfNotPresent",
                "envs": {
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "OTEL_SERVICE_NAME": "{fieldRef:metadata.labels['app']}",
                    "OTEL_RESOURCE_ATTRIBUTES": "pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE),host=$(NODE_NAME)",
                    "OTEL_EXPORTER_OTLP_ENDPOINT": "http://datakit-service.datakit.svc.cluster.local:9529/otel",
                    "OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf"
                }
            },
            {
                "name": "beacon-python",
                "language": "python",
                "namespace_selectors": ["^default$"],
                "label_selectors": ["app=beacon-python-demo"],
                "image": "{{.BeaconPythonImage}}",
                "image_pull_policy": "IfNotPresent",
                "envs": {
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "OTEL_SERVICE_NAME": "{fieldRef:metadata.labels['app']}",
                    "OTEL_RESOURCE_ATTRIBUTES": "pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE),host=$(NODE_NAME)",
                    "OTEL_EXPORTER_OTLP_ENDPOINT": "http://datakit-service.datakit.svc.cluster.local:9529/otel",
                    "OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf"
                }
            }
        ]
    }
}
```

이 태그는 DDTrace와 같습니다. `pod_name`과 `pod_namespace`로 Pod를 찾고, `host`로 해당 Pod가 실행되는 Kubernetes 노드를 찾을 수 있습니다.

`http/protobuf`를 사용하면 에이전트가 `/otel` 뒤에 신호별 경로를 붙입니다. `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`를 별도로 설정할 때는 `/otel/v1/traces`로 끝나는 전체 URL을 지정하세요.

애플리케이션 Pod에서 DataKit의 gRPC 포트에 연결할 수 있으면 Java 에이전트에 `OTEL_EXPORTER_OTLP_PROTOCOL=grpc`와 `OTEL_EXPORTER_OTLP_ENDPOINT=http://datakit-service.datakit.svc.cluster.local:4317`를 설정할 수 있습니다.

### 규칙 필드 {#beacon-rule-fields}

| 필드 | 설명 |
| --- | --- |
| `name` | 로그에서 규칙을 식별하는 이름. 구성을 권장합니다. |
| `language` | 필수. `java`, `python` 또는 `nodejs`를 사용할 수 있습니다. |
| `namespace_selectors` | Namespace 정규식 배열 |
| `label_selectors` | Pod Label Selector 배열 |
| `check_annotation` | Pod에 해당 언어의 버전 Annotation을 요구할지 여부. 기본값은 `false`입니다. |
| `image` | 필수. 애플리케이션 런타임과 호환되는 Beacon 주입 이미지를 사용하세요. |
| `image_pull_policy` | 선택 사항. `Always`, `IfNotPresent`, `Never`를 지원하며 값이 없거나 잘못되면 `Always`를 사용합니다. [이미지 가져오기 정책](datakit-operator.md#image-pull-policy)을 참조하십시오 |
| `envs` | 모든 일반 애플리케이션 컨테이너에 주입할 환경 변수 |
| `resources` | init Container 리소스 구성. 없거나 잘못된 경우 기본값을 사용합니다. |

### OTel 및 DDTrace와의 관계 {#beacon-probe-selection}

한 Pod에는 트레이싱 프로브를 최대 하나만 주입하며, Beacon → OTel → DDTrace 순서로 확인합니다. 조건을 충족하는 규칙이 없을 때만 다음 프로브를 확인합니다. 일부 앱에 OTel이나 DDTrace를 사용하려면 Beacon 규칙의 선택 범위를 좁히거나 해당 앱의 Pod 템플릿에서 Beacon을 끕니다.

같은 프로브에 규칙이 여러 개면 Pod가 선택 조건과 어노테이션 요건을 모두 충족하는 첫 번째 규칙을 설정 순서대로 적용합니다.

### Java 선택 기능 {#beacon-signals}

기본적으로 트레이스만 내보냅니다. 메트릭, 로그, 프로파일링 또는 보안 기능을 활성화하려면 [Beacon Java 가이드](../beacon/java.md)를 참조하세요. DataKit으로 프로파일을 보내려면 DataKit Profile 수집기를 활성화하고 `OTEL_PROFILING_EXPORTER=datakit`과 `OTEL_PROFILING_ENDPOINT`를 설정합니다.

## Deployment 예시 {#beacon-deployment}

이 Deployment는 `app=beacon-java-demo` 레이블로 위 Java 규칙과 일치합니다. 실행할 때는 자신의 Java 앱 이미지를 지정합니다.

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: beacon-java-demo
  namespace: default
spec:
  replicas: 1
  selector:
    matchLabels:
      app: beacon-java-demo
  template:
    metadata:
      labels:
        app: beacon-java-demo
    spec:
      containers:
        - name: app
          image: registry.example.com/apps/java-demo:1.0.0
```

## 주입 및 트레이스 확인 {#beacon-verify}

예시 Deployment가 준비되면 init 컨테이너의 종료 코드와 JVM 옵션을 확인하십시오. 종료 코드는 `0`이고 기존 JVM 옵션에 `-javaagent:/beacon-auto-instrumentation-java/javaagent.jar`가 한 번만 추가되어야 합니다.

```shell
kubectl -n default rollout status deployment/beacon-java-demo
pod=$(kubectl -n default get pods -l app=beacon-java-demo -o jsonpath='{.items[0].metadata.name}')
kubectl -n default get pod "$pod" -o jsonpath='{.status.initContainerStatuses[?(@.name=="datakit-beacon-lib-init")].state.terminated.exitCode}{"\n"}'
kubectl -n default get pod "$pod" -o jsonpath='{.spec.containers[?(@.name=="app")].env[?(@.name=="JAVA_TOOL_OPTIONS")].value}{"\n"}'
kubectl -n default logs "$pod" -c app
```

Node.js는 애플리케이션 컨테이너의 `NODE_OPTIONS`에서 `register.mjs` 프리로드 옵션을 확인하세요. Python은 `PYTHONPATH`의 에이전트 디렉터리와 `OTEL_PYTHON_DISTRO=beacon`을 확인하세요. 계측 대상 요청을 보낸 후 `app` 레이블의 서비스 이름으로 트레이스를 검색하세요. Java 예시의 서비스 이름은 `beacon-java-demo`입니다.

주입되지 않거나 init 컨테이너에 실패하면 [공통 문제 해결](datakit-operator.md#debug)을 참조하세요. 주입 후에도 트레이스가 없으면 DataKit 수집기, OTLP 주소 및 기존 `OTEL_*` 또는 JVM `-D` 옵션을 확인하세요. 롤백하려면 Beacon 규칙을 비활성화하거나 `admission.datakit/beacon.enabled: "false"`를 설정한 후 Pod를 다시 생성하세요.

### init 컨테이너 권한 {#beacon-init-permissions}

Beacon init 컨테이너는 루트가 아닌 사용자(기본 UID/GID `65532`)로 실행됩니다. 사용자 지정 이미지를 쓰는 경우 해당 사용자가 프로브 파일을 읽을 수 있어야 합니다.

### 읽기 전용 루트 파일 시스템 {#beacon-writable-tmp}

읽기 전용 루트 파일 시스템에서 Beacon Java 1.3.4가 `Failed to open embedded extensions`를 기록하면 Java 컨테이너에 쓰기 가능한 임시 디렉터리를 제공하세요. 예를 들어 `/tmp`에 `emptyDir`를 마운트합니다.

## 자주 묻는 질문(FAQ) {#beacon-faq}

### Pod 생성 시 에이전트는 어떻게 주입되나요? {#beacon-injection}

Operator는 `datakit-beacon-lib-init` init 컨테이너를 추가해 선택한 언어의 에이전트를 `datakit-beacon-auto-instrument` EmptyDir로 복사합니다. 애플리케이션 컨테이너는 볼륨을 읽기 전용으로 마운트하고 프로세스를 시작할 때 에이전트를 로드합니다.

규칙의 `language`와 `envs`는 Pod의 모든 일반 앱 컨테이너에 적용됩니다. 앱 컨테이너에 명시한 같은 이름의 환경 변수가 우선합니다. 컨테이너와 규칙 양쪽에서 `OTEL_RESOURCE_ATTRIBUTES`를 문자열로 지정하면 Operator는 컨테이너의 기존 속성을 유지하고 빠진 키를 규칙에 정의된 순서대로 추가합니다. 기존 프로브나 시작 옵션과 충돌해 주입을 건너뛴 경우 Operator 로그에서 이유를 확인하세요.

### Java 컨테이너에서는 무엇이 바뀌나요? {#beacon-java-startup}

Java 컨테이너는 `/beacon-auto-instrumentation-java`에 볼륨을 마운트합니다. Operator는 이미지의 `/javaagent.jar`를 볼륨에 복사하고 `JAVA_TOOL_OPTIONS`에 `-javaagent:/beacon-auto-instrumentation-java/javaagent.jar`를 추가합니다.

앱이 이미 APM 에이전트를 수동으로 로드한다면 Pod 템플릿에 `admission.datakit/tracing.enabled: "false"`를 설정하여 트레이싱 자동 주입을 끕니다.

### Node.js 컨테이너에서는 무엇이 바뀌나요? {#beacon-nodejs}

Node.js 컨테이너는 공유 볼륨을 `/beacon-auto-instrumentation-nodejs`에 마운트합니다. Operator는 `NODE_OPTIONS`에 다음 프리로드 옵션을 추가합니다.

```text
--import=/beacon-auto-instrumentation-nodejs/node_modules/@beacon-observability/nodejs/register.mjs
```

[Beacon Node.js 가이드](../beacon/nodejs.md)

### Python 컨테이너에서는 무엇이 바뀌나요? {#beacon-python}

Operator는 `PYTHONPATH`로 `sitecustomize.py`를 로드하고 `OTEL_PYTHON_DISTRO`와 `OTEL_PYTHON_CONFIGURATOR`를 `beacon`으로 설정합니다. Python이 시작 시 `site` 모듈을 로드하고 환경 변수를 읽을 수 있어야 합니다.

[Beacon Python 가이드](../beacon/python.md)

:material-bullhorn-outline: DDTrace는 Datadog이 시작하고 오픈 소스로 공개한 트레이싱 프로젝트이며, 관련 저작권은 Datadog 및 기타 기여자에게 있습니다. <<<custom_key.brand_name>>>는 DDTrace 데이터 수신을 지원하며, DDTrace 사용 시 해당 프로젝트의 오픈 소스 라이선스를 따라야 합니다.
