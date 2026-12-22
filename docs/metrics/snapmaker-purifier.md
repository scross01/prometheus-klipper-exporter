# Snapmaker Purifier — U1 Top Cover

**Module:** `snapmaker_purifier` (optional)
**API Endpoint:** [`/printer/objects/query`](https://moonraker.readthedocs.io/en/latest/web_api/#query-printer-object-status)
with the `purifier` object.

Collects metrics from the `purifier` Klipper object added by the **Snapmaker U1 top
cover**. The object is defined in Snapmaker's Klipper fork
([`klippy/extras/purifier.py`](https://github.com/Snapmaker/u1-klipper/blob/main/klippy/extras/purifier.py))
and controls two fans:

- **Inner fan** — internal circulation through the filter (G3 pre-filter, H12 HEPA,
  activated carbon). Has a tachometer.
- **Exhaust fan** — external circulation, vents chamber heat without using the
  filter. No tachometer on the U1, so only speed is reported.

On printers without a `purifier` object, Moonraker returns an empty object and the
module emits nothing.

::: info Module name vs. Klipper object name
The module and metrics are named `snapmaker_purifier` / `klipper_snapmaker_purifier_*`,
while the Klipper object it reads is named `purifier`. This is intentional. The
`purifier` object comes from Snapmaker's Klipper fork, not upstream Klipper, and its
fields are specific to Snapmaker hardware. The vendor prefix keeps the name from
clashing with a different `purifier` object from another vendor or a future upstream
module.
:::

The U1's `cavity_fan` (`fan_generic`) and `cavity` temperature sensor are not part
of this object. They are already reported by the [`printer_objects`](./printer-objects)
module as `klipper_generic_fan_*{fan="cavity_fan"}` and
`klipper_temperature_sensor_temperature{sensor="cavity"}`.

## Metrics

### Top Cover State

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `klipper_snapmaker_purifier_power_detected` | Gauge | | Top cover power detected (0/1) |
| `klipper_snapmaker_purifier_power_detect_voltage` | Gauge | | Power detect pin voltage. This is the presence signal, **not** power draw |
| `klipper_snapmaker_purifier_mode` | Gauge | | Purifier mode number (see below) |
| `klipper_snapmaker_purifier_mode_info` | Gauge=1 | `mode` | Purifier mode name |
| `klipper_snapmaker_purifier_desired_chamber_temperature_celsius` | Gauge | | Desired chamber temperature in °C |
| `klipper_snapmaker_purifier_critical_chamber_temperature_celsius` | Gauge | | Critical chamber temperature in °C |

### Fans and Filter

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `klipper_snapmaker_purifier_inner_fan_speed` | Gauge | | Inner (filter) fan speed (0–1) |
| `klipper_snapmaker_purifier_inner_fan_rpm` | Gauge | | Inner (filter) fan RPM |
| `klipper_snapmaker_purifier_inner_fan_work_time_seconds` | Gauge | | Inner (filter) fan accumulated run time in seconds, used for filter life |
| `klipper_snapmaker_purifier_exhaust_fan_speed` | Gauge | | Exhaust fan speed (0–1) |

### Modes

| `mode` | `mode_info` | Fans |
|--------|-------------|------|
| `0` | `idle` | Manual control |
| `1` | `cool_chamber` | Exhaust fan with dynamic speed control (external circulation) |
| `2` | `preheat_chamber` | Inner fan, waits for chamber temperature (internal circulation) |
| `3` | `hot_chamber` | Inner fan (internal circulation) |

## Notes & Caveats

- `klipper_snapmaker_purifier_inner_fan_work_time_seconds` is the filter timer. It only
  counts inner fan run time; external circulation does not use the filter. The value
  is persisted on the printer and is set back to `0` when the filter is replaced
  (`SET_PURIFIER FAN=inner WORK=0`), so it is a Gauge, not a Counter. The U1
  touchscreen shows a filter replacement guide after 720 hours.
- The timer counts run time only. It does not measure airflow or filter saturation.
- If the top cover is unplugged, `klipper_snapmaker_purifier_power_detected` drops to `0` and
  the printer switches the purifier to `idle`.

## Example PromQL

```promql
# Filter life used (%) against the 720 h replacement interval
klipper_snapmaker_purifier_inner_fan_work_time_seconds / (720 * 3600) * 100

# Filter hours remaining
clamp_min((720 * 3600 - klipper_snapmaker_purifier_inner_fan_work_time_seconds) / 3600, 0)

# Top cover unplugged
klipper_snapmaker_purifier_power_detected == 0
```
