package handlers

import (
	"context"
	"errors"
	"log"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/project/user-service/internal/geo"
	"github.com/project/user-service/internal/models"
)

// fallbackRoadFactor approximates road distance from straight-line distance
// when Google Routes API is unavailable, times out, or has no key configured.
const fallbackRoadFactor = 1.3

const (
	fallbackReasonUnavailable = "unavailable"
	fallbackReasonTimeout     = "timeout"
	fallbackReasonRateLimited = "rate-limited"
	fallbackReasonUpstream    = "upstream"

	fallbackLogInterval = time.Minute
)

type fallbackLogger struct {
	mu       sync.Mutex
	now      func() time.Time
	lastSent map[string]time.Time
	emit     func(reason string)
}

func newFallbackLogger(now func() time.Time, emit func(reason string)) *fallbackLogger {
	if now == nil {
		now = time.Now
	}
	if emit == nil {
		emit = func(reason string) {
			log.Printf("[USER] Routes API fallback to 1.3x straight-line estimate (reason=%s)", reason)
		}
	}
	return &fallbackLogger{
		now:      now,
		lastSent: make(map[string]time.Time),
		emit:     emit,
	}
}

func (l *fallbackLogger) log(reason string) {
	if l == nil || reason == "" {
		return
	}
	now := l.now()
	l.mu.Lock()
	last, seen := l.lastSent[reason]
	if seen && now.Sub(last) < fallbackLogInterval {
		l.mu.Unlock()
		return
	}
	l.lastSent[reason] = now
	l.mu.Unlock()
	l.emit(reason)
}

var defaultTripFallbackLogger = newFallbackLogger(nil, nil)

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
	return priceTripWithGeoAndLogger(ctx, geoClient, svc, from, to, defaultTripFallbackLogger)
}

func priceTripWithGeo(ctx context.Context, geoClient *geo.Client, svc *models.Service, from, to models.Location) TripPrice {
	return priceTripWithGeoAndLogger(ctx, geoClient, svc, from, to, defaultTripFallbackLogger)
}

func priceTripWithGeoAndLogger(
	ctx context.Context,
	geoClient *geo.Client,
	svc *models.Service,
	from, to models.Location,
	fbLog *fallbackLogger,
) TripPrice {
	var distKM float64
	var durationMin int
	source := models.DistanceSourceEstimate
	fallbackReason := fallbackReasonUnavailable

	if geoClient != nil {
		route, err := geoClient.ComputeRoute(ctx, from.Latitude, from.Longitude, to.Latitude, to.Longitude)
		if err == nil {
			distKM = roundDistanceKM(route.DistanceKM())
			durationMin = route.DurationMinutes()
			source = models.DistanceSourceRoad
			fallbackReason = ""
		} else {
			fallbackReason = classifyRoutesFallbackReason(err)
		}
	}
	if source == models.DistanceSourceEstimate {
		fbLog.log(fallbackReason)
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

func classifyRoutesFallbackReason(err error) string {
	if errors.Is(err, geo.ErrUnavailable) {
		return fallbackReasonUnavailable
	}
	if errors.Is(err, geo.ErrRateLimited) {
		return fallbackReasonRateLimited
	}
	msg := strings.ToLower(err.Error())
	if errors.Is(err, context.DeadlineExceeded) ||
		strings.Contains(msg, "context deadline exceeded") ||
		strings.Contains(msg, "timeout") {
		return fallbackReasonTimeout
	}
	return fallbackReasonUpstream
}
