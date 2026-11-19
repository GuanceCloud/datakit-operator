// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Guance Cloud (https://www.guance.com/).
// Copyright 2021-present Guance, Inc.

package injector

import (
	"fmt"
	"path"
	"strings"

	"gitlab.jiagouyun.com/cloudcare-tools/datakit-operator/pkg/manager"
	corev1 "k8s.io/api/core/v1"
)

const beaconPythonMountPath = "/beacon-auto-instrumentation-python"
const beaconPythonBootstrap = beaconPythonMountPath + "/opentelemetry/instrumentation/auto_instrumentation"

var beaconPythonLibrary = beaconLibrary{
	mountPath:   beaconPythonMountPath,
	copyCommand: []string{"cp", "-R", "--no-preserve=mode", "/opt/beacon-python/lib/python3.13/site-packages/.", beaconPythonMountPath + "/"},
	injectEnv: func(c *corev1.Container) error {
		if forwardsLibraryEnv(c, otelPythonPathKey) {
			return fmt.Errorf("%s is forwarded to another environment variable or command", otelPythonPathKey)
		}
		for _, name := range []string{"OTEL_PYTHON_DISTRO", "OTEL_PYTHON_CONFIGURATOR"} {
			for _, env := range c.Env {
				if env.Name == name && (env.ValueFrom != nil || env.Value != "beacon") {
					return fmt.Errorf("incompatible %s", name)
				}
			}
			c.Env = manager.AddOrUpdateEnvVar(c.Env, corev1.EnvVar{Name: name, Value: "beacon"}, manager.KeepExistingEnvVar)
		}
		return injectLibraryEnvToContainer(c, otelPythonPathKey, func(existing string) string {
			if existing == "" {
				return beaconPythonBootstrap + ":" + beaconPythonMountPath
			}
			return beaconPythonBootstrap + ":" + existing + ":" + beaconPythonMountPath
		})
	},
}

func hasPythonBootstrapPath(value string) bool {
	for _, dir := range strings.Split(value, ":") {
		if strings.HasSuffix(path.Clean(dir), "/opentelemetry/instrumentation/auto_instrumentation") {
			return true
		}
	}
	return false
}
