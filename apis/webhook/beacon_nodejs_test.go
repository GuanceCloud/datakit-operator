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

func TestBeaconNodeJSAdmission(t *testing.T) {
	saved := config.Cfg
	t.Cleanup(func() { config.Cfg = saved })
	rawRule, err := os.ReadFile("../../samples/beacon-nodejs.json")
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
	pod.Labels = map[string]string{"admission.datakit/beacon-language": "nodejs", "app": "demo"}
	pod.Spec.Containers = []corev1.Container{{Name: "app", Image: "demo", Command: []string{"node"}, Args: []string{"app.cjs"}, Env: []corev1.EnvVar{{Name: "NODE_OPTIONS", Value: "--max-old-space-size=128"}}}}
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
	assert.Equal(t, []string{"cp", "-R", "--no-preserve=mode", "/opt/beacon-nodejs/node_modules", "/beacon-auto-instrumentation-nodejs/"}, updated.Spec.InitContainers[0].Command)
	app := updated.Spec.Containers[0]
	assert.Equal(t, pod.Spec.Containers[0].Command, app.Command)
	assert.Equal(t, pod.Spec.Containers[0].Args, app.Args)
	assert.Contains(t, app.Env, corev1.EnvVar{Name: "NODE_OPTIONS", Value: "--max-old-space-size=128 --import=/beacon-auto-instrumentation-nodejs/node_modules/@beacon-observability/nodejs/register.mjs"})
	assert.Contains(t, app.Env, corev1.EnvVar{Name: "OTEL_PROFILING_ENABLED", Value: "false"})
	assert.Contains(t, app.Env, corev1.EnvVar{Name: "BEACON_SECURITY_ENABLED", Value: "false"})
	assert.Equal(t, []corev1.VolumeMount{{Name: "datakit-beacon-auto-instrument", MountPath: "/beacon-auto-instrumentation-nodejs", ReadOnly: true}}, app.VolumeMounts)
	_, ops = patchPod(&updated)
	assert.JSONEq(t, "[]", string(ops))
	shellPod := pod.DeepCopy()
	shellPod.Spec.Containers[0].Command = []string{"sh", "-c"}
	shellPod.Spec.Containers[0].Args = []string{"node app.js # don't remove"}
	_, ops = patchPod(shellPod)
	assert.Contains(t, string(ops), "datakit-beacon-lib-init")
	shellPod.Spec.Containers[0].Args = []string{`exec node --require "/opt/my app/node_modules/dd-trace/init" app.js # don't remove`}
	_, ops = patchPod(shellPod)
	assert.JSONEq(t, "[]", string(ops))
	shellPod.Spec.Containers[0].Env = []corev1.EnvVar{{Name: "PRELOAD", Value: "dd-trace/init"}}
	for _, arg := range []string{`exec node --require "$PRELOAD" app.cjs`, `exec node --require=${PRELOAD} app.cjs`} {
		shellPod.Spec.Containers[0].Args = []string{arg}
		_, ops = patchPod(shellPod)
		assert.JSONEq(t, "[]", string(ops), arg)
	}
	for _, literal := range []string{`exec node --require '$PRELOAD' app.cjs`, `exec node --require \$PRELOAD app.cjs`} {
		shellPod.Spec.Containers[0].Args = []string{literal}
		_, ops = patchPod(shellPod)
		assert.Contains(t, string(ops), "datakit-beacon-lib-init", literal)
	}
	shellPod.Spec.Containers[0].Args = []string{`exec node --require "$PRELOAD" app.cjs`}
	shellPod.Spec.Containers[0].Env[0].Value = "/app/ordinary-preload.cjs"
	_, ops = patchPod(shellPod)
	assert.Contains(t, string(ops), "datakit-beacon-lib-init")
	forwarded := pod.DeepCopy()
	forwarded.Spec.Containers[0].Args = []string{"$(NODE_OPTIONS)", "app"}
	_, ops = patchPod(forwarded)
	assert.JSONEq(t, "[]", string(ops))
	for _, last := range [][]corev1.EnvVar{
		{{Name: "NODE_OPTIONS", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{Key: "flags"}}}},
		{{Name: "NODE_OPTIONS", Value: "--max-old-space-size=128"}, {Name: "NODE_OPTIONS", Value: "duplicate"}},
		{{Name: "NODE_OPTIONS", Value: "--import=dd-trace/initialize.mjs"}},
		{{Name: "NODE_OPTIONS", Value: "--import /opt/app/node_modules/dd-trace/register.js"}},
		{{Name: "NODE_OPTIONS", Value: "--require=/opt/app/node_modules/@beacon-observability/nodejs/build/src/register.js"}},
		{{Name: "NODE_OPTIONS", Value: `--import="/opt/my app/node_modules/@beacon-observability/nodejs/register.mjs"`}},
	} {
		second := pod.DeepCopy()
		second.Spec.Containers = append(second.Spec.Containers, corev1.Container{Name: "worker", Env: last})
		_, ops = patchPod(second)
		assert.JSONEq(t, "[]", string(ops))
	}
}
