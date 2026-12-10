# REVIEW.md

Repository-specific guidance for automated reviews (e.g. Kilo / kilo-code-bot).
Kilo reads this file from the base branch and applies it to every review. This
file defines *how* to review, not *what* the upstream software currently supports.

## What matters in this repository

- The Prometheus metric surface is a contract. Emitted metrics must stay in sync
  with `docs/metrics/` tables, `CHANGELOG.md`, and both Grafana dashboard trees
  (`example/grafana/provisioning/dashboards/` and
  `test/grafana/provisioning/dashboards/`).
- Follow existing collector patterns: implement `Describe`/`Collect`, gate modules
  with `slices.Contains`, sanitize label names via `GetValidLabelName`, and avoid
  exposing arbitrary strings as labels.
- Facts about Klipper or Moonraker must be verified during the review — never
  assumed from memory, and never copied from an earlier review.

## Severity calibration

- **Critical:** fabricated or wrong data values (e.g. emitting `0` for a sensor
  that reports no reading), breaking a metric's label contract, exposing secrets.
- **Warning:** untested edge cases, docs/dashboard drift from actual behavior, and
  unverified upstream claims presented as findings.
- **Do not flag:** formatting-only differences that tooling already enforces, code
  that matches existing repo conventions, or anything you could not verify.

## Verification expectations

- New or changed metrics need a test that asserts the observable Prometheus output
  (descriptor, labels, value) using the mock Moonraker pattern in `tests/`.
- Edge cases named in the change must be exercised, not just reasoned about.
- Discovery/regex changes must include negative cases asserting that non-matching
  object names are not emitted.
- When docs change, the docs site must build (`cd docs && npm run build`).

## How to verify upstream claims

Treat every statement about Klipper/Moonraker as unverified until you have checked
current upstream sources. Start here, but do not assume these locations are
permanent — if a source is unreachable or moved, say so instead of guessing.

- Klipper configuration reference: <https://www.klipper3d.org/Config_Reference.html>
- Klipper module implementations: <https://github.com/Klipper3d/klipper/tree/master/klippy/extras>
- Moonraker API docs: <https://moonraker.readthedocs.io/en/latest/web_api/>

Verification workflow:

1. To claim a sensor/module exists: find its implementation under `klippy/extras/`
   and its config section in `Config_Reference.md` at the current master.
2. To claim the *object name* Klipper registers: read the
   `printer.add_object(...)` call in that implementation. Object prefixes are not
   the same as config section names.
3. To claim a status field exists (e.g. `humidity`): read the `get_status()`
   implementation of that module.
4. Cite the exact source file, line, or URL for every factual claim.
5. **If you cannot validate a claim — or the sources disagree — do not make the
   claim.** Raise an action item asking the author or maintainer to confirm it,
   stating exactly what you checked and what was inconclusive.
6. Never rely on a static list of supported features embedded in this file or in
   prior reviews; re-check on every review.

## Common review traps

- Physical sensor existence ≠ Klipper support. Only verified Klipper support
  matters — and if you cannot verify it, follow step 5 above.
- A regex/detection addition is only useful if a matching object name can actually
  be produced; unverified alternatives should be confirmation items, not fixes.
- Review both Grafana dashboard trees, not just `example/`.
- `docs/metrics/` is the contract for emitted metrics; changes must update it and
  `docs/metrics/index.md`.
- The CHANGELOG top section must match `version.txt` when preparing a release.

## Mistake log

- **PR #61 (2026-12-10):** the bot claimed Klipper exposes `bme680` and `sht4x`
  environment sensors. Neither claim survived checking the upstream sources: the
  `bme680` claim confused a physical chip with Klipper's object naming, and
  `sht4x` was not present in Klipper at all. The author followed the `sht4x`
  suggestion, requiring a follow-up fix. Lesson: verify first, and when in doubt
  raise a confirmation item instead of a suggestion.
