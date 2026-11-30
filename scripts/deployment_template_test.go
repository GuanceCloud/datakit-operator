// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Guance Cloud (https://www.guance.com/).
// Copyright 2021-present Guance, Inc.

package scripts

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	"sigs.k8s.io/yaml"

	"gitlab.jiagouyun.com/cloudcare-tools/datakit-operator/config"
)

func TestDeploymentTemplatesUseTracingDefaults(t *testing.T) {
	paths := []string{
		"../templates/charts-values.template.yaml",
		"../templates/datakit-operator.template.yaml",
	}

	configs := make([]string, 0, len(paths))
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			cfg, rawConfig := readTemplateConfiguration(t, path)
			configs = append(configs, rawConfig)

			if len(cfg.AdmissionInject.Beacons) != 1 {
				t.Fatalf("default beacons must contain only Java, got %d rules", len(cfg.AdmissionInject.Beacons))
			}
			java := cfg.AdmissionInject.Beacons[0]
			if java.Language != "java" {
				t.Fatalf("default Beacon language = %q, want java", java.Language)
			}
			if len(cfg.AdmissionInject.DDTraces) != 0 {
				t.Fatalf("default ddtraces must be empty, got %d rules", len(cfg.AdmissionInject.DDTraces))
			}
			if len(cfg.AdmissionInject.OTels) != 0 {
				t.Fatalf("default otels must be empty, got %d rules", len(cfg.AdmissionInject.OTels))
			}
			if strings.Index(rawConfig, `"beacons"`) > strings.Index(rawConfig, `"otels"`) || strings.Index(rawConfig, `"otels"`) > strings.Index(rawConfig, `"ddtraces"`) {
				t.Fatal("tracing configuration must recommend Beacon, OTel, then DDTrace")
			}
			documentedImage := readExportImage(t, "../export/config.env", "BeaconJavaImage")
			taggedImage, digest, _ := strings.Cut(java.Image, "@")
			if taggedImage != documentedImage || !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(digest) {
				t.Fatalf("default Beacon image %q must pin %q by SHA-256 digest", java.Image, documentedImage)
			}
			if err := cfg.Setup(); err != nil {
				t.Fatal(err)
			}
			if java.ImagePullPolicy.Value() != "IfNotPresent" {
				t.Fatalf("default Beacon image pull policy = %q, want IfNotPresent", java.ImagePullPolicy.Value())
			}
			if !java.CheckAnnotation || len(java.Labels) != 0 {
				t.Fatal("the default Java Beacon rule must require an annotation and accept Pods without labels")
			}

			checkKubernetesTraceTags(t, java.Envs)
			envs := map[string]string{}
			for _, env := range java.Envs {
				envs[env.Key] = env.Value
			}
			for key, want := range map[string]string{
				"OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf",
				"OTEL_EXPORTER_OTLP_ENDPOINT": "http://datakit-service.datakit.svc.cluster.local:9529/otel",
				"OTEL_TRACES_EXPORTER":        "otlp", "OTEL_METRICS_EXPORTER": "none", "OTEL_LOGS_EXPORTER": "none",
				"OTEL_PROFILING_ENABLED": "false", "BEACON_SECURITY_ENABLED": "false",
			} {
				if envs[key] != want {
					t.Errorf("default %s = %q, want %q", key, envs[key], want)
				}
			}
		})
	}

	if len(configs) == len(paths) && configs[0] != configs[1] {
		t.Fatal("Helm values and single-manifest templates must contain identical default JSON configuration")
	}
}

func TestDefaultSidecarRulesMatchOnlyDefaultNamespace(t *testing.T) {
	for _, path := range []string{"../templates/charts-values.template.yaml", "../templates/datakit-operator.template.yaml"} {
		t.Run(path, func(t *testing.T) {
			cfg, _ := readTemplateConfiguration(t, path)
			if err := cfg.Setup(); err != nil {
				t.Fatal(err)
			}
			for _, namespace := range []string{"default", "nondefault", "default-test"} {
				want := namespace == "default"
				logfwd, _ := cfg.AdmissionInject.Logfwds.Matches(namespace, nil)
				flameshot, _ := cfg.AdmissionInject.Flameshots.Matches(namespace, nil)
				if logfwd != want || flameshot != want {
					t.Errorf("namespace %q: logfwd=%t flameshot=%t, want both %t", namespace, logfwd, flameshot, want)
				}
			}
		})
	}
}

func TestInjectionSampleMatchesRecommendedDefaults(t *testing.T) {
	data, err := os.ReadFile("../samples/injection-config.json")
	if err != nil {
		t.Fatal(err)
	}
	var sample config.Configuration
	if err := json.Unmarshal(data, &sample); err != nil {
		t.Fatal(err)
	}
	defaults, _ := readTemplateConfiguration(t, "../templates/charts-values.template.yaml")
	sampleRules, err := json.Marshal(sample.AdmissionInject.Beacons)
	if err != nil {
		t.Fatal(err)
	}
	defaultRules, err := json.Marshal(defaults.AdmissionInject.Beacons)
	if err != nil {
		t.Fatal(err)
	}
	if string(sampleRules) != string(defaultRules) || len(sample.AdmissionInject.OTels) != 0 || len(sample.AdmissionInject.DDTraces) != 0 {
		t.Fatal("sample must use the default Beacon rule and leave OTel/DDTrace empty")
	}
}

func TestBeaconDeploymentSamples(t *testing.T) {
	for _, language := range []string{"java", "nodejs", "python"} {
		t.Run(language, func(t *testing.T) {
			data, err := os.ReadFile("../samples/beacon-" + language + ".yaml")
			if err != nil {
				t.Fatal(err)
			}
			var deployment appsv1.Deployment
			if err := yaml.UnmarshalStrict(data, &deployment); err != nil {
				t.Fatal(err)
			}

			podLabels := deployment.Spec.Template.Labels
			if len(podLabels) != 1 || podLabels["app"] == "" || len(deployment.Spec.Template.Annotations) != 0 {
				t.Fatal("the workload example must use only its existing app label")
			}
			if deployment.Spec.Selector == nil || deployment.Spec.Selector.MatchLabels["app"] != podLabels["app"] {
				t.Fatal("the Deployment must select Pods by their app label")
			}

			data, err = os.ReadFile("../samples/beacon-" + language + ".json")
			if err != nil {
				t.Fatal(err)
			}
			var sample config.Configuration
			if err := json.Unmarshal(data, &sample); err != nil {
				t.Fatal(err)
			}
			if err := sample.Setup(); err != nil {
				t.Fatal(err)
			}
			matched, found := sample.AdmissionInject.Beacons.MatchesAll(deployment.Namespace, podLabels)
			if !matched || len(found) != 1 || found[0].Language != language || found[0].CheckAnnotation {
				t.Fatalf("example must select only the %s Beacon rule", language)
			}
			checkKubernetesTraceTags(t, found[0].Envs)
		})
	}
}

func checkKubernetesTraceTags(t *testing.T, envs config.Envs) {
	t.Helper()
	preceding := map[string]string{}
	for _, env := range envs {
		if env.Key == "OTEL_RESOURCE_ATTRIBUTES" {
			const want = "pod_name=$(POD_NAME),pod_namespace=$(POD_NAMESPACE),host=$(NODE_NAME)"
			if env.Value != want {
				t.Errorf("OTEL_RESOURCE_ATTRIBUTES = %q, want %q", env.Value, want)
			}
			for name, field := range map[string]string{
				"POD_NAME":      "{fieldRef:metadata.name}",
				"POD_NAMESPACE": "{fieldRef:metadata.namespace}",
				"NODE_NAME":     "{fieldRef:spec.nodeName}",
			} {
				if preceding[name] != field {
					t.Errorf("expected %s=%s before OTEL_RESOURCE_ATTRIBUTES", name, field)
				}
			}
			return
		}
		preceding[env.Key] = env.Value
	}
	t.Error("missing OTEL_RESOURCE_ATTRIBUTES")
}

func TestFlameshotDocumentationImageMatchesDeploymentDefaults(t *testing.T) {
	wantTag := readExportImageTag(t, "../export/config.env", "FlameshotImage")
	for _, path := range []string{
		"../templates/charts-values.template.yaml",
		"../templates/datakit-operator.template.yaml",
	} {
		t.Run(path, func(t *testing.T) {
			cfg, _ := readTemplateConfiguration(t, path)
			if len(cfg.AdmissionInject.Flameshots) != 1 {
				t.Fatalf("default flameshots must contain one rule, got %d", len(cfg.AdmissionInject.Flameshots))
			}
			if got := imageTag(t, cfg.AdmissionInject.Flameshots[0].Image); got != wantTag {
				t.Fatalf("default Flameshot image tag = %q, documentation uses %q", got, wantTag)
			}
		})
	}
}

func readExportImageTag(t *testing.T, path, key string) string {
	t.Helper()
	return imageTag(t, readExportImage(t, path, key))
}

func readExportImage(t *testing.T, path, key string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	prefix := key + "="
	for _, line := range strings.Split(string(data), "\n") {
		if image, found := strings.CutPrefix(line, prefix); found {
			return image
		}
	}
	t.Fatalf("%s does not define %s", path, key)
	return ""
}

func imageTag(t *testing.T, image string) string {
	t.Helper()
	idx := strings.LastIndex(image, ":")
	if idx == -1 || idx < strings.LastIndex(image, "/") {
		t.Fatalf("image %q does not contain a tag", image)
	}
	return image[idx+1:]
}

func readTemplateConfiguration(t *testing.T, path string) (config.Configuration, string) {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	const marker = "  jsonconfig: |-\n"
	_, content, found := strings.Cut(string(data), marker)
	if !found {
		t.Fatalf("%s does not contain jsonconfig", path)
	}

	var lines []string
	for _, line := range strings.Split(content, "\n") {
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "    ") {
			break
		}
		lines = append(lines, strings.TrimPrefix(line, "    "))
	}

	rawConfig := strings.Join(lines, "\n")
	var cfg config.Configuration
	if err := json.Unmarshal([]byte(rawConfig), &cfg); err != nil {
		t.Fatalf("parse %s jsonconfig: %v", path, err)
	}
	return cfg, rawConfig
}
