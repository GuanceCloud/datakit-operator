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

func newTestBeaconRule() *config.BeaconRule {
	return &config.BeaconRule{InjectRule: newTestOTelRule("ghcr.io/beacon-observability/beacon-java:1.3.4").InjectRule, Language: "java"}
}

func useBeaconRules(t *testing.T, rules ...*config.BeaconRule) {
	t.Helper()
	original := beaconMatchAllNamespaceOrLabelsForConfig
	beaconMatchAllNamespaceOrLabelsForConfig = func(string, map[string]string) (bool, []*config.BeaconRule) {
		return len(rules) > 0, rules
	}
	t.Cleanup(func() { beaconMatchAllNamespaceOrLabelsForConfig = original })
}

func TestBeaconJavaInjectionAndReinvocation(t *testing.T) {
	rule := newTestBeaconRule()
	rule.ImagePullPolicy = config.ImagePullPolicy(corev1.PullIfNotPresent)
	rule.Envs = config.Envs{
		{Key: "OTEL_SERVICE_NAME", Value: "configured"},
		{Key: "POD_NAME", Value: "{fieldRef:metadata.name}"},
		{Key: "OTEL_RESOURCE_ATTRIBUTES", Value: "k8s.pod.name=$(POD_NAME)"},
		{Key: "OTEL_EXPORTER_OTLP_HEADERS", Value: "{secretKeyRef:otlp.headers}"},
		{Key: "OTEL_LOGS_EXPORTER", Value: "otlp"},
	}
	useBeaconRules(t, rule)
	pod := createTestPod("beacon", nil)
	pod.Spec.Containers[0].Env = []corev1.EnvVar{
		{Name: javaToolOptionsKey, Value: "-Xmx512m -javaagent:/tools/jacoco.jar"},
		{Name: "OTEL_SERVICE_NAME", Value: "existing"},
	}
	pod.Spec.InitContainers = []corev1.Container{{Name: "application-init", Image: "busybox"}}
	pod.Spec.Containers = append(pod.Spec.Containers, corev1.Container{Name: "second", Image: "java:21"})

	changed, err := InjectBeaconToPod("default", pod.Name, pod)
	if !assert.NoError(t, err) {
		return
	}
	if !assert.True(t, changed) {
		return
	}
	if !assert.Len(t, pod.Spec.InitContainers, 2) {
		return
	}
	init := &pod.Spec.InitContainers[1]
	assert.Equal(t, beaconInitContainerName, init.Name)
	assert.Equal(t, rule.Image, init.Image)
	assert.Equal(t, corev1.PullIfNotPresent, init.ImagePullPolicy)
	assert.Equal(t, []string{"cp", "-f", "/javaagent.jar", beaconJavaAgentPath}, init.Command)
	assert.Equal(t, "100m", init.Resources.Requests.Cpu().String())
	if !assert.Len(t, pod.Spec.Volumes, 1) {
		return
	}
	assert.NotNil(t, pod.Spec.Volumes[0].EmptyDir)
	assert.Empty(t, pod.Spec.InitContainers[0].Env)
	for _, container := range pod.Spec.Containers {
		if !assert.Len(t, container.VolumeMounts, 1) {
			return
		}
		assert.Equal(t, corev1.VolumeMount{Name: beaconVolumeName, MountPath: beaconJavaMountPath, ReadOnly: true}, container.VolumeMounts[0])
		envs := envValues(container.Env)
		assert.Contains(t, envs[javaToolOptionsKey], beaconJavaAgentOption)
		assert.Equal(t, "none", envs["OTEL_METRICS_EXPORTER"])
		assert.Equal(t, "otlp", envs["OTEL_LOGS_EXPORTER"])
		assert.Equal(t, "false", envs["BEACON_SECURITY_ENABLED"])
		assert.Equal(t, "false", envs["OTEL_PROFILING_ENABLED"])
		assert.Less(t, envIndex(container.Env, "POD_NAME"), envIndex(container.Env, "OTEL_RESOURCE_ATTRIBUTES"))
		headers, exists := findEnv(container.Env, "OTEL_EXPORTER_OTLP_HEADERS")
		if !assert.True(t, exists) {
			return
		}
		if !assert.NotNil(t, headers.ValueFrom) {
			return
		}
		assert.Equal(t, "otlp", headers.ValueFrom.SecretKeyRef.Name)
	}
	assert.Equal(t, "existing", envValues(pod.Spec.Containers[0].Env)["OTEL_SERVICE_NAME"])
	assert.Equal(t, "-Xmx512m -javaagent:/tools/jacoco.jar "+beaconJavaAgentOption, envValues(pod.Spec.Containers[0].Env)[javaToolOptionsKey])

	// Reinvocation leaves both API defaults and other webhooks’ changes intact.
	init.TerminationMessagePath = "/dev/termination-log"
	init.Env = []corev1.EnvVar{{Name: "WEBHOOK_ADDED", Value: "true"}}
	init.VolumeMounts = append(init.VolumeMounts, corev1.VolumeMount{Name: "api-access", MountPath: "/var/run/secrets"})
	before := pod.DeepCopy()
	changed, err = InjectBeaconToPod("default", pod.Name, pod)
	if !assert.NoError(t, err) {
		return
	}
	assert.False(t, changed)
	assert.Equal(t, before, pod)

	pod.Spec.Containers[0].Env[0].Value = "-Xmx512m"
	pod.Spec.Containers = append(pod.Spec.Containers, corev1.Container{Name: "late", Image: "java:17"})
	before = pod.DeepCopy()
	changed, err = InjectBeaconToPod("default", pod.Name, pod)
	assert.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, before, pod)
}

func TestBeaconRuleSelection(t *testing.T) {
	for _, tc := range []struct {
		name        string
		annotations map[string]string
		check       bool
		want        bool
		version     string
	}{
		{name: "default enabled", want: true},
		{name: "invalid enabled is permissive", annotations: map[string]string{beaconEnabledAnnotationKey: "invalid"}, want: true},
		{name: "disabled", annotations: map[string]string{beaconEnabledAnnotationKey: "false"}},
		{name: "requires annotation", check: true},
		{name: "version ignored without check", annotations: map[string]string{"admission.datakit/beacon-java-lib.version": "2"}, want: true},
		{name: "version override", annotations: map[string]string{"admission.datakit/beacon-java-lib.version": "2"}, check: true, want: true, version: "2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule := newTestBeaconRule()
			rule.Image = "registry.example:5000/beacon:1"
			rule.CheckAnnotation = tc.check
			useBeaconRules(t, nil, rule)
			pod := createTestPod(tc.name, tc.annotations)
			before := pod.DeepCopy()
			changed, err := InjectBeaconToPod("default", pod.Name, pod)
			if !assert.NoError(t, err) {
				return
			}
			assert.Equal(t, tc.want, changed)
			if !tc.want {
				assert.Equal(t, before, pod)
				return
			}
			wantImage := rule.Image
			if tc.version != "" {
				wantImage = "registry.example:5000/beacon:" + tc.version
			}
			assert.Equal(t, wantImage, pod.Spec.InitContainers[0].Image)
		})
	}
	t.Run("first selected unsupported language does not fall back", func(t *testing.T) {
		rule := newTestBeaconRule()
		rule.Language = "unsupported"
		useBeaconRules(t, rule, newTestBeaconRule())
		pod := createTestPod("unsupported", nil)
		before := pod.DeepCopy()
		changed, err := InjectBeaconToPod("default", pod.Name, pod)
		if !assert.NoError(t, err) {
			return
		}
		assert.False(t, changed)
		assert.Equal(t, before, pod)
	})
	_, err := InjectBeaconToPod("default", "nil", nil)
	assert.Error(t, err)
}

func TestBeaconRejectsConflictsWithoutPartialMutation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*corev1.Pod, *config.BeaconRule)
	}{
		{"quoted DDTrace path", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].Env = []corev1.EnvVar{{Name: javaToolOptionsKey, Value: `-javaagent:"/opt/agent libs/dd-java-agent.jar"`}}
		}},
		{"unclosed Java quote", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].Env = []corev1.EnvVar{{Name: javaToolOptionsKey, Value: `-javaagent:"/opt/agent libs/dd-java-agent.jar`}}
		}},
		{"argv path with spaces", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].Args = []string{"-javaagent:/opt/otel agent/opentelemetry-javaagent.jar"}
		}},
		{"shell command agent", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].Command = []string{"sh", "-c", `exec java -javaagent:"/opt/agent libs/dd-java-agent.jar" -jar app.jar`}
		}},
		{"shell metacharacter in quoted path", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].Command = []string{"sh", "-c", `exec java -javaagent:"/opt/agent&libs/dd-java-agent.jar" -jar app.jar`}
		}},
		{"shell escaped space", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].Command = []string{"sh", "-c", `exec java -javaagent:/opt/agent\ libs/dd-java-agent.jar -jar app.jar`}
		}},
		{"shell JVM option assignment", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].Command = []string{"sh", "-c", `JAVA_TOOL_OPTIONS="$JAVA_TOOL_OPTIONS -javaagent:/opt/dd-java-agent.jar" exec java -jar app.jar`}
		}},
		{"shadowed JAR", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].VolumeMounts = []corev1.VolumeMount{{Name: "shadow", MountPath: beaconJavaAgentPath}}
		}},
		{"empty image", func(_ *corev1.Pod, r *config.BeaconRule) { r.Image = " " }},
		{"no containers", func(p *corev1.Pod, _ *config.BeaconRule) { p.Spec.Containers = nil }},
		{"valueFrom in later container", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers = append(p.Spec.Containers, corev1.Container{Name: "second", Env: []corev1.EnvVar{fieldRefEnv(javaToolOptionsKey)}})
		}},
		{"duplicate env", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].Env = []corev1.EnvVar{{Name: javaToolOptionsKey}, {Name: javaToolOptionsKey}}
		}},
		{"DDTrace env", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].Env = []corev1.EnvVar{{Name: javaToolOptionsKey, Value: "-javaagent:/custom/dd-java-agent-1.jar"}}
		}},
		{"OTel command", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].Command = []string{"java", "-javaagent:/custom/opentelemetry-javaagent.jar"}
		}},
		{"manual Beacon args", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].Args = []string{"-javaagent:/custom/beacon-javaagent.jar"}
		}},
		{"JDK options", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].Env = []corev1.EnvVar{{Name: "JDK_JAVA_OPTIONS", Value: beaconJavaAgentOption}}
		}},
		{"rule agent conflict", func(_ *corev1.Pod, r *config.BeaconRule) {
			r.Envs = config.Envs{{Key: javaToolOptionsKey, Value: "-javaagent:/custom/dd-java-agent.jar"}}
		}},
		{"DDTrace init", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.InitContainers = []corev1.Container{{Name: ddtraceInitContainerName}}
		}},
		{"OTel init", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.InitContainers = []corev1.Container{{Name: otelInitContainerName}}
		}},
		{"application container uses init name", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].Name = beaconInitContainerName
		}},
		{"conflicting Beacon init", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.InitContainers = []corev1.Container{{Name: beaconInitContainerName, Image: "other"}}
		}},
		{"non EmptyDir volume", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Volumes = []corev1.Volume{{Name: beaconVolumeName, VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: "existing"}}}}
		}},
		{"foreign tracing volume", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Volumes = []corev1.Volume{{Name: otelVolumeName, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}}}
		}},
		{"mount path collision", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].VolumeMounts = []corev1.VolumeMount{{Name: "other", MountPath: beaconJavaMountPath}}
		}},
		{"mount name collision", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].VolumeMounts = []corev1.VolumeMount{{Name: beaconVolumeName, MountPath: "/other"}}
		}},
		{"writable application mount", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].VolumeMounts = []corev1.VolumeMount{{Name: beaconVolumeName, MountPath: beaconJavaMountPath}}
		}},
		{"SubPath mount", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].VolumeMounts = []corev1.VolumeMount{{Name: beaconVolumeName, MountPath: beaconJavaMountPath, ReadOnly: true, SubPath: "other"}}
		}},
		{"duplicate agent", func(p *corev1.Pod, _ *config.BeaconRule) {
			p.Spec.Containers[0].Env = []corev1.EnvVar{{Name: javaToolOptionsKey, Value: beaconJavaAgentOption + " " + beaconJavaAgentOption}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule := newTestBeaconRule()
			pod := createTestPod("conflict", nil)
			tc.mutate(pod, rule)
			useBeaconRules(t, rule)
			before := pod.DeepCopy()
			changed, err := InjectBeaconToPod("default", pod.Name, pod)
			if !assert.NoError(t, err) {
				return
			}
			assert.False(t, changed)
			assert.Equal(t, before, pod)
		})
	}
}

func TestBeaconInitSecurityContext(t *testing.T) {
	yes, zero, uid, gid := true, int64(0), int64(12345), int64(23456)
	for _, tc := range []struct {
		name             string
		security         *corev1.PodSecurityContext
		wantUID, wantGID int64
	}{
		{"default", nil, 65532, 65532},
		{"nonroot without UID", &corev1.PodSecurityContext{RunAsNonRoot: &yes}, 65532, 65532},
		{"application root", &corev1.PodSecurityContext{RunAsUser: &zero}, 65532, 65532},
		{"pod identity", &corev1.PodSecurityContext{RunAsUser: &uid, RunAsGroup: &gid, FSGroup: &gid}, uid, gid},
		{"pod seccomp", &corev1.PodSecurityContext{SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}}, 65532, 65532},
	} {
		t.Run(tc.name, func(t *testing.T) {
			useBeaconRules(t, newTestBeaconRule())
			pod := createTestPod("security", nil)
			pod.Spec.SecurityContext = tc.security
			pod.Spec.Containers[0].SecurityContext = &corev1.SecurityContext{ReadOnlyRootFilesystem: &yes}
			before := pod.DeepCopy()
			changed, err := InjectBeaconToPod("default", pod.Name, pod)
			if !assert.NoError(t, err) {
				return
			}
			if !assert.True(t, changed) {
				return
			}
			sc := pod.Spec.InitContainers[0].SecurityContext
			if !assert.NotNil(t, sc) {
				return
			}
			assert.Equal(t, tc.wantUID, *sc.RunAsUser)
			assert.Equal(t, tc.wantGID, *sc.RunAsGroup)
			assert.True(t, *sc.RunAsNonRoot)
			assert.True(t, *sc.ReadOnlyRootFilesystem)
			assert.False(t, *sc.AllowPrivilegeEscalation)
			assert.Equal(t, []corev1.Capability{"ALL"}, sc.Capabilities.Drop)
			assert.Equal(t, before.Spec.SecurityContext, pod.Spec.SecurityContext)
			assert.Equal(t, before.Spec.Containers[0].SecurityContext, pod.Spec.Containers[0].SecurityContext)
		})
	}
}

func TestTracingBeaconPriorityAndOwnership(t *testing.T) {
	for _, tc := range []struct {
		name, disabled string
		want           string
	}{
		{"Beacon wins", "", beaconInitContainerName},
		{"OTel wins", "beacon", otelInitContainerName},
		{"DDTrace selected", "both", ddtraceInitContainerName},
	} {
		t.Run(tc.name, func(t *testing.T) {
			useDDTraceRule(t, newTestDDTraceRule("java", "dd:1"))
			useOTelRules(t, newTestOTelRule("otel:1"))
			useBeaconRules(t, newTestBeaconRule())
			annotations := map[string]string{}
			if tc.disabled != "" {
				annotations[beaconEnabledAnnotationKey] = "false"
			}
			if tc.disabled == "both" {
				annotations[otelEnabledAnnotationKey] = "false"
			}
			pod := createTestPod(tc.name, annotations)
			changed, err := InjectTracingToPod("default", pod.Name, pod)
			if !assert.NoError(t, err) {
				return
			}
			if !assert.True(t, changed) {
				return
			}
			if !assert.Len(t, pod.Spec.InitContainers, 1) {
				return
			}
			assert.Equal(t, tc.want, pod.Spec.InitContainers[0].Name)
			// Newly matching higher-priority rules never replace an injected provider.
			pod.Annotations = nil
			before := pod.DeepCopy()
			changed, err = InjectTracingToPod("default", pod.Name, pod)
			if !assert.NoError(t, err) {
				return
			}
			assert.False(t, changed)
			assert.Equal(t, before, pod)
		})
	}
	for _, failure := range []string{"unsupported", "empty image", "conflicting mount"} {
		t.Run("selected Beacon failure does not fall back: "+failure, func(t *testing.T) {
			useDDTraceRule(t, newTestDDTraceRule("java", "dd:1"))
			useOTelRules(t, newTestOTelRule("otel:1"))
			rule := newTestBeaconRule()
			pod := createTestPod("no-fallback", nil)
			switch failure {
			case "unsupported":
				rule.Language = "unsupported"
			case "empty image":
				rule.Image = ""
			case "conflicting mount":
				pod.Spec.Containers[0].VolumeMounts = []corev1.VolumeMount{{Name: "other", MountPath: beaconJavaMountPath}}
			}
			useBeaconRules(t, rule)
			before := pod.DeepCopy()
			changed, err := InjectTracingToPod("default", pod.Name, pod)
			assert.NoError(t, err)
			assert.False(t, changed)
			assert.Equal(t, before, pod)
		})
	}
}

func TestOtherInjectorsPreserveManualBeacon(t *testing.T) {
	useDDTraceRule(t, newTestDDTraceRule("java", "dd:1"))
	useOTelRules(t, newTestOTelRule("otel:1"))
	for _, inject := range []func(string, string, *corev1.Pod) (bool, error){InjectDDTraceToPod, InjectOTelToPod, InjectTracingToPod} {
		pod := createTestPod("manual", nil)
		pod.Spec.Containers[0].Args = []string{"-javaagent:/app/agent libs/beacon-javaagent-1.3.4.jar"}
		before := pod.DeepCopy()
		changed, err := inject("default", pod.Name, pod)
		if !assert.NoError(t, err) {
			return
		}
		assert.False(t, changed)
		assert.Equal(t, before, pod)
	}
}

func TestBeaconDigestAndConfiguredJavaOptions(t *testing.T) {
	rule := newTestBeaconRule()
	rule.Image = "registry.example:5000/beacon:1.3.4@sha256:abcdef"
	rule.Envs = config.Envs{{Key: javaToolOptionsKey, Value: "-Xmx256m"}}
	useBeaconRules(t, rule)
	pod := createTestPod("digest", nil)
	changed, err := InjectBeaconToPod("default", pod.Name, pod)
	if !assert.NoError(t, err) || !assert.True(t, changed) || !assert.Len(t, pod.Spec.InitContainers, 1) {
		return
	}
	assert.Equal(t, rule.Image, pod.Spec.InitContainers[0].Image)
	assert.Equal(t, "-Xmx256m "+beaconJavaAgentOption, envValues(pod.Spec.Containers[0].Env)[javaToolOptionsKey])

	rule.CheckAnnotation = true
	pod = createTestPod("tag-override", map[string]string{"admission.datakit/beacon-java-lib.version": "1.3.5"})
	changed, err = InjectBeaconToPod("default", pod.Name, pod)
	if !assert.NoError(t, err) || !assert.True(t, changed) || !assert.Len(t, pod.Spec.InitContainers, 1) {
		return
	}
	assert.Equal(t, "registry.example:5000/beacon:1.3.5", pod.Spec.InitContainers[0].Image)
}
