package ephemeris

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestSwissProviderCalculatesSiderealPositions(t *testing.T) {
	provider := NewSwissProvider(repositoryEphemerisPath(t))
	result, err := provider.Calculate(context.Background(), Request{
		TimeUTC:   time.Date(2023, time.December, 25, 8, 30, 0, 0, time.UTC),
		Latitude:  37.28077,
		Longitude: 49.583057,
		Ayanamsha: "Lahiri",
	})
	if err != nil {
		t.Fatalf("Calculate() error = %v", err)
	}

	sun, ok := result.Planets[Sun]
	if !ok {
		t.Fatal("Sun position is missing")
	}
	if !isFinite(sun.Longitude) || sun.Longitude < 0 || sun.Longitude >= 360 {
		t.Errorf("Sun longitude = %v, want finite value in [0, 360)", sun.Longitude)
	}
	if !isFinite(sun.Ascension) || !isFinite(sun.Declination) {
		t.Errorf("invalid equatorial Sun position: %+v", sun)
	}
	if len(result.Planets) != 8 {
		t.Errorf("planet count = %d, want 8", len(result.Planets))
	}
	for i, house := range result.Houses {
		if !isFinite(house.Longitude) || house.Longitude < 0 || house.Longitude >= 360 {
			t.Errorf("house %d longitude = %v, want finite value in [0, 360)", i+1, house.Longitude)
		}
	}
	if !isFinite(result.Ascendant.Longitude) || !isFinite(result.Midheaven.Longitude) {
		t.Errorf("invalid angles: ascendant=%+v midheaven=%+v", result.Ascendant, result.Midheaven)
	}
}

func TestSwissProviderAcrossEphemerisSegments(t *testing.T) {
	provider := NewSwissProvider(repositoryEphemerisPath(t))
	for _, year := range []int{500, 1100, 1700, 2024, 2500} {
		t.Run(time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC).Format("2006"), func(t *testing.T) {
			_, err := provider.Calculate(context.Background(), Request{
				TimeUTC:   time.Date(year, 6, 15, 12, 0, 0, 0, time.UTC),
				Latitude:  28.6139,
				Longitude: 77.209,
				Ayanamsha: "lahiri",
			})
			if err != nil {
				t.Fatalf("Calculate() for year %d: %v", year, err)
			}
		})
	}
}

func TestSwissProviderDefaultsToLahiri(t *testing.T) {
	provider := NewSwissProvider(repositoryEphemerisPath(t))
	request := Request{
		TimeUTC:   time.Date(2023, time.December, 25, 8, 30, 0, 0, time.UTC),
		Latitude:  37.28077,
		Longitude: 49.583057,
	}

	defaultResult, err := provider.Calculate(context.Background(), request)
	if err != nil {
		t.Fatalf("Calculate() with default ayanamsha error = %v", err)
	}
	request.Ayanamsha = "lahiri"
	explicitResult, err := provider.Calculate(context.Background(), request)
	if err != nil {
		t.Fatalf("Calculate() with Lahiri error = %v", err)
	}
	if got, want := defaultResult.Planets[Sun].Longitude, explicitResult.Planets[Sun].Longitude; got != want {
		t.Errorf("default Sun longitude = %.12f, Lahiri longitude = %.12f", got, want)
	}
}

func TestSwissProviderRejectsInvalidRequest(t *testing.T) {
	provider := NewSwissProvider(repositoryEphemerisPath(t))
	validRequest := Request{
		TimeUTC:   time.Date(2023, time.December, 25, 8, 30, 0, 0, time.UTC),
		Latitude:  37,
		Longitude: 49,
	}

	tests := []struct {
		name    string
		request Request
	}{
		{
			name: "missing time",
		},
		{
			name: "latitude out of range",
			request: Request{
				TimeUTC:   validRequest.TimeUTC,
				Latitude:  91,
				Longitude: 49,
			},
		},
		{
			name: "longitude out of range",
			request: Request{
				TimeUTC:   validRequest.TimeUTC,
				Latitude:  37,
				Longitude: 181,
			},
		},
		{
			name: "unsupported ayanamsha",
			request: Request{
				TimeUTC:   validRequest.TimeUTC,
				Latitude:  37,
				Longitude: 49,
				Ayanamsha: "unknown",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := provider.Calculate(context.Background(), test.request); err == nil {
				t.Fatal("Calculate() error = nil, want validation error")
			}
		})
	}
}

func TestSwissProviderHonorsCancelledContext(t *testing.T) {
	provider := NewSwissProvider(repositoryEphemerisPath(t))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := provider.Calculate(ctx, Request{
		TimeUTC:   time.Date(2023, time.December, 25, 8, 30, 0, 0, time.UTC),
		Latitude:  37,
		Longitude: 49,
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Calculate() error = %v, want context.Canceled", err)
	}
}

func TestSwissProviderRequiresSwissEphemerisFiles(t *testing.T) {
	provider := NewSwissProvider(filepath.Join(t.TempDir(), "missing-ephemeris"))
	_, err := provider.Calculate(context.Background(), Request{
		TimeUTC:   time.Date(2023, time.December, 25, 8, 30, 0, 0, time.UTC),
		Latitude:  37,
		Longitude: 49,
	})
	if err == nil {
		t.Fatal("Calculate() error = nil, want missing ephemeris data error")
	}
}

func TestSwissProviderSerializesGlobalSiderealSettings(t *testing.T) {
	provider := NewSwissProvider(repositoryEphemerisPath(t))
	ayanamshas := []string{"Lahiri", "Raman", "Fagan", "Krishnamurti"}
	errors := make(chan error, len(ayanamshas))

	for _, ayanamsha := range ayanamshas {
		go func(ayanamsha string) {
			_, err := provider.Calculate(context.Background(), Request{
				TimeUTC:   time.Date(2023, time.December, 25, 8, 30, 0, 0, time.UTC),
				Latitude:  37,
				Longitude: 49,
				Ayanamsha: ayanamsha,
			})
			errors <- err
		}(ayanamsha)
	}

	for range ayanamshas {
		if err := <-errors; err != nil {
			t.Errorf("Calculate() error = %v", err)
		}
	}
}

func repositoryEphemerisPath(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve test source path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "swiss--eph", "swetest", "sweph"))
}
