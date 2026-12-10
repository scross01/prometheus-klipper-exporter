# REVIEW.md

Guidance for automated code reviewers (e.g. kilo-code-bot) reviewing pull requests
in this repository. The goal is to keep review feedback **factually grounded** and
to prevent spurious claims like the ones made on PR #61 (see [Mistake log](#mistake-log)).

## Rules

1. **Do not assert Klipper/Moonraker behavior from model knowledge alone.** Internal
   knowledge about Klipper is frequently outdated or wrong. Before making *any*
   factual claim about what Klipper exposes or supports, verify against the current
   upstream sources listed in [Ground truth sources](#ground-truth-sources).
2. **Cite evidence.** Claims about upstream behavior must reference the specific
   source file or documentation page (with URL or path) you checked.
3. **When in doubt, ask.** If you cannot verify a claim, phrase it as a question to
   the author, never as a finding.
4. **Separate object names from config section names.** Klipper printer objects
   (what Moonraker exposes in `/printer/objects/list`) are often named differently
   from config sections. Verify the actual object prefix, not the sensor type.
5. **Flag only real defects.** `SUGGESTION`-level comments must describe a change
   that fixes a real gap. Dead code or regex alternatives that match nothing real
   are not gaps.
6. **Respect repo conventions.** Metric names, docs, and Grafana dashboards must be
   consistent: see `AGENTS.md`, `docs/metrics/`, and both `example/grafana/...` and
   `test/grafana/...` dashboard directories.

## Ground truth sources

Check these before claiming anything about Klipper sensors:

- Klipper configuration reference (sensor sections):
  <https://www.klipper3d.org/Config_Reference.html>
  - Contains the full, authoritative list of supported environment sensors and the
    chips each section covers. Search for `[bme280]`, `[aht10]`, `[htu21d]`,
    `[sht3x]`.
- Klipper sensor implementations (object registration):
  <https://github.com/Klipper3d/klipper/tree/master/klippy/extras>
  - Each sensor module shows the exact object prefix used by
    `printer.add_object(...)`, e.g.:
    - `klippy/extras/aht10.py` → registers `aht10 <name>`
    - `klippy/extras/bme280.py` → registers `bme280 <name>`
    - `klippy/extras/htu21d.py` → registers `htu21d <name>`
    - `klippy/extras/sht3x.py` → registers `sht3x <name>`
- Klipper runtime status fields (which fields a sensor reports):
  <https://github.com/Klipper3d/klipper/blob/master/klippy/extras/bme280.py>
  - See `get_status()`: humidity is only present for BME280/BME680 chips.
- Moonraker API (printer object listing/query):
  <https://moonraker.readthedocs.io/en/latest/web_api/#query-printer-object-status>

## Environment sensor ground truth (verified 2026-12-10 against Klipper master)

Klipper's only environment sensors, their object prefixes, and their status fields:

| Object prefix | Config covers | `humidity` in status? |
|---------------|---------------|------------------------|
| `aht10 <name>` | AHT10, AHT15, AHT20, AHT21, AHT30 | Yes |
| `bme280 <name>` | BMP180, BMP280, BME280, BMP388, BME680 | **Only** BME280/BME680 (BMP180/BMP388 report temperature/pressure only) |
| `htu21d <name>` | HTU21D, SI7013, SI7020, SI7021, SHT21 | Yes |
| `sht3x <name>` | SHT3X family | Yes |

**Object prefixes that do NOT exist in Klipper** (do not claim they do):

- `bme680 <name>` — BME680 chips are detected at runtime and reported under
  `bme280 <name>`.
- `sht4x <name>` — Klipper has no SHT4X support (absent from `klippy/extras` and
  `Config_Reference.md`).
- `aht1x <name>`, `aht2x <name>`, `aht3x <name>` — all AHT variants register under
  `aht10 <name>`.

### Consequence for this exporter

The environment sensor regex in `collector/printer_object.go` matches object
prefixes. It must contain only real prefixes (`aht10|bme280|htu21d|sht3x`).
Furthermore, a matched `bme280` object only yields a humidity metric when its status
actually contains a `humidity` field — do not expect the metric for BMP180/BMP388.

## Common review traps

- **Claiming a sensor type exists because it exists physically.** Physical sensor
  existence ≠ Klipper support. Only Klipper support matters for this exporter.
- **Suggesting regex additions that match nothing.** An added alternative is only
  useful if a real Klipper object can produce that prefix.
- **Reviewing dashboards only in `example/`.** Per `AGENTS.md`, Grafana coverage
  must be kept in sync in both `example/grafana/provisioning/dashboards/` and
  `test/grafana/provisioning/dashboards/`.
- **Ignoring `docs/metrics/`.** Metric tables in `docs/metrics/` are the contract
  for what the exporter emits; changes must update them (and the summary in
  `docs/metrics/index.md`).
- **Version mismatch.** The CHANGELOG top section must match `version.txt` when a
  release is prepared.

## Mistake log

- **PR #61 (2026-12-10):** the bot claimed Klipper exposes `bme680` and `sht4x`
  environment sensors. Both claims were false:
  - `bme680` is not an object prefix; BME680 reports as `bme280`.
  - `sht4x` is not a Klipper sensor at all.
  The author correctly rejected `bme680` but added `sht4x` following the bot's
  suggestion, which required a follow-up fix. Lesson: verify sensor support against
  `Config_Reference.md` and `klippy/extras/` before commenting.
