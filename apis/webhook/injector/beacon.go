// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Guance Cloud (https://www.guance.com/).
// Copyright 2021-present Guance, Inc.

package injector

import (
	"fmt"
	"strings"

	"gitlab.jiagouyun.com/cloudcare-tools/datakit-operator/config"
	"gitlab.jiagouyun.com/cloudcare-tools/datakit-operator/pkg/envbuilder"
	"gitlab.jiagouyun.com/cloudcare-tools/datakit-operator/pkg/manager"
	"gitlab.jiagouyun.com/cloudcare-tools/datakit-operator/pkg/podcompare"
	corev1 "k8s.io/api/core/v1"
)

const (
	beaconInitContainerName          = "datakit-beacon-lib-init"
	beaconEnabledAnnotationKey       = "admission.datakit/beacon.enabled"
	beaconVersionAnnotationKeyFormat = "admission.datakit/beacon-%s-lib.version"
	beaconVolumeName                 = "datakit-beacon-auto-instrument"
	beaconJavaMountPath              = "/beacon-auto-instrumentation-java"
	beaconJavaAgentPath              = beaconJavaMountPath + "/javaagent.jar"
	beaconJavaAgentOption            = "-javaagent:" + beaconJavaAgentPath
)

// InjectBeaconToPod injects the selected Beacon distribution.
func InjectBeaconToPod(namespace, parent string, pod *corev1.Pod) (bool, error) {
	return injectTracing(namespace, parent, pod, false, injectBeaconToPod)
}

func injectBeaconToPod(namespace, parent string, pod *corev1.Pod) (bool, bool, error) {
	if pod == nil {
		return false, false, fmt.Errorf("cannot inject beacon-lib into nil pod")
	}
	if !CheckAnnotationIsTrue(pod.Annotations, beaconEnabledAnnotationKey) {
		return false, false, nil
	}
	if pod.Namespace != "" {
		namespace = pod.Namespace
	}
	matched, rules := beaconMatchAllNamespaceOrLabelsForConfig(namespace, pod.Labels)
	if !matched {
		return false, false, nil
	}
	rule, version := selectBeaconRule(rules, pod.Annotations)
	if rule == nil {
		return false, false, nil
	}
	if len(rules) > 1 {
		log.Warnf("multiple beacon rules matched: pod=%s, namespace=%s, selected_rule=%s", parent, namespace, rule.Name)
	}
	lang := language(rule.Language)
	library, supported := beaconLibraryFor(lang)
	if !supported || strings.TrimSpace(rule.Image) == "" {
		log.Warnf("beacon inject skipped: pod=%s, rule=%s, reason=unsupported language or empty image", parent, rule.Name)
		return true, false, nil
	}

	image := rule.Image
	if version != "" {
		image, _, _ = strings.Cut(image, "@")
		image = replaceImageVersion(image, version)
	}
	init := beaconInitContainer(pod, rule, image, library)
	// Validate the complete result, including rule-provided options, before
	// committing any changes to the Pod.
	mutated := pod.DeepCopy()
	envs := envbuilder.BuildEnvs(rule.Envs, enableEnvFieldRef)
	envs = envbuilder.FilterAndSetResourceFieldRefEnvVars(envs, mutated)
	var applications []*corev1.Container
	for i := range mutated.Spec.Containers {
		container := &mutated.Spec.Containers[i]
		// These Operator sidecars are added after tracing on the first admission.
		switch container.Name {
		case logfwdContainerName, flameshotContainerName, profilerContainerName:
			continue
		}
		if reason := inheritedBeaconStartup(container, lang); reason != "" {
			log.Warnf("beacon inject skipped: pod=%s, container=%s, rule=%s, reason=%s", parent, container.Name, rule.Name, reason)
			return true, false, nil
		}
		applications = append(applications, container)
		container.Env = manager.AddOrUpdateEnvVars(container.Env, envs, manager.KeepExistingEnvVar)
		container.Env = manager.AddOrUpdateEnvVars(container.Env, []corev1.EnvVar{
			{Name: "OTEL_TRACES_EXPORTER", Value: "otlp"},
			{Name: "OTEL_METRICS_EXPORTER", Value: "none"},
			{Name: "OTEL_LOGS_EXPORTER", Value: "none"},
			{Name: "OTEL_PROFILING_ENABLED", Value: "false"},
			{Name: "BEACON_SECURITY_ENABLED", Value: "false"},
		}, manager.KeepExistingEnvVar)
		// Rule envs may themselves introduce tracing options or references.
		if reason := tracingStartup(container, lang); reason != "" {
			log.Warnf("beacon inject skipped: pod=%s, container=%s, rule=%s, reason=%s", parent, container.Name, rule.Name, reason)
			return true, false, nil
		}
	}
	if len(applications) == 0 {
		return true, false, nil
	}
	manager.NewContainerManager(mutated).AddInitContainer(&init)
	manager.NewVolumeManager(mutated).AddVolume(&corev1.Volume{
		Name:         beaconVolumeName,
		VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}},
	})
	for _, container := range applications {
		if err := library.injectEnv(container); err != nil {
			log.Warnf("beacon inject skipped: pod=%s, container=%s, rule=%s, reason=%v", parent, container.Name, rule.Name, err)
			return true, false, nil
		}
		manager.AddVolumeMountToContainer(container, &corev1.VolumeMount{
			Name: beaconVolumeName, MountPath: library.mountPath, ReadOnly: true,
		})
	}
	changed := podcompare.Changed(pod, mutated)
	*pod = *mutated
	if changed {
		log.Infof("beacon injection completed: pod=%s, namespace=%s, rule=%s, image=%s", parent, namespace, rule.Name, image)
	}
	return true, changed, nil
}

type beaconLibrary struct {
	mountPath   string
	copyCommand []string
	injectEnv   func(*corev1.Container) error
}

func beaconLibraryFor(lang language) (beaconLibrary, bool) {
	switch lang {
	case nodejs:
		return beaconNodeJSLibrary, true
	case java:
		return beaconLibrary{
			mountPath:   beaconJavaMountPath,
			copyCommand: []string{"cp", "-f", "/javaagent.jar", beaconJavaAgentPath},
			injectEnv: func(c *corev1.Container) error {
				return injectLibraryEnvToContainer(c, javaToolOptionsKey, appendBeaconJavaAgent)
			},
		}, true
	case python:
		return beaconPythonLibrary, true
	default:
		return beaconLibrary{}, false
	}
}

func selectBeaconRule(rules []*config.BeaconRule, annotations map[string]string) (*config.BeaconRule, string) {
	for _, rule := range rules {
		if rule == nil {
			continue
		}
		if !rule.CheckAnnotation {
			return rule, ""
		}
		if version, exists := annotations[fmt.Sprintf(beaconVersionAnnotationKeyFormat, rule.Language)]; exists {
			return rule, version
		}
	}
	return nil, ""
}

func beaconInitContainer(pod *corev1.Pod, rule *config.BeaconRule, image string, library beaconLibrary) corev1.Container {
	uid, gid, yes, no := int64(65532), int64(65532), true, false
	security := &corev1.SecurityContext{
		RunAsUser: &uid, RunAsGroup: &gid,
		RunAsNonRoot: &yes, ReadOnlyRootFilesystem: &yes,
		AllowPrivilegeEscalation: &no,
		Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
	}
	// Honor Pod-level identities and seccomp profiles without changing application
	// containers or fsGroup. The init container never needs root privileges.
	if podSecurity := pod.Spec.SecurityContext; podSecurity != nil {
		if podSecurity.RunAsUser != nil && *podSecurity.RunAsUser > 0 {
			uid = *podSecurity.RunAsUser
		}
		if podSecurity.RunAsGroup != nil {
			gid = *podSecurity.RunAsGroup
		}
	}
	if pod.Spec.SecurityContext == nil || pod.Spec.SecurityContext.SeccompProfile == nil {
		security.SeccompProfile = &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}
	}
	container := corev1.Container{
		Name: beaconInitContainerName, Image: image,
		Command:         library.copyCommand,
		ImagePullPolicy: rule.ImagePullPolicy.Value(),
		SecurityContext: security,
		VolumeMounts:    []corev1.VolumeMount{{Name: beaconVolumeName, MountPath: library.mountPath}},
	}
	setContainerResources(&container, rule.Resources.Requests.CPU, rule.Resources.Requests.Memory, rule.Resources.Limits.CPU, rule.Resources.Limits.Memory)
	return container
}

func appendBeaconJavaAgent(value string) string {
	targets, _ := javaAgentPaths(value)
	for _, target := range targets {
		if target == beaconJavaAgentPath {
			return value
		}
	}
	if value == "" {
		return beaconJavaAgentOption
	}
	return value + " " + beaconJavaAgentOption
}
