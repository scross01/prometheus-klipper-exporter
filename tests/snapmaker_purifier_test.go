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

func collectSnapmakerPurifierMetrics(t *testing.T, response []byte) map[string]*dto.Metric {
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

	metrics := make(map[string]*dto.Metric)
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
		metrics[desc[start:end]] = &m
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
		if got := m.GetGauge().GetValue(); got != value {
			t.Errorf("Metric %s = %v, want %v", name, got, value)
		}
	}

	if m, ok := metrics["klipper_snapmaker_purifier_mode_info"]; ok {
		labels := m.GetLabel()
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
