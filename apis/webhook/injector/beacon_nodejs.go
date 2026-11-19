// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Guance Cloud (https://www.guance.com/).
// Copyright 2021-present Guance, Inc.

package injector

import (
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
)

const beaconNodeJSMountPath = "/beacon-auto-instrumentation-nodejs"
const beaconNodeJSRegister = beaconNodeJSMountPath + "/node_modules/@beacon-observability/nodejs/register.mjs"

var beaconNodeJSLibrary = beaconLibrary{
	mountPath:   beaconNodeJSMountPath,
	copyCommand: []string{"cp", "-R", "--no-preserve=mode", "/opt/beacon-nodejs/node_modules", beaconNodeJSMountPath + "/"},
	injectEnv: func(c *corev1.Container) error {
		if forwardsLibraryEnv(c, otelNodeJSOptionsKey) {
			return fmt.Errorf("%s is forwarded to another environment variable or command", otelNodeJSOptionsKey)
		}
		return injectLibraryEnvToContainer(c, otelNodeJSOptionsKey, func(options string) string {
			if strings.TrimSpace(options) == "" {
				return "--import=" + beaconNodeJSRegister
			}
			return options + " --import=" + beaconNodeJSRegister
		})
	},
}
