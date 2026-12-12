package ephemeris

import (
	"context"
	"time"
)

type Body string

const (
	Sun      Body = "sun"
	Moon     Body = "moon"
	Mars     Body = "mars"
	Mercury  Body = "mercury"
	Jupiter  Body = "jupiter"
	Venus    Body = "venus"
	Saturn   Body = "saturn"
	TrueNode Body = "true_node"
)

type Request struct {
	TimeUTC       time.Time
	LocalTime     time.Time
	Latitude      float64
	Longitude     float64
	Ayanamsha     string
	IncludeRising bool
}

type Position struct {
	Longitude   float64
	Latitude    float64
	Speed       float64
	Ascension   float64
	Declination float64
}

type HousePosition struct {
	Longitude   float64
	Ascension   float64
	Declination float64
}

type SolarDay struct {
	Sunrise time.Time
	Sunset  time.Time
}

type Result struct {
	Planets   map[Body]Position
	Houses    [12]HousePosition
	Ascendant Position
	Midheaven Position
	SolarDays [3]SolarDay
}

type Provider interface {
	Calculate(context.Context, Request) (Result, error)
}
