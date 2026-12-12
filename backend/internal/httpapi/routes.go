package httpapi

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/anshumanpatil/jyotish-api/jyotish-golang-api/internal/chart"
	"github.com/gin-gonic/gin"
)

type APIHandler struct {
	calculator chart.Calculator
	logger     *slog.Logger
}

func selectVargas(calculated map[string]any, requested []string) map[string]any {
	selected := make(map[string]any)
	hasD1 := len(requested) == 0
	for _, name := range requested {
		if strings.EqualFold(strings.TrimSpace(name), "D1") {
			hasD1 = true
		}
	}
	if hasD1 {
		selected["D1"] = map[string]any{
			"graha":  calculated["graha"],
			"bhava":  calculated["bhava"],
			"houses": calculated["houses"],
			"lagna":  calculated["lagna"],
		}
	}
	if vargas, ok := calculated["varga"].(map[string]any); ok {
		for name, value := range vargas {
			selected[name] = value
		}
	}
	return selected
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func NewAPIHandler(calculator chart.Calculator, logger *slog.Logger) *APIHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &APIHandler{calculator: calculator, logger: logger}
}

func (h *APIHandler) RegisterRoutes(router gin.IRoutes) {
	router.GET("/api/ping", h.ping)
	router.POST("/api/calculate", h.calculate)
	for _, section := range []string{
		"ashtakavarga",
		"bhava",
		"dasha",
		"graha",
		"houses",
		"lagna",
		"panchanga",
		"varga",
	} {
		router.POST("/api/calculate/"+section, h.calculateSection(section))
	}
	router.GET("/api/now", h.now)
}

func (h *APIHandler) ping(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"pong": "success"})
}

func (h *APIHandler) calculate(c *gin.Context) {
	h.calculateWithSection(c, "")
}

func (h *APIHandler) calculateSection(section string) gin.HandlerFunc {
	return func(c *gin.Context) {
		h.calculateWithSection(c, section)
	}
}

func (h *APIHandler) calculateWithSection(c *gin.Context, section string) {
	var request calculateRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		WriteError(c, http.StatusBadRequest, "Invalid calculation parameters", map[string]any{
			"reason": err.Error(),
		})
		return
	}

	required := []requiredField{
		{"latitude", request.Latitude != nil},
		{"longitude", request.Longitude != nil},
		{"year", request.Year != nil},
		{"month", request.Month != nil},
		{"day", request.Day != nil},
		{"hour", request.Hour != nil},
		{"min", request.Minute != nil},
		{"sec", request.Second != nil},
		{"time_zone", request.TimeZone != nil},
	}
	missing := make([]string, 0)
	for _, field := range required {
		if !field.present {
			missing = append(missing, field.name)
		}
	}
	if len(missing) > 0 {
		WriteError(c, http.StatusBadRequest, "Missing required parameters", map[string]any{
			"missing": missing,
		})
		return
	}

	input, err := parseCalculateInput(request)
	if err != nil {
		WriteError(c, http.StatusBadRequest, "Invalid calculation parameters", map[string]any{
			"reason": err.Error(),
		})
		return
	}
	if section == "panchanga" || section == "ashtakavarga" {
		input.InfoLevel = appendUnique(input.InfoLevel, section)
	}
	h.calculateChart(c, input, section)
}

type calculateRequest struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	Year      *int     `json:"year"`
	Month     *int     `json:"month"`
	Day       *int     `json:"day"`
	Hour      *int     `json:"hour"`
	Minute    *int     `json:"min"`
	Second    *int     `json:"sec"`
	TimeZone  *string  `json:"time_zone"`
	DSTHour   *int     `json:"dst_hour"`
	DSTMinute *int     `json:"dst_min"`
	Nesting   *int     `json:"nesting"`
	Ayanamsha *string  `json:"ayanamsha"`
	Varga     *string  `json:"varga"`
	InfoLevel *string  `json:"infolevel"`
}

type requiredField struct {
	name    string
	present bool
}

func (h *APIHandler) now(c *gin.Context) {
	latitude, err := queryCoordinate(c, "latitude", 35.7219)
	if err != nil {
		WriteError(c, http.StatusBadRequest, "Invalid coordinates", map[string]any{
			"latitude": c.Query("latitude"),
		})
		return
	}
	longitude, err := queryCoordinate(c, "longitude", 51.3347)
	if err != nil {
		WriteError(c, http.StatusBadRequest, "Invalid coordinates", map[string]any{
			"longitude": c.Query("longitude"),
		})
		return
	}

	timeZone := normalizeTimeZone(c.Query("time_zone"))
	if timeZone == "" {
		timeZone = "+03:30"
	}
	location, err := parseLocation(timeZone)
	if err != nil {
		WriteError(c, http.StatusBadRequest, "Invalid timezone", map[string]any{
			"time_zone": timeZone,
		})
		return
	}
	h.calculateChart(c, chart.Input{
		LocalTime: time.Now().In(location),
		TimeZone:  timeZone,
		Latitude:  latitude,
		Longitude: longitude,
		Vargas:    []string{"D1", "D9"},
		Nesting:   2,
	}, "")
}

func (h *APIHandler) calculateChart(c *gin.Context, input chart.Input, section string) {
	if h.calculator == nil {
		h.logger.Error("chart calculator is not configured")
		WriteInternalError(c)
		return
	}
	startedAt := time.Now()
	calculated, err := h.calculator.Calculate(c.Request.Context(), input)
	if err != nil {
		if errors.Is(err, chart.ErrUnsupportedOption) {
			WriteError(c, http.StatusNotImplemented, err.Error(), nil)
			return
		}
		h.logger.Error("chart calculation failed", "error", err)
		WriteInternalError(c)
		return
	}
	if section != "" {
		selected, ok := calculated[section]
		if section == "varga" {
			selected = selectVargas(calculated, input.Vargas)
			ok = true
		}
		if !ok {
			h.logger.Error("requested chart section was not calculated", "section", section)
			WriteInternalError(c)
			return
		}
		calculated = map[string]any{
			"user":  calculated["user"],
			section: selected,
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"chart":                calculated,
		"duration_of_response": math.Round(time.Since(startedAt).Seconds()*1000) / 1000,
		"created_at":           time.Now().Format("2006-01-02 15:04:05"),
	})
}

func parseCalculateInput(request calculateRequest) (chart.Input, error) {
	latitude, longitude := *request.Latitude, *request.Longitude
	if err := validateCoordinate(latitude, -90, 90); err != nil {
		return chart.Input{}, fmt.Errorf("latitude: %w", err)
	}
	if err := validateCoordinate(longitude, -180, 180); err != nil {
		return chart.Input{}, fmt.Errorf("longitude: %w", err)
	}

	year, month, day := *request.Year, *request.Month, *request.Day
	hour, minute, second := *request.Hour, *request.Minute, *request.Second
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 || second < 0 || second > 59 {
		return chart.Input{}, errors.New("hour, min, or sec is outside its valid range")
	}

	timeZone := normalizeTimeZone(*request.TimeZone)
	location, err := parseLocation(timeZone)
	if err != nil {
		return chart.Input{}, fmt.Errorf("time_zone: %w", err)
	}
	localTime := time.Date(year, time.Month(month), day, hour, minute, second, 0, location)
	if localTime.Year() != year || int(localTime.Month()) != month || localTime.Day() != day {
		return chart.Input{}, errors.New("year, month, or day is not a valid date")
	}

	dstHour, dstMinute, nesting := integerOrDefault(request.DSTHour, 0), integerOrDefault(request.DSTMinute, 0), integerOrDefault(request.Nesting, 0)
	if math.Abs(float64(dstHour)) > 24 || math.Abs(float64(dstMinute)) > 59 {
		return chart.Input{}, errors.New("dst_hour or dst_min is outside its valid range")
	}
	if nesting < 0 || nesting > 6 {
		return chart.Input{}, errors.New("nesting must be between 0 and 6")
	}

	return chart.Input{
		LocalTime: localTime,
		DST:       time.Duration(dstHour)*time.Hour + time.Duration(dstMinute)*time.Minute,
		TimeZone:  timeZone,
		Latitude:  latitude,
		Longitude: longitude,
		Ayanamsha: stringPointerOrDefault(request.Ayanamsha, "lahiri"),
		Vargas:    splitList(request.Varga, "D1"),
		InfoLevel: splitList(request.InfoLevel),
		Nesting:   nesting,
	}, nil
}

func normalizeTimeZone(value string) string {
	return strings.TrimSpace(value)
}

func parseLocation(timeZone string) (*time.Location, error) {
	location, err := time.LoadLocation(timeZone)
	if err == nil {
		return location, nil
	}
	offset, offsetErr := time.Parse("-07:00", timeZone)
	if offsetErr == nil {
		_, seconds := offset.Zone()
		return time.FixedZone(timeZone, seconds), nil
	}
	return nil, fmt.Errorf("must be an IANA timezone or a UTC offset such as +03:30")
}

func queryCoordinate(c *gin.Context, name string, fallback float64) (float64, error) {
	value, exists := c.GetQuery(name)
	if !exists {
		return fallback, nil
	}
	minimum, maximum := -180.0, 180.0
	if name == "latitude" {
		minimum, maximum = -90, 90
	}
	return parseCoordinate(value, minimum, maximum)
}

func parseCoordinate(value string, minimum, maximum float64) (float64, error) {
	coordinate, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("must be a finite number between %g and %g", minimum, maximum)
	}
	if err := validateCoordinate(coordinate, minimum, maximum); err != nil {
		return 0, err
	}
	return coordinate, nil
}

func validateCoordinate(coordinate, minimum, maximum float64) error {
	if math.IsNaN(coordinate) || math.IsInf(coordinate, 0) || coordinate < minimum || coordinate > maximum {
		return fmt.Errorf("must be a finite number between %g and %g", minimum, maximum)
	}
	return nil
}

func stringPointerOrDefault(value *string, fallback string) string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return fallback
	}
	return strings.TrimSpace(*value)
}

func integerOrDefault(value *int, fallback int) int {
	if value == nil {
		return fallback
	}
	return *value
}

func splitList(value *string, fallback ...string) []string {
	if value == nil {
		return fallback
	}
	parts := strings.Split(*value, ",")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			values = append(values, part)
		}
	}
	return values
}
