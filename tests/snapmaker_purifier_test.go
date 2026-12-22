package test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/scross01/prometheus-klipper-exporter/collector"
)

type collectedMetric struct {
	desc   string
	metric *dto.Metric
}

// collectSnapmakerPurifierMetrics runs the snapmaker_purifier module against a test
// server returning response, and returns the collected metrics keyed by fqName.
func collectSnapmakerPurifierMetrics(t *testing.T, response []byte) map[string]collectedMetric {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write(response)
	}))
	defer server.Close()

	c := collector.New(context.Background(), server.URL[7:], []string{"snapmaker_purifier"}, "")

	ch := make(chan prometheus.Metric, 100)
	go func() {
		c.Collect(ch)
		close(ch)
	}()

	metrics := make(map[string]collectedMetric)
	for metric := range ch {
		var m dto.Metric
		if err := metric.Write(&m); err != nil {
			t.Fatalf("Failed to write metric: %v", err)
		}
		// fqName is the first quoted value in the Desc string
		desc := metric.Desc().String()
		start := len("Desc{fqName: \"")
		end := start
		for end < len(desc) && desc[end] != '"' {
			end++
		}
		metrics[desc[start:end]] = collectedMetric{desc: desc, metric: &m}
	}
	return metrics
}

// Test Purifier (Snapmaker U1 top cover) metric collection
func TestSnapmakerPurifierMetrics(t *testing.T) {
	responseData, err := os.ReadFile("snapmaker_purifier_response.json")
	if err != nil {
		t.Fatalf("Failed to read test response: %v", err)
	}

	metrics := collectSnapmakerPurifierMetrics(t, responseData)

	if len(metrics) == 0 {
		t.Fatal("No metrics were collected")
	}

	// Full descriptors (name, help text and labels)
	expectedDescs := []string{
		"Desc{fqName: \"klipper_snapmaker_purifier_power_detected\", help: \"Purifier (top cover) power detected (0/1)\", constLabels: {}, variableLabels: {}}",
		"Desc{fqName: \"klipper_snapmaker_purifier_power_detect_voltage\", help: \"Purifier power detect pin voltage (presence signal, not power draw)\", constLabels: {}, variableLabels: {}}",
		"Desc{fqName: \"klipper_snapmaker_purifier_mode\", help: \"Purifier mode (0=idle, 1=cool_chamber, 2=preheat_chamber, 3=hot_chamber)\", constLabels: {}, variableLabels: {}}",
		"Desc{fqName: \"klipper_snapmaker_purifier_mode_info\", help: \"Purifier mode name (always 1)\", constLabels: {}, variableLabels: {mode}}",
		"Desc{fqName: \"klipper_snapmaker_purifier_desired_chamber_temperature_celsius\", help: \"Purifier desired chamber temperature in celsius\", constLabels: {}, variableLabels: {}}",
		"Desc{fqName: \"klipper_snapmaker_purifier_critical_chamber_temperature_celsius\", help: \"Purifier critical chamber temperature in celsius\", constLabels: {}, variableLabels: {}}",
		"Desc{fqName: \"klipper_snapmaker_purifier_inner_fan_work_time_seconds\", help: \"Purifier inner (filter) fan accumulated run time in seconds, used for filter life\", constLabels: {}, variableLabels: {}}",
		"Desc{fqName: \"klipper_snapmaker_purifier_inner_fan_rpm\", help: \"Purifier inner (filter) fan RPM\", constLabels: {}, variableLabels: {}}",
		"Desc{fqName: \"klipper_snapmaker_purifier_inner_fan_speed\", help: \"Purifier inner (filter) fan speed (0-1)\", constLabels: {}, variableLabels: {}}",
		"Desc{fqName: \"klipper_snapmaker_purifier_exhaust_fan_speed\", help: \"Purifier exhaust fan speed (0-1)\", constLabels: {}, variableLabels: {}}",
	}
	for _, want := range expectedDescs {
		found := false
		for _, m := range metrics {
			if m.desc == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Expected metric %s not found", want)
		}
	}

	// Values
	expected := map[string]float64{
		"klipper_snapmaker_purifier_power_detected":                       1,
		"klipper_snapmaker_purifier_power_detect_voltage":                 2.6,
		"klipper_snapmaker_purifier_mode":                                 0,
		"klipper_snapmaker_purifier_mode_info":                            1,
		"klipper_snapmaker_purifier_desired_chamber_temperature_celsius":  0,
		"klipper_snapmaker_purifier_critical_chamber_temperature_celsius": 0,
		"klipper_snapmaker_purifier_inner_fan_work_time_seconds":          62073.1,
		"klipper_snapmaker_purifier_inner_fan_rpm":                        0,
		"klipper_snapmaker_purifier_inner_fan_speed":                      0,
		"klipper_snapmaker_purifier_exhaust_fan_speed":                    0,
	}

	for name, value := range expected {
		m, ok := metrics[name]
		if !ok {
			t.Errorf("Expected metric %s not found", name)
			continue
		}
		if got := m.metric.GetGauge().GetValue(); got != value {
			t.Errorf("Metric %s = %v, want %v", name, got, value)
		}
	}

	if m, ok := metrics["klipper_snapmaker_purifier_mode_info"]; ok {
		labels := m.metric.GetLabel()
		if len(labels) != 1 || labels[0].GetName() != "mode" || labels[0].GetValue() != "idle" {
			t.Errorf("klipper_snapmaker_purifier_mode_info labels = %v, want mode=\"idle\"", labels)
		}
	}
}

// Printers without a purifier object return an empty object: nothing should be emitted
func TestSnapmakerPurifierMetricsAbsent(t *testing.T) {
	response := []byte(`{"result": {"eventtime": 1.0, "status": {"purifier": {}}}}`)

	metrics := collectSnapmakerPurifierMetrics(t, response)

	if len(metrics) != 0 {
		t.Errorf("Expected no metrics for printer without purifier, got %d", len(metrics))
	}
}
