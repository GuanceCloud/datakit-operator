// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Guance Cloud (https://www.guance.com/).
// Copyright 2021-present Guance, Inc.

package webhook

import (
	"encoding/json"
	"os"
	"testing"

	jsonpatch "github.com/evanphx/json-patch"
	"github.com/stretchr/testify/assert"
	"gitlab.jiagouyun.com/cloudcare-tools/datakit-operator/config"
	admissionv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
)

func useWebhookBeaconConfig(t *testing.T) {
	t.Helper()
	original := config.Cfg
	config.Cfg = &config.Configuration{AdmissionInject: config.AdmissionInjectConfig{
		Logfwds: config.LogfwdRules{&config.LogfwdRule{
			InjectRule: config.InjectRule{
				Selector: config.Selector{Labels: []string{"with-logfwd=true"}},
				Image:    "logfwd:test",
			},
		}},
		Beacons: config.BeaconRules{&config.BeaconRule{
			InjectRule: config.InjectRule{
				Selector: config.Selector{Namespaces: []string{"default"}},
				Image:    "ghcr.io/beacon-observability/beacon-java:1.3.4",
			},
			Language: "java",
		}},
	}}
	assert.NoError(t, config.Cfg.Setup())
	t.Cleanup(func() { config.Cfg = original })
}

func TestDefaultJavaBeaconRequiresVersionAnnotation(t *testing.T) {
	original := config.Cfg
	t.Cleanup(func() { config.Cfg = original })
	data, err := os.ReadFile("../../samples/injection-config.json")
	if err != nil {
		t.Fatal(err)
	}
	config.Cfg = &config.Configuration{}
	if err := json.Unmarshal(data, config.Cfg); err != nil {
		t.Fatal(err)
	}
	if err := config.Cfg.Setup(); err != nil {
		t.Fatal(err)
	}

	const versionKey = "admission.datakit/beacon-java-lib.version"
	for _, tc := range []struct {
		name        string
		namespace   string
		labels      map[string]string
		annotations map[string]string
		wantBeacon  bool
	}{
		{"no opt-in", "default", nil, nil, false},
		{"old label only", "default", map[string]string{"admission.datakit/beacon-language": "java"}, nil, false},
		{"enabled switch only", "default", nil, map[string]string{"admission.datakit/beacon.enabled": "true"}, false},
		{"Java version without labels", "default", nil, map[string]string{versionKey: "test-version"}, true},
		{"other language", "default", nil, map[string]string{"admission.datakit/beacon-python-lib.version": "test-version"}, false},
		{"other namespace", "nondefault", nil, map[string]string{versionKey: "test-version"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pod := corev1.Pod{}
			pod.Name, pod.Namespace = "orders", tc.namespace
			pod.Labels, pod.Annotations = tc.labels, tc.annotations
			pod.Spec.Containers = []corev1.Container{{Name: "app", Image: "orders:test"}}
			raw, err := json.Marshal(pod)
			if err != nil {
				t.Fatal(err)
			}
			req := podAdmissionRequest(raw, admissionv1.Create)
			req.Namespace = tc.namespace
			ops, err := mutateRequest(req)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.wantBeacon {
				assert.JSONEq(t, "[]", string(ops))
				return
			}
			patch, err := jsonpatch.DecodePatch(ops)
			if err != nil {
				t.Fatal(err)
			}
			updated, err := patch.Apply(raw)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(updated, &pod); err != nil {
				t.Fatal(err)
			}
			if !assert.Len(t, pod.Spec.InitContainers, 1) {
				return
			}
			assert.Equal(t, "datakit-beacon-lib-init", pod.Spec.InitContainers[0].Name)
			assert.Equal(t, "ghcr.io/beacon-observability/beacon-java:test-version", pod.Spec.InitContainers[0].Image)
		})
	}
}

func TestSavedBeaconLabelRuleStillInjectsWithoutAnnotation(t *testing.T) {
	original := config.Cfg
	t.Cleanup(func() { config.Cfg = original })
	config.Cfg = &config.Configuration{}
	rawConfig := []byte(`{"admission_inject_v2":{"beacons":[{
		"language":"java",
		"namespace_selectors":["^default$"],
		"label_selectors":["admission.datakit/beacon-language=java"],
		"check_annotation":false,
		"image":"example.com/beacon-java:saved"
	}]}}`)
	if err := json.Unmarshal(rawConfig, config.Cfg); err != nil {
		t.Fatal(err)
	}
	if err := config.Cfg.Setup(); err != nil {
		t.Fatal(err)
	}
	rawPod := []byte(`{"metadata":{"name":"orders","labels":{"admission.datakit/beacon-language":"java"}},
		"spec":{"containers":[{"name":"app","image":"orders:test"}]}}`)
	patch, err := mutateRequest(podAdmissionRequest(rawPod, admissionv1.Create))
	if err != nil {
		t.Fatal(err)
	}
	assert.Contains(t, string(patch), "datakit-beacon-lib-init")
	assert.Contains(t, string(patch), "example.com/beacon-java:saved")
}

func TestBeaconAdmissionPatchAndReinvocation(t *testing.T) {
	useWebhookBeaconConfig(t)
	raw := []byte(`{
  "apiVersion":"v1","kind":"Pod","metadata":{"name":"beacon","namespace":"default","labels":{"with-logfwd":"true"}},
  "spec":{
    "securityContext":{"runAsNonRoot":true,"supplementalGroupsPolicy":"Strict"},
    "containers":[{"name":"app","image":"java:21","env":[{"name":"JAVA_TOOL_OPTIONS","value":"-Xmx256m"}],"securityContext":{"appArmorProfile":{"type":"RuntimeDefault"}}}],
    "initContainers":[{"name":"application-init","image":"busybox","restartPolicy":"Always"}]
  },
  "status":{"hostIPs":[{"ip":"10.0.0.1"}]}
}`)
	patchBytes, err := mutateRequest(podAdmissionRequest(raw, admissionv1.Create))
	if !assert.NoError(t, err) {
		return
	}
	response := mutationResponsev1(patchBytes, err)
	assert.True(t, response.Allowed)
	var operations []struct {
		Path string `json:"path"`
	}
	if !assert.NoError(t, json.Unmarshal(patchBytes, &operations)) {
		return
	}
	for _, op := range operations {
		assert.NotEqual(t, "/spec", op.Path)
		assert.NotEqual(t, "/spec/containers", op.Path)
		assert.NotEqual(t, "/spec/initContainers", op.Path)
		assert.NotContains(t, op.Path, "securityContext")
	}
	patch, err := jsonpatch.DecodePatch(patchBytes)
	if !assert.NoError(t, err) {
		return
	}
	mutated, err := patch.Apply(raw)
	if !assert.NoError(t, err) {
		return
	}
	for _, unknown := range []string{`"supplementalGroupsPolicy":"Strict"`, `"appArmorProfile"`, `"restartPolicy":"Always"`, `"hostIPs"`} {
		assert.Contains(t, string(mutated), unknown)
	}
	var pod corev1.Pod
	if !assert.NoError(t, json.Unmarshal(mutated, &pod)) || !assert.Len(t, pod.Spec.InitContainers, 2) {
		return
	}
	assert.Equal(t, "datakit-beacon-lib-init", pod.Spec.InitContainers[1].Name)
	assert.Contains(t, pod.Spec.Containers[0].Env[0].Value, "-Xmx256m -javaagent:/beacon-auto-instrumentation-java/javaagent.jar")
	if assert.Len(t, pod.Spec.Containers[0].VolumeMounts, 1) {
		assert.True(t, pod.Spec.Containers[0].VolumeMounts[0].ReadOnly)
	}
	if assert.Len(t, pod.Spec.Containers, 2) {
		assert.Equal(t, "datakit-logfwd", pod.Spec.Containers[1].Name)
	}
	patchBytes, err = mutateRequest(podAdmissionRequest(mutated, admissionv1.Create))
	assert.NoError(t, err)
	assert.JSONEq(t, `[]`, string(patchBytes))
}

func TestBeaconAdmissionSkipsWithoutRejectingPod(t *testing.T) {
	useWebhookBeaconConfig(t)
	for _, tc := range []struct {
		name, annotations, env string
		operation              admissionv1.Operation
	}{
		{"global disabled", `"admission.datakit/enabled":"false"`, `[]`, admissionv1.Create},
		{"beacon disabled", `"admission.datakit/beacon.enabled":"false"`, `[]`, admissionv1.Create},
		{"update", ``, `[]`, admissionv1.Update},
		{"unmergeable startup env", ``, `[{"name":"JAVA_TOOL_OPTIONS","valueFrom":{"secretKeyRef":{"name":"jvm","key":"options"}}}]`, admissionv1.Create},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte(`{"apiVersion":"v1","kind":"Pod","metadata":{"name":"skip","namespace":"default","annotations":{` + tc.annotations + `}},"spec":{"containers":[{"name":"app","image":"java:21","env":` + tc.env + `}]}}`)
			patch, err := mutateRequest(podAdmissionRequest(raw, tc.operation))
			assert.NoError(t, err)
			assert.JSONEq(t, `[]`, string(patch))
			assert.True(t, mutationResponsev1(patch, err).Allowed)
		})
	}
}

func TestTracingExclusionAdmission(t *testing.T) {
	useWebhookBeaconConfig(t)
	cfg := &config.Cfg.AdmissionInject
	rule := cfg.Beacons[0].InjectRule
	cfg.OTels = config.OTelRules{&config.OTelRule{InjectRule: rule, Language: "java"}}
	cfg.DDTraces = config.DDTraceRules{&config.DDTraceRule{InjectRule: rule, Language: "java"}}
	assert.NoError(t, cfg.Setup())

	const manual = "-javaagent:/custom/renamed.jar"
	ref := corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "options"}, Key: "value"}}
	from := corev1.EnvFromSource{ConfigMapRef: &corev1.ConfigMapEnvSource{
		LocalObjectReference: corev1.LocalObjectReference{Name: "jvm-settings"},
	}}
	prefixed := from
	prefixed.Prefix = "APP_"
	for _, tc := range []struct {
		name        string
		env         []corev1.EnvVar
		envFrom     []corev1.EnvFromSource
		cmd         []string
		annotations map[string]string
		inject      bool
	}{
		{name: "manual flags through earlier env", env: []corev1.EnvVar{{Name: "FLAGS", Value: manual}, {Name: "MORE", Value: "-Xmx128m $(FLAGS)"}, {Name: "JAVA_TOOL_OPTIONS", Value: "$(MORE)"}}},
		{name: "app flags from ConfigMap or Secret", env: []corev1.EnvVar{{Name: "FLAGS", ValueFrom: &ref}, {Name: "JAVA_TOOL_OPTIONS", Value: "$(FLAGS)"}}},
		{name: "opaque JDK options", env: []corev1.EnvVar{{Name: "JDK_JAVA_OPTIONS", ValueFrom: &ref}}},
		{name: "opaque legacy options", env: []corev1.EnvVar{{Name: "_JAVA_OPTIONS", ValueFrom: &ref}}},
		{name: "forward reference", env: []corev1.EnvVar{{Name: "JDK_JAVA_OPTIONS", Value: "$(LATER)"}, {Name: "LATER", Value: "-Xmx128m"}}},
		{name: "entrypoint expands flags", env: []corev1.EnvVar{{Name: "FLAGS", Value: manual}}, cmd: []string{"java", "$(FLAGS)", "Main"}},
		{name: "shell expands flags", env: []corev1.EnvVar{{Name: "FLAGS", Value: manual}}, cmd: []string{"sh", "-c", "exec java ${FLAGS} Main"}},
		{name: "shell expands flags with empty default", env: []corev1.EnvVar{{Name: "JAVA_OPTS", Value: manual}}, cmd: []string{"sh", "-c", "exec java ${JAVA_OPTS:-} -jar app.jar"}},
		{name: "shell forwards injected JVM options with a heap fallback", cmd: []string{"sh", "-c", "exec java ${JAVA_TOOL_OPTIONS:--Xmx128m} -jar app.jar"}},
		{name: "shell forwards injected JVM options with an unset-only fallback", cmd: []string{"sh", "-c", "exec java ${JAVA_TOOL_OPTIONS--Xmx128m} -jar app.jar"}},
		{name: "shell assigns a JVM heap default", cmd: []string{"sh", "-c", "exec java ${JAVA_TOOL_OPTIONS:=-Xmx128m} -jar app.jar"}},
		{name: "shell default before a manual agent", env: []corev1.EnvVar{{Name: "JAVA_OPTS", Value: "-Xmx128m"}}, cmd: []string{"sh", "-c", "exec java ${JAVA_OPTS:--Xmx128m} -javaagent:/app/otel.jar -jar app.jar"}},
		{name: "known heap options with a plain shell fallback", env: []corev1.EnvVar{{Name: "JAVA_OPTS", Value: "-Xmx128m"}}, cmd: []string{"sh", "-c", "exec java ${JAVA_OPTS:--Xmx128m} -jar app.jar"}, inject: true},
		{name: "OTel respects the same JVM fallback", annotations: map[string]string{"admission.datakit/beacon.enabled": "false"}, cmd: []string{"sh", "-c", "exec java ${JAVA_TOOL_OPTIONS:--Xmx128m} -jar app.jar"}},
		{name: "unrelated heap fallback after jar", cmd: []string{"sh", "-c", "exec java -jar app.jar ${APP_HEAP:--Xmx128m}"}, inject: true},
		{name: "shell expands heap flags with empty default", env: []corev1.EnvVar{{Name: "JAVA_OPTS", Value: "-Xmx128m"}}, cmd: []string{"sh", "-c", "exec java ${JAVA_OPTS:-} -jar app.jar"}, inject: true},
		{name: "kubelet forwards updated options into shell", env: []corev1.EnvVar{{Name: "JAVA_TOOL_OPTIONS", Value: "-Xmx128m"}}, cmd: []string{"sh", "-c", "exec java $(JAVA_TOOL_OPTIONS) -jar app.jar"}},
		{name: "unresolved app argument does not hide manual flags", env: []corev1.EnvVar{{Name: "FLAGS", Value: manual}}, cmd: []string{"sh", "-c", "exec java ${FLAGS} -jar app.jar $(POD_IP)"}},
		{name: "unresolved Kubernetes argument after jar", cmd: []string{"sh", "-c", "exec java -jar app.jar $(POD_IP)"}, inject: true},
		{name: "shell path is a classpath argument", cmd: []string{"sh", "-c", "exec java -cp $APP_HOME/classes Main"}, inject: true},
		{name: "classpath and application arguments in argv", env: []corev1.EnvVar{{Name: "CLASSPATH", ValueFrom: &ref}}, cmd: []string{"java", "-cp", "$(CLASSPATH)", "com.example.Main", "$(INSTANCE_ID)", manual}, inject: true},
		{name: "classpath and application arguments in shell", env: []corev1.EnvVar{{Name: "CLASSPATH", ValueFrom: &ref}}, cmd: []string{"sh", "-c", `exec java -classpath "$CLASSPATH" com.example.Main "$INSTANCE_ID"`}, inject: true},
		{name: "manual agent after JVM arguments", cmd: []string{"sh", "-c", `exec java @/app/jvm.options -cp "/app with spaces" -javaagent:/manual/tracer.jar Main`}},
		{name: "manual agent on outer shell environment", cmd: []string{"/usr/bin/env", "JDK_JAVA_OPTIONS=" + manual, "sh", "-c", "exec java -jar app.jar"}},
		{name: "opaque flags after module path", cmd: []string{"java", "--module-path", "$(MODULE_PATH)", "$(FLAGS)", "-m", "demo/main"}},
		{name: "forwarding updated options", env: []corev1.EnvVar{{Name: "JAVA_TOOL_OPTIONS", Value: "-Xmx128m"}, {Name: "_JAVA_OPTIONS", Value: "$(JAVA_TOOL_OPTIONS)"}}},
		{name: "tracing disabled", annotations: map[string]string{"admission.datakit/tracing.enabled": "false"}},
		{name: "app on its own node preload", env: []corev1.EnvVar{{Name: "NODE_OPTIONS", Value: "--require @opentelemetry/auto-instrumentations-node/register"}}},
		{name: "manual datadog python launcher", cmd: []string{"ddtrace-run", "python", "app.py"}},
		{name: "known unrelated JVM flags", env: []corev1.EnvVar{{Name: "FLAGS", Value: "-Xmx128m -javaagent:/tools/org.jacoco.agent-0.8.12-runtime.jar"}, {Name: "JAVA_TOOL_OPTIONS", Value: "$(FLAGS)"}, {Name: "OTEL_SERVICE_NAME", Value: "app"}}, inject: true},
		{name: "escaped Kubernetes dollar", env: []corev1.EnvVar{{Name: "JAVA_TOOL_OPTIONS", Value: "-Dexample=$$(LITERAL)"}}, inject: true},
		{name: "unrelated unresolved app argument", cmd: []string{"app", "--listen=$(POD_IP)"}, inject: true},
		{name: "shell variable belongs to the application", env: []corev1.EnvVar{{Name: "PORT", ValueFrom: &ref}}, cmd: []string{"sh", "-c", "exec java -jar /app.jar --server.port=$PORT"}, inject: true},
		{name: "startup options may come from envFrom", envFrom: []corev1.EnvFromSource{from}},
		{name: "explicit startup options take precedence", envFrom: []corev1.EnvFromSource{from}, env: []corev1.EnvVar{{Name: "JAVA_TOOL_OPTIONS", Value: "-Xmx128m"}}, inject: true},
		{name: "unrelated envFrom prefix", envFrom: []corev1.EnvFromSource{prefixed}, inject: true},
		{name: "permissive tracing annotation", annotations: map[string]string{"admission.datakit/tracing.enabled": "typo"}, inject: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pod := corev1.Pod{}
			pod.Name, pod.Namespace, pod.Annotations = "probe", "default", tc.annotations
			pod.Spec.Containers = []corev1.Container{{Name: "app", Image: "java:17", Command: tc.cmd, Env: tc.env, EnvFrom: tc.envFrom}}
			raw, err := json.Marshal(pod)
			if !assert.NoError(t, err) {
				return
			}
			patchBytes, err := mutateRequest(podAdmissionRequest(raw, admissionv1.Create))
			if !assert.NoError(t, err) {
				return
			}
			if !tc.inject {
				assert.JSONEq(t, `[]`, string(patchBytes))
				return
			}
			patch, err := jsonpatch.DecodePatch(patchBytes)
			if !assert.NoError(t, err) {
				return
			}
			mutated, err := patch.Apply(raw)
			if !assert.NoError(t, err) {
				return
			}
			var result corev1.Pod
			if !assert.NoError(t, json.Unmarshal(mutated, &result)) || !assert.Len(t, result.Spec.InitContainers, 1) {
				return
			}
			assert.Equal(t, "datakit-beacon-lib-init", result.Spec.InitContainers[0].Name)
			for i, old := range tc.env {
				got := result.Spec.Containers[0].Env[i]
				if old.Name == "JAVA_TOOL_OPTIONS" {
					assert.Equal(t, old.Value+" -javaagent:/beacon-auto-instrumentation-java/javaagent.jar", got.Value)
				} else {
					assert.Equal(t, old, got)
				}
			}
			again, err := mutateRequest(podAdmissionRequest(mutated, admissionv1.Create))
			assert.NoError(t, err)
			assert.JSONEq(t, `[]`, string(again))
		})
	}
}

func TestTracingOptOutKeepsLogfwd(t *testing.T) {
	useWebhookBeaconConfig(t)
	raw := []byte(`{"apiVersion":"v1","kind":"Pod","metadata":{"name":"app","namespace":"default","labels":{"with-logfwd":"true"},"annotations":{"admission.datakit/tracing.enabled":"false"}},"spec":{"containers":[{"name":"app","image":"demo"}]}}`)
	patchBytes, err := mutateRequest(podAdmissionRequest(raw, admissionv1.Create))
	assert.NoError(t, err)
	assert.Contains(t, string(patchBytes), "datakit-logfwd")
	assert.NotContains(t, string(patchBytes), "javaagent")
	assert.NotContains(t, string(patchBytes), "initContainers")
}
