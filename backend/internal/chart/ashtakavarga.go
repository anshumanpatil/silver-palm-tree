package chart

import (
	"fmt"
	"math"

	"github.com/anshumanpatil/jyotish-api/jyotish-golang-api/internal/ephemeris"
)

var ashtakavargaRules = map[string]map[string][]int{
	"Su": {
		"Su": {1, 2, 4, 7, 8, 9, 10, 11}, "Mo": {3, 6, 10, 11},
		"Ma": {1, 2, 4, 7, 8, 9, 10, 11}, "Me": {3, 5, 6, 9, 10, 11, 12},
		"Ju": {5, 6, 9, 11}, "Ve": {6, 7, 12},
		"Sa": {1, 2, 4, 7, 8, 9, 10, 11}, "Lg": {3, 4, 6, 10, 11, 12},
	},
	"Mo": {
		"Su": {3, 6, 7, 8, 10, 11}, "Mo": {1, 3, 6, 7, 9, 10, 11},
		"Ma": {2, 3, 5, 6, 10, 11}, "Me": {1, 3, 4, 5, 7, 8, 10, 11},
		"Ju": {1, 2, 4, 7, 8, 10, 11}, "Ve": {3, 4, 5, 7, 9, 10, 11},
		"Sa": {3, 5, 6, 11}, "Lg": {3, 6, 10, 11},
	},
	"Ma": {
		"Su": {3, 5, 6, 10, 11}, "Mo": {3, 6, 11},
		"Ma": {1, 2, 4, 7, 8, 10, 11}, "Me": {3, 5, 6, 11},
		"Ju": {6, 10, 11, 12}, "Ve": {6, 8, 11, 12},
		"Sa": {1, 4, 7, 8, 9, 10, 11}, "Lg": {1, 3, 6, 10, 11},
	},
	"Me": {
		"Su": {5, 6, 9, 11, 12}, "Mo": {2, 4, 6, 8, 10, 11},
		"Ma": {1, 2, 4, 7, 8, 9, 10, 11}, "Me": {1, 3, 5, 6, 9, 10, 11, 12},
		"Ju": {6, 8, 11, 12}, "Ve": {1, 2, 3, 4, 5, 8, 9, 11},
		"Sa": {1, 2, 4, 7, 8, 9, 10, 11}, "Lg": {1, 2, 4, 6, 8, 10, 11},
	},
	"Ju": {
		"Su": {1, 2, 3, 4, 7, 8, 9, 10, 11}, "Mo": {2, 5, 7, 9, 11},
		"Ma": {1, 2, 4, 7, 8, 10, 11}, "Me": {1, 2, 4, 5, 6, 9, 10, 11},
		"Ju": {1, 2, 3, 4, 7, 8, 10, 11}, "Ve": {2, 5, 6, 9, 10, 11},
		"Sa": {3, 5, 6, 12}, "Lg": {1, 2, 4, 5, 6, 7, 9, 10, 11},
	},
	"Ve": {
		"Su": {8, 11, 12}, "Mo": {1, 2, 3, 4, 5, 8, 9, 11, 12},
		"Ma": {3, 4, 6, 9, 11, 12}, "Me": {3, 5, 6, 9, 11},
		"Ju": {5, 8, 9, 10, 11}, "Ve": {1, 2, 3, 4, 5, 8, 9, 10, 11},
		"Sa": {3, 4, 5, 8, 9, 10, 11}, "Lg": {1, 2, 3, 4, 5, 8, 9, 11},
	},
	"Sa": {
		"Su": {1, 2, 4, 7, 8, 10, 11}, "Mo": {3, 6, 11},
		"Ma": {3, 5, 6, 10, 11, 12}, "Me": {6, 8, 9, 10, 11, 12},
		"Ju": {5, 6, 11, 12}, "Ve": {6, 11, 12},
		"Sa": {3, 5, 6, 11}, "Lg": {1, 3, 4, 6, 10, 11},
	},
	"Lg": {
		"Su": {3, 4, 6, 10, 11, 12}, "Mo": {3, 6, 10, 11, 12},
		"Ma": {1, 3, 6, 10, 11}, "Me": {1, 2, 4, 6, 8, 10, 11},
		"Ju": {1, 2, 4, 5, 6, 7, 9, 10, 11}, "Ve": {1, 2, 3, 4, 5, 8, 9},
		"Sa": {1, 3, 4, 6, 10, 11}, "Lg": {3, 6, 10, 11},
	},
}

var ashtakavargaBodies = []string{"Su", "Mo", "Ma", "Me", "Ju", "Ve", "Sa", "Lg"}
var ashtakavargaPlanets = map[string]ephemeris.Body{
	"Su": ephemeris.Sun, "Mo": ephemeris.Moon, "Ma": ephemeris.Mars,
	"Me": ephemeris.Mercury, "Ju": ephemeris.Jupiter, "Ve": ephemeris.Venus,
	"Sa": ephemeris.Saturn,
}

func calculateAshtakavarga(result ephemeris.Result) (map[string]any, error) {
	signs := make(map[string]int, len(ashtakavargaBodies))
	for key, body := range ashtakavargaPlanets {
		position, exists := result.Planets[body]
		if !exists || !finite(position.Longitude) {
			return nil, fmt.Errorf("ashtakavarga requires a valid %s longitude", key)
		}
		signs[key] = int(math.Floor(normalizeLongitude(position.Longitude)/30)) + 1
	}
	if !finite(result.Ascendant.Longitude) {
		return nil, fmt.Errorf("ashtakavarga requires a valid ascendant longitude")
	}
	signs["Lg"] = int(math.Floor(normalizeLongitude(result.Ascendant.Longitude)/30)) + 1

	bhinn := make(map[string]any, 7)
	for _, target := range ashtakavargaBodies[:7] {
		ruleSet := ashtakavargaRules[target]
		signTotals := make(map[int]int, 12)
		for sign := 1; sign <= 12; sign++ {
			total := 0
			for _, contributor := range ashtakavargaBodies {
				distance := (sign-signs[contributor]+12)%12 + 1
				for _, beneficDistance := range ruleSet[contributor] {
					if distance == beneficDistance {
						total++
						break
					}
				}
			}
			signTotals[sign] = total
		}
		bhinn[target] = signTotals
	}
	return bhinn, nil
}
