# REVIEW.md

Repository-specific guidance for automated reviews (e.g. Kilo / kilo-code-bot).
Kilo reads this file from the base branch and applies it to every review. It is
intended to keep feedback factually grounded and consistent with the codebase.

## What matters in this repository

- The Prometheus metric surface is a contract. Emitted metrics must stay in sync
  with `docs/metrics/` tables, `CHANGELOG.md`, and both Grafana dashboard trees
  (`example/grafana/provisioning/dashboards/` and
  `test/grafana/provisioning/dashboards/`).
- Claims about Klipper or Moonraker behavior must be verified against current
  upstream sources — never from model memory alone (see
  [Ground truth sources](#ground-truth-sources)).
- Environment-sensor handling must follow verified Klipper object prefixes and
  status fields (see [Environment sensor ground truth](#environment-sensor-ground-truth)).
- Follow existing collector patterns: implement `Describe`/`Collect`, gate modules
  with `slices.Contains`, sanitize label names via `GetValidLabelName`, and avoid
  exposing arbitrary strings as labels.

## Severity calibration

- **Critical:** fabricated or wrong data values (e.g. emitting `0` for a sensor
  that reports no reading), breaking a metric's label contract, exposing secrets.
- **Warning:** untested edge cases, regex/discovery alternatives that match nothing
  real, and docs/dashboard drift from actual behavior.
- **Do not flag:** formatting-only differences that tooling already enforces, code
  that matches existing repo conventions, or sensor types that do not exist in
  Klipper (phantom support claims).

## Verification expectations

- New or changed metrics need a test that asserts the observable Prometheus output
  (descriptor, labels, value) using the mock Moonraker pattern in `tests/`.
- Edge cases named in the change must be exercised, not just reasoned about.
- Discovery/regex changes must include negative cases asserting that non-matching
  object names are not emitted.
- When docs change, the docs site must build (`cd docs && npm run build`).

## Ground truth sources

- Klipper configuration reference (authoritative sensor list):
  <https://www.klipper3d.org/Config_Reference.html>
  - Check the `[bme280]`, `[aht10]`, `[htu21d]`, `[sht3x]` sections.
- Klipper sensor implementations (object registration):
  <https://github.com/Klipper3d/klipper/tree/master/klippy/extras>
  - `aht10.py` registers `aht10 <name>`; `bme280.py` registers `bme280 <name>`;
    `htu21d.py` registers `htu21d <name>`; `sht3x.py` registers `sht3x <name>`.
- Klipper status fields (what a sensor reports):
  <https://github.com/Klipper3d/klipper/blob/master/klippy/extras/bme280.py>
  - See `get_status()`: humidity exists only for BME280/BME680 chips.
- Moonraker API (printer object query):
  <https://moonraker.readthedocs.io/en/latest/web_api/#query-printer-object-status>

## Environment sensor ground truth (verified 2026-12-10 against Klipper master)

| Object prefix | Config covers | `humidity` in status? |
|---------------|---------------|------------------------|
| `aht10 <name>` | AHT10, AHT15, AHT20, AHT21, AHT30 | Yes |
| `bme280 <name>` | BMP180, BMP280, BME280, BMP388, BME680 | **Only** BME280/BME680 (BMP180/BMP388 report temperature/pressure only) |
| `htu21d <name>` | HTU21D, SI7013, SI7020, SI7021, SHT21 | Yes |
| `sht3x <name>` | SHT3X family | Yes |

Object prefixes that do **not** exist in Klipper (do not claim them):

- `bme680 <name>` — BME680 chips are auto-detected and reported under
  `bme280 <name>`.
- `sht4x <name>` — Klipper has no SHT4X support (absent from `klippy/extras` and
  `Config_Reference.md`).
- `aht1x/2x/3x <name>` — all AHT variants register under `aht10 <name>`.

Consequence: the environment-sensor regex in `collector/printer_object.go` must
contain only real prefixes (`aht10|bme280|htu21d|sht3x`), and a `bme280` object
only yields a humidity metric when its status actually contains a `humidity` field.

## Common review traps

- Physical sensor existence ≠ Klipper support. Only Klipper support matters here.
- A regex addition is only useful if a real Klipper object can produce that prefix.
- Review both Grafana dashboard trees, not just `example/`.
- `docs/metrics/` is the contract for emitted metrics; changes must update it and
  `docs/metrics/index.md`.
- The CHANGELOG top section must match `version.txt` when preparing a release.

## Mistake log

- **PR #61 (2026-12-10):** the bot claimed Klipper exposes `bme680` and `sht4x`
  environment sensors. Both were false: `bme680` is not an object prefix (BME680
  reports as `bme280`), and `sht4x` is not a Klipper sensor at all. The author
  correctly rejected `bme680` but added `sht4x` following the bot's suggestion,
  requiring a follow-up fix. Lesson: verify sensor support against `Config_Reference.md`
  and `klippy/extras/` before commenting.
