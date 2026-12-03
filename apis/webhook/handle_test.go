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
	"k8s.io/apimachinery/pkg/runtime"
)

func podAdmissionRequest(raw []byte, operation admissionv1.Operation) *admissionv1.AdmissionRequest {
	return &admissionv1.AdmissionRequest{
		Operation: operation,
		Namespace: "default",
		Resource:  podResource,
		Object:    runtime.RawExtension{Raw: raw},
	}
}

func useWebhookOTelConfig(t *testing.T) {
	t.Helper()
	original := config.Cfg
	config.Cfg = &config.Configuration{
		AdmissionInject: config.AdmissionInjectConfig{
			OTels: config.OTelRules{&config.OTelRule{
				InjectRule: config.InjectRule{
					Name:     "otel-java",
					Selector: config.Selector{Namespaces: []string{"default"}},
					Image:    "example.com/otel-java:1",
				},
				Language: "java",
			}},
		},
	}
	assert.NoError(t, config.Cfg.Setup())
	t.Cleanup(func() { config.Cfg = original })
}

func TestMutateRequestSkipsDisabledCreateAndEnabledUpdate(t *testing.T) {
	useWebhookOTelConfig(t)
	disabled := []byte(`{
  "apiVersion":"v1","kind":"Pod",
  "metadata":{"name":"app","namespace":"default","annotations":{"admission.datakit/enabled":"false"}},
  "spec":{"containers":[{"name":"app","image":"nginx","securityContext":{"appArmorProfile":{"type":"Unconfined"}}}]},
  "status":{"hostIPs":[{"ip":"10.0.0.1"}]}
}`)
	enabled := []byte(`{"apiVersion":"v1","kind":"Pod","metadata":{"name":"app","namespace":"default","annotations":{"admission.datakit/ddtrace.enabled":"false"}},"spec":{"containers":[{"name":"app","image":"nginx"}]}}`)

	for _, tc := range []struct {
		name string
		raw  []byte
		op   admissionv1.Operation
	}{{"disabled create", disabled, admissionv1.Create}, {"enabled update", enabled, admissionv1.Update}} {
		t.Run(tc.name, func(t *testing.T) {
			patch, err := mutateRequest(podAdmissionRequest(tc.raw, tc.op))
			assert.NoError(t, err)
			assert.JSONEq(t, `[]`, string(patch))
		})
	}
}

func TestBuildPodInjectionPatchOnlyAddsOwnedFields(t *testing.T) {
	oldPod := &corev1.Pod{}
	oldPod.Annotations = map[string]string{"existing": "true"}
	oldPod.Spec.Containers = []corev1.Container{{
		Name:  "app",
		Image: "busybox",
		Env:   []corev1.EnvVar{{Name: "DD_TAGS", Value: "env:dev"}},
	}}
	oldPod.Spec.InitContainers = []corev1.Container{{Name: "istio-init", Image: "istio"}}

	newPod := oldPod.DeepCopy()
	newPod.Annotations["datakit/logs"] = `[{"type":"stdout"}]`
	newPod.Spec.InitContainers = append(newPod.Spec.InitContainers, corev1.Container{Name: "datakit-lib-init"})
	newPod.Spec.Volumes = []corev1.Volume{{Name: "datakit-auto-instrument"}}
	newPod.Spec.Containers[0].Env[0].Value += ",pod_name:app"
	newPod.Spec.Containers[0].Env = append(newPod.Spec.Containers[0].Env, corev1.EnvVar{Name: "DD_AGENT_HOST"})
	newPod.Spec.Containers[0].VolumeMounts = []corev1.VolumeMount{{
		Name: "datakit-auto-instrument", MountPath: "/datadog-lib",
	}}
	newPod.Spec.Containers = append(newPod.Spec.Containers, corev1.Container{Name: "datakit-sidecar"})
	shareProcessNamespace := true
	newPod.Spec.ShareProcessNamespace = &shareProcessNamespace
	newPod.Spec.RestartPolicy = corev1.RestartPolicyNever

	patches := buildPodInjectionPatch(oldPod, newPod)
	assert.NotEmpty(t, patches)
	operations := map[string]string{}
	for _, patch := range patches {
		operations[patch.Path] = patch.Operation
		assert.NotEqual(t, "remove", patch.Operation)
		assert.NotContains(t, patch.Path, "/status")
		assert.NotContains(t, patch.Path, "appArmorProfile")
	}
	assert.Equal(t, "replace", operations["/spec/containers/0/env/0"])
	assert.Equal(t, "add", operations["/spec/containers/0/env/-"])

	oldRaw, err := json.Marshal(oldPod)
	assert.NoError(t, err)
	patchRaw, err := json.Marshal(patches)
	assert.NoError(t, err)
	patch, err := jsonpatch.DecodePatch(patchRaw)
	assert.NoError(t, err)
	mutatedRaw, err := patch.Apply(oldRaw)
	assert.NoError(t, err)
	var patchedPod corev1.Pod
	assert.NoError(t, json.Unmarshal(mutatedRaw, &patchedPod))
	assert.Equal(t, newPod.Annotations, patchedPod.Annotations)
	assert.Equal(t, newPod.Spec.Containers, patchedPod.Spec.Containers)
	assert.Equal(t, newPod.Spec.InitContainers, patchedPod.Spec.InitContainers)
	assert.Equal(t, newPod.Spec.Volumes, patchedPod.Spec.Volumes)
	assert.Equal(t, newPod.Spec.ShareProcessNamespace, patchedPod.Spec.ShareProcessNamespace)
	assert.Equal(t, newPod.Spec.RestartPolicy, patchedPod.Spec.RestartPolicy)
}

func TestMutateRequestProducesApplicableOTelPatch(t *testing.T) {
	useWebhookOTelConfig(t)
	raw := []byte(`{
  "apiVersion":"v1","kind":"Pod",
  "metadata":{"name":"app","namespace":"default","annotations":{"admission.datakit/ddtrace.enabled":"false"}},
  "spec":{"containers":[{"name":"app","image":"example.com/app:1","securityContext":{"appArmorProfile":{"type":"Unconfined"}}}]},
  "status":{"hostIPs":[{"ip":"10.0.0.1"}]}
}`)

	patchBytes, err := mutateRequest(podAdmissionRequest(raw, admissionv1.Create))
	if !assert.NoError(t, err) {
		return
	}
	patch, err := jsonpatch.DecodePatch(patchBytes)
	if !assert.NoError(t, err) {
		return
	}
	mutatedRaw, err := patch.Apply(raw)
	if !assert.NoError(t, err) {
		return
	}

	var pod corev1.Pod
	if !assert.NoError(t, json.Unmarshal(mutatedRaw, &pod)) {
		return
	}
	if !assert.Len(t, pod.Spec.Containers, 1) {
		return
	}
	if assert.Len(t, pod.Spec.InitContainers, 1) {
		assert.Equal(t, "datakit-otel-lib-init", pod.Spec.InitContainers[0].Name)
	}
	if assert.Len(t, pod.Spec.Volumes, 1) {
		assert.Equal(t, "datakit-otel-auto-instrument", pod.Spec.Volumes[0].Name)
	}
	if assert.Len(t, pod.Spec.Containers[0].VolumeMounts, 1) {
		assert.Equal(t, "/otel-auto-instrumentation-java", pod.Spec.Containers[0].VolumeMounts[0].MountPath)
	}
	if assert.Len(t, pod.Spec.Containers[0].Env, 1) {
		assert.Equal(t, "JAVA_TOOL_OPTIONS", pod.Spec.Containers[0].Env[0].Name)
	}

	assert.Contains(t, string(mutatedRaw), `"appArmorProfile"`)
	assert.Contains(t, string(mutatedRaw), `"hostIPs"`)
}

func TestMutateRequestAppendsOTelResourceAttributes(t *testing.T) {
	const attributes = "OTEL_RESOURCE_ATTRIBUTES"
	ruleEnvs := config.Envs{
		{Key: "POD_NAME", Value: "{fieldRef:metadata.name}"},
		{Key: attributes, Value: "env=staging,pod_name=$(POD_NAME)"},
	}
	raw := []byte(`{
  "apiVersion":"v1","kind":"Pod","metadata":{"name":"123123123123","namespace":"default"},
  "spec":{"containers":[
    {"name":"app","image":"java:21","env":[
      {"name":"OTEL_RESOURCE_ATTRIBUTES","value":"env=prod,version=1.2"},
      {"name":"COPY","value":"$(OTEL_RESOURCE_ATTRIBUTES)"}
    ]},
    {"name":"worker","image":"java:21","env":[{"name":"OTEL_RESOURCE_ATTRIBUTES","valueFrom":{"secretKeyRef":{"name":"otel","key":"attributes"}}}]}
  ]}
}`)
	for _, probe := range []string{"otel", "beacon"} {
		t.Run(probe, func(t *testing.T) {
			if probe == "otel" {
				useWebhookOTelConfig(t)
				config.Cfg.AdmissionInject.OTels[0].Envs = ruleEnvs
			} else {
				useWebhookBeaconConfig(t)
				config.Cfg.AdmissionInject.Beacons[0].Envs = ruleEnvs
			}
			ops, err := mutateRequest(podAdmissionRequest(raw, admissionv1.Create))
			if err != nil {
				t.Fatal(err)
			}
			patch, err := jsonpatch.DecodePatch(ops)
			if err != nil {
				t.Fatal(err)
			}
			updated, err := patch.Apply(raw)
			if err != nil {
				t.Fatal(err)
			}
			var pod corev1.Pod
			if err := json.Unmarshal(updated, &pod); err != nil {
				t.Fatal(err)
			}
			var envs []corev1.EnvVar
			for _, env := range pod.Spec.Containers[0].Env {
				if env.Name == "POD_NAME" || env.Name == attributes || env.Name == "COPY" {
					envs = append(envs, env)
				}
			}
			assert.Equal(t, []corev1.EnvVar{
				{Name: "POD_NAME", ValueFrom: &corev1.EnvVarSource{FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.name"}}},
				{Name: attributes, Value: "env=prod,version=1.2,pod_name=$(POD_NAME)"},
				{Name: "COPY", Value: "$(OTEL_RESOURCE_ATTRIBUTES)"},
			}, envs)
			workerAttr := pod.Spec.Containers[1].Env[0]
			assert.Equal(t, attributes, workerAttr.Name)
			assert.Equal(t, &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
				LocalObjectReference: corev1.LocalObjectReference{Name: "otel"}, Key: "attributes",
			}}, workerAttr.ValueFrom)

			ops, err = mutateRequest(podAdmissionRequest(updated, admissionv1.Create))
			assert.NoError(t, err)
			assert.JSONEq(t, "[]", string(ops))
		})
	}
}

func TestMutateRequestMovesMergedDDTagsAfterItsDependencies(t *testing.T) {
	useWebhookDDTraceConfig(t)
	config.Cfg.AdmissionInject.DDTraces[0].Envs = config.Envs{
		{Key: "POD_NAME", Value: "{fieldRef:metadata.name}"},
		{Key: "DD_TAGS", Value: "pod_name:$(POD_NAME)"},
	}
	raw := []byte(`{
  "apiVersion":"v1","kind":"Pod","metadata":{"name":"checkout-0","namespace":"default"},
  "spec":{"containers":[{"name":"app","image":"example.com/app:1","env":[
    {"name":"DD_TAGS","value":"user:value"},{"name":"EXISTING","value":"keep-me"}
  ],"securityContext":{"appArmorProfile":{"type":"Unconfined"}}}]},
  "status":{"hostIPs":[{"ip":"10.0.0.1"}]}
}`)

	patchBytes, err := mutateRequest(podAdmissionRequest(raw, admissionv1.Create))
	if !assert.NoError(t, err) {
		return
	}
	var operations []struct {
		Operation string `json:"op"`
		Path      string `json:"path"`
	}
	if !assert.NoError(t, json.Unmarshal(patchBytes, &operations)) {
		return
	}
	var envOperation string
	for _, operation := range operations {
		if operation.Path == "/spec/containers/0/env" {
			envOperation = operation.Operation
		}
		assert.NotEqual(t, "/spec/containers/0", operation.Path)
		assert.NotEqual(t, "/spec", operation.Path)
	}
	assert.Equal(t, "replace", envOperation)

	patch, err := jsonpatch.DecodePatch(patchBytes)
	if !assert.NoError(t, err) {
		return
	}
	mutatedRaw, err := patch.Apply(raw)
	if !assert.NoError(t, err) {
		return
	}
	var pod corev1.Pod
	if !assert.NoError(t, json.Unmarshal(mutatedRaw, &pod)) || !assert.Len(t, pod.Spec.Containers, 1) {
		return
	}
	names := make([]string, 0, len(pod.Spec.Containers[0].Env))
	for _, env := range pod.Spec.Containers[0].Env {
		names = append(names, env.Name)
	}
	assert.Equal(t, []string{"EXISTING", "JAVA_TOOL_OPTIONS", "POD_NAME", "DD_TAGS"}, names)
	assert.Equal(t, "user:value,pod_name:$(POD_NAME)", pod.Spec.Containers[0].Env[3].Value)
	assert.Contains(t, string(mutatedRaw), `"appArmorProfile"`)
	assert.Contains(t, string(mutatedRaw), `"hostIPs"`)
}

func TestWebhookDeploymentSourcesEnableReinvocation(t *testing.T) {
	for _, path := range []string{
		"../../charts/datakit-operator/templates/mutatingwebhook.yaml",
		"../../templates/datakit-operator.template.yaml",
	} {
		contents, err := os.ReadFile(path)
		assert.NoError(t, err)
		assert.Contains(t, string(contents), "reinvocationPolicy: IfNeeded")
		assert.NotContains(t, string(contents), "reinvocationPolicy: Never")
	}
}
