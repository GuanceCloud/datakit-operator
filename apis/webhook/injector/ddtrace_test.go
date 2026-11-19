// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Guance Cloud (https://www.guance.com/).
// Copyright 2021-present Guance, Inc.

package injector

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"gitlab.jiagouyun.com/cloudcare-tools/datakit-operator/config"
	corev1 "k8s.io/api/core/v1"
)

func newTestDDTraceRule(language, image string) *config.DDTraceRule {
	return &config.DDTraceRule{
		InjectRule: config.InjectRule{
			Image: image,
			Resources: config.ResourceRequirements{
				Requests: config.ResourceQuotaConfig{CPU: "100m", Memory: "64Mi"},
				Limits:   config.ResourceQuotaConfig{CPU: "500m", Memory: "512Mi"},
			},
		},
		Language: language,
	}
}

func useDDTraceRule(t *testing.T, rule *config.DDTraceRule) {
	t.Helper()
	original := ddtraceMatchAllNamespaceOrLabelsForConfig
	ddtraceMatchAllNamespaceOrLabelsForConfig = func(string, map[string]string) (bool, []*config.DDTraceRule) {
		return true, []*config.DDTraceRule{rule}
	}
	t.Cleanup(func() { ddtraceMatchAllNamespaceOrLabelsForConfig = original })
}

func TestInjectDDTraceJava(t *testing.T) {
	rule := newTestDDTraceRule("java", "example.com/dd-java:1.0.0")
	rule.Envs = config.Envs{{Key: "DD_SERVICE", Value: "checkout"}}
	useDDTraceRule(t, rule)
	pod := createTestPod("java", nil)
	pod.Spec.Containers[0].Env = []corev1.EnvVar{{Name: javaToolOptionsKey, Value: "-Xms128m"}}

	changed, err := InjectDDTraceToPod("default", pod.Name, pod)
	assert.NoError(t, err)
	assert.True(t, changed)
	assert.Len(t, pod.Spec.InitContainers, 1)
	assert.Len(t, pod.Spec.Volumes, 1)
	assert.Len(t, pod.Spec.Containers[0].VolumeMounts, 1)
	assert.Equal(t, 1, countNamedEnv(pod.Spec.Containers[0].Env, javaToolOptionsKey))
	options, ok := findEnv(pod.Spec.Containers[0].Env, javaToolOptionsKey)
	if assert.True(t, ok) {
		assert.Contains(t, options.Value, "-Xms128m")
		assert.Equal(t, 1, strings.Count(options.Value, javaAgentOption))
	}
	service, ok := findEnv(pod.Spec.Containers[0].Env, "DD_SERVICE")
	if assert.True(t, ok) {
		assert.Equal(t, "checkout", service.Value)
	}

	afterFirstInjection := pod.DeepCopy()
	changed, err = InjectDDTraceToPod("default", pod.Name, pod)
	assert.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, afterFirstInjection, pod)
}

func TestInjectDDTraceRepairsOnlyMountedJavaOptions(t *testing.T) {
	useDDTraceRule(t, newTestDDTraceRule("java", "dd-java:1"))
	pod := createTestPod("reinvoked", nil)
	changed, err := InjectDDTraceToPod("default", pod.Name, pod)
	if !assert.NoError(t, err) || !assert.True(t, changed) {
		return
	}
	pod.Spec.Containers[0].Env = []corev1.EnvVar{{Name: javaToolOptionsKey, Value: "-Xmx128m"}}
	instrumented := pod.Spec.Containers[0].DeepCopy()
	instrumented.Name = "already-instrumented"
	instrumented.Env[0].Value = javaAgentOption
	pod.Spec.Containers = append(pod.Spec.Containers, *instrumented, corev1.Container{Name: "new-sidecar"})
	want := pod.DeepCopy()
	want.Spec.Containers[0].Env[0].Value += " " + javaAgentOption
	for _, expectChange := range []bool{true, false} {
		changed, err = InjectDDTraceToPod("default", pod.Name, pod)
		assert.NoError(t, err)
		assert.Equal(t, expectChange, changed)
		assert.Equal(t, want, pod)
	}
}

func TestInjectDDTraceLeavesExistingLibraryUntouched(t *testing.T) {
	useDDTraceRule(t, newTestDDTraceRule("java", "example.com/dd-java:1.0.0"))
	complete := createTestPod("partial", nil)
	changed, err := InjectDDTraceToPod("default", complete.Name, complete)
	if !assert.NoError(t, err) || !assert.True(t, changed) || !assert.Len(t, complete.Spec.InitContainers, 1) {
		return
	}

	tests := []struct {
		name   string
		remove func(*corev1.Pod)
	}{
		{"foreign tracing volume", func(p *corev1.Pod) { p.Spec.Volumes = append(p.Spec.Volumes, corev1.Volume{Name: beaconVolumeName}) }},
		{"other Java agent", func(p *corev1.Pod) {
			p.Spec.Containers[0].Env = []corev1.EnvVar{{Name: javaToolOptionsKey, Value: otelJavaAgentOption}}
		}},
		{"manual agent in another container", func(p *corev1.Pod) {
			p.Spec.Containers = append(p.Spec.Containers, corev1.Container{Name: "other-app", Env: []corev1.EnvVar{{Name: javaToolOptionsKey, Value: otelJavaAgentOption}}})
		}},
		{"non-Java library image", func(p *corev1.Pod) { p.Spec.InitContainers[0].Image = "example.com/dd-python:1" }},
		{"tracing disabled", func(p *corev1.Pod) { p.Annotations = map[string]string{"admission.datakit/tracing.enabled": "false"} }},
		{"DDTrace disabled", func(p *corev1.Pod) { p.Annotations = map[string]string{ddtraceEnabledAnnotationKey: "false"} }},
		{"volume", func(p *corev1.Pod) { p.Spec.Volumes = nil }},
		{"application mount", func(p *corev1.Pod) { p.Spec.Containers[0].VolumeMounts = nil }},
		{"init mount", func(p *corev1.Pod) { p.Spec.InitContainers[0].VolumeMounts = nil }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pod := complete.DeepCopy()
			pod.Spec.Containers[0].Env = nil
			tc.remove(pod)
			before := pod.DeepCopy()
			changed, err := InjectDDTraceToPod("default", pod.Name, pod)
			assert.NoError(t, err)
			assert.False(t, changed)
			assert.Equal(t, before, pod)
		})
	}
}

func TestInjectDDTraceMovesMergedDDTagsAfterItsDependencies(t *testing.T) {
	rule := newTestDDTraceRule("java", "example.com/dd-java:1.0.0")
	rule.Envs = config.Envs{
		{Key: "NEW_FIRST", Value: "one"},
		{Key: "POD_NAME", Value: "checkout-0"},
		{Key: "EXISTING", Value: "replace-me"},
		{Key: ddtraceDDTagsKey, Value: "pod_name:$(POD_NAME),cluster:prod"},
	}
	useDDTraceRule(t, rule)
	pod := createTestPod("ordered", nil)
	pod.Spec.Containers[0].Env = []corev1.EnvVar{
		{Name: "BEFORE", Value: "before"},
		{Name: ddtraceDDTagsKey, Value: "user:value"},
		{Name: "EXISTING", Value: "keep-me"},
		{Name: "AFTER", Value: "after"},
	}

	changed, err := InjectDDTraceToPod("default", pod.Name, pod)
	assert.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, []string{
		"BEFORE", "EXISTING", "AFTER", javaToolOptionsKey,
		"NEW_FIRST", "POD_NAME", ddtraceDDTagsKey,
	}, envNames(pod.Spec.Containers[0].Env))
	tags, _ := findEnv(pod.Spec.Containers[0].Env, ddtraceDDTagsKey)
	assert.Equal(t, "user:value,pod_name:$(POD_NAME),cluster:prod", tags.Value)
	existing, _ := findEnv(pod.Spec.Containers[0].Env, "EXISTING")
	assert.Equal(t, "keep-me", existing.Value)
}

func TestInjectDDTracePreservesValueFromDDTags(t *testing.T) {
	rule := newTestDDTraceRule("java", "example.com/dd-java:1.0.0")
	rule.Envs = config.Envs{{Key: ddtraceDDTagsKey, Value: "cluster:prod"}}
	useDDTraceRule(t, rule)
	pod := createTestPod("tags-value-from", nil)
	pod.Spec.Containers[0].Env = []corev1.EnvVar{
		{Name: "BEFORE", Value: "before"}, fieldRefEnv(ddtraceDDTagsKey), {Name: "AFTER", Value: "after"},
	}

	changed, err := InjectDDTraceToPod("default", pod.Name, pod)
	if !assert.NoError(t, err) || !assert.True(t, changed) {
		return
	}
	assert.Equal(t, []string{"BEFORE", ddtraceDDTagsKey, "AFTER", javaToolOptionsKey}, envNames(pod.Spec.Containers[0].Env))
	tags, ok := findEnv(pod.Spec.Containers[0].Env, ddtraceDDTagsKey)
	if !assert.True(t, ok) {
		return
	}
	assert.Equal(t, fieldRefEnv(ddtraceDDTagsKey), tags)
}

func TestInjectDDTraceReinvocationLeavesValueFromJavaOptionsUntouched(t *testing.T) {
	useDDTraceRule(t, newTestDDTraceRule("java", "example.com/dd-java:1.0.0"))
	pod := createTestPod("value-from", nil)
	changed, err := InjectDDTraceToPod("default", pod.Name, pod)
	if !assert.NoError(t, err) || !assert.True(t, changed) {
		return
	}
	pod.Spec.Containers[0].Env = []corev1.EnvVar{fieldRefEnv(javaToolOptionsKey)}
	before := pod.DeepCopy()

	changed, err = InjectDDTraceToPod("default", pod.Name, pod)
	assert.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, before, pod)
}
