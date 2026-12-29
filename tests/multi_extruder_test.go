package test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/scross01/prometheus-klipper-exporter/collector"
)

// collectPrinterObjects runs the printer_objects module against a mock Moonraker
// serving the given object list and query status. It returns the collected
// metrics grouped by metric name, and the raw query string sent to Moonraker.
func collectPrinterObjects(t *testing.T, objects []string, status map[string]any) (map[string][]*dto.Metric, string) {
	t.Helper()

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
	ch := make(chan prometheus.Metric, 200)
	go func() {
		c.Collect(ch)
		close(ch)
	}()

	metrics := make(map[string][]*dto.Metric)
	for metric := range ch {
		desc := metric.Desc().String()
		start := strings.Index(desc, `fqName: "`) + len(`fqName: "`)
		name := desc[start : start+strings.Index(desc[start:], `"`)]
		m := &dto.Metric{}
		if err := metric.Write(m); err != nil {
			t.Fatalf("Failed to write metric: %v", err)
		}
		metrics[name] = append(metrics[name], m)
	}
	return metrics, queryRawURL
}

// labelValues maps the value of the given label to the gauge value for each metric.
func labelValues(metrics []*dto.Metric, label string) map[string]float64 {
	out := make(map[string]float64)
	for _, m := range metrics {
		for _, l := range m.GetLabel() {
			if l.GetName() == label {
				out[l.GetValue()] = m.GetGauge().GetValue()
			}
		}
	}
	return out
}

func extruderStatus(temp, target, power float64) map[string]any {
	return map[string]any{
		"temperature":      temp,
		"target":           target,
		"power":            power,
		"pressure_advance": 0.02,
		"smooth_time":      0.04,
	}
}

// TestMultiExtruderMetrics verifies that additional extruders (extruder1..N) are
// discovered, queried and exported with an `extruder` label, that the legacy
// unlabeled klipper_extruder_* metrics still report the primary extruder, and that
// the active toolhead extruder is exported.
func TestMultiExtruderMetrics(t *testing.T) {
	objects := []string{
		"toolhead",
		"extruder",
		"extruder1",
		"extruder2",
		"extruder3",
		"extruder0", "extruder01", "extruder_stepper belted",
		"tmc2209 extruder1",
	}
	status := map[string]any{
		"extruder0":               extruderStatus(1, 0, 0),
		"extruder01":              extruderStatus(1, 0, 0),
		"extruder_stepper belted": extruderStatus(1, 0, 0),
		"tmc2209 extruder1":       map[string]any{},
		"toolhead":                map[string]any{"extruder": "extruder3"},
		"extruder":                extruderStatus(26, 0, 0),
		"extruder1":               extruderStatus(27, 0, 0),
		"extruder2":               extruderStatus(29, 0, 0),
		"extruder3":               extruderStatus(220, 220, 0.43),
	}

	metrics, query := collectPrinterObjects(t, objects, status)

	for _, param := range []string{"&extruder&", "&extruder1", "&extruder2", "&extruder3", ",extruder&"} {
		if !strings.Contains(query, param) {
			t.Errorf("Expected query %q to contain %q", query, param)
		}
	}
	if strings.Contains(query, "extruder_stepper") || strings.Contains(query, "&extruder0") {
		t.Errorf("Unexpected extruder name in query %q", query)
	}

	wantTemps := map[string]float64{"extruder": 26, "extruder1": 27, "extruder2": 29, "extruder3": 220}
	gotTemps := labelValues(metrics["klipper_extruders_temperature"], "extruder")
	if len(gotTemps) != len(wantTemps) {
		t.Errorf("klipper_extruders_temperature: got %v, want %v", gotTemps, wantTemps)
	}
	for name, want := range wantTemps {
		if got, ok := gotTemps[name]; !ok || got != want {
			t.Errorf("klipper_extruders_temperature{extruder=%q} = %v (present=%v), want %v", name, got, ok, want)
		}
	}
	if got := labelValues(metrics["klipper_extruders_target"], "extruder")["extruder3"]; got != 220 {
		t.Errorf("klipper_extruders_target{extruder=\"extruder3\"} = %v, want 220", got)
	}
	if got := labelValues(metrics["klipper_extruders_power"], "extruder")["extruder3"]; got != 0.43 {
		t.Errorf("klipper_extruders_power{extruder=\"extruder3\"} = %v, want 0.43", got)
	}
	for name, want := range map[string]float64{"klipper_extruders_pressure_advance": 0.02, "klipper_extruders_smooth_time": 0.04} {
		got := labelValues(metrics[name], "extruder")
		if len(got) != len(wantTemps) {
			t.Errorf("%s: got %v, want %d series", name, got, len(wantTemps))
		}
		for extruder := range wantTemps {
			if v, ok := got[extruder]; !ok || v != want {
				t.Errorf("%s{extruder=%q} = %v (present=%v), want %v", name, extruder, v, ok, want)
			}
		}
	}

	// legacy unlabeled metric still reports the primary extruder only
	legacy := metrics["klipper_extruder_temperature"]
	if len(legacy) != 1 || len(legacy[0].GetLabel()) != 0 || legacy[0].GetGauge().GetValue() != 26 {
		t.Errorf("klipper_extruder_temperature: got %v, want single unlabeled series = 26", legacy)
	}

	active := labelValues(metrics["klipper_toolhead_active_extruder_info"], "extruder")
	if len(active) != 1 || active["extruder3"] != 1 {
		t.Errorf("klipper_toolhead_active_extruder_info: got %v, want {extruder3: 1}", active)
	}
}

// TestSingleExtruderMetrics verifies a single-extruder printer exports the labeled
// family for `extruder` only and adds no extra query parameters.
func TestSingleExtruderMetrics(t *testing.T) {
	objects := []string{"toolhead", "extruder"}
	status := map[string]any{
		"toolhead": map[string]any{"extruder": "extruder"},
		"extruder": extruderStatus(210, 210, 0.5),
	}

	metrics, query := collectPrinterObjects(t, objects, status)

	if strings.Contains(query, "extruder1") {
		t.Errorf("Unexpected extruder1 in query %q", query)
	}
	got := labelValues(metrics["klipper_extruders_temperature"], "extruder")
	if len(got) != 1 || got["extruder"] != 210 {
		t.Errorf("klipper_extruders_temperature: got %v, want {extruder: 210}", got)
	}
	active := labelValues(metrics["klipper_toolhead_active_extruder_info"], "extruder")
	if len(active) != 1 || active["extruder"] != 1 {
		t.Errorf("klipper_toolhead_active_extruder_info: got %v, want {extruder: 1}", active)
	}
}

func TestInvalidExtruderStatus(t *testing.T) {
	for _, invalid := range []string{"extruder", "extruder1"} {
		t.Run(invalid, func(t *testing.T) {
			status := map[string]any{
				"extruder":  extruderStatus(200, 210, 0.5),
				"extruder1": extruderStatus(200, 210, 0.5),
				"extruder2": nil,
			}
			status[invalid] = map[string]any{"temperature": 205, "power": "bad"}
			metrics, _ := collectPrinterObjects(t, []string{"extruder", "extruder1", "extruder2"}, status)
			valid := "extruder"
			if invalid == "extruder" {
				valid = "extruder1"
			}
			for _, field := range []string{"temperature", "target", "power", "pressure_advance", "smooth_time"} {
				got := labelValues(metrics["klipper_extruders_"+field], "extruder")
				if _, ok := got[valid]; !ok || len(got) != 1 {
					t.Errorf("%s: expected only %s, got %v", field, valid, got)
				}
				if legacy := metrics["klipper_extruder_"+field]; (len(legacy) == 1) != (valid == "extruder") {
					t.Errorf("unexpected legacy %s series: %v", field, legacy)
				}
			}
			if len(metrics["klipper_toolhead_active_extruder_info"]) != 0 {
				t.Error("missing toolhead.extruder should omit the active extruder metric")
			}
		})
	}
}

func TestExtruderTemperaturePresence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status map[string]any
		want   bool
	}{
		{"empty", map[string]any{}, false},
		{"missing", map[string]any{"target": 215}, false},
		{"null", map[string]any{"temperature": nil, "target": 215}, false},
		{"zero", extruderStatus(0, 215, 0), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			metrics, _ := collectPrinterObjects(t, []string{"extruder", "extruder1"}, map[string]any{
				"extruder":  tc.status,
				"extruder1": extruderStatus(200, 210, 0.5),
			})
			temps := labelValues(metrics["klipper_extruders_temperature"], "extruder")
			if temp, present := temps["extruder"]; present != tc.want || temp != 0 || temps["extruder1"] != 200 {
				t.Errorf("unexpected temperatures: %v", temps)
			}
			legacy := metrics["klipper_extruder_temperature"]
			if tc.want {
				if len(legacy) != 1 || legacy[0].GetGauge().GetValue() != 0 {
					t.Errorf("expected a legacy zero reading, got %v", legacy)
				}
			} else if len(legacy) != 0 {
				t.Errorf("unexpected legacy reading: %v", legacy)
			}
		})
	}
}

func TestConcurrentExtruderDiscovery(t *testing.T) {
	for i := 1; i <= 16; i++ {
		name := "extruder" + strconv.Itoa(i)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, query := collectPrinterObjects(t, []string{"extruder", name}, map[string]any{})
			params, err := url.ParseQuery(query)
			if err != nil || !params.Has(name) {
				t.Fatalf("expected %s in query %q, err=%v", name, query, err)
			}
		})
	}
}
