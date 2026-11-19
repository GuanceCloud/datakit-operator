// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Guance Cloud (https://www.guance.com/).
// Copyright 2021-present Guance, Inc.

package injector

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
)

// InjectTracingToPod selects at most one configured tracing auto-injection
// provider. Existing injection is preserved; otherwise priority is Beacon,
// OTel, then DDTrace. A selected provider never falls back on injection failure.
func InjectTracingToPod(namespace, parent string, pod *corev1.Pod) (bool, error) {
	return injectTracing(namespace, parent, pod, true, injectBeaconToPod, injectOTelToPod, injectDDTraceToPod)
}

type tracingInjector func(namespace, parent string, pod *corev1.Pod) (selected, changed bool, err error)

func injectTracing(namespace, parent string, pod *corev1.Pod, allowDDTraceRepair bool, providers ...tracingInjector) (bool, error) {
	if pod == nil {
		return false, fmt.Errorf("cannot inject tracing into nil pod")
	}
	if !CheckAnnotationIsTrue(pod.Annotations, "admission.datakit/tracing.enabled") {
		return false, nil
	}
	var ddInit *corev1.Container
	if allowDDTraceRepair {
		for i := range pod.Spec.InitContainers {
			if pod.Spec.InitContainers[i].Name == ddtraceInitContainerName {
				ddInit = &pod.Spec.InitContainers[i]
				break
			}
		}
	}
	if reason := existingTracing(pod, ddInit != nil); reason != "" {
		log.Infof("tracing injection skipped: pod=%s, namespace=%s, reason=%s", parent, namespace, reason)
		return false, nil
	}
	if ddInit != nil {
		r := newDDTraceResource(namespace, parent, pod)
		return r.repairJavaOptions(ddInit), nil
	}
	for _, inject := range providers {
		selected, changed, err := inject(namespace, parent, pod)
		if selected || err != nil {
			return changed, err
		}
	}
	return false, nil
}

func tracingVolume(name string, ignoreDDTrace bool) bool {
	return name == beaconVolumeName || name == otelVolumeName || (!ignoreDDTrace && name == ddtraceVolumeName)
}

func tracingMount(mount corev1.VolumeMount, ignoreDDTrace bool) bool {
	if tracingVolume(mount.Name, ignoreDDTrace) {
		return true
	}
	mountPath := path.Clean(mount.MountPath)
	for _, dir := range []string{beaconJavaMountPath, beaconNodeJSMountPath, beaconPythonMountPath, otelJavaMountPath, otelPythonMountPath, otelNodeJSMountPath} {
		if mountPath == dir || strings.HasPrefix(mountPath, dir+"/") {
			return true
		}
	}
	return !ignoreDDTrace && (mountPath == ddtraceMountPath || strings.HasPrefix(mountPath, ddtraceMountPath+"/"))
}

func existingTracing(pod *corev1.Pod, ignoreDDTrace bool) string {
	for _, volume := range pod.Spec.Volumes {
		if tracingVolume(volume.Name, ignoreDDTrace) {
			return "existing tracing volume " + volume.Name
		}
	}
	for _, containers := range [][]corev1.Container{pod.Spec.InitContainers, pod.Spec.Containers} {
		for i := range containers {
			c := &containers[i]
			if c.Name == beaconInitContainerName || c.Name == otelInitContainerName || (!ignoreDDTrace && c.Name == ddtraceInitContainerName) {
				return "existing tracing container " + c.Name
			}
			for _, mount := range c.VolumeMounts {
				if tracingMount(mount, ignoreDDTrace) {
					return "existing tracing mount in container " + c.Name
				}
			}
		}
	}
	return ""
}

// Run startup checks only after selecting a rule. A visible manual agent in
// any application container still prevents a second provider on the Pod.
func validateTracingStartup(pod *corev1.Pod, lang language) error {
	for i := range pod.Spec.Containers {
		c := &pod.Spec.Containers[i]
		if reason := tracingStartup(c, lang); reason != "" {
			return fmt.Errorf("container %q: %s", c.Name, reason)
		}
	}
	return nil
}

// Resolve Kubernetes $(VAR) using only earlier env entries. Never resolve
// valueFrom or envFrom through the API, or write expanded values into the Pod.
var podEnvReference = regexp.MustCompile(`\$\$|\$\(([^)]*)\)`)

type podEnvResolver struct {
	values map[string]string
	// Bound the total work for chained, repeating references in one container.
	remaining int
}

func (r *podEnvResolver) expand(value string) (string, bool) {
	if !strings.Contains(value, "$") {
		return value, true
	}
	var out strings.Builder
	for {
		match := podEnvReference.FindStringSubmatchIndex(value)
		if match == nil {
			if out.Len() == 0 {
				return value, true
			}
			if len(value) > r.remaining {
				return "", false
			}
			r.remaining -= len(value)
			out.WriteString(value)
			return out.String(), true
		}
		replacement := "$"
		if match[2] >= 0 {
			var ok bool
			replacement, ok = r.values[value[match[2]:match[3]]]
			if !ok {
				return "", false
			}
		}
		size := match[0] + len(replacement)
		if size > r.remaining {
			return "", false
		}
		r.remaining -= size
		out.WriteString(value[:match[0]])
		out.WriteString(replacement)
		value = value[match[1]:]
	}
}

func tracingStartup(c *corev1.Container, lang language) string {
	return tracingStartupExcept(c, lang, "")
}

func tracingStartupExcept(c *corev1.Container, lang language, allowedToolAgent string) string {
	env := podEnvResolver{values: make(map[string]string, len(c.Env)), remaining: 1 << 20}
	seen := make(map[string]bool)
	for _, item := range c.Env {
		value, known := env.expand(item.Value)
		if item.ValueFrom != nil || !known {
			delete(env.values, item.Name)
			known = false
		} else {
			env.values[item.Name] = value
		}
		if isJavaOptionsEnv(item.Name) {
			if lang == java && (!known || seen[item.Name]) {
				return "ambiguous " + item.Name
			}
			if !known {
				continue
			}
			seen[item.Name] = true
			// Forwarding JAVA_TOOL_OPTIONS into a second JVM option would
			// forward the agent appended during injection a second time.
			if item.Name == javaToolOptionsKey {
				delete(env.values, item.Name)
			}
			agents, err := javaAgentPaths(value)
			if item.Name == javaToolOptionsKey && allowedToolAgent != "" {
				agents = slices.DeleteFunc(agents, func(agent string) bool { return agent == allowedToolAgent })
			}
			if hasTracingAgent(agents) || lang == java && err != nil {
				return "existing or ambiguous Java agent in " + item.Name
			}
		}
		if libraryStartupConflict(item.Name, value, known, lang) {
			return "existing or unresolved tracing configuration in " + item.Name
		}
	}

	return tracingCommand(c, &env, lang)
}

func libraryStartupConflict(name, value string, known bool, lang language) bool {
	switch name {
	case otelNodeJSOptionsKey:
		if !known {
			return lang == nodejs
		}
		return hasNodeTracingPreload(value, lang == nodejs)
	case otelPythonPathKey:
		if !known {
			return lang == python
		}
		return containsPathComponent(value, beaconPythonMountPath) || hasPythonBootstrapPath(value) || containsPathComponent(value, ddtraceMountPath) || containsPathComponent(value, otelPythonPathPrefix) || containsPathComponent(value, otelPythonMountPath)
	case "DD_LOADER_PACKAGE_PATH":
		return known && value != "" || !known && lang == python
	case phpIniScanDirKey:
		return known && containsPathComponent(value, ddtraceMountPath) || !known && lang == php
	}
	return false
}

func tracingCommand(c *corev1.Container, env *podEnvResolver, lang language) string {
	args := append(append([]string{}, c.Command...), c.Args...)
	for i, arg := range args {
		if value, known := env.expand(arg); known {
			args[i] = value
		}
	}
	if shellArgs := shellScriptArgs(startupExecutable(args, false)); len(shellArgs) > 0 {
		for _, words := range shellCommands(shellArgs[0]) {
			// A conditional's test and each branch start a new command.
			for len(words) > 0 && slices.Contains([]string{"if", "then", "elif", "else", "while", "until", "do"}, words[0]) {
				words = words[1:]
			}
			shell := true
			// In sh -c 'exec "$@"' NAME ARG..., NAME is $0.
			if len(shellArgs) > 2 && (slices.Equal(words, []string{"exec", "$@"}) || slices.Equal(words, []string{"$@"})) {
				words, shell = shellArgs[2:], false
			}
			if reason := launchConflict(words, env.values, lang, shell, false); reason != "" {
				return reason
			}
		}
		// Still inspect any explicit env assignments wrapping the shell.
		args = args[:len(args)-len(shellArgs)]
	}
	return launchConflict(args, env.values, lang, false, len(c.Command) == 0)
}

func launchConflict(words []string, env map[string]string, lang language, shell, imageEntrypoint bool) string {
	var shellEnv map[string]string
	if shell {
		shellEnv = env
	}
	if hasNodeTracingPreloadArgs(words, shellEnv) {
		return "existing Node.js tracing preload in command or args"
	}
	command := startupExecutable(words, shell)
	if len(command) > 0 {
		switch path.Base(command[0]) {
		case "beacon", "ddtrace-run", "opentelemetry-instrument":
			return "existing Python tracing launcher"
		case "java":
			if javaLaunchConflict(command[1:], env, shell, lang == java) {
				return "existing or unresolved JVM startup flags in command or args"
			}
			// Already checked the JVM arguments. Keep any leading env assignments.
			words = words[:len(words)-len(command)]
		default:
			// With only Pod args the executable may be java in the image.
			if imageEntrypoint && lang == java && javaLaunchConflict(command, env, false, true) {
				return "existing or unresolved JVM startup flags in image entrypoint arguments"
			}
		}
	}
	for _, word := range words {
		if containsJavaAgentArgument(word) {
			return "existing Java agent in command or args"
		}
	}
	return ""
}

// Return the executable and its arguments after an explicit launcher prefix.
func startupExecutable(words []string, shell bool) []string {
	assignments := shell
	for len(words) > 0 {

		if assignments && strings.Contains(words[0], "=") {
			words = words[1:]
			continue
		}
		switch path.Base(words[0]) {
		case "exec":
			if !shell {
				return words
			}
			words = words[1:]
		case "env":
			words = words[1:]
			for len(words) > 0 && strings.HasPrefix(words[0], "-") {
				option := words[0]
				words = words[1:]
				if (option == "-u" || option == "--unset" || option == "-C" || option == "--chdir") && len(words) > 0 {
					words = words[1:]
				}
				if option == "--" {
					break
				}
			}
			assignments = true
		case "tini", "dumb-init":
			if end := slices.Index(words, "--"); end >= 0 {
				words = words[end+1:]
				continue
			}
			return words
		default:
			return words
		}
	}
	return words
}

func shellScriptArgs(command []string) []string {
	if len(command) > 1 {
		switch path.Base(command[0]) {
		case "sh", "bash", "dash", "ash", "ksh", "zsh":
			for i := 1; i+1 < len(command); i++ {
				arg := command[i]
				if arg == "-o" || arg == "+o" || arg == "-O" || arg == "+O" {
					i++ // The next word is the shell option name.
					continue
				}
				if !strings.HasPrefix(arg, "-") || arg == "--" {
					break
				}
				if !strings.HasPrefix(arg, "--") && strings.Contains(arg, "c") {
					return command[i+1:]
				}
			}
		}
	}
	return nil
}

// Read words and command separators from a literal sh -c script. Leave
// substitutions untouched and keep quoted separators inside their argument.
func shellCommands(script string) [][]string {
	var commands [][]string
	var words []string
	var word strings.Builder
	var quote byte
	inWord := false
	for i := 0; i < len(script); i++ {
		ch := script[i]
		switch {
		case ch == '\\' && quote != '\'' && i+1 < len(script):
			i++
			if script[i] != '\n' {
				// Keep a literal dollar distinguishable from a shell reference.
				if script[i] == '$' {
					word.WriteByte('\\')
				}
				word.WriteByte(script[i])
				inWord = true
			}
		case quote != 0:
			if ch == quote {
				quote = 0
			} else {
				if quote == '\'' && ch == '$' {
					word.WriteByte('\\')
				}
				word.WriteByte(ch)
			}
		case ch == '"' || ch == '\'':
			quote = ch
			inWord = true
		case ch == '#' && !inWord:
			if end := strings.IndexByte(script[i:], '\n'); end >= 0 {
				i += end - 1
			} else {
				i = len(script)
			}
		case strings.IndexByte(" \t\r\n;&|", ch) >= 0:
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
			if strings.IndexByte("\n;&|", ch) >= 0 && len(words) > 0 {
				commands = append(commands, words)
				words = nil
			}
		default:
			word.WriteByte(ch)
			inWord = true
		}
	}
	if inWord {
		words = append(words, word.String())
	}
	if len(words) > 0 {
		commands = append(commands, words)
	}
	return commands
}
