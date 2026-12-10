package test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/scross01/prometheus-klipper-exporter/collector"
)

// TestEnvironmentSensorsMetrics tests fetching and collecting environment sensor
// metrics using env_sensors.json as mock Moonraker response data.
func TestEnvironmentSensorsMetrics(t *testing.T) {
	responseData, err := os.ReadFile("env_sensors.json")
	if err != nil {
		t.Fatalf("Failed to read env_sensors.json: %v", err)
	}

	objectsList := map[string]any{
		"result": map[string]any{
			"objects": []string{
				"bme280 unit0_Env0",
				"bme280 unit0_Env1",
				"bme280 unit0_Env2",
				"bme280 unit0_Env3",
				"aht10 unit0_Env4",
			},
		},
	}
	objectsListData, err := json.Marshal(objectsList)
	if err != nil {
		t.Fatalf("Failed to marshal objects list: %v", err)
	}

	var queryRawURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		switch r.URL.Path {
		case "/printer/objects/list":
			w.Write(objectsListData)
		case "/printer/objects/query":
			queryRawURL = r.URL.RawQuery
			w.Write(responseData)
		default:
			t.Errorf("Unexpected request path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	c := collector.New(context.Background(), strings.TrimPrefix(server.URL, "http://"), []string{"printer_objects"}, "")

	ch := make(chan prometheus.Metric, 100)
	go func() {
		c.Collect(ch)
		close(ch)
	}()

	var metrics []prometheus.Metric
	for metric := range ch {
		metrics = append(metrics, metric)
	}

	if len(metrics) == 0 {
		t.Fatal("No metrics were collected")
	}

	expectedQueryParams := []string{
		"bme280%20unit0_Env0",
		"bme280%20unit0_Env1",
		"bme280%20unit0_Env2",
		"bme280%20unit0_Env3",
		"aht10%20unit0_Env4",
	}
	for _, param := range expectedQueryParams {
		if !strings.Contains(queryRawURL, param) {
			t.Errorf("Expected query URL %q to contain %q", queryRawURL, param)
		}
	}

	const expectedDesc = `Desc{fqName: "klipper_environment_sensor_humidity", help: "The humidity of the environment sensor", constLabels: {}, variableLabels: {sensor,sensor_type}}`

	type sensorExpectation struct {
		sensorType string
		humidity   float64
	}
	expectedSensors := map[string]sensorExpectation{
		"unit0_Env0": {sensorType: "bme280", humidity: 11.062068651670137},
		"unit0_Env1": {sensorType: "bme280", humidity: 7.32511670198664},
		"unit0_Env2": {sensorType: "bme280", humidity: 6.09199137870916},
		"unit0_Env3": {sensorType: "bme280", humidity: 7.6016154364229775},
		"unit0_Env4": {sensorType: "aht10", humidity: 10.062435054508947},
	}

	seen := make(map[string]bool)
	for _, metric := range metrics {
		if metric.Desc().String() != expectedDesc {
			continue
		}

		var m dto.Metric
		if err := metric.Write(&m); err != nil {
			t.Fatalf("Failed to write metric: %v", err)
		}

		var sensorName, sensorType string
		for _, label := range m.GetLabel() {
			switch label.GetName() {
			case "sensor":
				sensorName = label.GetValue()
			case "sensor_type":
				sensorType = label.GetValue()
			}
		}

		exp, ok := expectedSensors[sensorName]
		if !ok {
			t.Errorf("Unexpected environment sensor label %q", sensorName)
			continue
		}
		seen[sensorName] = true

		if sensorType != exp.sensorType {
			t.Errorf("Sensor %s: got sensor_type %q, want %q", sensorName, sensorType, exp.sensorType)
		}
		if got := m.GetGauge().GetValue(); got != exp.humidity {
			t.Errorf("Sensor %s: got humidity %v, want %v", sensorName, got, exp.humidity)
		}
	}

	if len(seen) != len(expectedSensors) {
		t.Errorf("Expected %d klipper_environment_sensor_humidity metrics, got %d", len(expectedSensors), len(seen))
	}
}

// TestEnvironmentSensorsAllSupportedTypes verifies discovery and metric collection
// for all supported environment sensor types and ensures invalid prefixes are ignored.
func TestEnvironmentSensorsAllSupportedTypes(t *testing.T) {
	sensorTypes := []string{"aht10", "bme280", "htu21d", "sht3x"}

	objects := make([]string, 0, len(sensorTypes)+1)
	status := make(map[string]any, len(sensorTypes)+1)
	expected := make(map[string]string, len(sensorTypes))

	for i, st := range sensorTypes {
		name := "env_" + st
		objKey := st + " " + name
		objects = append(objects, objKey)
		status[objKey] = map[string]any{"humidity": float64(40 + i)}
		expected[name] = st
	}
	// Missing space after prefix should not be matched as an environment sensor.
	objects = append(objects, "bme280_invalid")
	status["bme280_invalid"] = map[string]any{"humidity": 99.0}

	objectsListData, err := json.Marshal(map[string]any{
		"result": map[string]any{"objects": objects},
	})
	if err != nil {
		t.Fatalf("Failed to marshal objects list: %v", err)
	}
	queryRespData, err := json.Marshal(map[string]any{
		"result": map[string]any{"status": status},
	})
	if err != nil {
		t.Fatalf("Failed to marshal query response: %v", err)
	}

	var queryRawURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		switch r.URL.Path {
		case "/printer/objects/list":
			w.Write(objectsListData)
		case "/printer/objects/query":
			queryRawURL = r.URL.RawQuery
			w.Write(queryRespData)
		default:
			t.Errorf("Unexpected request path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	c := collector.New(context.Background(), strings.TrimPrefix(server.URL, "http://"), []string{"printer_objects"}, "")

	ch := make(chan prometheus.Metric, 100)
	go func() {
		c.Collect(ch)
		close(ch)
	}()

	const expectedDesc = `Desc{fqName: "klipper_environment_sensor_humidity", help: "The humidity of the environment sensor", constLabels: {}, variableLabels: {sensor,sensor_type}}`
	seen := make(map[string]string)
	for metric := range ch {
		if metric.Desc().String() != expectedDesc {
			continue
		}
		var m dto.Metric
		if err := metric.Write(&m); err != nil {
			t.Fatalf("Failed to write metric: %v", err)
		}
		var sensorName, sensorType string
		for _, label := range m.GetLabel() {
			switch label.GetName() {
			case "sensor":
				sensorName = label.GetValue()
			case "sensor_type":
				sensorType = label.GetValue()
			}
		}
		seen[sensorName] = sensorType
	}

	if strings.Contains(queryRawURL, "bme280_invalid") {
		t.Errorf("Unexpected bme280_invalid in query URL: %s", queryRawURL)
	}
	if len(seen) != len(expected) {
		t.Fatalf("Expected %d sensors, got %d (%v)", len(expected), len(seen), seen)
	}
	for name, wantType := range expected {
		if gotType, ok := seen[name]; !ok || gotType != wantType {
			t.Errorf("Sensor %s: got type %q (present=%v), want %q", name, gotType, ok, wantType)
		}
	}
}

// TestEnvironmentSensorsSkipNonHumidity verifies that environment sensors without a
// humidity reading (e.g. BMP180/BMP388 configured under `bme280`) do not emit a
// fabricated zero humidity metric.
func TestEnvironmentSensorsSkipNonHumidity(t *testing.T) {
	objectsListData, err := json.Marshal(map[string]any{
		"result": map[string]any{"objects": []string{"bme280 bmp388"}},
	})
	if err != nil {
		t.Fatalf("Failed to marshal objects list: %v", err)
	}
	queryRespData, err := json.Marshal(map[string]any{
		"result": map[string]any{"status": map[string]any{
			"bme280 bmp388": map[string]any{"temperature": 30.0, "pressure": 1010.0},
		}},
	})
	if err != nil {
		t.Fatalf("Failed to marshal query response: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		switch r.URL.Path {
		case "/printer/objects/list":
			w.Write(objectsListData)
		case "/printer/objects/query":
			w.Write(queryRespData)
		default:
			t.Errorf("Unexpected request path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	c := collector.New(context.Background(), strings.TrimPrefix(server.URL, "http://"), []string{"printer_objects"}, "")
	ch := make(chan prometheus.Metric, 100)
	go func() {
		c.Collect(ch)
		close(ch)
	}()

	const expectedDesc = `Desc{fqName: "klipper_environment_sensor_humidity", help: "The humidity of the environment sensor", constLabels: {}, variableLabels: {sensor,sensor_type}}`
	for metric := range ch {
		if metric.Desc().String() == expectedDesc {
			t.Fatal("Expected no klipper_environment_sensor_humidity metric for pressure-only sensor")
		}
	}
}
