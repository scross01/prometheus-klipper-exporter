# Snapmaker Filament Feed — U1 Feeders

**Module:** `snapmaker_filament_feed` (optional)
**API Endpoint:** [`/printer/objects/query`](https://moonraker.readthedocs.io/en/latest/web_api/#query-printer-object-status)
with the `filament_feed <name>` objects.

Collects metrics from the `filament_feed` Klipper objects that drive the **Snapmaker
U1** filament feeders. The objects are defined in Snapmaker's Klipper fork
([`klippy/extras/filament_feed.py`](https://github.com/Snapmaker/u1-klipper/blob/main/klippy/extras/filament_feed.py)).
The U1 has two feeders, `filament_feed left` and `filament_feed right`, and each one
drives two filament channels.

`get_status()` returns one entry per channel, keyed `extruder<N>`
([`filament_feed.py#L1603-L1629`](https://github.com/Snapmaker/u1-klipper/blob/ec74215dee209a47fcde0f5db42894fd1d4f2532/klippy/extras/filament_feed.py#L1603-L1629)).
`N` is the 0-based filament channel set by the `filament_ch_1` and `filament_ch_2`
config options
([`filament_feed.py#L396-L399`](https://github.com/Snapmaker/u1-klipper/blob/ec74215dee209a47fcde0f5db42894fd1d4f2532/klippy/extras/filament_feed.py#L396-L399)),
so it matches the toolhead number: channel `0` feeds the toolhead Klipper calls
`extruder`, channel `1` feeds `extruder1`, and so on. The metrics carry it as the
`channel` label, and the feeder name as the `feed` label.

The module lists the printer objects on every scrape to find the `filament_feed`
objects. On printers without them it emits nothing and logs nothing above debug level.

::: tip Filament presence on the U1
Use `klipper_snapmaker_filament_feed_filament_detected` for filament presence. The
U1's `filament_motion_sensor eN_filament` objects, reported by the
[`printer_objects`](./printer-objects) module as `klipper_filament_sensor_detected`,
show `1` on an empty channel too. A motion sensor only clears `filament_detected` after
it sees a runout while extruding.
:::

::: info Module name vs. Klipper object name
The module and metrics are named `snapmaker_filament_feed` /
`klipper_snapmaker_filament_feed_*`, while the Klipper objects are named
`filament_feed <name>`. This is intentional. The objects come from Snapmaker's Klipper
fork, not upstream Klipper, so the vendor prefix keeps the name from clashing with a
different object from another vendor or a future upstream module.
:::

## Metrics

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `klipper_snapmaker_filament_feed_filament_detected` | Gauge | `feed`, `channel` | Filament detected at the feeder channel (0/1) |
| `klipper_snapmaker_filament_feed_module_present` | Gauge | `feed`, `channel` | Feeder module present for the channel (0/1) |
| `klipper_snapmaker_filament_feed_auto_mode_enabled` | Gauge | `feed`, `channel` | Automatic filament loading enabled (0/1), the inverse of `disable_auto` |
| `klipper_snapmaker_filament_feed_channel_state_info` | Gauge=1 | `feed`, `channel`, `state` | Feeder channel state |
| `klipper_snapmaker_filament_feed_channel_error_info` | Gauge=1 | `feed`, `channel`, `error` | Feeder channel error, `ok` when there is none |

### Channel states and errors

`state` and `error` values are the `FEED_STA_*` and `FEED_ERR_*` constants in
[`filament_feed.py#L9-L72`](https://github.com/Snapmaker/u1-klipper/blob/ec74215dee209a47fcde0f5db42894fd1d4f2532/klippy/extras/filament_feed.py#L9-L72).
Common states:

| `state` | Meaning |
|---------|---------|
| `wait_insert` | Channel empty, waiting for filament |
| `preload_finish` | Filament inserted and preloaded, not yet loaded to the toolhead |
| `load_finish` | Filament loaded to the toolhead |
| `load_fail`, `unload_fail`, `preload_fail` | Load, unload or preload failed |

The remaining states mark the steps of a load, unload or manual feed in progress.

## Example PromQL

```promql
# Empty channels
klipper_snapmaker_filament_feed_filament_detected == 0

# Channels with filament loaded to the toolhead
klipper_snapmaker_filament_feed_channel_state_info{state="load_finish"}

# Channels reporting an error
klipper_snapmaker_filament_feed_channel_error_info{error!="ok"}
```
