import { useEffect, useRef, useState } from "react";
import { SVG } from "@svgdotjs/svg.js";
import {
  Box, Button, Card, CardActions, CardContent, Container, List, ListItemButton,
  ListItemText, MenuItem, Stack, TextField, Typography,
} from "@mui/material";
import { render as renderChart } from "../chart.js";

const initialForm = {
  endpoint: "", datetime: "1981-06-15T10:00:00", timeZone: "+05:30",
  latitude: "28.6139", longitude: "77.209", dstHour: "0", dstMin: "0",
  nesting: "0", ayanamsha: "lahiri", varga: "D1,D9", infolevel: "",
};
const defaultCityStatus = "Search provided by OpenStreetMap Nominatim.";
const defaultTimezoneStatus = "Select or enter an IANA timezone or a signed UTC offset.";
const zones = typeof Intl.supportedValuesOf === "function"
  ? Intl.supportedValuesOf("timeZone")
  : ["UTC", "Asia/Kolkata", "Europe/London", "America/New_York"];
const sections = ["ashtakavarga", "bhava", "dasha", "graha", "houses", "lagna", "panchanga", "varga"];

function payloadFor(form) {
  const [date, time] = form.datetime.split("T");
  const [year, month, day] = date.split("-").map(Number);
  const [hour, min, sec = "0"] = time.split(":").map(Number);
  return {
    latitude: Number(form.latitude), longitude: Number(form.longitude), year, month, day,
    hour, min, sec: Number(sec), time_zone: form.timeZone.trim(),
    dst_hour: Number(form.dstHour || 0), dst_min: Number(form.dstMin || 0),
    nesting: Number(form.nesting || 0), ayanamsha: form.ayanamsha.trim(),
    varga: form.varga.trim(), infolevel: form.infolevel.trim(),
  };
}

function Chart({ chart, onError }) {
  const container = useRef(null);
  useEffect(() => {
    const node = container.current;
    try {
      renderChart(node, chart, SVG);
    } catch (error) {
      node.replaceChildren();
      onError(error.message);
    }
    return () => node.replaceChildren();
  }, [chart, onError]);
  return <Box id="chart-container" ref={container} sx={{ maxWidth: 600, "& svg": { display: "block", width: "100%", height: "auto" } }} />;
}

export default function App() {
  const [form, setForm] = useState(initialForm);
  const [city, setCity] = useState("");
  const [cityStatus, setCityStatus] = useState(defaultCityStatus);
  const [timezoneStatus, setTimezoneStatus] = useState(defaultTimezoneStatus);
  const [results, setResults] = useState([]);
  const [searching, setSearching] = useState(false);
  const [calculating, setCalculating] = useState(false);
  const [responseStatus, setResponseStatus] = useState("");
  const [responseText, setResponseText] = useState("Submit the form to see the response.");
  const [chart, setChart] = useState(null);
  const [chartStatus, setChartStatus] = useState("Calculate a full chart to see the Lagna chart.");
  const searchVersion = useRef(0);
  const timezoneVersion = useRef(0);
  const chartError = useRef((message) => setChartStatus(`Chart could not be displayed: ${message}.`)).current;

  function updateField(event) {
    const { name, value } = event.target;
    if (["latitude", "longitude", "timeZone"].includes(name)) {
      timezoneVersion.current++;
      setTimezoneStatus(defaultTimezoneStatus);
    }
    setForm((previous) => ({ ...previous, [name]: value }));
  }

  async function searchCities() {
    const query = city.trim();
    const version = ++searchVersion.current;
    setResults([]);
    if (!query) {
      setCityStatus("Enter a city or place to search.");
      return;
    }
    setSearching(true);
    setCityStatus("Searching…");
    try {
      const params = new URLSearchParams({ q: query, format: "json", limit: "5", addressdetails: "1" });
      const response = await fetch(`https://nominatim.openstreetmap.org/search?${params}`, {
        headers: { "Accept-Language": "en" },
      });
      if (!response.ok) throw new Error(`Search service returned HTTP ${response.status}`);
      const data = await response.json();
      if (!Array.isArray(data)) throw new Error("Search service returned an invalid response");
      if (version !== searchVersion.current) return;
      const valid = data.filter((item) => item && typeof item.display_name === "string" &&
        typeof item.lat === "string" && item.lat.trim() && typeof item.lon === "string" && item.lon.trim());
      if (data.length && !valid.length) throw new Error("Search service returned invalid locations");
      setResults(valid);
      setCityStatus(valid.length ? "Select a location from the results." : "No locations found. Try a different search.");
    } catch (error) {
      if (version === searchVersion.current) setCityStatus(`City search failed: ${error.message}. Please try again.`);
    } finally {
      if (version === searchVersion.current) setSearching(false);
    }
  }

  async function selectCity(result) {
    const lat = Number(result.lat);
    const lon = Number(result.lon);
    if (!Number.isFinite(lat) || lat < -90 || lat > 90 || !Number.isFinite(lon) || lon < -180 || lon > 180) {
      setCityStatus("The selected result has invalid coordinates. Please choose another result.");
      return;
    }
    searchVersion.current++;
    const version = ++timezoneVersion.current;
    setForm((previous) => ({ ...previous, latitude: result.lat, longitude: result.lon }));
    setCity(result.display_name);
    setResults([]);
    setCityStatus("Location selected.");
    setTimezoneStatus("Looking up timezone…");
    try {
      const params = new URLSearchParams({ latitude: result.lat, longitude: result.lon });
      const response = await fetch(`https://timeapi.io/api/TimeZone/coordinate?${params}`);
      if (!response.ok) throw new Error(`Timezone service returned HTTP ${response.status}`);
      const data = await response.json();
      if (typeof data.timeZone !== "string" || !data.timeZone.trim()) throw new Error("Timezone service returned no timezone");
      if (version !== timezoneVersion.current) return;
      setForm((previous) => ({ ...previous, timeZone: data.timeZone }));
      setTimezoneStatus("Timezone selected for this location. You can change it manually.");
    } catch (error) {
      if (version === timezoneVersion.current) setTimezoneStatus(`Timezone lookup failed: ${error.message}. Please select or enter it manually.`);
    }
  }

  async function calculate(event) {
    event.preventDefault();
    const section = form.endpoint;
    const endpoint = section ? `/api/calculate/${section}` : "/api/calculate";
    setCalculating(true);
    setResponseStatus(`POST ${endpoint}`);
    setResponseText("Waiting for API response…");
    setChart(null);
    setChartStatus("Waiting for calculation…");
    try {
      const response = await fetch(endpoint, {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payloadFor(form)),
      });
      const text = await response.text();
      let result;
      try { result = JSON.parse(text); } catch { result = text; }
      setResponseStatus(`HTTP ${response.status}`);
      setResponseText(typeof result === "string" ? result : JSON.stringify(result, null, 2));
      if (!response.ok) setChartStatus("The calculation failed; no chart is available.");
      else if (section) setChartStatus("Select Full chart to display the Lagna chart.");
      else {
        setChart(result && result.chart ? result.chart : {});
        setChartStatus("North Indian chart. Numbers indicate zodiac signs.");
      }
    } catch (error) {
      setResponseStatus("Request failed");
      setResponseText(error.message);
      setChartStatus("The calculation failed; no chart is available.");
    } finally {
      setCalculating(false);
    }
  }

  const field = (name, label, props = {}) => (
    <TextField fullWidth name={name} id={props.id || name} label={label} value={form[name]}
      onChange={updateField} {...props} />
  );
  const columns = (xs, md) => ({ gridColumn: { xs: `span ${xs}`, md: `span ${md}` } });
  return (
    <Container component="main" maxWidth="md" sx={{ py: 5 }}>
      <Typography variant="h4" component="h1" gutterBottom>Jyotish Chart Calculator</Typography>
      <Typography color="text.secondary" sx={{ mb: 3 }}>Submit birth details to the chart API and inspect its JSON response.</Typography>
      <Card component="form" id="calculate-form" onSubmit={calculate}>
        <CardContent sx={{ p: 3 }}>
          <Box sx={{ display: "grid", gridTemplateColumns: "repeat(12, 1fr)", gap: 2 }}>
            <Box sx={columns(12, 6)}>
              <TextField fullWidth select name="endpoint" id="endpoint" label="Calculate" value={form.endpoint} onChange={updateField}>
                <MenuItem value="">Full chart</MenuItem>
                {sections.map((section) => <MenuItem key={section} value={section}>{section[0].toUpperCase() + section.slice(1)}</MenuItem>)}
              </TextField>
            </Box>
            <Box sx={columns(12, 6)}>{field("datetime", "Birth date and local time", { id: "birth-datetime", type: "datetime-local", required: true, slotProps: { inputLabel: { shrink: true }, htmlInput: { step: 1 } } })}</Box>
            <Box sx={columns(12, 12)}>
              <Stack direction="row" spacing={1}>
                <TextField fullWidth id="city-search" label="City or place of birth" value={city}
                  onChange={(event) => { searchVersion.current++; setCity(event.target.value); setResults([]); setSearching(false); setCityStatus(defaultCityStatus); }}
                  onKeyDown={(event) => { if (event.key === "Enter") { event.preventDefault(); if (!searching) searchCities(); } }} />
                <Button id="city-search-button" variant="outlined" type="button" disabled={searching} onClick={searchCities}>Search</Button>
              </Stack>
              <Typography id="city-status" role="status" variant="caption" color="text.secondary">{cityStatus}</Typography>
              {results.length > 0 && <List aria-label="City search results" dense>{results.map((result, index) =>
                <ListItemButton component="button" type="button" key={`${result.lat}-${result.lon}-${index}`} onClick={() => selectCity(result)}>
                  <ListItemText primary={result.display_name} />
                </ListItemButton>)}</List>}
            </Box>
            <Box sx={columns(12, 6)}>
              {field("timeZone", "Timezone", { id: "time-zone", required: true, placeholder: "Asia/Kolkata or +05:30", helperText: <span role="status">{timezoneStatus}</span>, slotProps: { htmlInput: { list: "time-zone-options" } } })}
              <datalist id="time-zone-options">{zones.map((zone) => <option value={zone} key={zone} />)}</datalist>
            </Box>
            <Box sx={columns(6, 3)}>{field("latitude", "Latitude", { type: "number", required: true, slotProps: { htmlInput: { min: -90, max: 90, step: "any" } } })}</Box>
            <Box sx={columns(6, 3)}>{field("longitude", "Longitude", { type: "number", required: true, slotProps: { htmlInput: { min: -180, max: 180, step: "any" } } })}</Box>
            <Box sx={columns(6, 3)}>{field("dstHour", "DST hours", { id: "dst-hour", type: "number", slotProps: { htmlInput: { min: -24, max: 24, step: 1 } } })}</Box>
            <Box sx={columns(6, 3)}>{field("dstMin", "DST minutes", { id: "dst-min", type: "number", slotProps: { htmlInput: { min: -59, max: 59, step: 1 } } })}</Box>
            <Box sx={columns(6, 3)}>{field("nesting", "Dasha nesting", { type: "number", slotProps: { htmlInput: { min: 0, max: 6, step: 1 } } })}</Box>
            <Box sx={columns(6, 3)}>{field("ayanamsha", "Ayanamsha")}</Box>
            <Box sx={columns(12, 6)}>{field("varga", "Vargas", { placeholder: "D1,D9", helperText: "Comma-separated; used by the Varga endpoint and full chart." })}</Box>
            <Box sx={columns(12, 6)}>{field("infolevel", "Info levels", { placeholder: "ayanamsa,panchanga,ashtakavarga", helperText: "Optional comma-separated calculation blocks." })}</Box>
          </Box>
        </CardContent>
        <CardActions sx={{ justifyContent: "space-between", p: 3 }}>
          <Typography variant="body2" color="text.secondary">POST request with JSON payload</Typography>
          <Button type="submit" id="submit-button" variant="contained" disabled={calculating}>{calculating ? "Calculating…" : "Calculate"}</Button>
        </CardActions>
      </Card>
      <Box component="section" sx={{ mt: 4 }} aria-labelledby="chart-heading">
        <Typography id="chart-heading" variant="h6">Lagna Chart</Typography>
        <Typography id="chart-status" role="status" color="text.secondary" sx={{ mb: 2 }}>{chartStatus}</Typography>
        {chart && <Chart chart={chart} onError={chartError} />}
      </Box>
      <Box component="section" sx={{ mt: 4 }} aria-labelledby="response-heading">
        <Stack direction="row" justifyContent="space-between">
          <Typography id="response-heading" variant="h6">Response</Typography>
          <Typography id="response-status" variant="body2" color="text.secondary" aria-live="polite">{responseStatus}</Typography>
        </Stack>
        <Box component="pre" id="response" aria-live="polite" sx={{ bgcolor: "#212529", color: "white", p: 2, borderRadius: 1, minHeight: "7rem", maxHeight: "32rem", overflow: "auto", whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>{responseText}</Box>
      </Box>
    </Container>
  );
}
