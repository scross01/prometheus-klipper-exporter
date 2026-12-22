package collector

// Snapmaker Purifier collector (Snapmaker U1 top cover)
// https://github.com/Snapmaker/u1-klipper/blob/ec74215dee209a47fcde0f5db42894fd1d4f2532/klippy/extras/purifier.py
//
// The module and metric names use `snapmaker_purifier` while the Klipper object is
// named `purifier`. This is intentional: `purifier` is defined by Snapmaker's Klipper
// fork, not upstream Klipper, so the vendor prefix avoids clashing with a different
// `purifier` object from another vendor or a future upstream module.
//
// The Snapmaker U1 top cover adds a `purifier` Klipper object with two fans:
//   - inner fan   : internal circulation through the filter (has a tachometer)
//   - exhaust fan : external circulation, vents the chamber (no tachometer on the U1)
//
// `inner_fan_work_time` is the filter usage timer. It accumulates inner fan run time
// in seconds (reactor monotonic time), is persisted across restarts, and is set back
// to 0 when the filter is replaced (SET_PURIFIER FAN=inner WORK=0), so it is a Gauge.
//
// Moonraker answers with HTTP 200 and an empty object for an object name the printer
// does not have (e.g. {"result": {"status": {"purifier": {}}}}), so on printers
// without a purifier nothing is emitted and nothing is logged above debug level.
// Fields are pointers so absent values are skipped rather than reported as 0.

import (
	"github.com/prometheus/client_golang/prometheus"
	log "github.com/sirupsen/logrus"
)

type SnapmakerPurifierResponse struct {
	Result struct {
		EventTime float64 `json:"eventtime"`
		Status    struct {
			Purifier SnapmakerPurifierObject `json:"purifier"`
		} `json:"status"`
	} `json:"result"`
}

type SnapmakerPurifierObject struct {
	PowerDetected       *bool                 `json:"power_detected"`
	PowerDetValue       *float64              `json:"power_det_value"` // detect pin voltage (ADC * 3.3)
	Mode                *int                  `json:"mode"`
	DesiredChamberTemp  *float64              `json:"desired_chamber_temp"`
	CriticalChamberTemp *float64              `json:"critical_chamber_temp"`
	InnerFanWorkTime    *float64              `json:"inner_fan_work_time"` // seconds
	InnerFanRPM         *float64              `json:"inner_fan_rpm"`
	ExhaustFan          *SnapmakerPurifierFan `json:"exhaust_fan"`
	InnerFan            *SnapmakerPurifierFan `json:"inner_fan"`
}

type SnapmakerPurifierFan struct {
	Speed *float64 `json:"speed"`
}

// snapmakerPurifierModeName maps the purifier mode number to the name used in purifier.py.
func snapmakerPurifierModeName(mode int) string {
	switch mode {
	case 0:
		return "idle"
	case 1:
		return "cool_chamber"
	case 2:
		return "preheat_chamber"
	case 3:
		return "hot_chamber"
	default:
		return "unknown"
	}
}

func (c Collector) fetchMoonrakerSnapmakerPurifier() (*SnapmakerPurifierResponse, error) {
	var response SnapmakerPurifierResponse
	if err := c.fetchFromMoonraker("/printer/objects/query?purifier", &response); err != nil {
		return nil, err
	}
	return &response, nil
}

func (c Collector) collectSnapmakerPurifier(ch chan<- prometheus.Metric) {
	result, err := c.fetchMoonrakerSnapmakerPurifier()
	if err != nil {
		log.Errorf("Failed to fetch snapmaker_purifier data: %v", err)
		return
	}

	p := result.Result.Status.Purifier
	if p.PowerDetected == nil && p.Mode == nil {
		log.Debugf("No snapmaker_purifier object found on %s", c.target)
		return
	}

	if p.PowerDetected != nil {
		c.emitGauge(ch, "klipper_snapmaker_purifier_power_detected", "Purifier (top cover) power detected (0/1)", boolToFloat64(*p.PowerDetected))
	}
	if p.PowerDetValue != nil {
		c.emitGauge(ch, "klipper_snapmaker_purifier_power_detect_voltage", "Purifier power detect pin voltage (presence signal, not power draw)", *p.PowerDetValue)
	}
	if p.Mode != nil {
		c.emitGauge(ch, "klipper_snapmaker_purifier_mode", "Purifier mode (0=idle, 1=cool_chamber, 2=preheat_chamber, 3=hot_chamber)", float64(*p.Mode))
		emitStateInfoMetric(ch, "klipper_snapmaker_purifier_mode_info", "Purifier mode name (always 1)", "mode", snapmakerPurifierModeName(*p.Mode))
	}
	if p.DesiredChamberTemp != nil {
		c.emitGauge(ch, "klipper_snapmaker_purifier_desired_chamber_temperature_celsius", "Purifier desired chamber temperature in celsius", *p.DesiredChamberTemp)
	}
	if p.CriticalChamberTemp != nil {
		c.emitGauge(ch, "klipper_snapmaker_purifier_critical_chamber_temperature_celsius", "Purifier critical chamber temperature in celsius", *p.CriticalChamberTemp)
	}
	if p.InnerFanWorkTime != nil {
		c.emitGauge(ch, "klipper_snapmaker_purifier_inner_fan_work_time_seconds", "Purifier inner (filter) fan accumulated run time in seconds, used for filter life", *p.InnerFanWorkTime)
	}
	if p.InnerFanRPM != nil {
		c.emitGauge(ch, "klipper_snapmaker_purifier_inner_fan_rpm", "Purifier inner (filter) fan RPM", *p.InnerFanRPM)
	}
	if p.InnerFan != nil && p.InnerFan.Speed != nil {
		c.emitGauge(ch, "klipper_snapmaker_purifier_inner_fan_speed", "Purifier inner (filter) fan speed (0-1)", *p.InnerFan.Speed)
	}
	if p.ExhaustFan != nil && p.ExhaustFan.Speed != nil {
		c.emitGauge(ch, "klipper_snapmaker_purifier_exhaust_fan_speed", "Purifier exhaust fan speed (0-1)", *p.ExhaustFan.Speed)
	}
}
