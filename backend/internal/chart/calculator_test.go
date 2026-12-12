package chart

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/anshumanpatil/jyotish-api/jyotish-golang-api/internal/ephemeris"
)

func TestSwissCalculatorBuildsD1AndD9AgainstSwetest(t *testing.T) {
	provider := ephemeris.NewSwissProvider("../../swiss--eph/swetest/sweph")
	calculator := NewSwissCalculator(provider)
	chartData, err := calculator.Calculate(context.Background(), Input{
		LocalTime: time.Date(2023, time.December, 25, 8, 30, 0, 0, time.UTC),
		TimeZone:  "+00:00",
		Latitude:  37.28077,
		Longitude: 49.583057,
		Ayanamsha: "lahiri",
		Vargas:    []string{"D1", "D9"},
		InfoLevel: []string{"ayanamsa", "panchanga", "ashtakavarga"},
	})
	if err != nil {
		t.Fatalf("Calculate() error = %v", err)
	}

	graha := chartData["graha"].(map[string]any)
	sun := graha["Su"].(map[string]any)
	if got := sun["longitude"].(float64); math.Abs(got-249.0786419) > 0.001 {
		t.Errorf("D1 Sun longitude = %.7f, want 249.0786419 ± 0.001", got)
	}
	if sun["nakshatra"].(map[string]any)["name"] != "Moola" {
		t.Errorf("Sun nakshatra = %#v, want Moola", sun["nakshatra"])
	}
	rahu := graha["Ra"].(map[string]any)["longitude"].(float64)
	ketu := graha["Ke"].(map[string]any)["longitude"].(float64)
	if math.Abs(normalizeLongitude(rahu+180)-ketu) > 1e-9 {
		t.Errorf("Ketu longitude = %.9f, want opposite Rahu longitude", ketu)
	}

	vargas := chartData["varga"].(map[string]any)
	d9 := vargas["D9"].(map[string]any)
	d9Sun := d9["graha"].(map[string]any)["Su"].(map[string]any)
	if got := d9Sun["longitude"].(float64); math.Abs(got-81.707776) > 0.01 {
		t.Errorf("D9 Sun longitude = %.6f, want about 81.707776", got)
	}
	if _, exists := d9Sun["latitude"]; exists {
		t.Error("D9 graha unexpectedly contains latitude")
	}
	if _, exists := d9["houses"]; exists {
		t.Error("D9 varga unexpectedly contains houses block")
	}
	d9Bhava := d9["bhava"].(map[string]any)
	firstHouse := d9Bhava["1"].(map[string]any)
	secondHouse := d9Bhava["2"].(map[string]any)
	if got, want := secondHouse["rashi"].(int), firstHouse["rashi"].(int)%12+1; got != want {
		t.Errorf("D9 second house rashi = %d, want sequential sign %d", got, want)
	}
	if got, want := secondHouse["degree"].(float64), firstHouse["degree"].(float64); got != want {
		t.Errorf("D9 house degrees differ: second=%f first=%f", got, want)
	}
	lagna := chartData["lagna"].(map[string]any)["Lg"].(map[string]any)
	if got := lagna["longitude"].(float64); math.Abs(got-336.9218529) > 0.001 {
		t.Errorf("Ascendant longitude = %.7f, want 336.9218529 ± 0.001", got)
	}
	dasha := chartData["dasha"].(map[string]any)
	if dasha["type"] != "vimshottari" {
		t.Errorf("dasha type = %v, want vimshottari", dasha["type"])
	}
	if got, ok := chartData["ayanamsa"].(float64); !ok || got <= 0 {
		t.Errorf("ayanamsa = %#v, want positive numeric value", chartData["ayanamsa"])
	}
	panchanga := chartData["panchanga"].(map[string]any)
	for _, anga := range []string{"tithi", "nakshatra", "yoga", "vara", "karana"} {
		if _, ok := panchanga[anga].(map[string]any); !ok {
			t.Errorf("panchanga missing %s anga", anga)
		}
	}
	if panchanga["vara"].(map[string]any)["name"] != "Somavar" {
		t.Errorf("vara = %#v, want local Monday (Somavar)", panchanga["vara"])
	}
	ashtakavarga := chartData["ashtakavarga"].(map[string]any)
	for body, want := range map[string]int{
		"Su": 48, "Mo": 49, "Ma": 39, "Me": 54, "Ju": 56, "Ve": 52, "Sa": 39,
	} {
		points := ashtakavarga[body].(map[int]int)
		total := 0
		for _, bindus := range points {
			total += bindus
		}
		if total != want {
			t.Errorf("%s Bhinnashtakavarga total = %d, want %d", body, total, want)
		}
	}
}

func TestTransformPointD9SignRules(t *testing.T) {
	tests := []struct {
		name      string
		longitude float64
		wantSign  int
	}{
		{name: "movable sign", longitude: 10, wantSign: 4},
		{name: "fixed sign", longitude: 40, wantSign: 1},
		{name: "dual sign", longitude: 70, wantSign: 10},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := transformVargaLongitude(test.longitude, 9)
			sign := int(math.Floor(got/30)) + 1
			if sign != test.wantSign {
				t.Errorf("D9 sign = %d, want %d", sign, test.wantSign)
			}
		})
	}
}

func TestSwissCalculatorAppliesDSTToReturnedDatetime(t *testing.T) {
	calculator := NewSwissCalculator(ephemeris.NewSwissProvider("../../swiss--eph/swetest/sweph"))
	chartData, err := calculator.Calculate(context.Background(), Input{
		LocalTime: time.Date(2023, time.December, 25, 8, 30, 0, 0, time.UTC),
		DST:       time.Hour,
		TimeZone:  "+00:00",
		Latitude:  37.28077,
		Longitude: 49.583057,
	})
	if err != nil {
		t.Fatalf("Calculate() error = %v", err)
	}
	user := chartData["user"].(map[string]any)
	if got, want := user["datetime"], "2023-12-25 07:30:00"; got != want {
		t.Errorf("returned datetime = %v, want DST-adjusted local time %v", got, want)
	}
}

func TestSupportedVargasProduceLegacyBlocks(t *testing.T) {
	provider := ephemeris.NewSwissProvider("../../swiss--eph/swetest/sweph")
	calculator := NewSwissCalculator(provider)
	chartData, err := calculator.Calculate(context.Background(), Input{
		LocalTime: time.Date(2023, time.December, 25, 8, 30, 0, 0, time.UTC),
		Latitude:  37.28077,
		Longitude: 49.583057,
		Vargas:    []string{"D2", "D3", "D4", "D7", "D10", "D12", "D16", "D20", "D24", "D27", "D30", "D40", "D45", "D60"},
	})
	if err != nil {
		t.Fatalf("Calculate() error = %v", err)
	}
	vargas := chartData["varga"].(map[string]any)
	for _, name := range []string{"D2", "D3", "D4", "D7", "D10", "D12", "D16", "D20", "D24", "D27", "D30", "D40", "D45", "D60"} {
		value, ok := vargas[name].(map[string]any)
		if !ok {
			t.Errorf("%s is missing from varga output", name)
			continue
		}
		for _, block := range []string{"graha", "bhava", "lagna"} {
			if _, ok := value[block]; !ok {
				t.Errorf("%s is missing block %q", name, block)
			}
		}
		if _, ok := value["houses"]; ok {
			t.Errorf("%s unexpectedly includes D1 house occupants", name)
		}
	}
}

func TestLegacyVargaMappingsAtSegmentBoundaries(t *testing.T) {
	tests := []struct {
		varga     int
		longitude float64
		wantLong  float64
	}{
		{varga: 2, longitude: 10, wantLong: 140},
		{varga: 3, longitude: 10, wantLong: 120},
		{varga: 4, longitude: 10, wantLong: 100},
		{varga: 7, longitude: 10, wantLong: 70},
		{varga: 9, longitude: 10, wantLong: 90},
		{varga: 10, longitude: 10, wantLong: 100},
		{varga: 12, longitude: 10, wantLong: 120},
		{varga: 16, longitude: 10, wantLong: 160},
		{varga: 20, longitude: 10, wantLong: 200},
		{varga: 24, longitude: 10, wantLong: 0},
		{varga: 27, longitude: 10, wantLong: 270},
		{varga: 30, longitude: 10, wantLong: 240},
		{varga: 40, longitude: 10, wantLong: 40},
		{varga: 45, longitude: 10, wantLong: 90},
		{varga: 60, longitude: 10, wantLong: 240},
	}
	for _, test := range tests {
		got := transformVargaLongitude(test.longitude, test.varga)
		if math.Abs(got-test.wantLong) > 1e-9 {
			t.Errorf("D%d longitude %.6f -> %.6f, want %.6f", test.varga, test.longitude, got, test.wantLong)
		}
	}
}

func TestCalculateRejectsUnsupportedVargaAndInfoLevel(t *testing.T) {
	calculator := NewSwissCalculator(ephemeris.NewSwissProvider("unused"))
	base := Input{
		LocalTime: time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC),
		Latitude:  0,
		Longitude: 0,
	}
	for _, input := range []Input{
		func() Input { input := base; input.Vargas = []string{"D5"}; return input }(),
		func() Input { input := base; input.InfoLevel = []string{"rashibala"}; return input }(),
	} {
		if _, err := calculator.Calculate(context.Background(), input); !errors.Is(err, ErrUnsupportedOption) {
			t.Errorf("Calculate(%+v) error = %v, want unsupported option", input, err)
		}
	}
}

func TestApproximateLahiriAyanamsa(t *testing.T) {
	if got := approximateLahiriAyanamsa(time.Date(285, time.January, 1, 0, 0, 0, 0, time.UTC)); got != 0 {
		t.Errorf("ayanamsa at epoch = %f, want 0", got)
	}
	got := approximateLahiriAyanamsa(time.Date(286, time.January, 1, 0, 0, 0, 0, time.UTC))
	if math.Abs(got-360.0/25880) > 0.001 {
		t.Errorf("ayanamsa after one year = %f, want about %f", got, 360.0/25880)
	}
}

func TestNakshatraBoundariesAndPada(t *testing.T) {
	tests := []struct {
		longitude float64
		key       int
		pada      int
	}{
		{longitude: 0, key: 1, pada: 1},
		{longitude: 360.0 / 27, key: 2, pada: 1},
		{longitude: 360.0 / 27 * 3.5, key: 4, pada: 3},
		{longitude: 359.999, key: 27, pada: 4},
	}
	for _, test := range tests {
		got := nakshatraData(test.longitude)
		if got["key"] != test.key || got["pada"] != test.pada {
			t.Errorf("nakshatraData(%f) = key %v pada %v, want key %d pada %d",
				test.longitude, got["key"], got["pada"], test.key, test.pada)
		}
	}
}

func TestVimshottariPeriodsFollowNestingOption(t *testing.T) {
	start := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
	dasha := calculateVimshottari(start, 0, 2)
	periods := dasha["periods"].(map[string]any)
	ketu := periods["Ke"].(map[string]any)
	if ketu["type"] != "mahadasha" || ketu["nesting"] != 1 {
		t.Fatalf("first dasha = %#v", ketu)
	}
	subperiods, ok := ketu["periods"].(map[string]any)
	if !ok {
		t.Fatal("expected antardasha periods at nesting=2")
	}
	if _, ok := subperiods["Ke"]; !ok {
		t.Fatal("expected Ketu antardasha in Ketu mahadasha")
	}
	if _, ok := subperiods["Ve"]; !ok {
		t.Fatal("expected Venus antardasha in Ketu mahadasha")
	}

	shallow := calculateVimshottari(start, 0, 0)["periods"].(map[string]any)
	if _, ok := shallow["Ke"].(map[string]any)["periods"]; ok {
		t.Fatal("unexpected subperiods at nesting=0")
	}
}
