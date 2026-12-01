package handlers

import (
	"context"
	"math"

	"github.com/project/user-service/internal/geo"
	"github.com/project/user-service/internal/models"
)

// fallbackRoadFactor approximates road distance from straight-line distance
// when Google Routes API is unavailable, times out, or has no key configured.
const fallbackRoadFactor = 1.3

// TripPrice is the single server-computed trip distance, duration, source, and
// fare produced for both booking/acceptance pricing and pre-booking quotes.
type TripPrice struct {
	Price          float64
	DistanceKM     float64
	DurationMin    int
	DistanceSource string
	SuggestedPrice *float64
	MinPrice       *float64
	MaxPrice       *float64
}

func (u *UserService) priceTrip(ctx context.Context, svc *models.Service, from, to models.Location) TripPrice {
	var geoClient *geo.Client
	if u != nil && u.geo != nil {
		geoClient = u.geo.client
	}
	return priceTripWithGeo(ctx, geoClient, svc, from, to)
}

func priceTripWithGeo(ctx context.Context, geoClient *geo.Client, svc *models.Service, from, to models.Location) TripPrice {
	var distKM float64
	var durationMin int
	source := models.DistanceSourceEstimate

	if geoClient != nil {
		if route, err := geoClient.ComputeRoute(ctx, from.Latitude, from.Longitude, to.Latitude, to.Longitude); err == nil {
			distKM = roundDistanceKM(route.DistanceKM())
			durationMin = route.DurationMinutes()
			source = models.DistanceSourceRoad
		}
	}
	if source == models.DistanceSourceEstimate {
		straight := haversineKm(from.Latitude, from.Longitude, to.Latitude, to.Longitude)
		distKM = roundDistanceKM(straight * fallbackRoadFactor)
		durationMin = models.EstimateDurationMinutes(distKM)
	}

	price := roundMoney(svc.TenantBasePrice + (distKM * svc.TenantPricePerKM))
	res := TripPrice{
		Price:          price,
		DistanceKM:     distKM,
		DurationMin:    durationMin,
		DistanceSource: source,
	}
	if svc.Category == "transport" {
		suggested := price
		minP := 0.5 * suggested
		maxP := 1.5 * suggested
		res.SuggestedPrice = &suggested
		res.MinPrice = &minP
		res.MaxPrice = &maxP
	}
	return res
}

func roundDistanceKM(km float64) float64 {
	return math.Round(km*1000) / 1000
}
