import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/models/job.dart';

import '../customer_harness.dart';
import 'order_harness.dart';

Job _customerJob({
  required String status,
  double? distanceKm,
  int? durationMin,
  String? distanceSource,
}) =>
    Job(
      id: 'ord-road-1',
      ownerId: 'tenant-svc-1',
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
      agreedPrice: status == 'completed' ? 87 : null,
      createdAt: fixedNow.subtract(const Duration(minutes: 20)),
      distanceKm: distanceKm,
      durationMin: durationMin,
      distanceSource: distanceSource,
    );

void main() {
  testWidgets(
      'customer order shows road distance and ETA and estimate approx in AR RTL',
      (tester) async {
    final deps = CustomerTestDeps();
    await pumpOrder(
      tester,
      deps,
      _customerJob(
        status: 'active',
        distanceKm: 12.4,
        durationMin: 25,
        distanceSource: 'road',
      ),
    );
    expect(find.byKey(const Key('ord_distance_eta')), findsOneWidget);
    expect(find.text('12.4 km · 25 min'), findsOneWidget);
    await unmountOrder(tester, deps);

    final arDeps = CustomerTestDeps();
    await pumpOrder(
      tester,
      arDeps,
      _customerJob(
        status: 'active',
        distanceKm: 12.4,
        durationMin: 25,
        distanceSource: 'estimate',
      ),
      locale: ar,
    );
    expect(find.byKey(const Key('ord_distance_eta')), findsOneWidget);
    expect(find.text('12.4 كم · 25 دقيقة · تقريباً'), findsOneWidget);
    expect(tester.takeException(), isNull);
    await unmountOrder(tester, arDeps);
  });

  testWidgets('customer completed legacy job hides distance and ETA label',
      (tester) async {
    final deps = CustomerTestDeps();
    await pumpOrder(
      tester,
      deps,
      _customerJob(status: 'completed'),
    );
    expect(find.byKey(const Key('ord_view_completed')), findsOneWidget);
    expect(find.byKey(const Key('ord_distance_eta')), findsNothing);
    await unmountOrder(tester, deps);
  });
}
