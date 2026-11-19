// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Guance Cloud (https://www.guance.com/).
// Copyright 2021-present Guance, Inc.

package injector

import (
	"fmt"
	"strings"

	"gitlab.jiagouyun.com/cloudcare-tools/datakit-operator/pkg/manager"
	corev1 "k8s.io/api/core/v1"
)

func injectLibraryEnvToContainer(container *corev1.Container, envKey string, envVal func(string) string) error {
	found := false
	for idx := range container.Env {
		if container.Env[idx].Name != envKey {
			continue
		}
		if container.Env[idx].ValueFrom != nil {
			return fmt.Errorf("%q is defined via ValueFrom", envKey)
		}
		if found {
			return fmt.Errorf("duplicate %s", envKey)
		}
		found = true
	}

	incoming := corev1.EnvVar{Name: envKey, Value: envVal("")}
	resolve := func(existing, _ corev1.EnvVar) corev1.EnvVar {
		existing.Value = envVal(existing.Value)
		return existing
	}

	container.Env = manager.AddOrUpdateEnvVar(container.Env, incoming, resolve)
	return nil
}

// An appended preload or search path would also change every consumer of
// the original variable. Inspect PodSpec references without expanding them.
func forwardsLibraryEnv(c *corev1.Container, name string) bool {
	references := func(value string) bool {
		for _, match := range podEnvReference.FindAllStringSubmatch(value, -1) {
			if match[1] == name {
				return true
			}
		}
		return false
	}
	for _, env := range c.Env {
		if references(env.Value) {
			return true
		}
	}
	for _, args := range [][]string{c.Command, c.Args} {
		for _, arg := range args {
			if references(arg) {
				return true
			}
			for _, match := range shellEnvReference.FindAllStringSubmatch(arg, -1) {
				if strings.Trim(match[1], "{}") == name {
					return true
				}
			}
		}
	}
	return false
}

// An explicit env entry overrides envFrom. Without reading its sources,
// Beacon can only merge a startup variable already declared in env.
func inheritedBeaconStartup(c *corev1.Container, lang language) string {
	if len(c.EnvFrom) == 0 {
		return ""
	}
	var key string
	switch lang {
	case java:
		key = javaToolOptionsKey
	case nodejs:
		key = otelNodeJSOptionsKey
	case python:
		key = otelPythonPathKey
	}
	if envIndex(c.Env, key) >= 0 {
		return ""
	}
	for _, source := range c.EnvFrom {
		if len(source.Prefix) < len(key) && strings.HasPrefix(key, source.Prefix) {
			return key + " may be supplied by envFrom"
		}
	}
	return ""
}
