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
	otelInitContainerName          = "datakit-otel-lib-init"
	otelEnabledAnnotationKey       = "admission.datakit/otel.enabled"
	otelVersionAnnotationKeyFormat = "admission.datakit/otel-%s-lib.version"

	otelVolumeName          = "datakit-otel-auto-instrument"
	otelJavaMountPath       = "/otel-auto-instrumentation-java"
	otelJavaAgentSourcePath = "/javaagent.jar"
	otelJavaAgentPath       = otelJavaMountPath + "/javaagent.jar"
	otelJavaToolOptionsKey  = "JAVA_TOOL_OPTIONS"
	otelJavaAgentOption     = "-javaagent:" + otelJavaAgentPath
	ddJavaAgentFileName     = "dd-java-agent.jar"
	ddNodeJSInitModule      = "dd-trace/init"

	otelPythonMountPath        = "/otel-auto-instrumentation-python"
	otelPythonSourcePath       = "/autoinstrumentation/."
	otelPythonPathKey          = "PYTHONPATH"
	otelPythonPathPrefix       = otelPythonMountPath + "/opentelemetry/instrumentation/auto_instrumentation"
	otelPythonInitCopyArgument = "-r"

	otelNodeJSMountPath        = "/otel-auto-instrumentation-nodejs"
	otelNodeJSSourcePath       = "/autoinstrumentation/."
	otelNodeJSOptionsKey       = "NODE_OPTIONS"
	otelNodeJSRequirePath      = otelNodeJSMountPath + "/autoinstrumentation.js"
	otelNodeJSRequireOption    = "--require " + otelNodeJSRequirePath
	otelNodeJSInitCopyArgument = "-r"
)

func InjectOTelToPod(namespace, parent string, pod *corev1.Pod) (bool, error) {
	return injectTracing(namespace, parent, pod, false, injectOTelToPod)
}

func injectOTelToPod(namespace, parent string, pod *corev1.Pod) (bool, bool, error) {
	if pod == nil {
		return false, false, fmt.Errorf("cannot inject otel-lib into nil pod")
	}

	before := pod.DeepCopy()
	r := &otelResource{namespace: namespace, parent: parent, pod: pod}
	selected := r.process()
	return selected, podcompare.Changed(before, pod), nil
}

type otelResource struct {
	namespace string
	parent    string
	pod       *corev1.Pod
}

func (r *otelResource) process() bool {
	if r.pod.Namespace != "" {
		r.namespace = r.pod.Namespace
	}

	if !CheckAnnotationIsTrue(r.pod.GetAnnotations(), otelEnabledAnnotationKey) {
		log.Debugf("otel annotation disabled: pod=%s, namespace=%s", r.parent, r.namespace)
		return false
	}

	matched, rules := otelMatchAllNamespaceOrLabelsForConfig(r.namespace, r.pod.GetLabels())
	if !matched || len(rules) == 0 {
		return false
	}

	rule, imageVersion := selectOTelRule(rules, r.pod.GetAnnotations())
	if rule == nil {
		return false
	}
	r.warnIfMultipleRulesMatched(rules, rule)
	ruleLanguage := language(rule.Language)
	library, supported := r.libraryForLanguage(ruleLanguage)
	if !supported {
		log.Warnf("otel language not supported: pod=%s, namespace=%s, rule=%s, language=%s", r.parent, r.namespace, rule.Name, rule.Language)
		return true
	}

	image := rule.Image
	if imageVersion != "" {
		image = replaceImageVersion(image, imageVersion)
	}
	if strings.TrimSpace(rule.Image) == "" || len(r.pod.Spec.Containers) == 0 {
		log.Warnf("otel inject skipped: pod=%s, rule=%s, reason=missing image or application containers", r.parent, rule.Name)
		return true
	}
	if err := validateTracingStartup(r.pod, ruleLanguage); err != nil {
		log.Warnf("otel inject skipped: pod=%s, namespace=%s, rule=%s, reason=%v", r.parent, r.namespace, rule.Name, err)
		return true
	}
	initContainer := r.initContainer(rule, image, library)
	if runAsNonRootWithoutNonRootUser(r.pod.Spec.SecurityContext, initContainer.SecurityContext) {
		podLogName := r.pod.Name
		if podLogName == "" {
			podLogName = r.parent
		}
		log.Warnf(
			"otel inject skipped: pod=%s, namespace=%s, rule=%s, language=%s, image=%s, reason=run_as_non_root_without_run_as_user",
			podLogName,
			r.namespace,
			rule.Name,
			rule.Language,
			image,
		)
		return true
	}
	if err := library.validate(); err != nil {
		log.Warnf("otel inject skipped: pod=%s, namespace=%s, rule=%s, reason=%v", r.parent, r.namespace, rule.Name, err)
		return true
	}

	log.Infof("otel injection started: pod=%s, namespace=%s, language=%s, rule=%s", r.parent, r.namespace, rule.Language, rule.Name)
	r.injectInitContainer(&initContainer)
	r.injectVolume()
	library.inject()

	envs := envbuilder.BuildEnvs(rule.Envs, enableEnvFieldRef)
	envs = envbuilder.FilterAndSetResourceFieldRefEnvVars(envs, r.pod)
	for idx := range r.pod.Spec.Containers {
		container := &r.pod.Spec.Containers[idx]
		container.Env = addOTelRuleEnvs(container.Env, envs)
	}
	log.Infof("otel injection completed: pod=%s, namespace=%s, image=%s, rule=%s", r.parent, r.namespace, image, rule.Name)
	return true
}

func addOTelRuleEnvs(envs, ruleEnvs []corev1.EnvVar) []corev1.EnvVar {
	for _, incoming := range ruleEnvs {
		if incoming.Name == "OTEL_RESOURCE_ATTRIBUTES" && incoming.Value != "" {
			if idx := envIndex(envs, incoming.Name); idx >= 0 && envs[idx].ValueFrom == nil {
				envs[idx].Value = appendResourceAttributes(envs[idx].Value, incoming.Value)
				orderResourceAttributeEnv(envs, idx)
				continue
			}
		}
		envs = manager.AddOrUpdateEnvVar(envs, incoming, manager.KeepExistingEnvVar)
	}
	return envs
}

func orderResourceAttributeEnv(envs []corev1.EnvVar, idx int) {
	// Kubelet expands only earlier variables. Move the attributes just past
	// their last dependency, keeping any consumers after the attributes.
	attrs := envs[idx]
	last := idx
	for _, ref := range podEnvReference.FindAllStringSubmatch(attrs.Value, -1) {
		last = max(last, envIndex(envs, ref[1]))
	}
	if last == idx {
		return
	}
	deferred := []corev1.EnvVar{attrs}
	deferredNames := map[string]bool{attrs.Name: true}
	write := idx
nextEnv:
	for _, env := range envs[idx+1 : last+1] {
		for _, ref := range podEnvReference.FindAllStringSubmatch(env.Value, -1) {
			if deferredNames[ref[1]] {
				deferred = append(deferred, env)
				deferredNames[env.Name] = true
				continue nextEnv
			}
		}
		envs[write] = env
		write++
	}
	copy(envs[write:], deferred)
}

func appendResourceAttributes(existing, configured string) string {
	keys := make(map[string]bool)
	for pair := range strings.SplitSeq(existing, ",") {
		key, _, ok := strings.Cut(pair, "=")
		if ok {
			keys[strings.TrimSpace(key)] = true
		}
	}
	var parts []string
	if existing != "" {
		parts = append(parts, existing)
	}
	for pair := range strings.SplitSeq(configured, ",") {
		key, _, ok := strings.Cut(pair, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" || keys[key] {
			continue
		}
		parts = append(parts, pair)
		keys[key] = true
	}
	return strings.Join(parts, ",")
}

func runAsNonRootWithoutNonRootUser(podSecurityContext *corev1.PodSecurityContext, containerSecurityContext *corev1.SecurityContext) bool {
	var runAsNonRoot *bool
	var runAsUser *int64
	if podSecurityContext != nil {
		runAsNonRoot = podSecurityContext.RunAsNonRoot
		runAsUser = podSecurityContext.RunAsUser
	}
	if containerSecurityContext != nil {
		if containerSecurityContext.RunAsNonRoot != nil {
			runAsNonRoot = containerSecurityContext.RunAsNonRoot
		}
		if containerSecurityContext.RunAsUser != nil {
			runAsUser = containerSecurityContext.RunAsUser
		}
	}

	return runAsNonRoot != nil && *runAsNonRoot && (runAsUser == nil || *runAsUser == 0)
}

type otelLibrary struct {
	mountPath string
	command   []string
	validate  func() error
	inject    func()
}

func (r *otelResource) libraryForLanguage(lang language) (otelLibrary, bool) {
	switch lang {
	case java:
		return otelLibrary{
			mountPath: otelJavaMountPath,
			command:   []string{"cp", otelJavaAgentSourcePath, otelJavaAgentPath},
			validate:  r.validateJavaInjection,
			inject:    r.injectJavaConfig,
		}, true
	case python:
		return otelLibrary{
			mountPath: otelPythonMountPath,
			command:   []string{"cp", otelPythonInitCopyArgument, otelPythonSourcePath, otelPythonMountPath},
			validate:  r.validatePythonInjection,
			inject:    r.injectPythonConfig,
		}, true
	case nodejs:
		return otelLibrary{
			mountPath: otelNodeJSMountPath,
			command:   []string{"cp", otelNodeJSInitCopyArgument, otelNodeJSSourcePath, otelNodeJSMountPath},
			validate:  r.validateNodeJSInjection,
			inject:    r.injectNodeJSConfig,
		}, true
	default:
		return otelLibrary{}, false
	}
}

func (r *otelResource) warnIfMultipleRulesMatched(rules []*config.OTelRule, selected *config.OTelRule) {
	matchedRules := make([]string, 0, len(rules))
	for _, rule := range rules {
		if rule == nil {
			continue
		}
		matchedRules = append(matchedRules, fmt.Sprintf("%s(%s)", rule.Name, rule.Language))
	}
	if len(matchedRules) < 2 {
		return
	}
	log.Warnf(
		"multiple otel rules matched: pod=%s, namespace=%s, selected_rule=%s, selected_language=%s, matched_rules=%s",
		r.parent,
		r.namespace,
		selected.Name,
		selected.Language,
		strings.Join(matchedRules, ","),
	)
}

func (r *otelResource) validatePythonInjection() error {
	for _, container := range r.pod.Spec.Containers {
		pythonPathCount := 0
		for idx := range container.Env {
			env := &container.Env[idx]
			if env.Name != otelPythonPathKey {
				continue
			}
			pythonPathCount++
			if pythonPathCount > 1 {
				return fmt.Errorf("container %q has duplicate %s entries", container.Name, otelPythonPathKey)
			}
			if env.ValueFrom != nil {
				return fmt.Errorf("container %q has %s defined via ValueFrom", container.Name, otelPythonPathKey)
			}
			if containsPathComponent(env.Value, ddtraceMountPath) {
				return fmt.Errorf("container %q already uses the Datadog Python library", container.Name)
			}
			if !isOTelPythonPathInjected(env.Value) &&
				(containsPathComponent(env.Value, otelPythonPathPrefix) ||
					containsPathComponent(env.Value, otelPythonMountPath)) {
				return fmt.Errorf("container %q has an incompatible OpenTelemetry %s", container.Name, otelPythonPathKey)
			}
		}
	}
	return nil
}

func (r *otelResource) validateNodeJSInjection() error {
	for _, container := range r.pod.Spec.Containers {
		nodeOptionsCount := 0
		for idx := range container.Env {
			env := &container.Env[idx]
			if env.Name != otelNodeJSOptionsKey {
				continue
			}
			nodeOptionsCount++
			if nodeOptionsCount > 1 {
				return fmt.Errorf("container %q has duplicate %s entries", container.Name, otelNodeJSOptionsKey)
			}
			if env.ValueFrom != nil {
				return fmt.Errorf("container %q has %s defined via ValueFrom", container.Name, otelNodeJSOptionsKey)
			}
			if strings.Contains(env.Value, ddtraceMountPath) || hasNodeTracingPreload(env.Value, true) {
				return fmt.Errorf("container %q already has a Node.js tracing preload", container.Name)
			}
			requireCount := countNodeJSRequireOptions(env.Value)
			pathCount := strings.Count(env.Value, strings.TrimPrefix(otelNodeJSMountPath, "/"))
			if requireCount > 1 || pathCount > 0 && (requireCount != 1 || pathCount != 1) {
				return fmt.Errorf("container %q has incompatible OpenTelemetry %s", container.Name, otelNodeJSOptionsKey)
			}
		}
	}
	return nil
}

func containsPathComponent(value, path string) bool {
	for _, component := range strings.Split(value, ":") {
		if component == path || component == path+"/" {
			return true
		}
	}
	return false
}

func isOTelPythonPathInjected(value string) bool {
	components := strings.Split(value, ":")
	if len(components) < 2 || components[0] != otelPythonPathPrefix || components[len(components)-1] != otelPythonMountPath {
		return false
	}

	prefixCount := 0
	suffixCount := 0
	for _, component := range components {
		if component == otelPythonPathPrefix {
			prefixCount++
		}
		if component == otelPythonMountPath {
			suffixCount++
		}
	}
	return prefixCount == 1 && suffixCount == 1
}

func (r *otelResource) validateJavaInjection() error {
	for _, container := range r.pod.Spec.Containers {
		javaToolOptionsCount := 0
		for idx := range container.Env {
			env := &container.Env[idx]
			if env.Name != otelJavaToolOptionsKey {
				continue
			}
			javaToolOptionsCount++
			if javaToolOptionsCount > 1 {
				return fmt.Errorf("container %q has duplicate %s entries", container.Name, otelJavaToolOptionsKey)
			}
			if env.ValueFrom != nil {
				return fmt.Errorf("container %q has %s defined via ValueFrom", container.Name, otelJavaToolOptionsKey)
			}
			if strings.Contains(env.Value, ddJavaAgentFileName) {
				return fmt.Errorf("container %q already uses the Datadog Java agent", container.Name)
			}
		}
	}
	return nil
}

func selectOTelRule(rules []*config.OTelRule, annotations map[string]string) (*config.OTelRule, string) {
	for _, rule := range rules {
		if rule == nil {
			continue
		}
		if !rule.CheckAnnotation {
			return rule, ""
		}

		versionAnnotation := fmt.Sprintf(otelVersionAnnotationKeyFormat, language(rule.Language))
		if version, exists := annotations[versionAnnotation]; exists {
			return rule, version
		}
	}
	return nil, ""
}

func (r *otelResource) initContainer(rule *config.OTelRule, image string, library otelLibrary) corev1.Container {
	container := corev1.Container{
		Name:            otelInitContainerName,
		Image:           image,
		Command:         library.command,
		ImagePullPolicy: rule.ImagePullPolicy.Value(),
		VolumeMounts: []corev1.VolumeMount{
			{Name: otelVolumeName, MountPath: library.mountPath},
		},
	}
	if len(r.pod.Spec.Containers) > 0 && r.pod.Spec.Containers[0].SecurityContext != nil {
		container.SecurityContext = r.pod.Spec.Containers[0].SecurityContext.DeepCopy()
	}
	setContainerResources(&container, rule.Resources.Requests.CPU, rule.Resources.Requests.Memory, rule.Resources.Limits.CPU, rule.Resources.Limits.Memory)
	return container
}

func (r *otelResource) injectInitContainer(container *corev1.Container) {
	manager.NewContainerManager(r.pod).AddInitContainer(container)
}

func (r *otelResource) injectVolume() {
	manager.NewVolumeManager(r.pod).AddVolume(&corev1.Volume{
		Name: otelVolumeName,
		VolumeSource: corev1.VolumeSource{
			EmptyDir: &corev1.EmptyDirVolumeSource{},
		},
	})
}

func (r *otelResource) injectJavaConfig() {
	for idx := range r.pod.Spec.Containers {
		container := &r.pod.Spec.Containers[idx]
		envIdx := envIndex(container.Env, otelJavaToolOptionsKey)
		if envIdx < 0 {
			container.Env = manager.AddOrUpdateEnvVar(
				container.Env,
				corev1.EnvVar{Name: otelJavaToolOptionsKey, Value: otelJavaAgentOption},
				manager.KeepExistingEnvVar,
			)
		} else if !containsJavaToolOption(container.Env[envIdx].Value, otelJavaAgentOption) {
			if container.Env[envIdx].Value == "" {
				container.Env[envIdx].Value = otelJavaAgentOption
			} else {
				container.Env[envIdx].Value += " " + otelJavaAgentOption
			}
		}
		manager.AddVolumeMountToContainer(container, &corev1.VolumeMount{Name: otelVolumeName, MountPath: otelJavaMountPath})
	}
}

func (r *otelResource) injectPythonConfig() {
	for idx := range r.pod.Spec.Containers {
		container := &r.pod.Spec.Containers[idx]
		envIdx := envIndex(container.Env, otelPythonPathKey)
		if envIdx >= 0 && isOTelPythonPathInjected(container.Env[envIdx].Value) {
			manager.AddVolumeMountToContainer(container, &corev1.VolumeMount{Name: otelVolumeName, MountPath: otelPythonMountPath})
			continue
		}
		if envIdx < 0 || container.Env[envIdx].Value == "" {
			pythonPath := otelPythonPathPrefix + ":" + otelPythonMountPath
			if envIdx < 0 {
				container.Env = manager.AddOrUpdateEnvVar(
					container.Env,
					corev1.EnvVar{Name: otelPythonPathKey, Value: pythonPath},
					manager.KeepExistingEnvVar,
				)
			} else {
				container.Env[envIdx].Value = pythonPath
			}
		} else {
			container.Env[envIdx].Value = otelPythonPathPrefix + ":" + container.Env[envIdx].Value + ":" + otelPythonMountPath
		}
		manager.AddVolumeMountToContainer(container, &corev1.VolumeMount{Name: otelVolumeName, MountPath: otelPythonMountPath})
	}
}

func (r *otelResource) injectNodeJSConfig() {
	for idx := range r.pod.Spec.Containers {
		container := &r.pod.Spec.Containers[idx]
		envIdx := envIndex(container.Env, otelNodeJSOptionsKey)
		if envIdx < 0 {
			container.Env = manager.AddOrUpdateEnvVar(
				container.Env,
				corev1.EnvVar{Name: otelNodeJSOptionsKey, Value: " " + otelNodeJSRequireOption},
				manager.KeepExistingEnvVar,
			)
		} else if !containsNodeJSRequireOption(container.Env[envIdx].Value) {
			container.Env[envIdx].Value += " " + otelNodeJSRequireOption
		}
		manager.AddVolumeMountToContainer(container, &corev1.VolumeMount{Name: otelVolumeName, MountPath: otelNodeJSMountPath})
	}
}

func containsNodeJSRequireOption(value string) bool {
	return countNodeJSRequireOptions(value) == 1
}

func countNodeJSRequireOptions(value string) int {
	fields := strings.Fields(value)
	count := 0
	for idx := 0; idx+1 < len(fields); idx++ {
		if fields[idx] == "--require" && fields[idx+1] == otelNodeJSRequirePath {
			count++
		}
	}
	return count
}

func hasNodeTracingPreload(value string, rejectAmbiguous bool) bool {
	if !strings.Contains(value, "-") {
		return false
	}
	fields, err := splitStartupOptions(value)
	return hasNodeTracingPreloadArgs(fields, nil) || rejectAmbiguous && err != nil
}

func hasNodeTracingPreloadArgs(fields []string, shellEnv map[string]string) bool {
	for idx := 0; idx < len(fields); idx++ {
		var target string
		switch {
		case fields[idx] == "--require" || fields[idx] == "-r" || fields[idx] == "--import":
			if idx+1 < len(fields) {
				target = fields[idx+1]
				idx++
			}
		case strings.HasPrefix(fields[idx], "--require="):
			target = strings.TrimPrefix(fields[idx], "--require=")
		case strings.HasPrefix(fields[idx], "--import="):
			target = strings.TrimPrefix(fields[idx], "--import=")
		case strings.HasPrefix(fields[idx], "-r="):
			target = strings.TrimPrefix(fields[idx], "-r=")
		}

		target = strings.Trim(target, `"' `)
		if shellEnv != nil && strings.HasPrefix(target, "$") && shellEnvReference.FindString(target) == target {
			target = shellEnv[strings.Trim(target[1:], "{}")]
		}
		if target == "@beacon-observability/nodejs/register.mjs" || strings.HasSuffix(target, "/node_modules/@beacon-observability/nodejs/register.mjs") ||
			strings.HasSuffix(target, "/node_modules/@beacon-observability/nodejs/build/src/register.js") {
			return true
		}
		target = strings.TrimSuffix(target, ".js")
		if target == strings.TrimSuffix(otelNodeJSRequirePath, ".js") {
			return true
		}
		for _, module := range []string{
			ddNodeJSInitModule, "dd-trace/initialize.mjs", "dd-trace/register",
			"@opentelemetry/auto-instrumentations-node/register", "@beacon-observability/nodejs/register",
		} {
			if target == module || strings.HasSuffix(target, "/node_modules/"+module) {
				return true
			}
		}
	}
	return false
}

func containsJavaToolOption(value, option string) bool {
	for _, field := range strings.Fields(value) {
		if field == option {
			return true
		}
	}
	return false
}

func envIndex(envs []corev1.EnvVar, name string) int {
	for idx := range envs {
		if envs[idx].Name == name {
			return idx
		}
	}
	return -1
}
