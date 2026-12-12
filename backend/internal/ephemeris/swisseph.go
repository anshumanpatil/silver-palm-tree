package ephemeris

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	swisseph "github.com/tejzpr/go-swisseph"
)

var swissEphemerisMu sync.Mutex

type SwissProvider struct {
	ephemerisPath string
}

func NewSwissProvider(ephemerisPath string) *SwissProvider {
	return &SwissProvider{ephemerisPath: ephemerisPath}
}

func (p *SwissProvider) Calculate(ctx context.Context, request Request) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if request.TimeUTC.IsZero() {
		return Result{}, fmt.Errorf("calculation time must be set")
	}
	if !isFinite(request.Latitude) || request.Latitude < -90 || request.Latitude > 90 {
		return Result{}, fmt.Errorf("latitude must be between -90 and 90 degrees")
	}
	if !isFinite(request.Longitude) || request.Longitude < -180 || request.Longitude > 180 {
		return Result{}, fmt.Errorf("longitude must be between -180 and 180 degrees")
	}

	siderealMode, err := siderealMode(request.Ayanamsha)
	if err != nil {
		return Result{}, err
	}

	utc := request.TimeUTC.UTC()
	hour := float64(utc.Hour()) +
		float64(utc.Minute())/60 +
		float64(utc.Second())/3600 +
		float64(utc.Nanosecond())/3.6e12
	julianDay := swisseph.Julday(
		int32(utc.Year()),
		int32(utc.Month()),
		int32(utc.Day()),
		hour,
		swisseph.GregCal,
	)

	// Swiss Ephemeris uses process-global settings, so protect setting and
	// calculation as one critical section even across multiple providers.
	swissEphemerisMu.Lock()
	defer swissEphemerisMu.Unlock()

	swisseph.SetEphePath(p.ephemerisPath)
	swisseph.SetSidMode(siderealMode, 0, 0)

	result := Result{Planets: make(map[Body]Position, len(swissBodies))}
	for _, body := range swissBodies {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}

		ecliptic := swisseph.CalcUT(
			julianDay,
			body.id,
			swisseph.FlagSwieph|swisseph.FlagSpeed|swisseph.FlagSidereal,
		)
		if err := calculationError("planet "+string(body.name), ecliptic); err != nil {
			return Result{}, err
		}
		equatorial := swisseph.CalcUT(
			julianDay,
			body.id,
			swisseph.FlagSwieph|swisseph.FlagEquatorial,
		)
		if err := calculationError("equatorial coordinates for "+string(body.name), equatorial); err != nil {
			return Result{}, err
		}

		result.Planets[body.name] = Position{
			Longitude:   ecliptic.Data[0],
			Latitude:    ecliptic.Data[1],
			Speed:       ecliptic.Data[3],
			Ascension:   equatorial.Data[0],
			Declination: equatorial.Data[1],
		}
	}

	houses := swisseph.HousesEx(
		julianDay,
		swisseph.FlagSidereal,
		request.Latitude,
		request.Longitude,
		'a',
	)
	if houses.Flag < 0 {
		return Result{}, fmt.Errorf("calculate house cusps: Swiss Ephemeris returned flag %d", houses.Flag)
	}
	if len(houses.Houses) != len(result.Houses) || len(houses.Points) <= swisseph.MC {
		return Result{}, fmt.Errorf(
			"calculate house cusps: unexpected result dimensions (houses=%d, points=%d)",
			len(houses.Houses),
			len(houses.Points),
		)
	}

	obliquity := meanObliquity(julianDay)
	for i, cusp := range houses.Houses {
		raDec := eclipticToEquatorial(cusp, 0, obliquity)
		result.Houses[i] = HousePosition{
			Longitude:   cusp,
			Ascension:   raDec[0],
			Declination: raDec[1],
		}
	}
	result.Ascendant = Position{
		Longitude:   houses.Points[swisseph.Asc],
		Ascension:   eclipticToEquatorial(houses.Points[swisseph.Asc], 0, obliquity)[0],
		Declination: eclipticToEquatorial(houses.Points[swisseph.Asc], 0, obliquity)[1],
	}
	result.Midheaven = Position{
		Longitude:   houses.Points[swisseph.MC],
		Ascension:   eclipticToEquatorial(houses.Points[swisseph.MC], 0, obliquity)[0],
		Declination: eclipticToEquatorial(houses.Points[swisseph.MC], 0, obliquity)[1],
	}

	if request.IncludeRising {
		localTime := request.LocalTime
		if localTime.IsZero() {
			localTime = request.TimeUTC
		}
		localDate := time.Date(localTime.Year(), localTime.Month(), localTime.Day(), 0, 0, 0, 0, localTime.Location())
		for i, offset := range []int{-1, 0, 1} {
			dayStartUTC := localDate.AddDate(0, 0, offset).UTC()
			dayStartJD := julianDayAt(dayStartUTC)
			sunrise := swisseph.RiseTrans(
				dayStartJD,
				swisseph.Sun,
				"",
				swisseph.FlagSwieph,
				swisseph.CalcRise|swisseph.BitHinduRising,
				[3]float64{request.Longitude, request.Latitude, 0},
				0,
				15,
			)
			if sunrise.Flag < 0 {
				return Result{}, fmt.Errorf("calculate sunrise for %s: %s", dayStartUTC.Format("2006-01-02"), sunrise.Error)
			}
			sunset := swisseph.RiseTrans(
				dayStartJD,
				swisseph.Sun,
				"",
				swisseph.FlagSwieph,
				swisseph.CalcSet|swisseph.BitHinduRising,
				[3]float64{request.Longitude, request.Latitude, 0},
				0,
				15,
			)
			if sunset.Flag < 0 {
				return Result{}, fmt.Errorf("calculate sunset for %s: %s", dayStartUTC.Format("2006-01-02"), sunset.Error)
			}
			result.SolarDays[i] = SolarDay{
				Sunrise: timeFromJulianDay(sunrise.Time),
				Sunset:  timeFromJulianDay(sunset.Time),
			}
		}
	}

	return result, nil
}

type planet struct {
	name Body
	id   int32
}

var swissBodies = [...]planet{
	{name: Sun, id: swisseph.Sun},
	{name: Moon, id: swisseph.Moon},
	{name: Mars, id: swisseph.Mars},
	{name: Mercury, id: swisseph.Mercury},
	{name: Jupiter, id: swisseph.Jupiter},
	{name: Venus, id: swisseph.Venus},
	{name: Saturn, id: swisseph.Saturn},
	{name: TrueNode, id: swisseph.TrueNode},
}

func siderealMode(name string) (int32, error) {
	normalized := strings.NewReplacer("-", "", "_", "", " ", "").Replace(strings.ToLower(name))
	switch normalized {
	case "", "lahiri":
		return swisseph.SidmLahiri, nil
	case "deluce":
		return swisseph.SidmDeluce, nil
	case "fagan", "faganbradley":
		return swisseph.SidmFaganBradley, nil
	case "jnbhasin":
		return swisseph.SidmJNBhasin, nil
	case "krishnamurti":
		return swisseph.SidmKrishnamurti, nil
	case "djwhalkhul":
		return swisseph.SidmDjwhalKhul, nil
	case "raman":
		return swisseph.SidmRaman, nil
	case "sassanian":
		return swisseph.SidmSassanian, nil
	case "ushashashi":
		return swisseph.SidmUshashashi, nil
	case "yukteshwar":
		return swisseph.SidmYukteshwar, nil
	default:
		return 0, fmt.Errorf("unsupported ayanamsha %q", name)
	}
}

func calculationError(operation string, result swisseph.CalcResult) error {
	if result.Flag < 0 {
		if result.Error != "" {
			return fmt.Errorf("%s: %s", operation, result.Error)
		}
		return fmt.Errorf("%s: Swiss Ephemeris returned flag %d", operation, result.Flag)
	}
	if result.Flag&swisseph.FlagSwieph == 0 {
		return fmt.Errorf("%s: Swiss Ephemeris files were not used (actual flags %d)", operation, result.Flag)
	}
	if len(result.Data) < 4 {
		return fmt.Errorf("%s: Swiss Ephemeris returned %d values, want at least 4", operation, len(result.Data))
	}
	return nil
}

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func meanObliquity(julianDay float64) float64 {
	centuries := (julianDay - 2451545.0) / 36525
	arcseconds := 84381.448 -
		46.8150*centuries -
		0.00059*centuries*centuries +
		0.001813*centuries*centuries*centuries
	return arcseconds / 3600
}

func julianDayAt(utc time.Time) float64 {
	utc = utc.UTC()
	hour := float64(utc.Hour()) +
		float64(utc.Minute())/60 +
		float64(utc.Second())/3600 +
		float64(utc.Nanosecond())/3.6e12
	return swisseph.Julday(
		int32(utc.Year()),
		int32(utc.Month()),
		int32(utc.Day()),
		hour,
		swisseph.GregCal,
	)
}

func timeFromJulianDay(julianDay float64) time.Time {
	unixNanoseconds := int64(math.Round((julianDay - 2440587.5) * 86400 * 1e9))
	return time.Unix(0, unixNanoseconds).UTC()
}

func eclipticToEquatorial(longitude, latitude, obliquity float64) [2]float64 {
	lambda := longitude * math.Pi / 180
	beta := latitude * math.Pi / 180
	epsilon := obliquity * math.Pi / 180

	ascension := math.Atan2(
		math.Sin(lambda)*math.Cos(epsilon)-math.Tan(beta)*math.Sin(epsilon),
		math.Cos(lambda),
	) * 180 / math.Pi
	if ascension < 0 {
		ascension += 360
	}
	declination := math.Asin(
		math.Sin(beta)*math.Cos(epsilon)+math.Cos(beta)*math.Sin(epsilon)*math.Sin(lambda),
	) * 180 / math.Pi

	return [2]float64{ascension, declination}
}
