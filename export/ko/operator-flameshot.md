# DataKit Operator Flameshot 주입

DataKit Operator는 [:octicons-tag-24: v1.7.0](operator-changelog.md#cl-1.7.0)부터 Flameshot 사이드카 주입을 지원합니다. Flameshot은 일정 또는 리소스 임계값에 따라 Java, Python 및 Go 애플리케이션의 Profiling 데이터를 수집하며 레거시 Profiler 주입을 대체합니다.

## 사전 요구 사항 {#flameshot-prerequisites}

- [DataKit Operator를 설치](datakit-operator.md#install)하고 클러스터에 [DataKit](https://docs.<<<custom_key.brand_main_domain>>>/datakit/datakit-daemonset-deploy/){:target="_blank"}을 배포합니다.
- DataKit에서 [Profile 수집기](https://docs.<<<custom_key.brand_main_domain>>>/datakit/datakit-daemonset-deploy/#using-k8-env){:target="_blank"}가 활성화되어 있어야 합니다.
- 대상 Pod의 보안 정책에서 사이드카에 `SYS_PTRACE` capability를 추가할 수 있어야 합니다.

## Operator 구성 {#flameshot-usage}

Operator의 `admission_inject_v2.flameshots`에서 `namespace_selectors`와 `label_selectors`로 주입할 Pod를, `processes`로 샘플링할 프로세스를 선택합니다. 배포 템플릿은 `default`만 선택하고 `processes`는 비어 있습니다. 그 범위에서 사용하려면 기본 규칙을 수정하거나 더 구체적인 규칙을 앞에 둡니다.

```json
{
    "admission_inject_v2": {
        "flameshots": [
            {
                "name": "flameshot-java",
                "namespace_selectors": ["^production$"],
                "label_selectors": ["app=java-demo"],
                "image": "{{.FlameshotImage}}",
                "envs": {
                    "FLAMESHOT_DATAKIT_ADDR": "http://datakit-service.datakit:9529/profiling/v1/input",
                    "FLAMESHOT_PROFILING_PATH": "/flameshot-data",
                    "FLAMESHOT_HTTP_LOCAL_IP": "{fieldRef:status.podIP}",
                    "FLAMESHOT_HTTP_LOCAL_PORT": "8089"
                },
                "processes": "[{\"service\":\"java-demo\",\"language\":\"java\",\"command\":\"^java\\\\b.*app\\\\.jar$\",\"events\":\"cpu\",\"duration\":\"30s\",\"cpu_usage_percent\":80}]",
                "enable_prometheus_annotations": true
            }
        ]
    }
}
```

이 규칙은 `production`에서 기존 레이블이 `app=java-demo`인 Pod를 선택합니다. 두 조건을 모두 충족해야 합니다. 워크로드에 전용 레이블이나 버전 어노테이션을 추가할 필요는 없습니다.

| 필드 | 설명 |
| --- | --- |
| `name` | 로그에서 규칙을 식별하는 이름. 구성을 권장합니다. |
| `namespace_selectors` | Namespace 정규식 배열 |
| `label_selectors` | Pod Label Selector 배열 |
| `image` | Flameshot 사이드카 이미지 |
| `envs` | 사이드카 환경 변수 |
| `processes` | **필수**이며 비워 둘 수 없습니다. 프로세스 일치 및 수집 정책을 정의하는 JSON 배열 문자열입니다. |
| `enable_prometheus_annotations` | Flameshot 메트릭 수집 Annotation을 자동으로 추가할지 여부. 기본값은 `false`입니다. |
| `resources` | 사이드카 리소스 구성. 없거나 잘못된 경우 기본값을 사용합니다. |

주입하려면 `FLAMESHOT_PROFILING_PATH`와 유효한 `FLAMESHOT_HTTP_LOCAL_PORT`가 필요합니다. 둘 중 하나라도 없거나 `processes`가 비어 있으면 Operator는 주입을 건너뛰고 warning을 기록합니다.

Flameshot은 처음 일치하는 규칙을 사용합니다. 특정 워크로드를 제외하려면 Pod 템플릿에 `admission.datakit/flameshot.enabled: "false"`를 설정합니다.

## 주입 결과 {#flameshot-injection-result}

새 Pod에는 `datakit-flameshot` 사이드카가 추가되고 프로세스 네임스페이스가 공유됩니다. 사이드카는 `SYS_PTRACE`로 대상 프로세스에 접근하고 공유 `FLAMESHOT_PROFILING_PATH` 디렉터리에서 샘플링 파일을 읽습니다. Pod의 `restartPolicy`는 `Always`로 설정됩니다.

## 수집 구성 {#envs}

이 예시는 Java 프로세스의 CPU 사용률이 80%에 이르면 30초 동안 샘플링하며 서비스 이름은 `java-demo`입니다. 정기적으로도 샘플링하려면 `envs`에서 `FLAMESHOT_AUTO_PROFILING`을 예를 들어 `5m`으로 설정합니다. `processes`의 명령 정규식과 서비스 이름을 실제 앱에 맞게 변경하세요.

| 환경 변수 | 설명 |
| --- | --- |
| `FLAMESHOT_DATAKIT_ADDR` | DataKit Profiling 수신 주소 |
| `FLAMESHOT_MONITOR_INTERVAL` | 프로세스 및 리소스 모니터링 간격 |
| `FLAMESHOT_LOG_LEVEL` | Flameshot 로그 수준 |
| `FLAMESHOT_PROFILING_PATH` | Profiling 임시 파일 공유 디렉터리. 주입에 필요합니다. |
| `FLAMESHOT_HTTP_LOCAL_IP` | Flameshot HTTP 수신 IP |
| `FLAMESHOT_HTTP_LOCAL_PORT` | Flameshot HTTP 및 메트릭 포트. 주입에 필요합니다. |
| `FLAMESHOT_SERVICE` | 모든 프로세스 규칙의 service 덮어쓰기 |
| `FLAMESHOT_TAGS` | 전역 Profiling 태그 |
| `FLAMESHOT_POD_CPU_LIMIT` | Pod CPU limit. CPU 코어의 1/1000 단위입니다. |
| `FLAMESHOT_POD_MEM_LIMIT` | Pod 메모리 limit. 단위는 MiB입니다. |

언어별 프로세스 선택, 샘플링 이벤트, 임곗값은 [Flameshot 가이드](../integrations/flameshot.md)를 참조하세요.

### Prometheus Annotation {#prom-anno}

Flameshot 자체 메트릭도 수집하려면 DataKit KubernetesPrometheus에서 Pod 어노테이션 자동 검색을 켜고 규칙에 `enable_prometheus_annotations: true`를 설정합니다. Operator가 다음 어노테이션을 추가합니다. 프로파일링 자체에는 이 어노테이션이 필요하지 않습니다.

```yaml
prometheus.io/scrape: "true"
prometheus.io/port: "8089"
prometheus.io/scheme: "http"
prometheus.io/path: "/metrics"
prometheus.io/param_measurement: "flameshot"
```

포트는 `FLAMESHOT_HTTP_LOCAL_PORT`에서 가져옵니다. Pod에 `prometheus.io/`로 시작하는 Annotation이 하나라도 있으면 Operator는 사용자 구성을 유지하고 위 Annotation을 추가하지 않습니다.

## Deployment 예시 {#flameshot-example}

`production` 네임스페이스를 준비합니다. 예시는 `java -jar /app/app.jar`로 시작하는 앱을 가정합니다. 실제 이미지와 시작 명령으로 바꾸고 Operator 규칙의 `command` 정규식도 맞춰 주세요.

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: java-demo
  namespace: production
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
          command: ["java", "-jar", "/app/app.jar"]
```

Operator ConfigMap을 직접 수정했다면 Operator를 재시작하고 대상 Pod를 생성하거나 다시 만듭니다. 사이드카가 주입되었는지 확인하세요.

```shell
kubectl -n production get pod -l app=java-demo -o jsonpath='{.items[0].spec.containers[*].name}'
kubectl -n production logs -l app=java-demo -c datakit-flameshot
```

컨테이너 목록에서 `datakit-flameshot`을 확인합니다. CPU 임곗값에 도달해 샘플링이 완료되면 <<<custom_key.brand_name>>> Profiling 화면에서 서비스 `java-demo`를 조회합니다. 데이터가 없으면 프로세스 명령, 임곗값 충족 여부, 사이드카에서 DataKit 수신 주소로의 연결을 확인하세요.
