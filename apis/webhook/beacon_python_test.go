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

func TestBeaconPythonAdmission(t *testing.T) {
	saved := config.Cfg
	t.Cleanup(func() { config.Cfg = saved })
	rawRule, err := os.ReadFile("../../samples/beacon-python.json")
	if err != nil {
		t.Fatal(err)
	}
	config.Cfg = &config.Configuration{}
	if err := json.Unmarshal(rawRule, config.Cfg); err != nil {
		t.Fatal(err)
	}
	if err := config.Cfg.Setup(); err != nil {
		t.Fatal(err)
	}
	pod := corev1.Pod{}
	pod.Name, pod.Namespace = "test", "default"
	pod.Labels = map[string]string{"admission.datakit/beacon-language": "python", "app": "demo"}
	pod.Spec.Containers = []corev1.Container{{Name: "app", Image: "demo", Command: []string{"python"}, Args: []string{"app.py"}, Env: []corev1.EnvVar{{Name: "PYTHONPATH", Value: "/app/modules:/app/extra"}}}}
	patchPod := func(p *corev1.Pod) ([]byte, []byte) {
		t.Helper()
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		ops, err := mutateRequest(podAdmissionRequest(raw, admissionv1.Create))
		if err != nil {
			t.Fatal(err)
		}
		return raw, ops
	}
	raw, ops := patchPod(&pod)
	patch, err := jsonpatch.DecodePatch(ops)
	if err != nil {
		t.Fatal(err)
	}
	result, err := patch.Apply(raw)
	if err != nil {
		t.Fatal(err)
	}
	var updated corev1.Pod
	if err := json.Unmarshal(result, &updated); err != nil {
		t.Fatal(err)
	}
	if !assert.Len(t, updated.Spec.InitContainers, 1) {
		t.FailNow()
	}
	assert.Equal(t, []string{"cp", "-R", "--no-preserve=mode", "/opt/beacon-python/lib/python3.13/site-packages/.", "/beacon-auto-instrumentation-python/"}, updated.Spec.InitContainers[0].Command)
	app := updated.Spec.Containers[0]
	assert.Equal(t, pod.Spec.Containers[0].Command, app.Command)
	assert.Equal(t, pod.Spec.Containers[0].Args, app.Args)
	assert.Contains(t, app.Env, corev1.EnvVar{Name: "PYTHONPATH", Value: "/beacon-auto-instrumentation-python/opentelemetry/instrumentation/auto_instrumentation:/app/modules:/app/extra:/beacon-auto-instrumentation-python"})
	assert.Contains(t, app.Env, corev1.EnvVar{Name: "OTEL_PROFILING_ENABLED", Value: "false"})
	for _, key := range []string{"OTEL_PYTHON_DISTRO", "OTEL_PYTHON_CONFIGURATOR"} {
		assert.Contains(t, app.Env, corev1.EnvVar{Name: key, Value: "beacon"})
	}
	assert.Equal(t, []corev1.VolumeMount{{Name: "datakit-beacon-auto-instrument", MountPath: "/beacon-auto-instrumentation-python", ReadOnly: true}}, app.VolumeMounts)
	_, ops = patchPod(&updated)
	assert.JSONEq(t, "[]", string(ops))
	for _, test := range []struct {
		cmd  []string
		skip bool
	}{
		{[]string{"sh", "-ec", "OTEL_TRACES_EXPORTER=otlp,console \\\n exec /opt/bin/beacon uvicorn myapp:app"}, true},
		{[]string{"sh", "-c", "cd /app && DD_SERVICE=checkout /opt/bin/ddtrace-run python app.py"}, true},
		{[]string{"sh", "-c", `exec env OTEL_SERVICE_NAME="checkout api" opentelemetry-instrument python app.py`}, true},
		{[]string{"/sbin/tini", "--", "env", "SERVICE=x", "beacon", "python", "app.py"}, true},
		{[]string{"sh", "-c", `exec "$@"`, "launcher", "ddtrace-run", "python", "app.py"}, true},
		{[]string{"sh", "-c", `if [ -d /app ]; then exec ddtrace-run python app.py; fi`}, true},
		{[]string{"sh", "-c", `if test -f app.py; then exec python app.py; else exec opentelemetry-instrument python worker.py; fi`}, true},
		{[]string{"sh", "-c", `if test -f app.py; then exec python app.py --label ddtrace-run; fi`}, false},
		{[]string{"python", "app.py", "--service", "ddtrace-run", "--name", "beacon"}, false},
		{[]string{"sh", "-c", `exec python app.py --service ddtrace-run --label "worker; beacon python job.py"`}, false},
	} {
		p := pod.DeepCopy()
		p.Spec.Containers[0].Command = test.cmd
		p.Spec.Containers[0].Args = nil
		_, patch := patchPod(p)
		if test.skip {
			assert.JSONEq(t, "[]", string(patch), "%q", test.cmd)
		} else {
			assert.Contains(t, string(patch), "datakit-beacon-lib-init", "%q", test.cmd)
		}
	}
	forwarded := pod.DeepCopy()
	forwarded.Spec.Containers[0].Args = []string{"$(PYTHONPATH)", "app"}
	_, ops = patchPod(forwarded)
	assert.JSONEq(t, "[]", string(ops))
	for _, last := range [][]corev1.EnvVar{
		{{Name: "PYTHONPATH", Value: "/opt/venv/lib/python3.13/site-packages/opentelemetry/instrumentation/auto_instrumentation/"}},
		{{Name: "PYTHONPATH", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{Key: "flags"}}}},
		{{Name: "PYTHONPATH", Value: "/app/modules:/app/extra"}, {Name: "PYTHONPATH", Value: "duplicate"}},
		{{Name: "OTEL_PYTHON_DISTRO", Value: "other"}},
		{{Name: "PYTHONPATH", Value: "/app:/beacon-auto-instrumentation-python"}},
	} {
		second := pod.DeepCopy()
		second.Spec.Containers = append(second.Spec.Containers, corev1.Container{Name: "worker", Env: last})
		_, ops = patchPod(second)
		assert.JSONEq(t, "[]", string(ops))
	}
}
