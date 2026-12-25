import 'dart:math' as math;

import 'app_map_types.dart';

const double _kmPerDegree = 6371.0 * math.pi / 180;

/// Kilometres left from [from] to the end of [route], measured on the device:
/// the distance to the nearest point of the road plus the road after it.
///
/// It goes down as the courier moves without asking Google again. Off the
/// road (a shortcut, another street) the way back to it is counted as a
/// straight line. A route with a single point gives the straight line to it.
double remainingRouteKm(AppLatLng from, List<AppLatLng> route) {
  assert(route.isNotEmpty);
  // Flat coordinates around the courier; exact enough within one trip.
  final lonScale = math.cos(from.latitude * math.pi / 180) * _kmPerDegree;
  (double, double) flat(AppLatLng p) => (
        (p.longitude - from.longitude) * lonScale,
        (p.latitude - from.latitude) * _kmPerDegree,
      );

  final pts = [for (final p in route) flat(p)];
  double length((double, double) a, (double, double) b) =>
      math.sqrt(math.pow(b.$1 - a.$1, 2) + math.pow(b.$2 - a.$2, 2));

  const here = (0.0, 0.0);
  var after = 0.0;
  var offRoad = length(here, pts.last);
  var left = offRoad;
  for (var i = pts.length - 2; i >= 0; i--) {
    final a = pts[i];
    final b = pts[i + 1];
    final dx = b.$1 - a.$1;
    final dy = b.$2 - a.$2;
    final squared = dx * dx + dy * dy;
    final t = squared == 0
        ? 0.0
        : ((-a.$1 * dx - a.$2 * dy) / squared).clamp(0.0, 1.0);
    final nearest = (a.$1 + t * dx, a.$2 + t * dy);
    final off = length(here, nearest);
    if (off < offRoad) {
      offRoad = off;
      left = off + length(nearest, b) + after;
    }
    after += length(a, b);
  }
  return left;
}
