# 레거시 Profiler 주입

???+ warning "Profiler 주입은 이전 버전과의 호환성을 위한 기능입니다"
    새 배포에는 [Flameshot](operator-flameshot.md)을 사용하세요. Flameshot에서는 프로세스별로 프로파일링 시간을 설정하고, 정해진 일정에 따라 또는 CPU나 메모리 사용량이 임계값에 도달할 때 프로파일링을 시작할 수 있습니다.

기존 `datakit-profiler` 사이드카는 Java 애플리케이션을 async-profiler로, Python 애플리케이션을 py-spy로 샘플링합니다.

## 사전 요구 사항 {#async-profiler-prerequisites}

- DataKit에서 Profile 수집기가 활성화되어 있어야 합니다.
- Pod 보안 정책에서 사이드카에 `SYS_PTRACE` 및 `SYS_ADMIN` capability를 추가할 수 있어야 합니다.

## Operator 구성 {#annotation-injection}

Operator의 `admission_inject_v2.profilers`에 언어별로 규칙을 설정합니다. 이 예시는 `check_annotation: false`이므로 `production`에서 기존 레이블이 `app=movies-java`인 Pod에 Java Profiler를 자동 주입합니다. 워크로드에 이미 사용 중인 네임스페이스와 레이블로 선택 조건을 바꾸세요.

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

워크로드별로 활성화하려면 규칙에 `check_annotation: true`를 설정합니다. 조건에 맞는 Deployment의 `spec.template.metadata.annotations`에 `admission.datakit/java-profiler.version` 또는 `admission.datakit/python-profiler.version`를 설정하고 값으로 해당 이미지 태그를 지정합니다. 개별 워크로드에서 끄려면 `admission.datakit/profiler.enabled: "false"`를 설정합니다.

규칙이 일치하면 Operator는 `datakit-profiler` 사이드카, 공유 프로세스 네임스페이스, 작업 디렉터리, `/tmp` 및 `/etc/localtime` 마운트를 추가하고 Pod의 `restartPolicy`를 `Always`로 설정합니다. 운영 환경에 적용하기 전에 이러한 변경 사항이 Pod 보안 정책에 부합하는지 확인하십시오.

## Java (async-profiler) {#async-profiler-example}

노드에서 `perf_events`를 허용해야 하며, 일반적으로 `kernel.perf_event_paranoid` 값이 `2` 이하여야 합니다.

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

py-spy는 CPython만 지원합니다. 위 규칙을 복사해 `name`을 바꾸고 `language`를 `python`으로, `image`를 `{{.K8sProfilersPySpyImage}}`로 설정합니다. 선택 조건에는 `app=movies-python` 등 Python 워크로드에 있는 레이블을 지정합니다.

## 주입 확인 {#profiler-verify}

ConfigMap을 직접 수정한 후에는 Operator를 재시작하고 대상 Pod를 다시 만듭니다. 새 Pod에 `datakit-profiler` 컨테이너가 있는지 확인합니다.

```shell
kubectl get pods -n production -l 'app in (movies-java,movies-python)' -o custom-columns='POD:.metadata.name,CONTAINERS:.spec.containers[*].name'
```

샘플이 없으면 사이드카 로그, capability, DataKit Profile 수신 주소를 확인합니다. Java는 노드의 `perf_events` 설정도 확인하고, Python은 대상 프로세스가 CPython인지 확인합니다.
