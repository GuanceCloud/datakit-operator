# DataKit Operator DDTrace 주입

DataKit Operator는 Pod 생성 시 DDTrace 자동 계측 에이전트를 주입하며 Java, Python, PHP 및 Node.js를 지원합니다. Operator는 Pod에 `datakit-lib-init` init Container와 `/datadog-lib` 공유 볼륨을 추가하고 모든 일반 애플리케이션 컨테이너의 시작 환경을 변경합니다. 기존 Pod는 변경되지 않으므로 다시 생성해야 적용됩니다.

## 사용 방법 {#datakit-operator-inject-lib-usage}

[DataKit Operator를 설치](datakit-operator.md#install)하고 DataKit에서 [DDTrace 수집기](../integrations/ddtrace.md)를 활성화합니다. 애플리케이션 Pod에서 DataKit의 HTTP 포트(기본값 `9529`)에 접근할 수 있어야 합니다.

### 주입 방식 선택 {#ddtrace-injection-modes}

Operator YAML의 `admission_inject_v2.ddtraces`에서 대상을 선택합니다. `namespace_selectors`는 네임스페이스를, `label_selectors`는 Pod의 기존 레이블을 확인합니다. 하나 이상의 목록을 설정합니다. 설정한 각 목록에서 하나 이상 일치해야 합니다. 자세한 내용은 [선택 조건 문법](datakit-operator.md#selectors-injection)을 참조하세요.

| 사용 방식 | Operator 규칙 | 워크로드 설정 |
| --- | --- | --- |
| [플랫폼에서 일괄 주입](operator-ddtrace.md#ddtrace-config) | `check_annotation: false`(필드 기본값)로 두고 `image`에 버전을 지정합니다. | 워크로드 YAML은 그대로 둡니다. Pod에 버전 어노테이션이 있어도 규칙의 이미지를 사용합니다. |
| [워크로드별로 활성화](operator-ddtrace.md#check-annotation-config) | 같은 규칙에서 선택 조건을 유지하고 `check_annotation: true`로 설정합니다. | 대상 Deployment의 `spec.template.metadata.annotations`에 언어별 버전 어노테이션을 설정합니다. 기존 값은 그대로 사용할 수 있습니다. 선택 범위 밖의 Pod는 어노테이션을 추가해도 이 규칙과 일치하지 않습니다. |

### 지원 범위 및 이미지 {#ddtrace-lib-image-selection}

| 언어 | 애플리케이션 런타임 | 기본 이미지 |
| --- | --- | --- |
| Java | DDTrace Java Agent가 지원하는 JVM | `{{.DDTraceJavaImage}}` |
| Python | Python 3.7 | `{{.DDTracePython37Image}}` |
| Python | Python 3.8 | `{{.DDTracePython38Image}}` |
| Python | Python 3.9~3.14 | `{{.DDTracePythonImage}}` |
| PHP | Linux GNU 또는 musl | `{{.DDTracePHPImage}}` |
| Node.js | Node.js 16 | `{{.DDTraceNodeJS16Image}}` |
| Node.js | Node.js 18~25 | `{{.DDTraceNodeJSImage}}` |

이미지 버전은 애플리케이션 컨테이너의 언어 런타임과 호환되어야 합니다. 오프라인 환경에서는 이미지를 프라이빗 레지스트리에 동기화하고 규칙의 `image`에 전체 주소를 입력할 수 있습니다.

PHP 앱 이미지가 glibc를 사용하면 `php_loader_flavor`를 `linux-gnu`로, Alpine처럼 musl을 사용하면 `linux-musl`로 설정합니다. Operator는 libc를 감지하지 않으며 값이 없거나 잘못되면 `linux-gnu`를 사용합니다.

### 구성 규칙 {#ddtrace-config}

Operator의 `admission_inject_v2.ddtraces`에 기존 순서를 유지하며 규칙을 추가합니다. 아래 Java 규칙은 `default`에서 기존 레이블이 `app=java-demo`인 Pod를 선택합니다.

배포 템플릿의 `ddtraces` 기본값은 `[]`입니다. 기본 설정에서는 규칙을 먼저 추가해야 하며, Pod 어노테이션만으로는 DDTrace가 활성화되지 않습니다.

```json
{
    "admission_inject_v2": {
        "ddtraces": [
            {
                "name": "ddtrace-java",
                "language": "java",
                "namespace_selectors": ["^default$"],
                "label_selectors": ["app=java-demo"],
                "check_annotation": false,
                "image": "{{.DDTraceJavaImage}}",
                "envs": {
                    "DD_AGENT_HOST": "datakit-service.datakit.svc.cluster.local",
                    "DD_TRACE_AGENT_PORT": "9529",
                    "DD_JMXFETCH_STATSD_HOST": "datakit-service.datakit.svc.cluster.local",
                    "DD_JMXFETCH_STATSD_PORT": "8125",
                    "DD_SERVICE": "{fieldRef:metadata.labels['app']}",
                    "POD_NAME": "{fieldRef:metadata.name}",
                    "POD_NAMESPACE": "{fieldRef:metadata.namespace}",
                    "NODE_NAME": "{fieldRef:spec.nodeName}",
                    "DD_TAGS": "pod_name:$(POD_NAME),pod_namespace:$(POD_NAMESPACE),host:$(NODE_NAME)"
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

다른 언어에는 규칙을 복사하여 `name`, `language`, 선택 조건, `image`를 변경합니다. [이미지 표](operator-ddtrace.md#ddtrace-lib-image-selection)에서 런타임에 맞는 이미지를 선택하고 Java 전용 변수인 `DD_JMXFETCH_STATSD_HOST`와 `DD_JMXFETCH_STATSD_PORT`는 삭제합니다. PHP는 libc에 맞게 `php_loader_flavor`도 설정합니다.

| 필드 | 설명 |
| --- | --- |
| `name` | 로그에서 규칙을 식별하는 이름. 구성을 권장합니다. |
| `language` | 필수. `java`, `python`, `php` 또는 `nodejs`를 사용할 수 있습니다. |
| `namespace_selectors` | Namespace 정규식 배열 |
| `label_selectors` | Pod Label Selector 배열 |
| `check_annotation` | Pod에 해당 언어의 버전 Annotation을 요구할지 여부. 기본값은 `false`입니다. |
| `image` | 필수. 언어 라이브러리 init Container 이미지 |
| `envs` | 모든 일반 애플리케이션 컨테이너에 주입할 환경 변수 |
| `resources` | init Container 리소스 구성. 없거나 잘못된 경우 기본값을 사용합니다. |
| `php_loader_flavor` | PHP에서만 사용. `linux-gnu` 또는 `linux-musl`을 선택할 수 있습니다. |

## 주입 방식 {#ddtrace-injection}

| 언어 | Operator가 애플리케이션 컨테이너에 적용하는 변경 |
| --- | --- |
| Java | `/datadog-lib`를 마운트하고 `JAVA_TOOL_OPTIONS`에 `-javaagent:/datadog-lib/dd-java-agent.jar` 추가 |
| Python | `/datadog-lib`를 마운트하고 `/datadog-lib/`를 `PYTHONPATH` 앞에 추가 |
| PHP | `/datadog-lib`를 마운트하고 `DD_LOADER_PACKAGE_PATH` 및 `PHP_INI_SCAN_DIR`를 구성하여 `dd_library_loader.ini` 로드 |
| Node.js | `/datadog-lib`를 마운트하고 `NODE_OPTIONS`에 `--require=/datadog-lib/node_modules/dd-trace/init` 추가 |

Operator는 기존 시작 옵션을 유지합니다. 시작 옵션 충돌로 주입을 건너뛰면 Operator 로그를 확인하세요.

규칙의 일반 환경 변수는 애플리케이션 컨테이너에 있는 동일한 이름의 변수를 덮어쓰지 않습니다. `DD_TAGS`는 예외입니다. 양쪽 값이 모두 일반 문자열이면 Operator가 태그를 병합합니다.

## Annotation 및 버전 {#check-annotation-config}

한 워크로드에서 DDTrace 주입을 끄려면 Pod 템플릿에 `admission.datakit/ddtrace.enabled: "false"`를 설정합니다. 이 스위치가 `"true"`여도 규칙의 선택 조건과 버전 어노테이션 요건을 충족해야 합니다. 모든 트레이싱 프로브를 끄려면 `admission.datakit/tracing.enabled: "false"`를 설정합니다.

규칙에서 `check_annotation: true`를 설정하면 Pod에 해당 언어의 버전 Annotation도 있어야 합니다.

| 언어 | 버전 Annotation |
| --- | --- |
| Java | `admission.datakit/java-lib.version` |
| Python | `admission.datakit/python-lib.version` |
| PHP | `admission.datakit/php-lib.version` |
| Node.js | `admission.datakit/nodejs-lib.version` |

버전 값이 비어 있지 않으면 `image`의 태그만 바뀌며 레지스트리와 이미지 이름은 유지됩니다.

예를 들어 `default`에서 `app=java-demo`가 있는 Java 워크로드를 개별 활성화하려면 위 규칙의 `check_annotation`을 `true`로 바꾸고 대상 Deployment의 Pod 템플릿에 버전을 지정합니다.

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/java-lib.version: "v1.60.4-ext"
```

### Beacon 및 OTel과의 관계 {#ddtrace-probe-selection}

한 Pod에는 트레이싱 프로브를 최대 하나만 주입하며, Beacon → OTel → DDTrace 순서로 확인합니다. 조건을 충족하는 규칙이 없을 때만 다음 프로브를 확인합니다. Beacon이나 OTel 대상이기도 한 앱에 DDTrace를 사용하려면 해당 앱을 선택하는 모든 상위 규칙의 범위를 좁힙니다. 또는 필요에 따라 Pod 템플릿에 `admission.datakit/beacon.enabled: "false"`와 `admission.datakit/otel.enabled: "false"`를 설정합니다.

같은 프로브에 규칙이 여러 개면 Pod가 선택 조건과 어노테이션 요건을 모두 충족하는 첫 번째 규칙을 설정 순서대로 적용합니다.

## Deployment 예시 {#anno-demo}

이 Deployment는 앞의 Java 규칙과 일치합니다. 적용하기 전에 `example/java-demo:1.0.0`를 사용할 Java 애플리케이션 이미지로 바꾸세요.

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: java-demo
  namespace: default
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
```

이 워크로드에서 DDTrace 주입을 비활성화하려면 Pod 템플릿에 다음 어노테이션을 추가하세요.

```yaml
spec:
  template:
    metadata:
      annotations:
        admission.datakit/ddtrace.enabled: "false"
```

## 검증 및 문제 해결 {#ddtrace-verify}

ConfigMap을 직접 수정했다면 먼저 Operator를 재시작합니다. 애플리케이션 Pod를 다시 생성한 후 각 Pod의 init 컨테이너를 확인합니다.

```shell
kubectl -n default get pods -l app=java-demo \
  -o custom-columns='POD:.metadata.name,INIT:.spec.initContainers[*].name'
```

`INIT` 열에 `datakit-lib-init`이 있으면 에이전트가 주입된 것입니다. 애플리케이션에 요청을 보낸 후 APM의 트레이스 목록에서 서비스 이름 `java-demo`로 필터링합니다.

주입되지 않거나 init 컨테이너에 실패하면 [공통 문제 해결](datakit-operator.md#debug)을 참조하세요.

- init Container는 성공했지만 Trace가 없음: 애플리케이션 프로세스에 주입된 시작 환경이 유지되는지 확인하고 `DD_AGENT_HOST` 및 `DD_TRACE_AGENT_PORT`에 접근할 수 있는지 확인하십시오.
- PHP 시작 실패: 애플리케이션 이미지가 glibc와 musl 중 무엇을 사용하는지 확인하고 올바른 `php_loader_flavor`를 설정하십시오.

:material-bullhorn-outline: DDTrace는 Datadog이 시작하고 오픈 소스로 공개한 트레이싱 프로젝트이며, 관련 저작권은 Datadog 및 기타 기여자에게 있습니다. <<<custom_key.brand_name>>>는 DDTrace 데이터 수신을 지원하며, DDTrace 사용 시 해당 프로젝트의 오픈 소스 라이선스를 따라야 합니다.
