import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../../l10n/l10n.dart';
import '../../models/job.dart';
import '../../providers/marketplace_provider.dart';
import '../../ui/qd_ui.dart';
import '../api_client.dart';

/// Server-computed pre-booking trip quote returned by `POST /users/jobs/quote`.
///
/// Results are never cached client-side per Google Maps Platform Terms of Service.
@immutable
class TripQuote {
  const TripQuote({
    required this.price,
    required this.distanceKm,
    required this.durationMin,
    required this.distanceSource,
    this.suggestedPrice,
    this.minPrice,
    this.maxPrice,
  });

  final double price;
  final double distanceKm;
  final int durationMin;

  /// `"road"` from Google Routes API, or `"estimate"` (1.3× straight-line fallback).
  final String distanceSource;
  final double? suggestedPrice;
  final double? minPrice;
  final double? maxPrice;

  bool get isEstimate => distanceSource.trim().toLowerCase() == 'estimate';

  factory TripQuote.fromJson(Map<String, dynamic> json) => TripQuote(
        price: (json['price'] as num).toDouble(),
        distanceKm: (json['distance_km'] as num).toDouble(),
        durationMin: (json['duration_min'] as num).toInt(),
        distanceSource: (json['distance_source'] as String?) ?? 'estimate',
        suggestedPrice: (json['suggested_price'] as num?)?.toDouble(),
        minPrice: (json['min_price'] as num?)?.toDouble(),
        maxPrice: (json['max_price'] as num?)?.toDouble(),
      );
}

/// Client interface for `POST /users/jobs/quote`.
abstract class TripQuoteService {
  const TripQuoteService();

  Future<TripQuote> quote({
    required String serviceId,
    required double fromLat,
    required double fromLng,
    required double toLat,
    required double toLng,
  });
}

/// Production [TripQuoteService] backed by [ApiClient].
class ApiTripQuoteService extends TripQuoteService {
  const ApiTripQuoteService(this.apiClient);

  final ApiClient apiClient;

  @override
  Future<TripQuote> quote({
    required String serviceId,
    required double fromLat,
    required double fromLng,
    required double toLat,
    required double toLng,
  }) async {
    final res = await apiClient.post('/users/jobs/quote', {
      'service_id': serviceId,
      'location': {'latitude': fromLat, 'longitude': fromLng},
      'destination': {'latitude': toLat, 'longitude': toLng},
    });
    if (res is Map<String, dynamic>) {
      return TripQuote.fromJson(res);
    }
    if (res is Map) {
      return TripQuote.fromJson(Map<String, dynamic>.from(res));
    }
    throw ApiClientException('Invalid quote response');
  }
}

/// Supplies [TripQuoteService] to booking widgets (swapped in widget tests).
class TripQuoteScope extends InheritedWidget {
  const TripQuoteScope({
    super.key,
    required this.service,
    required super.child,
  });

  final TripQuoteService? service;

  static TripQuoteService? maybeOf(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<TripQuoteScope>()?.service;

  @override
  bool updateShouldNotify(TripQuoteScope oldWidget) =>
      service != oldWidget.service;
}

/// Resolves the active [TripQuoteService] from [TripQuoteScope] or the live
/// [MarketplaceProvider.apiClient]. Returns null in test harnesses where
/// `FakeMarketplace` leaves `apiClient` unimplemented.
TripQuoteService? resolveTripQuoteService(
  BuildContext context,
  MarketplaceProvider marketplace,
) {
  final scoped = TripQuoteScope.maybeOf(context);
  if (scoped != null) return scoped;
  try {
    return ApiTripQuoteService(marketplace.apiClient);
  } on NoSuchMethodError {
    return null;
  }
}

final NumberFormat _kmFormat = NumberFormat('#,##0.#', 'en');
final NumberFormat _minFormat = NumberFormat('#,##0', 'en');

/// Formats trip distance and duration (e.g. `"12.4 km · 25 min"` or
/// `"12.4 km · 25 min (approx.)"` in EN and `"12.4 كم · 25 دقيقة"` in AR) using
/// the app's Western digit number formatting.
String formatTripDistanceDuration(
  AppLocalizations l10n,
  double distanceKm,
  int durationMin, {
  bool approx = false,
}) {
  final km = _kmFormat.format(distanceKm);
  final min = _minFormat.format(durationMin);
  return approx
      ? l10n.tripDistanceDurationApprox(km, min)
      : l10n.tripDistanceDuration(km, min);
}

/// Formats a persisted [Job]'s road/estimate distance and ETA when present, or
/// returns null on legacy or unpriced jobs (hiding the label).
String? formatJobDistanceDuration(AppLocalizations l10n, Job job) {
  final km = job.distanceKm;
  final minutes = job.durationMin;
  if (km == null || minutes == null) return null;
  return formatTripDistanceDuration(
    l10n,
    km,
    minutes,
    approx: job.distanceSource?.trim().toLowerCase() == 'estimate',
  );
}

/// Compact row displaying formatted distance and ETA across booking,
/// courier, and customer order screens.
class TripDistanceEtaRow extends StatelessWidget {
  const TripDistanceEtaRow({super.key, required this.text});

  final String text;

  @override
  Widget build(BuildContext context) {
    final c = QdColors.of(context);
    return Row(
      children: [
        Icon(Icons.route_outlined, size: 16, color: c.textSecondary),
        const SizedBox(width: QdSpace.x2),
        Expanded(
          child: Text(
            text,
            style: QdText.secondary.copyWith(color: c.textPrimary),
          ),
        ),
      ],
    );
  }
}
