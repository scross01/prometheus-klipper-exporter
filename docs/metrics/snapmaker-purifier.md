# Snapmaker Purifier — U1 Top Cover

**Module:** `snapmaker_purifier` (optional)
**API Endpoint:** [`/printer/objects/query`](https://moonraker.readthedocs.io/en/latest/web_api/#query-printer-object-status)
with the `purifier` object.

Collects metrics from the `purifier` Klipper object added by the **Snapmaker U1 top
cover**. The object is defined in Snapmaker's Klipper fork
([`klippy/extras/purifier.py`](https://github.com/Snapmaker/u1-klipper/blob/main/klippy/extras/purifier.py))
and controls two fans:

- **Inner fan** — internal circulation through the filter (G3 pre-filter, H12 HEPA,
  activated carbon). Reports speed and RPM.
- **Exhaust fan** — external circulation, vents chamber heat without using the
  filter. Reports speed only: `get_status()` only includes an RPM for the inner fan
  ([`purifier.py#L846-L877`](https://github.com/Snapmaker/u1-klipper/blob/ec74215dee209a47fcde0f5db42894fd1d4f2532/klippy/extras/purifier.py#L846-L877)), and the stock U1 config sets
  `inner_tach_pin` but no `exhaust_tach_pin`.

On printers without a `purifier` object, Moonraker still answers the query with HTTP
200 and an empty object for it (`{"result": {"status": {"purifier": {}}}}`), so the
module emits nothing and logs nothing above debug level. This was confirmed against
a live Moonraker instance by querying an object name that does not exist.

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

Mode numbers and descriptions are the `MODE_*` constants in
[`purifier.py#L8-L12`](https://github.com/Snapmaker/u1-klipper/blob/ec74215dee209a47fcde0f5db42894fd1d4f2532/klippy/extras/purifier.py#L8-L12):

| `mode` | `mode_info` | Fans |
|--------|-------------|------|
| `0` | `idle` | No automatic control ("original functionality") |
| `1` | `cool_chamber` | Exhaust fan, temperature detection and dynamic fan control (external circulation) |
| `2` | `preheat_chamber` | Inner fan, fan RPM monitoring, waits for chamber temperature (internal circulation) |
| `3` | `hot_chamber` | Inner fan and fan RPM monitoring (internal circulation) |

Any other value is reported as `klipper_snapmaker_purifier_mode_info{mode="unknown"}`,
with the raw number still available in `klipper_snapmaker_purifier_mode`. This
covers modes a future firmware might add.

## Notes & Caveats

- `klipper_snapmaker_purifier_inner_fan_work_time_seconds` is the filter timer. It
  adds up inner fan run time from the Klipper reactor's monotonic clock, in seconds
  ([`purifier.py#L372-L417`](https://github.com/Snapmaker/u1-klipper/blob/ec74215dee209a47fcde0f5db42894fd1d4f2532/klippy/extras/purifier.py#L372-L417)); external circulation does not use the
  filter. The value is saved to `purifier.json` on the printer, so it survives
  restarts ([`purifier.py#L140-L148`](https://github.com/Snapmaker/u1-klipper/blob/ec74215dee209a47fcde0f5db42894fd1d4f2532/klippy/extras/purifier.py#L140-L148)). It can be set to any value,
  and is set back to `0` when the filter is replaced (`SET_PURIFIER FAN=inner WORK=0`,
  [`purifier.py#L955`](https://github.com/Snapmaker/u1-klipper/blob/ec74215dee209a47fcde0f5db42894fd1d4f2532/klippy/extras/purifier.py#L955) and [`#L986-L989`](https://github.com/Snapmaker/u1-klipper/blob/ec74215dee209a47fcde0f5db42894fd1d4f2532/klippy/extras/purifier.py#L986-L989)), so it is a
  Gauge, not a Counter.
- Snapmaker recommends replacing the filter after 720 hours of internal circulation
  ([Replacement Filter for U1 Top Cover](https://us.snapmaker.com/products/replacement-filter-for-u1-top-cover)).
  This interval is not part of the Klipper object; the examples below use it as a
  constant.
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
