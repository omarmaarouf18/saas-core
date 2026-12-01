import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/features/courier/task_page.dart';
import 'package:frontend/models/job.dart';

import 'courier_harness.dart';

Job _job({
  required String status,
  double? distanceKm,
  int? durationMin,
  String? distanceSource,
}) =>
    Job(
      id: 'job-road-1',
      ownerId: 'owner-1',
      employeeId: status == 'pending_dispatch' ? null : 'emp-1',
      userId: 'user-1',
      serviceId: 'svc-1',
      status: status,
      location: JobLocation(
        latitude: 30.0444,
        longitude: 31.2357,
        address: '15 Qasr El Nil St',
      ),
      destination: JobLocation(
        latitude: 30.0600,
        longitude: 31.2200,
        address: 'Zamalek, 26th of July St',
      ),
      paymentMethod: 'cod',
      suggestedPrice: 87,
      currentOfferedEmployeeId: status == 'pending_dispatch' ? 'emp-1' : null,
      offerExpiresAt: status == 'pending_dispatch'
          ? courierNow.add(const Duration(seconds: 40))
          : null,
      createdAt: courierNow.subtract(const Duration(minutes: 15)),
      distanceKm: distanceKm,
      durationMin: durationMin,
      distanceSource: distanceSource,
    );

void main() {
  test('Job.fromJson parses optional road distance fields and legacy jobs', () {
    final withRoad = Job.fromJson({
      'id': 'j1',
      'owner_id': 'o1',
      'user_id': 'u1',
      'service_id': 's1',
      'status': 'active',
      'location': {'latitude': 30.04, 'longitude': 31.23},
      'destination': {'latitude': 30.06, 'longitude': 31.22},
      'payment_method': 'cod',
      'distance_km': 12.4,
      'duration_min': 25,
      'distance_source': 'road',
    });
    expect(withRoad.distanceKm, 12.4);
    expect(withRoad.durationMin, 25);
    expect(withRoad.distanceSource, 'road');

    final legacy = Job.fromJson({
      'id': 'j2',
      'owner_id': 'o1',
      'user_id': 'u1',
      'service_id': 's1',
      'status': 'completed',
      'location': {'latitude': 30.04, 'longitude': 31.23},
      'payment_method': 'cod',
    });
    expect(legacy.distanceKm, isNull);
    expect(legacy.durationMin, isNull);
    expect(legacy.distanceSource, isNull);
  });

  testWidgets(
      'courier offer renders road distance and ETA in EN and estimate approx in AR RTL',
      (tester) async {
    usePhone(tester);
    final deps = CourierTestDeps();
    deps.jobs.seed([
      _job(
        status: 'pending_dispatch',
        distanceKm: 12.4,
        durationMin: 25,
        distanceSource: 'road',
      ),
    ]);
    await pumpCourier(tester, deps, const CourierTaskPage());

    expect(find.byKey(const Key('courier_offer_distance_eta')), findsOneWidget);
    expect(find.text('12.4 km · 25 min'), findsOneWidget);

    deps.jobs.seed([
      _job(
        status: 'pending_dispatch',
        distanceKm: 12.4,
        durationMin: 25,
        distanceSource: 'estimate',
      ),
    ]);
    await pumpCourier(tester, deps, const CourierTaskPage(), locale: ar);

    expect(find.byKey(const Key('courier_offer_distance_eta')), findsOneWidget);
    expect(find.text('12.4 كم · 25 دقيقة · تقريباً'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'courier active job shows estimate approx label and hides row on legacy jobs',
      (tester) async {
    usePhone(tester);
    final deps = CourierTestDeps();
    deps.jobs.seed([
      _job(
        status: 'active',
        distanceKm: 12.4,
        durationMin: 25,
        distanceSource: 'estimate',
      ),
    ]);
    await pumpCourier(tester, deps, const CourierTaskPage());

    expect(
        find.byKey(const Key('courier_active_distance_eta')), findsOneWidget);
    expect(find.text('12.4 km · 25 min · approx.'), findsOneWidget);

    deps.jobs.seed([_job(status: 'active')]);
    await pumpCourier(tester, deps, const CourierTaskPage());

    expect(find.byKey(const Key('courier_active_distance_eta')), findsNothing);
    expect(tester.takeException(), isNull);
  });
}
