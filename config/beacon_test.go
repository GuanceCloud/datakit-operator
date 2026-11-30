// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Guance Cloud (https://www.guance.com/).
// Copyright 2021-present Guance, Inc.

package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
)

func TestBeaconConfiguration(t *testing.T) {
	var cfg Configuration
	raw := `{"admission_inject_v2":{"beacons":[null,{
		"name":"beacon-java", "language":"java",
		"namespace_selectors":["production"], "label_selectors":["app=checkout"],
		"check_annotation":true, "image":"beacon:1.3.4", "image_pull_policy":"IfNotPresent",
		"envs":{
			"POD_NAME":"{fieldRef:metadata.name}",
			"POD_NAMESPACE":"{fieldRef:metadata.namespace}",
			"NODE_NAME":"{fieldRef:spec.nodeName}",
			"OTEL_RESOURCE_ATTRIBUTES":"pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE),host=$(NODE_NAME)"
		}
	}]}, "admission_inject":{"ddtrace":{"images":{"java":"legacy:1"}}}}`
	if !assert.NoError(t, parseConfig(raw, &cfg)) || !assert.Len(t, cfg.AdmissionInject.Beacons, 2) {
		return
	}
	rule := cfg.AdmissionInject.Beacons[1]
	assert.Equal(t, "java", rule.Language)
	assert.True(t, rule.CheckAnnotation)
	assert.Equal(t, "beacon:1.3.4", rule.Image)
	assert.Equal(t, corev1.PullIfNotPresent, rule.ImagePullPolicy.Value())
	assert.Equal(t, "100m", rule.Resources.Requests.CPU)
	assert.Equal(t, Envs{
		{Key: "POD_NAME", Value: "{fieldRef:metadata.name}"},
		{Key: "POD_NAMESPACE", Value: "{fieldRef:metadata.namespace}"},
		{Key: "NODE_NAME", Value: "{fieldRef:spec.nodeName}"},
		{Key: "OTEL_RESOURCE_ATTRIBUTES", Value: "pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE),host=$(NODE_NAME)"},
	}, rule.Envs)
	matched, rules := cfg.AdmissionInject.Beacons.MatchesAll("production", map[string]string{"app": "checkout"})
	assert.True(t, matched)
	assert.Equal(t, []*BeaconRule{rule}, rules)
	matched, _ = cfg.AdmissionInject.Beacons.MatchesAll("default", map[string]string{"app": "checkout"})
	assert.False(t, matched)
	matched, _ = cfg.AdmissionInject.Beacons.MatchesAll("production", map[string]string{"app": "other"})
	assert.False(t, matched)
}

func TestBeaconInvalidSelectorsDoNotBroadenInjection(t *testing.T) {
	for _, selectors := range []string{``, `"namespace_selectors":["["],`, `"label_selectors":["app in ("],`} {
		var cfg Configuration
		if !assert.NoError(t, parseConfig(`{"admission_inject_v2":{"beacons":[{`+selectors+`"language":"java","image":"beacon:1"}]}}`, &cfg)) {
			continue
		}
		matched, _ := cfg.AdmissionInject.Beacons.MatchesAll("default", map[string]string{"app": "checkout"})
		assert.False(t, matched)
	}
}
