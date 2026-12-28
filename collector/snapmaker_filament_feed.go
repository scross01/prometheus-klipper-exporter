package collector

// Snapmaker Filament Feed collector (Snapmaker U1 filament feeders)
// https://github.com/Snapmaker/u1-klipper/blob/ec74215dee209a47fcde0f5db42894fd1d4f2532/klippy/extras/filament_feed.py
//
// The module and metric names use `snapmaker_filament_feed` while the Klipper objects
// are named `filament_feed <name>` (`filament_feed left` and `filament_feed right` on
// the U1). This is intentional: `filament_feed` is defined by Snapmaker's Klipper fork,
// not upstream Klipper, so the vendor prefix avoids clashing with a different object
// from another vendor or a future upstream module.
//
// Each feeder drives two channels. get_status() returns one entry per channel, keyed
// `extruder<N>` where N is the 0-based filament channel from the `filament_ch_1` /
// `filament_ch_2` config options (so `extruder0` is the toolhead Klipper calls
// `extruder`). N is exported as the `channel` label, matching the toolhead number.
//
// The feeder's `filament_detected` is the reliable filament presence signal on the U1:
// the `filament_motion_sensor eN_filament` objects report `filament_detected: true` on
// an empty channel, because a motion sensor only clears that flag after a runout
// while extruding.
//
// The filament on each channel (vendor, material, color) is read from the Snapmaker
// `print_task_config` object, which keeps one entry per channel in index order:
// https://github.com/Snapmaker/u1-klipper/blob/ec74215dee209a47fcde0f5db42894fd1d4f2532/klippy/extras/print_task_config.py
// The values come from the spool's RFID tag (official spools) or are entered on the
// printer screen. They are saved and only replaced by the next RFID read or edit, so they
// remain after a spool is removed: pair them with `filament_detected` for presence.
// Channels still at the factory default (`NONE`) are skipped. `filament_exist` from the
// same object is not exported, because it checks the motion sensor first and so reads
// true on an empty channel.
//
// Fields are pointers so absent values are skipped rather than reported as 0.

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	log "github.com/sirupsen/logrus"
)

const snapmakerFilamentFeedPrefix = "filament_feed "

const snapmakerPrintTaskConfigQuery = "print_task_config=filament_vendor,filament_type,filament_sub_type,filament_color_rgba,filament_official"

// snapmakerFilamentUnset is the value print_task_config uses for a channel that has
// never been configured.
const snapmakerFilamentUnset = "NONE"

type SnapmakerFilamentFeedResponse struct {
	Result struct {
		Status map[string]json.RawMessage `json:"status"`
	} `json:"result"`
}

type SnapmakerPrintTaskConfig struct {
	FilamentVendor    []string `json:"filament_vendor"`
	FilamentType      []string `json:"filament_type"`
	FilamentSubType   []string `json:"filament_sub_type"`
	FilamentColorRGBA []string `json:"filament_color_rgba"`
	FilamentOfficial  []bool   `json:"filament_official"`
}

type SnapmakerFilamentFeedChannel struct {
	ModuleExist      *bool   `json:"module_exist"`
	FilamentDetected *bool   `json:"filament_detected"`
	DisableAuto      *bool   `json:"disable_auto"`
	ChannelState     *string `json:"channel_state"`
	ChannelError     *string `json:"channel_error"`
}

// fetchSnapmakerFilamentFeedNames returns the names of the `filament_feed <name>`
// objects on the printer, e.g. ["left", "right"].
func (c Collector) fetchSnapmakerFilamentFeedNames() ([]string, error) {
	var response PrinterObjectsList
	if err := c.fetchFromMoonraker("/printer/objects/list", &response); err != nil {
		return nil, err
	}
	names := []string{}
	for _, o := range response.Result.Objects {
		if strings.HasPrefix(o, snapmakerFilamentFeedPrefix) {
			names = append(names, strings.TrimPrefix(o, snapmakerFilamentFeedPrefix))
		}
	}
	return names, nil
}

func (c Collector) collectSnapmakerFilamentFeed(ch chan<- prometheus.Metric) {
	names, err := c.fetchSnapmakerFilamentFeedNames()
	if err != nil {
		log.Errorf("Failed to list printer objects for snapmaker_filament_feed: %v", err)
		return
	}
	if len(names) == 0 {
		log.Debugf("No snapmaker_filament_feed objects found on %s", c.target)
		return
	}

	query := make([]string, 0, len(names)+1)
	for _, name := range names {
		query = append(query, url.QueryEscape(snapmakerFilamentFeedPrefix+name))
	}
	query = append(query, snapmakerPrintTaskConfigQuery)
	var result SnapmakerFilamentFeedResponse
	if err := c.fetchFromMoonraker("/printer/objects/query?"+strings.Join(query, "&"), &result); err != nil {
		log.Errorf("Failed to fetch snapmaker_filament_feed data: %v", err)
		return
	}

	labels := []string{"feed", "channel"}
	detectedDesc := prometheus.NewDesc("klipper_snapmaker_filament_feed_filament_detected", "Filament detected at the feeder channel (0/1)", labels, nil)
	modulePresentDesc := prometheus.NewDesc("klipper_snapmaker_filament_feed_module_present", "Feeder module present for the channel (0/1)", labels, nil)
	autoModeDesc := prometheus.NewDesc("klipper_snapmaker_filament_feed_auto_mode_enabled", "Automatic filament loading enabled for the channel (0/1)", labels, nil)
	stateDesc := prometheus.NewDesc("klipper_snapmaker_filament_feed_channel_state_info", "Feeder channel state (always 1)", []string{"feed", "channel", "state"}, nil)
	errorDesc := prometheus.NewDesc("klipper_snapmaker_filament_feed_channel_error_info", "Feeder channel error, `ok` when there is none (always 1)", []string{"feed", "channel", "error"}, nil)

	for object, raw := range result.Result.Status {
		if !strings.HasPrefix(object, snapmakerFilamentFeedPrefix) {
			continue
		}
		var channels map[string]SnapmakerFilamentFeedChannel
		if err := json.Unmarshal(raw, &channels); err != nil {
			log.Errorf("Failed to parse %s: %v", object, err)
			continue
		}
		feed := GetValidLabelName(strings.TrimPrefix(object, snapmakerFilamentFeedPrefix))
		for key, v := range channels {
			if !strings.HasPrefix(key, "extruder") {
				continue
			}
			channel := GetValidLabelName(strings.TrimPrefix(key, "extruder"))
			if channel == "" {
				continue
			}
			if v.FilamentDetected != nil {
				ch <- prometheus.MustNewConstMetric(detectedDesc, prometheus.GaugeValue, boolToFloat64(*v.FilamentDetected), feed, channel)
			}
			if v.ModuleExist != nil {
				ch <- prometheus.MustNewConstMetric(modulePresentDesc, prometheus.GaugeValue, boolToFloat64(*v.ModuleExist), feed, channel)
			}
			if v.DisableAuto != nil {
				ch <- prometheus.MustNewConstMetric(autoModeDesc, prometheus.GaugeValue, boolToFloat64(!*v.DisableAuto), feed, channel)
			}
			if v.ChannelState != nil && *v.ChannelState != "" {
				ch <- prometheus.MustNewConstMetric(stateDesc, prometheus.GaugeValue, 1, feed, channel, *v.ChannelState)
			}
			if v.ChannelError != nil && *v.ChannelError != "" {
				ch <- prometheus.MustNewConstMetric(errorDesc, prometheus.GaugeValue, 1, feed, channel, *v.ChannelError)
			}
		}
	}

	if raw, ok := result.Result.Status["print_task_config"]; ok {
		var cfg SnapmakerPrintTaskConfig
		if err := json.Unmarshal(raw, &cfg); err != nil {
			log.Errorf("Failed to parse print_task_config: %v", err)
			return
		}
		c.emitSnapmakerFilamentInfo(ch, cfg)
	}
}

// emitSnapmakerFilamentInfo exports the configured filament for each channel.
func (c Collector) emitSnapmakerFilamentInfo(ch chan<- prometheus.Metric, cfg SnapmakerPrintTaskConfig) {
	infoDesc := prometheus.NewDesc("klipper_snapmaker_filament_feed_filament_info",
		"Filament configured for the channel, from the spool RFID tag or the printer screen (always 1)",
		[]string{"channel", "vendor", "material", "sub_type", "color"}, nil)
	officialDesc := prometheus.NewDesc("klipper_snapmaker_filament_feed_filament_official",
		"Channel filament identified as an official Snapmaker spool by its RFID tag (0/1)",
		[]string{"channel"}, nil)

	for i, material := range cfg.FilamentType {
		if material == "" || material == snapmakerFilamentUnset {
			continue
		}
		channel := strconv.Itoa(i)
		vendor, subType, color := "", "", ""
		if i < len(cfg.FilamentVendor) && cfg.FilamentVendor[i] != snapmakerFilamentUnset {
			vendor = cfg.FilamentVendor[i]
		}
		if i < len(cfg.FilamentSubType) && cfg.FilamentSubType[i] != snapmakerFilamentUnset {
			subType = cfg.FilamentSubType[i]
		}
		if i < len(cfg.FilamentColorRGBA) && len(cfg.FilamentColorRGBA[i]) >= 6 {
			// RRGGBBAA; the alpha channel is dropped
			color = strings.ToUpper(cfg.FilamentColorRGBA[i][:6])
		}
		ch <- prometheus.MustNewConstMetric(infoDesc, prometheus.GaugeValue, 1, channel, vendor, material, subType, color)
		if i < len(cfg.FilamentOfficial) {
			ch <- prometheus.MustNewConstMetric(officialDesc, prometheus.GaugeValue, boolToFloat64(cfg.FilamentOfficial[i]), channel)
		}
	}
}
