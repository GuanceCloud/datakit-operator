# v1.6.x 이하 버전의 logfwd 사용법

이 문서는 기존 `instances` 어노테이션을 사용하는 배포용입니다. 현재 버전은 [logfwd 사용법](operator-logfwd.md)을 참조하세요.

DataKit의 `logfwdserver`를 활성화하고 Pod에서 `datakit_addr`의 `9533` 포트로 연결되는지 확인합니다. Deployment의 `spec.template.metadata.annotations`에 `admission.datakit/logfwd.instances`를 설정합니다. 이 어노테이션으로 사이드카를 활성화하고 수집 작업을 JSON 배열 문자열로 전달합니다.

```json
[
    {
        "datakit_addr": "datakit-service.datakit.svc:9533",
        "loggings": [
            {
                "logfiles": ["/var/log/app/*.log"],
                "ignore": [],
                "source": "app",
                "service": "checkout",
                "pipeline": "app.p",
                "character_encoding": "",
                "multiline_match": "^\\d{4}-\\d{2}-\\d{2}",
                "tags": {
                    "env": "production"
                }
            }
        ]
    }
]
```

주요 필드는 다음과 같습니다.

| 필드 | 설명 |
| --- | --- |
| `datakit_addr` | DataKit `logfwdserver` 주소 |
| `logfiles` | 파일 절대 경로 배열. glob을 지원합니다. |
| `ignore` | 제외할 파일 경로 배열. glob을 지원합니다. |
| `source` | 로그 소스 |
| `service` | 서비스 이름. 비어 있으면 `source`를 사용합니다. |
| `pipeline` | DataKit의 Pipeline 파일 이름 |
| `character_encoding` | 문자 인코딩. 일반적으로 비워 두면 자동으로 감지합니다. |
| `multiline_match` | 여러 줄 로그의 첫 줄 정규식. JSON에서는 백슬래시를 이스케이프해야 합니다. |
| `tags` | 로그에 추가할 태그 |

## Deployment 예시 {#datakit-operator-inject-logfwd-example}

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: logging-demo
spec:
  replicas: 1
  selector:
    matchLabels:
      app: logging-demo
  template:
    metadata:
      labels:
        app: logging-demo
      annotations:
        admission.datakit/logfwd.instances: '[{"datakit_addr":"datakit-service.datakit.svc:9533","loggings":[{"logfiles":["/var/log/app/*.log"],"source":"app"}]}]'
    spec:
      containers:
        - name: app
          image: busybox:1.36
          command: ["sh", "-c"]
          args:
            - mkdir -p /var/log/app; while true; do date >> /var/log/app/app.log; sleep 1; done
```

생성한 후 다음 명령을 실행합니다.

```shell
kubectl get pod -l app=logging-demo -o jsonpath='{.items[0].spec.containers[*].name}'
```

컨테이너 목록에 `datakit-logfwd`가 있는지 확인하고 로그 화면에서 `source=app`로 예시 기록을 검색합니다. 어노테이션 변경 후에는 Pod를 다시 만듭니다.
