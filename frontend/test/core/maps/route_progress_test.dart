import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/maps/app_map_types.dart';
import 'package:frontend/core/maps/route_progress.dart';

void main() {
  // North 1.112 km, then east 0.963 km.
  const route = [
    AppLatLng(30.05, 31.21),
    AppLatLng(30.06, 31.21),
    AppLatLng(30.06, 31.22),
  ];

  test('counts the road that is left, not the straight line', () {
    expect(remainingRouteKm(route.first, route), closeTo(2.075, 0.01));
    expect(remainingRouteKm(const AppLatLng(30.055, 31.21), route),
        closeTo(1.519, 0.01));
    expect(remainingRouteKm(route[1], route), closeTo(0.963, 0.01));
    expect(remainingRouteKm(route.last, route), closeTo(0, 1e-9));
  });

  test('only goes down along the road', () {
    var before = double.infinity;
    for (var i = 0; i <= 20; i++) {
      final at = i <= 10
          ? AppLatLng(30.05 + i * 0.001, 31.21)
          : AppLatLng(30.06, 31.21 + (i - 10) * 0.001);
      final left = remainingRouteKm(at, route);
      expect(left, lessThan(before));
      before = left;
    }
  });

  test('off the road adds the way back to it', () {
    // 0.001 degrees west of the middle of the first street: 0.096 km.
    expect(remainingRouteKm(const AppLatLng(30.055, 31.209), route),
        closeTo(1.519 + 0.096, 0.01));
  });

  test('a single point is the straight line; repeated points are harmless', () {
    expect(remainingRouteKm(route.first, [route[1]]), closeTo(1.112, 0.01));
    expect(remainingRouteKm(route.first, [route[1], route[1]]),
        closeTo(1.112, 0.01));
  });
}
