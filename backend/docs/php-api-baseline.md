# Existing PHP API Behavior Baseline

This is the Phase 1 compatibility inventory for the REST endpoints being migrated. It records current controller behavior; it does not prescribe improvements that could break compatibility.

## Routes

| Route | Method | Behavior |
| --- | --- | --- |
| `/api/ping` | GET | Returns `{"pong":"success"}` with HTTP 200. |
| `/api/calculate` | GET | Calculates a chart for the supplied birth date/time and location. |
| `/api/now` | GET | Calculates a chart for the current time at the supplied or default location. |

The root Twig page, mobile app, SVG chart route, and API documentation route are not part of this Go API scope.

## `GET /api/calculate`

Required query parameters are `latitude`, `longitude`, `year`, `month`, `day`, `hour`, `min`, `sec`, and `time_zone`. The controller checks that these parameters are present, but does not validate numeric types, calendar/time ranges, coordinate ranges, or timezone format before invoking the calculation library.

| Parameter | Default/behavior |
| --- | --- |
| `dst_hour` | `0` |
| `dst_min` | `0` |
| `nesting` | `0` |
| `varga` | `D1`; comma-separated values are trimmed and passed as a list |
| `infolevel` | Empty list; comma-separated values are trimmed and passed as a list |
| `time_zone` | Required by the controller. The underlying library has an `Asia/Tehran` fallback, but this is not reached when the parameter is absent. |

The library constructs local date/time using the supplied timezone, then subtracts the DST hour and minute offsets before calculation. The chart engine uses `api/lib/Lib.php` and ultimately invokes the `swetest` executable configured by `SWETEST_PATH`.

Successful responses use this wrapper:

```json
{
  "chart": {},
  "duration_of_response": 0.123,
  "created_at": "YYYY-MM-DD HH:MM:SS"
}
```

`duration_of_response` is rounded to three decimal places before conversion to a JSON number. `created_at` uses the PHP server's current local timezone.

If required parameters are missing, the endpoint returns HTTP 400:

```json
{
  "error": "Missing required parameters",
  "details": {
    "missing": ["latitude"]
  }
}
```

Other `ApiException` values retain their status code and include `error` and `details`. Unexpected exceptions return HTTP 500 with `{"error":"An internal error occurred"}`.

## `GET /api/now`

All query parameters are optional at runtime. The API controller defaults to latitude `35.7219`, longitude `51.3347`, and timezone `+03:30`. It validates that the coordinates are numeric, but does not enforce geographic bounds or validate the timezone before invoking the calculation library. (The library method's own coordinate defaults differ; the controller defaults take precedence for API calls.)

The library calculates the current local date/time in the requested timezone, uses DST offsets of zero, nesting level `2`, vargas `D1` and `D9`, and an empty infolevel list.

Successful and error responses use the same wrapper and error behavior as `/api/calculate`.

## Calculation module map

The current public calculation path begins at `api/lib/Lib.php`:

1. `Lib::calculator` applies endpoint-level defaults and delegates to `calculateChart`.
2. `calculateChart` creates a `Locality`, constructs a date/time with timezone and DST adjustments, and initializes `Base\Data` with the `Ganita\Method\Swetest` provider.
3. `Data` calculates requested varga data and base parameters. The `infolevel` list enables optional panchanga/rising/hora, ashtakavarga, ayanamsha, graha bala, rashi bala, yoga, and transit data.
4. Domain areas include `Ganita`, `Graha`, `Bhava`, `Rashi`, `Varga`, `Panchanga`, `Dasha`, `Bala`, `Yoga`, `Muhurta`, and `Calendar`. The `tests/unit` tree contains PHP behavior examples for many of these areas.
5. The current ephemeris adapter shells out to the `swetest` executable and reads Swiss Ephemeris data. The Go migration uses the `github.com/tejzpr/go-swisseph` CGO binding to call the same Swiss Ephemeris C library directly.

`DrawChart` is excluded because its only API endpoint is out of scope.

## Licensing

The project owner has accepted using the binding under AGPL-3.0-or-later. The binding includes Swiss Ephemeris C sources, whose source headers describe AGPL or Professional License alternatives and require a license choice before distribution or public service activation. The Go service is therefore intended to be released under AGPL-3.0-or-later, subject to confirming that the selected upstream source revision and notices satisfy the Swiss Ephemeris license terms. See [licensing.md](licensing.md). This inventory is not legal advice.

## Go compatibility implications

- The Go `/api/calculate` endpoint uses POST with a JSON body instead of the legacy GET query parameters; it retains the same input field names and output wrapper.
- The Go API also exposes POST `/api/calculate/{section}` endpoints for `ashtakavarga`, `bhava`, `dasha`, `graha`, `houses`, `lagna`, `panchanga`, and `varga`. They accept the same JSON body and return the selected chart section with user metadata in the standard response wrapper.
- Match current defaults and distinguish missing-parameter checks from value validation.
- Use fixtures from the PHP runtime for numerical and response parity; the chart object is produced by a broad calculation library and is not fully described by the endpoint controller.
- Treat differences in server-local `created_at`, duration, and floating-point values deliberately in tests rather than assuming byte-for-byte response equality.

## Go Phase 2 and Phase 3 status

- `GET /api/ping` is implemented and returns the PHP-compatible `{"pong":"success"}` response.
- `POST /api/calculate` checks for the same required parameter presence in its JSON body and returns HTTP 400 with a `details.missing` list when parameters are absent.
- `GET /api/now` rejects non-numeric coordinates with HTTP 400 and accepts omitted coordinates, matching the current controller's input behavior.
- The Phase 3 calculation slice computes D1 sidereal planetary positions, derives Ketu opposite the true node, and returns ascendant, MC, house cusps, and sign-based house occupants. All divisional charts exposed by the legacy library (D2, D3, D4, D7, D9, D10, D12, D16, D20, D24, D27, D30, D40, D45, D60) use their corresponding legacy transformations.
- Graha and lagna nakshatras and Vimshottari dasha periods are returned; `nesting` controls dasha subperiod depth, with the same 0–6 validation range as the PHP library.
- Birth input accepts IANA timezones and numeric UTC offsets, validates the calendar date and coordinate ranges, and applies the supplied DST offsets before ephemeris calculation. `/api/now` uses the endpoint's `35.7219, 51.3347` and `+03:30` defaults.
- `infolevel=ayanamsa` returns the legacy approximate Lahiri ayanamsha value. `infolevel=panchanga` returns tithi, nakshatra, yoga, vara, and karana; its Vara calculation uses calculated Hindu sunrise times. `infolevel=ashtakavarga` returns seven graha Bhinnashtakavarga tables. Requests for unsupported varga keys or other unsupported `infolevel` values are reported as HTTP 501; they are not silently omitted from a success response.
- Strengths, yogas, transit, rising/hora output, remaining optional graha enrichment, Sarvashtakavarga, and full PHP payload parity are still outstanding Phase 3 work. Exact PHP golden responses are not currently available because PHP and its project dependencies are not installed in the environment.
- Swiss Ephemeris parity for the core slice is checked against the repository's `swetest` executable output for a fixed 2023-12-25 08:30 UTC fixture.
