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

type filamentFeedSeries struct {
	desc   string
	labels map[string]string
	value  float64
}

// collectSnapmakerFilamentFeed runs the snapmaker_filament_feed module against a mock
// Moonraker serving the given object list and query response. It returns the collected
// series and the raw query string sent to /printer/objects/query.
func collectSnapmakerFilamentFeed(t *testing.T, objects []string, queryResponse []byte) ([]filamentFeedSeries, string) {
	t.Helper()

	objectsListData, err := json.Marshal(map[string]any{
		"result": map[string]any{"objects": objects},
	})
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
			w.Write(queryResponse)
		default:
			t.Errorf("Unexpected request path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	c := collector.New(context.Background(), strings.TrimPrefix(server.URL, "http://"), []string{"snapmaker_filament_feed"}, "")
	ch := make(chan prometheus.Metric, 100)
	go func() {
		c.Collect(ch)
		close(ch)
	}()

	var series []filamentFeedSeries
	for metric := range ch {
		var m dto.Metric
		if err := metric.Write(&m); err != nil {
			t.Fatalf("Failed to write metric: %v", err)
		}
		labels := make(map[string]string)
		for _, l := range m.GetLabel() {
			labels[l.GetName()] = l.GetValue()
		}
		series = append(series, filamentFeedSeries{desc: metric.Desc().String(), labels: labels, value: m.GetGauge().GetValue()})
	}
	return series, queryRawURL
}

// TestSnapmakerFilamentFeedMetrics uses a response captured from a Snapmaker U1 with
// filament loaded in channels 0, 1 and 3 and channel 2 empty.
func TestSnapmakerFilamentFeedMetrics(t *testing.T) {
	responseData, err := os.ReadFile("snapmaker_filament_feed_response.json")
	if err != nil {
		t.Fatalf("Failed to read test response: %v", err)
	}
	objects := []string{
		"filament_detect",
		"filament_motion_sensor e0_filament",
		"filament_feed left",
		"filament_feed right",
		"filament_feeder_other", // no space after the prefix: not a filament_feed object
	}

	series, query := collectSnapmakerFilamentFeed(t, objects, responseData)

	if query != "filament_feed+left&filament_feed+right&print_task_config=filament_vendor,filament_type,filament_sub_type,filament_color_rgba,filament_official" {
		t.Errorf("Unexpected query %q", query)
	}

	expectedDescs := map[string]string{
		"klipper_snapmaker_filament_feed_filament_detected":  `Desc{fqName: "klipper_snapmaker_filament_feed_filament_detected", help: "Filament detected at the feeder channel (0/1)", constLabels: {}, variableLabels: {feed,channel}}`,
		"klipper_snapmaker_filament_feed_module_present":     `Desc{fqName: "klipper_snapmaker_filament_feed_module_present", help: "Feeder module present for the channel (0/1)", constLabels: {}, variableLabels: {feed,channel}}`,
		"klipper_snapmaker_filament_feed_auto_mode_enabled":  `Desc{fqName: "klipper_snapmaker_filament_feed_auto_mode_enabled", help: "Automatic filament loading enabled for the channel (0/1)", constLabels: {}, variableLabels: {feed,channel}}`,
		"klipper_snapmaker_filament_feed_channel_state_info": `Desc{fqName: "klipper_snapmaker_filament_feed_channel_state_info", help: "Feeder channel state (always 1)", constLabels: {}, variableLabels: {feed,channel,state}}`,
		"klipper_snapmaker_filament_feed_channel_error_info": "Desc{fqName: \"klipper_snapmaker_filament_feed_channel_error_info\", help: \"Feeder channel error, `ok` when there is none (always 1)\", constLabels: {}, variableLabels: {feed,channel,error}}",
		"klipper_snapmaker_filament_feed_filament_info":      `Desc{fqName: "klipper_snapmaker_filament_feed_filament_info", help: "Filament configured for the channel, from the spool RFID tag or the printer screen (always 1)", constLabels: {}, variableLabels: {channel,vendor,material,sub_type,color}}`,
		"klipper_snapmaker_filament_feed_filament_official":  `Desc{fqName: "klipper_snapmaker_filament_feed_filament_official", help: "Channel filament identified as an official Snapmaker spool by its RFID tag (0/1)", constLabels: {}, variableLabels: {channel}}`,
	}

	// metric name -> "feed/channel[/extra]" -> value
	got := make(map[string]map[string]float64)
	for _, s := range series {
		var name string
		for n, d := range expectedDescs {
			if s.desc == d {
				name = n
			}
		}
		if name == "" {
			t.Errorf("Unexpected metric %s", s.desc)
			continue
		}
		key := s.labels["feed"] + "/" + s.labels["channel"]
		for _, l := range []string{"state", "error", "vendor", "material", "sub_type", "color"} {
			if v, ok := s.labels[l]; ok {
				key += "/" + v
			}
		}
		if got[name] == nil {
			got[name] = make(map[string]float64)
		}
		got[name][key] = s.value
	}

	want := map[string]map[string]float64{
		"klipper_snapmaker_filament_feed_filament_detected": {"left/0": 1, "left/1": 1, "right/2": 0, "right/3": 1},
		"klipper_snapmaker_filament_feed_module_present":    {"left/0": 1, "left/1": 1, "right/2": 1, "right/3": 1},
		"klipper_snapmaker_filament_feed_auto_mode_enabled": {"left/0": 1, "left/1": 1, "right/2": 1, "right/3": 1},
		"klipper_snapmaker_filament_feed_channel_state_info": {
			"left/0/load_finish": 1, "left/1/load_finish": 1, "right/2/wait_insert": 1, "right/3/load_finish": 1,
		},
		"klipper_snapmaker_filament_feed_channel_error_info": {
			"left/0/ok": 1, "left/1/ok": 1, "right/2/ok": 1, "right/3/ok": 1,
		},
		// print_task_config keeps the configured filament after the spool is removed (channel 2)
		"klipper_snapmaker_filament_feed_filament_info": {
			"/0/Snapmaker/PETG/HF/FFFFFF": 1, "/1/Snapmaker/PETG/HF/8C9099": 1,
			"/2/Generic/PLA//000000": 1, "/3/Snapmaker/PLA/SnapSpeed/6F4C2F": 1,
		},
		"klipper_snapmaker_filament_feed_filament_official": {"/0": 0, "/1": 0, "/2": 0, "/3": 0},
	}
	for name, wantSeries := range want {
		if len(got[name]) != len(wantSeries) {
			t.Errorf("%s: got %v, want %v", name, got[name], wantSeries)
			continue
		}
		for key, v := range wantSeries {
			if g, ok := got[name][key]; !ok || g != v {
				t.Errorf("%s{%s} = %v (present=%v), want %v", name, key, g, ok, v)
			}
		}
	}
}

// TestSnapmakerFilamentFeedAbsent verifies that a printer without filament_feed
// objects emits nothing and sends no object query.
func TestSnapmakerFilamentFeedAbsent(t *testing.T) {
	series, query := collectSnapmakerFilamentFeed(t, []string{"extruder", "filament_switch_sensor runout"}, []byte(`{}`))
	if query != "" {
		t.Errorf("Expected no object query, got %q", query)
	}
	if len(series) != 0 {
		t.Errorf("Expected no metrics, got %d", len(series))
	}
}

// TestSnapmakerFilamentFeedMissingFields verifies that absent fields are skipped
// rather than reported as 0.
func TestSnapmakerFilamentFeedMissingFields(t *testing.T) {
	response := []byte(`{"result": {"status": {"filament_feed left": {"extruder0": {"filament_detected": false}}}}}`)
	series, _ := collectSnapmakerFilamentFeed(t, []string{"filament_feed left"}, response)
	if len(series) != 1 {
		t.Fatalf("Expected 1 metric, got %d: %v", len(series), series)
	}
	s := series[0]
	if !strings.Contains(s.desc, "klipper_snapmaker_filament_feed_filament_detected") || s.labels["feed"] != "left" || s.labels["channel"] != "0" || s.value != 0 {
		t.Errorf("Unexpected metric %+v", s)
	}
}

// TestSnapmakerFilamentFeedUnsetFilament verifies that channels still at the
// print_task_config factory default (`NONE`) emit no filament info, and that an empty
// print_task_config object leaves the feeder metrics intact.
func TestSnapmakerFilamentFeedUnsetFilament(t *testing.T) {
	response := []byte(`{"result": {"status": {
		"filament_feed left": {"extruder0": {"filament_detected": true}},
		"print_task_config": {
			"filament_vendor": ["NONE", "Generic"],
			"filament_type": ["NONE", "PLA"],
			"filament_sub_type": ["NONE", "NONE"],
			"filament_color_rgba": ["FFFFFFFF", "ff0000ff"],
			"filament_official": [false, true]
		}
	}}}`)
	series, _ := collectSnapmakerFilamentFeed(t, []string{"filament_feed left"}, response)

	var info, official []filamentFeedSeries
	for _, s := range series {
		switch {
		case strings.Contains(s.desc, `"klipper_snapmaker_filament_feed_filament_info"`):
			info = append(info, s)
		case strings.Contains(s.desc, `"klipper_snapmaker_filament_feed_filament_official"`):
			official = append(official, s)
		}
	}
	if len(info) != 1 {
		t.Fatalf("Expected 1 filament_info series, got %d: %+v", len(info), info)
	}
	l := info[0].labels
	if l["channel"] != "1" || l["vendor"] != "Generic" || l["material"] != "PLA" || l["sub_type"] != "" || l["color"] != "FF0000" {
		t.Errorf("Unexpected filament_info labels %v", l)
	}
	if len(official) != 1 || official[0].labels["channel"] != "1" || official[0].value != 1 {
		t.Errorf("Unexpected filament_official %+v", official)
	}

	noConfig := []byte(`{"result": {"status": {"filament_feed left": {"extruder0": {"filament_detected": true}}, "print_task_config": {}}}}`)
	series, _ = collectSnapmakerFilamentFeed(t, []string{"filament_feed left"}, noConfig)
	if len(series) != 1 || !strings.Contains(series[0].desc, "filament_detected") {
		t.Errorf("Expected only the filament_detected metric with an empty print_task_config, got %+v", series)
	}
}

func TestSnapmakerFilamentFeedNullOfficial(t *testing.T) {
	response := []byte(`{"result":{"status":{"print_task_config":{
		"filament_type":["PLA","PETG","ABS"],
		"filament_official":[null,false,true]
	}}}}`)
	series, _ := collectSnapmakerFilamentFeed(t, []string{"filament_feed left"}, response)
	want := map[string]float64{"1": 0, "2": 1}
	for _, s := range series {
		if !strings.Contains(s.desc, "filament_official") {
			continue
		}
		channel := s.labels["channel"]
		if value, ok := want[channel]; !ok || value != s.value {
			t.Errorf("Unexpected filament_official for channel %s: %v", channel, s.value)
		}
		delete(want, channel)
	}
	if len(want) != 0 {
		t.Errorf("Missing filament_official metrics: %v", want)
	}
}
