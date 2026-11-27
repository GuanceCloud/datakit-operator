// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Guance Cloud (https://www.guance.com/).
// Copyright 2021-present Guance, Inc.

package logging

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"gitlab.jiagouyun.com/cloudcare-tools/datakit-operator/apis/logging/config"
	loggingv1alpha1 "gitlab.jiagouyun.com/cloudcare-tools/datakit-operator/pkg/kubernetes/pkg/apis/datakits/v1alpha1"
	"gitlab.jiagouyun.com/cloudcare-tools/datakit-operator/pkg/kubernetes/pkg/client/clientset/versioned/scheme"
)

func TestHandleConfigsPreservesOutputCategories(t *testing.T) {
	const rules = `[
		{"type":"file","source":"legacy"},
		{"type":"file","source":"empty","output_categories":[]},
		{"type":"file","source":"audit","output_categories":["security_logging","logging"]}
	]`
	var loggingConfig loggingv1alpha1.ClusterLoggingConfig
	if _, _, err := scheme.Codecs.UniversalDeserializer().Decode([]byte(`{
		"apiVersion":"logging.datakits.io/v1alpha1",
		"kind":"ClusterLoggingConfig",
		"metadata":{"name":"output-categories"},
		"spec":{"selector":{"namespaceRegex":"^output-categories$"},"configs":`+rules+`}
	}`), nil, &loggingConfig); err != nil {
		t.Fatal(err)
	}
	config.AddOrUpdateConfig(loggingConfig.Name, &loggingConfig)
	t.Cleanup(func() { config.RemoveConfig(loggingConfig.Name) })

	router := gin.New()
	router.GET("/v1/logging/configs", HandleConfigs)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/v1/logging/configs?namespace=output-categories&pod_name=pod", nil)
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}
	var response Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	assert.JSONEq(t, rules, response.Configs)
}
