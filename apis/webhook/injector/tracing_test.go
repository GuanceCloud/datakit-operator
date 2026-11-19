// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Guance Cloud (https://www.guance.com/).
// Copyright 2021-present Guance, Inc.

package injector

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"gitlab.jiagouyun.com/cloudcare-tools/datakit-operator/config"
	corev1 "k8s.io/api/core/v1"
)

func useUnmatchedDDTrace(t *testing.T) {
	t.Helper()
	original := ddtraceMatchAllNamespaceOrLabelsForConfig
	ddtraceMatchAllNamespaceOrLabelsForConfig = func(string, map[string]string) (bool, []*config.DDTraceRule) {
		return false, nil
	}
	t.Cleanup(func() { ddtraceMatchAllNamespaceOrLabelsForConfig = original })
}

func TestInjectTracingPrefersOTelToDDTrace(t *testing.T) {
	useDDTraceRule(t, newTestDDTraceRule("java", "example.com/dd-java:1"))
	useOTelRules(t, newTestOTelRule("example.com/otel-java:1"))
	pod := createTestPod("otel-wins", nil)

	changed, err := InjectTracingToPod("default", pod.Name, pod)
	assert.NoError(t, err)
	assert.True(t, changed)
	if assert.Len(t, pod.Spec.InitContainers, 1) {
		assert.Equal(t, otelInitContainerName, pod.Spec.InitContainers[0].Name)
	}
	options, ok := findEnv(pod.Spec.Containers[0].Env, javaToolOptionsKey)
	if assert.True(t, ok) {
		assert.Contains(t, options.Value, otelJavaAgentOption)
		assert.NotContains(t, options.Value, javaAgentOption)
	}
}

func TestInjectTracingDoesNotFallbackAfterOTelSelection(t *testing.T) {
	useDDTraceRule(t, newTestDDTraceRule("java", "example.com/dd:1"))
	useOTelRules(t, newTestOTelRuleForLanguage("unsupported", "example.com/otel-java:1"))
	pod := createTestPod("no-fallback", nil)
	before := pod.DeepCopy()

	changed, err := InjectTracingToPod("default", pod.Name, pod)
	assert.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, before, pod)
}

func TestInjectTracingUsesOTelWhenDDTraceIsDisabled(t *testing.T) {
	useDDTraceRule(t, newTestDDTraceRule("java", "example.com/dd-java:1"))
	useOTelRules(t, newTestOTelRuleForLanguage("nodejs", "example.com/otel-node:1"))
	pod := createTestPod("otel", map[string]string{ddtraceEnabledAnnotationKey: "false"})

	changed, err := InjectTracingToPod("default", pod.Name, pod)
	assert.NoError(t, err)
	assert.True(t, changed)
	if assert.Len(t, pod.Spec.InitContainers, 1) {
		assert.Equal(t, otelInitContainerName, pod.Spec.InitContainers[0].Name)
	}
	options, ok := findEnv(pod.Spec.Containers[0].Env, otelNodeJSOptionsKey)
	if assert.True(t, ok) {
		assert.Contains(t, options.Value, otelNodeJSRequireOption)
	}
}

func TestInjectTracingKeepsExistingOTelInjection(t *testing.T) {
	useUnmatchedDDTrace(t)
	useOTelRules(t, newTestOTelRule("example.com/otel-java:1"))
	pod := createTestPod("existing-otel", nil)
	changed, err := InjectTracingToPod("default", pod.Name, pod)
	assert.NoError(t, err)
	assert.True(t, changed)
	afterInjection := pod.DeepCopy()
	useBeaconRules(t, newTestBeaconRule())
	ddtraceMatchAllNamespaceOrLabelsForConfig = func(string, map[string]string) (bool, []*config.DDTraceRule) {
		return true, []*config.DDTraceRule{newTestDDTraceRule("java", "example.com/dd-java:1")}
	}

	changed, err = InjectTracingToPod("default", pod.Name, pod)
	assert.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, afterInjection, pod)
}

func TestInjectTracingSkipsDatadogNodePreload(t *testing.T) {
	for _, options := range []string{
		"--require dd-trace/init",
		"-r dd-trace/init",
		"--require=/app/node_modules/dd-trace/init",
	} {
		t.Run(options, func(t *testing.T) {
			useUnmatchedDDTrace(t)
			useOTelRules(t, newTestOTelRuleForLanguage("nodejs", "example.com/otel-node:1"))
			pod := createTestPod("datadog-node", nil)
			pod.Spec.Containers[0].Env = []corev1.EnvVar{{Name: otelNodeJSOptionsKey, Value: options}}
			before := pod.DeepCopy()

			changed, err := InjectTracingToPod("default", pod.Name, pod)
			assert.NoError(t, err)
			assert.False(t, changed)
			assert.Equal(t, before, pod)
		})
	}
}

func TestTracingProvidersRespectManualAgentInAnotherContainer(t *testing.T) {
	useBeaconRules(t, newTestBeaconRule())
	useOTelRules(t, newTestOTelRule("otel:1"))
	useDDTraceRule(t, newTestDDTraceRule("java", "dd:1"))
	for name, inject := range map[string]func(string, string, *corev1.Pod) (bool, error){
		"beacon": InjectBeaconToPod, "otel": InjectOTelToPod, "ddtrace": InjectDDTraceToPod, "admission": InjectTracingToPod,
	} {
		t.Run(name, func(t *testing.T) {
			pod := createTestPod("manual", nil)
			pod.Spec.Containers = append(pod.Spec.Containers, corev1.Container{Name: "worker", Env: []corev1.EnvVar{
				{Name: "FLAGS", Value: "-javaagent:/customer/agent.jar"},
				{Name: "JDK_JAVA_OPTIONS", Value: "$(FLAGS)"},
			}})
			before := pod.DeepCopy()
			changed, err := inject("default", pod.Name, pod)
			assert.NoError(t, err)
			assert.False(t, changed)
			assert.Equal(t, before, pod)
		})
	}
}
