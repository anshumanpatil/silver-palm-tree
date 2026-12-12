package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/anshumanpatil/jyotish-api/jyotish-golang-api/internal/chart"
	"github.com/gin-gonic/gin"
)

type testCalculator struct{}

func (testCalculator) Calculate(context.Context, chart.Input) (map[string]any, error) {
	return testChartData(), nil
}

type captureCalculator struct {
	input chart.Input
}

type errorCalculator struct {
	err error
}

func (calculator *captureCalculator) Calculate(_ context.Context, input chart.Input) (map[string]any, error) {
	calculator.input = input
	return testChartData(), nil
}

func testChartData() map[string]any {
	return map[string]any{
		"calculated":   true,
		"user":         map[string]any{"datetime": "2024-01-01 00:00:00"},
		"ashtakavarga": map[string]any{"Su": map[string]int{"1": 5}},
		"bhava":        map[string]any{"1": map[string]float64{"longitude": 1}},
		"dasha":        map[string]any{"type": "vimshottari"},
		"graha":        map[string]any{"Su": map[string]float64{"longitude": 1}},
		"houses":       map[string]any{"1": map[string]any{"graha": map[string]any{}}},
		"lagna":        map[string]any{"Lg": map[string]float64{"longitude": 1}},
		"panchanga":    map[string]any{"tithi": map[string]any{"name": "Pratipada"}},
		"varga":        map[string]any{"D9": map[string]any{"graha": map[string]any{"Su": "D9"}}},
	}
}

func (calculator errorCalculator) Calculate(context.Context, chart.Input) (map[string]any, error) {
	return nil, calculator.err
}

func newTestAPIHandler() *APIHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewAPIHandler(testCalculator{}, logger)
}

func TestAPIHandlerRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.NoRoute(func(c *gin.Context) {
		WriteError(c, http.StatusNotFound, "Not Found", nil)
	})
	newTestAPIHandler().RegisterRoutes(router)

	tests := []struct {
		name     string
		path     string
		status   int
		wantBody string
	}{
		{
			name:     "ping",
			path:     "/api/ping",
			status:   http.StatusOK,
			wantBody: `{"pong":"success"}`,
		},
		{
			name:   "calculate returns a chart",
			path:   "/api/calculate?latitude=1&longitude=2&year=2024&month=1&day=1&hour=0&min=0&sec=0&time_zone=%2B00%3A00",
			status: http.StatusOK,
		},
		{
			name:   "now returns a chart",
			path:   "/api/now",
			status: http.StatusOK,
		},
		{
			name:     "unknown route",
			path:     "/api/unknown",
			status:   http.StatusNotFound,
			wantBody: `{"error":"Not Found"}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			if test.name == "calculate returns a chart" {
				request = calculatePOSTRequest(t, test.path)
			}
			router.ServeHTTP(response, request)

			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
			}
			if test.wantBody == "" {
				var body struct {
					Chart    map[string]any `json:"chart"`
					Duration float64        `json:"duration_of_response"`
					Created  string         `json:"created_at"`
				}
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
					t.Fatalf("decode chart response: %v", err)
				}
				if body.Chart["calculated"] != true {
					t.Fatalf("chart = %#v, want calculator result", body.Chart)
				}
				if body.Duration < 0 || body.Duration > 60 {
					t.Errorf("duration_of_response = %v, want seconds in [0, 60]", body.Duration)
				}
				if _, err := time.Parse("2006-01-02 15:04:05", body.Created); err != nil {
					t.Errorf("created_at = %q, want PHP-compatible timestamp: %v", body.Created, err)
				}
			} else if body := response.Body.String(); body != test.wantBody {
				t.Fatalf("body = %q, want %q", body, test.wantBody)
			}
			if response.Header().Get("Content-Type") != "application/json; charset=utf-8" {
				t.Errorf("Content-Type = %q, want JSON", response.Header().Get("Content-Type"))
			}
		})
	}
}

func TestCalculateSectionRoutesReturnOnlyRequestedSection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	calculator := &captureCalculator{}
	router := gin.New()
	NewAPIHandler(calculator, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(router)

	sections := []string{
		"ashtakavarga", "bhava", "dasha", "graha", "houses", "lagna", "panchanga", "varga",
	}
	for _, section := range sections {
		t.Run(section, func(t *testing.T) {
			path := "/api/calculate/" + section + "?latitude=1&longitude=2&year=2024&month=1&day=1&hour=0&min=0&sec=0&time_zone=%2B00%3A00"
			if section == "varga" {
				path += "&varga=D9"
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, calculatePOSTRequest(t, path))

			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
			}
			var body struct {
				Chart    map[string]any `json:"chart"`
				Duration float64        `json:"duration_of_response"`
				Created  string         `json:"created_at"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if _, ok := body.Chart["user"]; !ok {
				t.Errorf("chart has no user metadata: %#v", body.Chart)
			}
			if _, ok := body.Chart[section]; !ok {
				t.Errorf("chart has no requested %q section: %#v", section, body.Chart)
			}
			if len(body.Chart) != 2 {
				t.Errorf("chart contains %d fields, want user and %q only: %#v", len(body.Chart), section, body.Chart)
			}
			if section == "varga" {
				if _, ok := body.Chart["varga"].(map[string]any)["D9"]; !ok {
					t.Errorf("varga result omits requested D9: %#v", body.Chart["varga"])
				}
			}
			if (section == "ashtakavarga" || section == "panchanga") && !containsString(calculator.input.InfoLevel, section) {
				t.Errorf("calculator info levels = %#v, want %q enabled", calculator.input.InfoLevel, section)
			}
		})
	}
}

func TestCalculateReportsAllMissingRequiredParameters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	newTestAPIHandler().RegisterRoutes(router)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, calculatePOSTRequest(t, "/api/calculate"))

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}

	var body ErrorResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error != "Missing required parameters" {
		t.Fatalf("error = %q", body.Error)
	}

	wantMissing := []any{"latitude", "longitude", "year", "month", "day", "hour", "min", "sec", "time_zone"}
	if !reflect.DeepEqual(body.Details["missing"], wantMissing) {
		t.Errorf("missing = %#v, want %#v", body.Details["missing"], wantMissing)
	}
}

func TestCalculateReportsOnlyMissingRequiredParameters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	newTestAPIHandler().RegisterRoutes(router)

	response := httptest.NewRecorder()
	router.ServeHTTP(
		response,
		calculatePOSTRequest(t, "/api/calculate?latitude=1&year=2024&time_zone=%2B00%3A00"),
	)

	var body ErrorResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	wantMissing := []any{"longitude", "month", "day", "hour", "min", "sec"}
	if !reflect.DeepEqual(body.Details["missing"], wantMissing) {
		t.Errorf("missing = %#v, want %#v", body.Details["missing"], wantMissing)
	}
}

func TestNowRejectsNonNumericCoordinates(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	newTestAPIHandler().RegisterRoutes(router)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/now?latitude=north", nil))

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	var body ErrorResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error != "Invalid coordinates" || body.Details["latitude"] != "north" {
		t.Errorf("unexpected response: %+v", body)
	}
}

func TestNowRejectsNonFiniteCoordinates(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	newTestAPIHandler().RegisterRoutes(router)

	for _, value := range []string{"NaN", "+Inf", "-Inf"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/now?longitude="+value, nil))
		if response.Code != http.StatusBadRequest {
			t.Errorf("longitude=%s status = %d, want %d", value, response.Code, http.StatusBadRequest)
		}
	}
}

func TestCalculateParsesTimezoneDSTAndVargaParameters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	calculator := &captureCalculator{}
	router := gin.New()
	NewAPIHandler(calculator, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(router)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, calculatePOSTRequest(t,
		"/api/calculate?latitude=35.7&longitude=51.3&year=2024&month=2&day=29&hour=12&min=30&sec=45&time_zone=%2B03%3A30&dst_hour=1&dst_min=30&varga=D1%2CD9",
	))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	if calculator.input.LocalTime.Format("2006-01-02 15:04:05") != "2024-02-29 12:30:45" {
		t.Errorf("local time = %s", calculator.input.LocalTime.Format("2006-01-02 15:04:05"))
	}
	if calculator.input.DST != 90*time.Minute {
		t.Errorf("DST = %s, want 1h30m", calculator.input.DST)
	}
	if calculator.input.TimeZone != "+03:30" {
		t.Errorf("timezone = %q, want +03:30", calculator.input.TimeZone)
	}
	if !reflect.DeepEqual(calculator.input.Vargas, []string{"D1", "D9"}) {
		t.Errorf("vargas = %#v, want [D1 D9]", calculator.input.Vargas)
	}
	if calculator.input.Nesting != 0 {
		t.Errorf("nesting = %d, want default 0", calculator.input.Nesting)
	}
}

func TestCalculateParsesNestingAndRejectsOutOfRange(t *testing.T) {
	gin.SetMode(gin.TestMode)
	calculator := &captureCalculator{}
	router := gin.New()
	NewAPIHandler(calculator, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(router)
	baseURL := "/api/calculate?latitude=1&longitude=2&year=2024&month=1&day=1&hour=0&min=0&sec=0&time_zone=%2B00%3A00"

	response := httptest.NewRecorder()
	router.ServeHTTP(response, calculatePOSTRequest(t, baseURL+"&nesting=4"))
	if response.Code != http.StatusOK || calculator.input.Nesting != 4 {
		t.Fatalf("status=%d nesting=%d, want status 200 nesting 4", response.Code, calculator.input.Nesting)
	}

	for _, value := range []string{"-1", "7", "invalid"} {
		response = httptest.NewRecorder()
		router.ServeHTTP(response, calculatePOSTRequest(t, baseURL+"&nesting="+value))
		if response.Code != http.StatusBadRequest {
			t.Errorf("nesting=%s status=%d, want 400", value, response.Code)
		}
	}
}

func TestNowUsesRequestedTimezone(t *testing.T) {
	gin.SetMode(gin.TestMode)
	calculator := &captureCalculator{}
	router := gin.New()
	NewAPIHandler(calculator, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(router)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/now?time_zone=Asia%2FTehran", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if calculator.input.TimeZone != "Asia/Tehran" {
		t.Errorf("timezone = %q, want Asia/Tehran", calculator.input.TimeZone)
	}
	if calculator.input.LocalTime.Location().String() != "Asia/Tehran" {
		t.Errorf("local time location = %q, want Asia/Tehran", calculator.input.LocalTime.Location())
	}
	if !reflect.DeepEqual(calculator.input.Vargas, []string{"D1", "D9"}) || calculator.input.Nesting != 2 {
		t.Errorf("now defaults = vargas %#v nesting %d, want D1/D9 and 2", calculator.input.Vargas, calculator.input.Nesting)
	}
}

func TestCalculateRejectsInvalidDateAndTimezone(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	newTestAPIHandler().RegisterRoutes(router)

	base := "/api/calculate?latitude=1&longitude=2&year=2024&month=2&day=29&hour=0&min=0&sec=0&time_zone=%2B00%3A00"
	for _, path := range []string{
		"/api/calculate?latitude=1&longitude=2&year=2023&month=2&day=29&hour=0&min=0&sec=0&time_zone=%2B00%3A00",
		base + "x",
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, calculatePOSTRequest(t, path))
		if response.Code != http.StatusBadRequest {
			t.Errorf("path %q status = %d, want %d", path, response.Code, http.StatusBadRequest)
		}
	}
}

func TestCalculateRejectsInvalidParameters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	newTestAPIHandler().RegisterRoutes(router)

	baseQuery := url.Values{
		"latitude":  {"1"},
		"longitude": {"2"},
		"year":      {"2024"},
		"month":     {"2"},
		"day":       {"29"},
		"hour":      {"0"},
		"min":       {"0"},
		"sec":       {"0"},
		"time_zone": {"+00:00"},
	}
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{name: "non-numeric latitude", key: "latitude", value: "north"},
		{name: "latitude out of range", key: "latitude", value: "91"},
		{name: "longitude out of range", key: "longitude", value: "181"},
		{name: "hour out of range", key: "hour", value: "24"},
		{name: "invalid DST offset", key: "dst_min", value: "60"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			query := url.Values{}
			for key, values := range baseQuery {
				query[key] = append([]string(nil), values...)
			}
			query.Set(test.key, test.value)
			router.ServeHTTP(response, calculatePOSTRequest(t, "/api/calculate?"+query.Encode()))
			if response.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", response.Code, http.StatusBadRequest)
			}
		})
	}
}

func TestNowRejectsInvalidTimezone(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	newTestAPIHandler().RegisterRoutes(router)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/now?time_zone=Invalid%2FZone", nil))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	var body ErrorResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error != "Invalid timezone" {
		t.Errorf("error = %q, want Invalid timezone", body.Error)
	}
}

func TestUnsupportedCalculationOptionReturnsNotImplemented(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	calculator := errorCalculator{err: chart.ErrUnsupportedOption}
	NewAPIHandler(calculator, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(router)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, calculatePOSTRequest(t,
		"/api/calculate?latitude=1&longitude=2&year=2024&month=1&day=1&hour=0&min=0&sec=0&time_zone=%2B00%3A00&infolevel=transit",
	))
	if response.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNotImplemented)
	}
	var body ErrorResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error == "" {
		t.Error("error message is empty")
	}
}

func TestCalculationFailureReturnsInternalError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	calculator := errorCalculator{err: errors.New("internal calculation detail")}
	NewAPIHandler(calculator, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(router)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, calculatePOSTRequest(t,
		"/api/calculate?latitude=1&longitude=2&year=2024&month=1&day=1&hour=0&min=0&sec=0&time_zone=%2B00%3A00",
	))
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
	if got, want := response.Body.String(), `{"error":"An internal error occurred"}`; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestCalculateAcceptsUnencodedPlusTimezone(t *testing.T) {
	gin.SetMode(gin.TestMode)
	calculator := &captureCalculator{}
	router := gin.New()
	NewAPIHandler(calculator, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(router)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, calculatePOSTRequest(t,
		"/api/calculate?latitude=28.6&longitude=77.2&year=2024&month=2&day=29&hour=12&min=0&sec=0&time_zone=%2B05%3A30",
	))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
	}
	if calculator.input.TimeZone != "+05:30" {
		t.Errorf("timezone = %q, want +05:30", calculator.input.TimeZone)
	}
}

func calculatePOSTRequest(t *testing.T, path string) *http.Request {
	t.Helper()
	parsed, err := url.Parse(path)
	if err != nil {
		t.Fatalf("parse test URL: %v", err)
	}

	body := make(map[string]any)
	integerFields := map[string]bool{
		"year": true, "month": true, "day": true, "hour": true,
		"min": true, "sec": true, "dst_hour": true, "dst_min": true, "nesting": true,
	}
	for name, values := range parsed.Query() {
		if len(values) == 0 {
			continue
		}
		switch {
		case name == "latitude" || name == "longitude":
			value, err := strconv.ParseFloat(values[0], 64)
			if err != nil {
				body[name] = values[0]
			} else {
				body[name] = value
			}
		case integerFields[name]:
			value, err := strconv.Atoi(values[0])
			if err != nil {
				body[name] = values[0]
			} else {
				body[name] = value
			}
		default:
			body[name] = values[0]
		}
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("encode test request: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, parsed.Path, bytes.NewReader(encoded))
	request.Header.Set("Content-Type", "application/json")
	return request
}

func containsString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
