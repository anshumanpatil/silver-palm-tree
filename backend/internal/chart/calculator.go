package chart

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/anshumanpatil/jyotish-api/jyotish-golang-api/internal/ephemeris"
)

var ErrUnsupportedOption = errors.New("unsupported calculation option")

type Calculator interface {
	Calculate(context.Context, Input) (map[string]any, error)
}

type Input struct {
	LocalTime time.Time
	DST       time.Duration
	TimeZone  string
	Latitude  float64
	Longitude float64
	Ayanamsha string
	Vargas    []string
	InfoLevel []string
	Nesting   int
}

type SwissCalculator struct {
	provider ephemeris.Provider
}

func NewSwissCalculator(provider ephemeris.Provider) *SwissCalculator {
	return &SwissCalculator{provider: provider}
}

func (c *SwissCalculator) Calculate(ctx context.Context, input Input) (map[string]any, error) {
	if c.provider == nil {
		return nil, errors.New("ephemeris provider is not configured")
	}
	if !finite(input.Latitude) || input.Latitude < -90 || input.Latitude > 90 {
		return nil, fmt.Errorf("latitude must be between -90 and 90 degrees")
	}
	if !finite(input.Longitude) || input.Longitude < -180 || input.Longitude > 180 {
		return nil, fmt.Errorf("longitude must be between -180 and 180 degrees")
	}
	for _, info := range input.InfoLevel {
		if info != "ayanamsa" && info != "panchanga" && info != "ashtakavarga" {
			return nil, fmt.Errorf("%w: infolevel %q", ErrUnsupportedOption, info)
		}
	}

	vargas := normalizeVargas(input.Vargas)
	for _, varga := range vargas {
		if !supportedVarga(varga) {
			return nil, fmt.Errorf("%w: varga %q", ErrUnsupportedOption, varga)
		}
	}
	if input.Nesting < 0 || input.Nesting > 6 {
		return nil, fmt.Errorf("nesting must be between 0 and 6")
	}

	result, err := c.provider.Calculate(ctx, ephemeris.Request{
		TimeUTC:       input.LocalTime.Add(-input.DST).UTC(),
		LocalTime:     input.LocalTime.Add(-input.DST),
		Latitude:      input.Latitude,
		Longitude:     input.Longitude,
		Ayanamsha:     input.Ayanamsha,
		IncludeRising: contains(input.InfoLevel, "panchanga"),
	})
	if err != nil {
		return nil, err
	}

	d1 := assembleD1(result)
	d1.graha = addNakshatras(d1.graha)
	calculationTime := input.LocalTime.Add(-input.DST)
	chart := map[string]any{
		"user": map[string]any{
			"datetime":  calculationTime.Format("2006-01-02 15:04:05"),
			"time_zone": input.TimeZone,
			"latitude":  input.Latitude,
			"longitude": input.Longitude,
		},
		"graha":  d1.graha,
		"bhava":  d1.bhava,
		"houses": d1.houses,
		"lagna":  addLagnaNakshatras(d1.lagna),
		"dasha":  calculateVimshottari(calculationTime, result.Planets[ephemeris.Moon].Longitude, input.Nesting),
	}
	if contains(input.InfoLevel, "ayanamsa") {
		chart["ayanamsa"] = approximateLahiriAyanamsa(calculationTime)
	}
	if contains(input.InfoLevel, "panchanga") {
		chart["panchanga"] = calculatePanchanga(
			result,
			calculationTime,
		)
	}
	if contains(input.InfoLevel, "ashtakavarga") {
		ashtakavarga, err := calculateAshtakavarga(result)
		if err != nil {
			return nil, err
		}
		chart["ashtakavarga"] = ashtakavarga
	}
	vargaData := make(map[string]any)
	for _, varga := range vargas {
		if varga == "D1" {
			continue
		}
		vargaData[varga] = assembleVarga(result, varga)
	}
	if len(vargaData) > 0 {
		chart["varga"] = vargaData
	}
	return chart, nil
}

type vargaData struct {
	graha  map[string]any
	bhava  map[string]any
	houses map[string]any
	lagna  map[string]any
}

type chartPoint struct {
	longitude   float64
	latitude    float64
	speed       float64
	ascension   float64
	declination float64
}

var planetKeys = map[ephemeris.Body]string{
	ephemeris.Sun:      "Su",
	ephemeris.Moon:     "Mo",
	ephemeris.Mars:     "Ma",
	ephemeris.Mercury:  "Me",
	ephemeris.Jupiter:  "Ju",
	ephemeris.Venus:    "Ve",
	ephemeris.Saturn:   "Sa",
	ephemeris.TrueNode: "Ra",
}

func assembleD1(result ephemeris.Result) vargaData {
	graha := make(map[string]any, len(planetKeys)+1)
	points := make(map[string]chartPoint, len(planetKeys)+1)
	for body, key := range planetKeys {
		position := result.Planets[body]
		point := chartPoint{
			longitude:   position.Longitude,
			latitude:    position.Latitude,
			speed:       position.Speed,
			ascension:   position.Ascension,
			declination: position.Declination,
		}
		points[key] = point
		graha[key] = pointMap(point)
	}
	if rahu, ok := result.Planets[ephemeris.TrueNode]; ok {
		ketu := chartPoint{
			longitude:   normalizeLongitude(rahu.Longitude + 180),
			latitude:    -rahu.Latitude,
			speed:       rahu.Speed,
			ascension:   normalizeLongitude(rahu.Ascension + 180),
			declination: -rahu.Declination,
		}
		points["Ke"] = ketu
		graha["Ke"] = pointMap(ketu)
	}

	cusps := make([]chartPoint, len(result.Houses))
	bhava := make(map[string]any, len(result.Houses))
	houses := make(map[string]any, len(result.Houses))
	for i, house := range result.Houses {
		point := chartPoint{
			longitude:   house.Longitude,
			ascension:   house.Ascension,
			declination: house.Declination,
		}
		cusps[i] = point
		houseNumber := fmt.Sprint(i + 1)
		bhava[houseNumber] = pointMap(point)
	}
	for i, cusp := range cusps {
		houseNumber := fmt.Sprint(i + 1)
		occupants := make(map[string]any)
		for name, point := range points {
			if int(math.Floor(normalizeLongitude(point.longitude)/30)) == int(math.Floor(normalizeLongitude(cusp.longitude)/30)) {
				occupants[name] = pointMap(point)
			}
		}
		houses[houseNumber] = map[string]any{
			"graha": occupants,
		}
	}

	ascendant := chartPoint{
		longitude:   result.Ascendant.Longitude,
		ascension:   result.Ascendant.Ascension,
		declination: result.Ascendant.Declination,
	}
	midheaven := chartPoint{
		longitude:   result.Midheaven.Longitude,
		ascension:   result.Midheaven.Ascension,
		declination: result.Midheaven.Declination,
	}

	return vargaData{
		graha:  graha,
		bhava:  bhava,
		houses: houses,
		lagna: map[string]any{
			"Lg":  pointMap(ascendant),
			"MLg": pointMap(midheaven),
		},
	}
}

func assembleVarga(result ephemeris.Result, varga string) map[string]any {
	if varga == "D9" {
		return assembleD9(result)
	}
	division := vargaDivision(varga)
	graha := make(map[string]any, len(planetKeys)+1)
	for body, key := range planetKeys {
		position := result.Planets[body]
		graha[key] = vargaGraha(position.Longitude, position.Speed, division)
	}
	if rahu, ok := result.Planets[ephemeris.TrueNode]; ok {
		graha["Ke"] = vargaGraha(normalizeLongitude(rahu.Longitude+180), rahu.Speed, division)
	}

	bhava := make(map[string]any, len(result.Houses))
	if len(result.Houses) == 12 {
		firstSign, firstDegree, _ := vargaLocation(result.Houses[0].Longitude, division)
		for i := range result.Houses {
			sign := (firstSign+i-1)%12 + 1
			bhava[fmt.Sprint(i+1)] = map[string]any{
				"rashi":     sign,
				"degree":    firstDegree,
				"longitude": float64(sign-1)*30 + firstDegree,
			}
		}
	}

	lagna := map[string]any{
		"Lg":  vargaLagna(result.Ascendant.Longitude, division),
		"MLg": vargaLagna(result.Midheaven.Longitude, division),
	}
	return map[string]any{
		"graha": graha,
		"bhava": bhava,
		"lagna": lagna,
	}
}

func assembleD9(result ephemeris.Result) map[string]any {
	graha := make(map[string]any, len(planetKeys)+1)
	for body, key := range planetKeys {
		position := result.Planets[body]
		graha[key] = vargaGraha(position.Longitude, position.Speed, 9)
	}
	if rahu, ok := result.Planets[ephemeris.TrueNode]; ok {
		graha["Ke"] = vargaGraha(normalizeLongitude(rahu.Longitude+180), rahu.Speed, 9)
	}

	bhava := make(map[string]any, len(result.Houses))
	if len(result.Houses) == 12 {
		firstSign, firstDegree, _ := vargaLocation(result.Houses[0].Longitude, 9)
		for i := range result.Houses {
			sign := (firstSign+i-1)%12 + 1
			bhava[fmt.Sprint(i+1)] = map[string]any{
				"rashi":     sign,
				"degree":    firstDegree,
				"longitude": float64(sign-1)*30 + firstDegree,
			}
		}
	}
	return map[string]any{
		"graha": graha,
		"bhava": bhava,
		"lagna": map[string]any{
			"Lg":  vargaLagna(result.Ascendant.Longitude, 9),
			"MLg": vargaLagna(result.Midheaven.Longitude, 9),
		},
	}
}

func vargaGraha(longitude, speed float64, division int) map[string]any {
	sign, degree, transformedLongitude := vargaLocation(longitude, division)
	return map[string]any{
		"rashi":     sign,
		"degree":    degree,
		"speed":     speed,
		"longitude": transformedLongitude,
	}
}

func vargaLagna(longitude float64, division int) map[string]any {
	sign, degree, transformedLongitude := vargaLocation(longitude, division)
	return map[string]any{
		"rashi":     sign,
		"degree":    degree,
		"longitude": transformedLongitude,
	}
}

func vargaLocation(longitude float64, division int) (int, float64, float64) {
	transformedLongitude := transformVargaLongitude(longitude, division)
	sign := int(math.Floor(transformedLongitude/30)) + 1
	degree := math.Mod(transformedLongitude, 30)
	return sign, degree, transformedLongitude
}

func transformVargaLongitude(longitude float64, division int) float64 {
	longitude = normalizeLongitude(longitude)
	sign := int(math.Floor(longitude / 30))
	degree := math.Mod(longitude, 30)
	segmentSize := 30 / float64(division)
	segment := int(math.Floor(degree * float64(division) / 30))
	if segment >= division {
		segment = division - 1
	}
	remainder := degree - float64(segment)*segmentSize
	if math.Abs(remainder) < 1e-12 {
		remainder = 0
	}
	if remainder >= segmentSize && remainder-segmentSize < 1e-12 {
		remainder = 0
		segment++
		if segment == division {
			segment = division - 1
		}
	}
	vargaDegree := remainder * float64(division)
	signNumber := sign + 1

	switch division {
	case 2:
		if (degree < 15 && signNumber%2 == 1) || (degree >= 15 && signNumber%2 == 0) {
			signNumber = 5
		} else {
			signNumber = 4
		}
	case 3:
		signNumber = cycleSign(signNumber, []int{0, 4, 8}[segment])
	case 4:
		signNumber = cycleSign(signNumber, segment*3)
	case 7:
		offset := segment
		if signNumber%2 == 0 {
			offset += 6
		}
		signNumber = cycleSign(signNumber, offset)
	case 9:
		start := sign
		switch sign % 3 {
		case 1:
			start += 8
		case 2:
			start += 4
		}
		signNumber = cycleSign(start+1, segment)
	case 10:
		offset := segment
		if signNumber%2 == 0 {
			offset += 8
		}
		signNumber = cycleSign(signNumber, offset)
	case 12:
		signNumber = cycleSign(signNumber, segment)
	case 16:
		start := []int{1, 5, 9}[sign%3]
		signNumber = cycleSign(start, segment)
	case 20:
		start := []int{1, 9, 5}[sign%3]
		signNumber = cycleSign(start, segment)
	case 24:
		start := 5
		if signNumber%2 == 0 {
			start = 4
		}
		signNumber = cycleSign(start, segment)
	case 27:
		start := []int{1, 4, 7, 10}[sign%4]
		signNumber = cycleSign(start, segment)
	case 30:
		signNumber = d30Sign(signNumber, degree)
		vargaDegree = math.Mod(degree, 1) * 30
	case 40:
		start := 1
		if signNumber%2 == 0 {
			start = 7
		}
		signNumber = cycleSign(start, segment)
	case 45:
		start := []int{1, 5, 9}[sign%3]
		signNumber = cycleSign(start, segment)
	case 60:
		step := int(math.Floor(degree*2)) % 12
		signNumber = cycleSign(signNumber, step)
	default:
		return longitude
	}
	return normalizeLongitude(float64(signNumber-1)*30 + vargaDegree)
}

func d30Sign(sign int, degree float64) int {
	odd := sign%2 == 1
	bounds := []float64{5, 10, 18, 25, 30}
	rulers := [2][5]int{
		{1, 11, 9, 3, 7},
		{2, 6, 12, 10, 8},
	}
	polarity := 0
	if !odd {
		polarity = 1
	}
	for i, bound := range bounds {
		if degree < bound {
			return rulers[polarity][i]
		}
	}
	return rulers[polarity][4]
}

func cycleSign(start, offset int) int {
	return (start-1+offset)%12 + 1
}

func vargaDivision(varga string) int {
	var division int
	fmt.Sscanf(strings.TrimPrefix(varga, "D"), "%d", &division)
	return division
}

func supportedVarga(varga string) bool {
	switch varga {
	case "D1", "D2", "D3", "D4", "D7", "D9", "D10", "D12", "D16", "D20", "D24", "D27", "D30", "D40", "D45", "D60":
		return true
	default:
		return false
	}
}

func pointMap(point chartPoint) map[string]any {
	longitude := normalizeLongitude(point.longitude)
	sign := int(math.Floor(longitude/30)) + 1
	degree := math.Mod(longitude, 30)
	return map[string]any{
		"longitude":   longitude,
		"latitude":    point.latitude,
		"speed":       point.speed,
		"ascension":   point.ascension,
		"declination": point.declination,
		"rashi":       sign,
		"degree":      degree,
	}
}

func normalizeVargas(requested []string) []string {
	if len(requested) == 0 {
		return []string{"D1"}
	}
	seen := make(map[string]bool, len(requested))
	vargas := make([]string, 0, len(requested))
	for _, value := range requested {
		varga := strings.ToUpper(strings.TrimSpace(value))
		if varga != "" && !seen[varga] {
			seen[varga] = true
			vargas = append(vargas, varga)
		}
	}
	return vargas
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func normalizeLongitude(longitude float64) float64 {
	normalized := math.Mod(longitude, 360)
	if normalized < 0 {
		normalized += 360
	}
	return normalized
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func approximateLahiriAyanamsa(date time.Time) float64 {
	date = date.In(time.UTC)
	start := time.Date(285, time.January, 1, 0, 0, 0, 0, time.UTC)
	days := math.Abs(date.Sub(start).Hours() / 24)
	return days / 365.2425 * 360 / 25880
}

var nakshatraNames = [...]string{
	"Ashwini", "Bharani", "Krittika", "Rohini", "Mrigashirsha", "Ardra",
	"Punarvasu", "Pushya", "Ashlesha", "Magha", "Poorva Phalguni",
	"Uttara Phalguni", "Hasta", "Chitra", "Swati", "Vishakha", "Anuradha",
	"Jyeshtha", "Moola", "Purva Ashadha", "Uttara Ashadha", "Shravana",
	"Dhanishta", "Shatabhisha", "Purva Bhadrapada", "Uttara Bhadrapada", "Revati",
}

func nakshatraData(longitude float64) map[string]any {
	const width = 360.0 / 27
	position := normalizeLongitude(longitude)
	index := int(math.Floor(position / width))
	fraction := position/width - float64(index)
	left := (1 - fraction) * 100
	pada := int(math.Floor(fraction*4+1e-12)) + 1
	if pada > 4 {
		pada = 4
	}
	return map[string]any{
		"anga":    "nakshatra",
		"key":     index + 1,
		"name":    nakshatraNames[index],
		"ratio":   1,
		"abhijit": false,
		"left":    left,
		"pada":    pada,
	}
}

func addNakshatras(graha map[string]any) map[string]any {
	for key, value := range graha {
		point, ok := value.(map[string]any)
		if !ok {
			continue
		}
		longitude, ok := point["longitude"].(float64)
		if ok {
			point["nakshatra"] = nakshatraData(longitude)
			graha[key] = point
		}
	}
	return graha
}

func addLagnaNakshatras(lagna map[string]any) map[string]any {
	for key, value := range lagna {
		point, ok := value.(map[string]any)
		if !ok {
			continue
		}
		longitude, ok := point["longitude"].(float64)
		if ok {
			point["nakshatra"] = nakshatraData(longitude)
			lagna[key] = point
		}
	}
	return lagna
}

var tithiNames = [...]string{
	"Pratipad", "Dwitiya", "Tritiya", "Chaturthi", "Panchami",
	"Shashti", "Saptami", "Ashtami", "Navami", "Dashami",
	"Ekadashi", "Dwadashi", "Trayodashi", "Chaturdashi", "Purnima",
	"Pratipad", "Dwitiya", "Tritiya", "Chaturthi", "Panchami",
	"Shashti", "Saptami", "Ashtami", "Navami", "Dashami",
	"Ekadashi", "Dwadashi", "Trayodashi", "Chaturdashi", "Amavasya",
}

var yogaNames = [...]string{
	"Vishkambha", "Preeti", "Ayushman", "Soubhagya", "Shobhana",
	"Athiganda", "Sukarma", "Dhriti", "Shoola", "Ganda", "Vriddhi",
	"Dhruva", "Vyaghata", "Harshana", "Vajra", "Siddhi", "Vyateepat",
	"Vareeyana", "Parigha", "Shiva", "Siddha", "Sadhya", "Shubha",
	"Shukla", "Brahma", "Indra", "Vaidhriti",
}

var karanaNames = [...]string{
	"Bava", "Balava", "Kaulava", "Taitila", "Gara", "Vanija", "Vishti",
	"Shakuni", "Chatushpada", "Naga", "Kinstugna",
}

var varaGrahas = [...]string{"Su", "Mo", "Ma", "Me", "Ju", "Ve", "Sa"}
var varaNames = [...]string{"Ravivar", "Somavar", "Mangalavar", "Budhavar", "Guruvar", "Shukravar", "Shanivar"}

func calculatePanchanga(result ephemeris.Result, localTime time.Time) map[string]any {
	sunLongitude := normalizeLongitude(result.Planets[ephemeris.Sun].Longitude)
	moonLongitude := normalizeLongitude(result.Planets[ephemeris.Moon].Longitude)
	elongation := normalizeLongitude(moonLongitude - sunLongitude)

	tithiKey := int(math.Ceil(elongation / 12))
	if tithiKey == 0 {
		tithiKey = 30
	}
	tithiRemainder := math.Mod(elongation, 12)
	tithiLeft := (12 - tithiRemainder) * 100 / 12
	paksha := "shukla"
	if tithiKey > 15 {
		paksha = "krishna"
	}
	tithi := map[string]any{
		"anga":   "tithi",
		"key":    tithiKey,
		"name":   tithiNames[tithiKey-1],
		"paksha": paksha,
		"left":   tithiLeft,
	}

	yogaUnit := 360.0 / 27
	yogaLongitude := normalizeLongitude(sunLongitude + moonLongitude)
	yogaKey := int(math.Ceil(yogaLongitude / yogaUnit))
	if yogaKey == 0 {
		yogaKey = 27
	}
	yoga := map[string]any{
		"anga": "yoga",
		"key":  yogaKey,
		"name": yogaNames[yogaKey-1],
		"left": (yogaUnit - math.Mod(yogaLongitude, yogaUnit)) * 100 / yogaUnit,
	}

	karanaIndex := int(math.Floor(elongation / 6))
	karanaKey := 0
	switch {
	case karanaIndex == 0:
		karanaKey = 11
	case karanaIndex <= 56:
		karanaKey = (karanaIndex-1)%7 + 1
	case karanaIndex == 57:
		karanaKey = 8
	case karanaIndex == 58:
		karanaKey = 9
	default:
		karanaKey = 10
	}
	karanaLeft := (1 - math.Mod(elongation, 6)/6) * 100
	karana := map[string]any{
		"anga": "karana",
		"key":  karanaKey,
		"name": karanaNames[karanaKey-1],
		"left": karanaLeft,
	}

	solar := result.SolarDays
	currentSunrise := solar[1].Sunrise.In(localTime.Location())
	previousSunrise := solar[0].Sunrise.In(localTime.Location())
	nextSunrise := solar[2].Sunrise.In(localTime.Location())
	week := int(localTime.Weekday())
	start, end, varaWeek := currentSunrise, nextSunrise, week
	if localTime.Before(currentSunrise) {
		start, end = previousSunrise, currentSunrise
		varaWeek = (week + 6) % 7
	}
	dayDuration := end.Sub(start).Seconds()
	varaLeft := 0.0
	if dayDuration > 0 {
		varaLeft = end.Sub(localTime).Seconds() * 100 / dayDuration
	}
	vara := map[string]any{
		"anga": "vara",
		"key":  varaGrahas[varaWeek],
		"name": varaNames[varaWeek],
		"week": week,
		"left": varaLeft,
	}

	return map[string]any{
		"tithi":     tithi,
		"nakshatra": nakshatraData(moonLongitude),
		"yoga":      yoga,
		"vara":      vara,
		"karana":    karana,
	}
}

var dashaOrder = [...]string{"Su", "Mo", "Ma", "Ra", "Ju", "Sa", "Me", "Ke", "Ve"}
var dashaYears = map[string]int{
	"Su": 6, "Mo": 10, "Ma": 7, "Ra": 18, "Ju": 16,
	"Sa": 19, "Me": 17, "Ke": 7, "Ve": 20,
}
var dashaRulers = [...]string{
	"Ke", "Ve", "Su", "Mo", "Ma", "Ra", "Ju", "Sa", "Me",
	"Ke", "Ve", "Su", "Mo", "Ma", "Ra", "Ju", "Sa", "Me",
	"Ke", "Ve", "Su", "Mo", "Ma", "Ra", "Ju", "Sa", "Me",
}
var dashaTypes = [...]string{"mahadasha", "antardasha", "pratyantardasha", "sookshmadasha", "pranadasha", "dehadasha"}

const gregorianYearSeconds = 365.2425 * 24 * 60 * 60

func calculateVimshottari(localTime time.Time, moonLongitude float64, nesting int) map[string]any {
	moonNakshatra := nakshatraData(moonLongitude)
	starIndex := moonNakshatra["key"].(int) - 1
	startingRuler := dashaRulers[starIndex]
	duration := float64(120) * gregorianYearSeconds
	elapsed := math.Round(float64(dashaYears[startingRuler]) * gregorianYearSeconds * (100 - moonNakshatra["left"].(float64)) / 100)
	start := localTime.Add(-time.Duration(elapsed) * time.Second)
	root := map[string]any{
		"nesting":  0,
		"type":     "vimshottari",
		"key":      "",
		"duration": duration,
		"start":    start.Format("2006-01-02 15:04:05"),
		"end":      start.Add(time.Duration(math.Round(duration)) * time.Second).Format("2006-01-02 15:04:05"),
		"periods":  buildDashaPeriods(start, duration, startingRuler, 0, nesting),
	}
	return root
}

func buildDashaPeriods(start time.Time, duration float64, startingRuler string, level, maxNesting int) map[string]any {
	order := make([]string, 0, len(dashaOrder))
	startIndex := 0
	for i, graha := range dashaOrder {
		if graha == startingRuler {
			startIndex = i
			break
		}
	}
	for i := range dashaOrder {
		order = append(order, dashaOrder[(startIndex+i)%len(dashaOrder)])
	}

	periods := make(map[string]any, len(order))
	cursor := start
	for _, graha := range order {
		periodDuration := math.Round(duration * float64(dashaYears[graha]) / 120)
		end := cursor.Add(time.Duration(periodDuration) * time.Second)
		period := map[string]any{
			"nesting":  level + 1,
			"type":     dashaTypes[level],
			"key":      graha,
			"duration": int64(periodDuration),
			"start":    cursor.Format("2006-01-02 15:04:05"),
			"end":      end.Format("2006-01-02 15:04:05"),
		}
		if level+1 < maxNesting {
			period["periods"] = buildDashaPeriods(cursor, periodDuration, graha, level+1, maxNesting)
		}
		periods[graha] = period
		cursor = end
	}
	return periods
}
