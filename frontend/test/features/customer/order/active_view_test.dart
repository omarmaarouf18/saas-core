import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/maps/app_map.dart';
import 'package:frontend/features/customer/chat/chat_page.dart';
import 'package:frontend/ui/qd_ui.dart';
import 'package:frontend/features/account/support/new_complaint_sheet.dart';

import '../../../helpers/fake_app_map.dart';
import '../customer_harness.dart';
import 'order_fixtures.dart';
import 'order_harness.dart';

void main() {
  final active = orderJob(
    status: 'active',
    employeeId: 'emp-1',
    agreed: 45,
    createdAt: DateTime(2026, 10, 19, 14, 5),
  );

  testWidgets('hydrates and subscribes to job:<id>; disconnects on close',
      (tester) async {
    final deps = CustomerTestDeps();
    await pumpOrder(tester, deps, active);
    expect(find.byKey(const Key('ord_view_active')), findsOneWidget);
    expect(find.byKey(const Key('ord_track_map')), findsOneWidget);
    expect(deps.map.hydrateCalls, ['a1b2c3d4e5f6']);
    expect(deps.map.subscribeCalls, ['job:a1b2c3d4e5f6']);

    await unmountOrder(tester, deps);
    expect(deps.map.disconnects, 1);
  });

  testWidgets('courier, steps, route, price to pay, complaint', (tester) async {
    final deps = CustomerTestDeps();
    deps.marketplace.services = [service(name: 'Nile Express')];
    await pumpOrder(tester, deps, active,
        lookup: FakeCourierLookup({'emp-1': 'Karim'}));

    expect(find.text('The courier is working on your order'), findsOneWidget);
    expect(find.text('Karim'), findsOneWidget);
    expect(find.text('Nile Express'), findsOneWidget);

    final steps =
        tester.widget<QdTimeline>(find.byKey(const Key('ord_timeline'))).steps;
    expect([
      for (final s in steps) s.label
    ], [
      'You ordered',
      'Karim accepted the order',
      'On the way',
      'Delivered',
    ]);
    expect([
      for (final s in steps) s.state
    ], [
      QdTimelineState.done,
      QdTimelineState.done,
      QdTimelineState.current,
      QdTimelineState.upcoming,
    ]);
    expect(steps[0].time, contains('Today'));
    expect(steps[2].time, 'Now');
    expect(steps[3].time, isNull, reason: 'no per-status times in the API');

    await tester.scrollUntilVisible(find.byKey(const Key('ord_complaint')), 100,
        scrollable: find.descendant(
            of: find.byKey(const Key('ord_list')),
            matching: find.byType(Scrollable)));
    expect(find.text("You'll pay cash"), findsOneWidget);
    expect(find.text('EGP 45'), findsOneWidget);

    await tester.tap(find.byKey(const Key('ord_complaint')));
    await tester.pumpAndSettle();
    final sheet =
        tester.widget<NewComplaintSheet>(find.byType(NewComplaintSheet));
    expect(sheet.preselectedJobId, 'a1b2c3d4e5f6');
    await unmountOrder(tester, deps);
  });

  testWidgets('assigned: accepted is current, no time on it', (tester) async {
    final deps = CustomerTestDeps();
    await pumpOrder(
        tester, deps, orderJob(status: 'assigned', employeeId: 'emp-1'));
    final steps =
        tester.widget<QdTimeline>(find.byKey(const Key('ord_timeline'))).steps;
    expect(steps[1].label, 'The courier accepted the order');
    expect(steps[1].state, QdTimelineState.current);
    expect(steps[2].state, QdTimelineState.upcoming);
    await unmountOrder(tester, deps);
  });

  testWidgets('chat button opens the job chat', (tester) async {
    final deps = CustomerTestDeps();
    await pumpOrder(tester, deps, active);
    await tester.tap(find.byKey(const Key('ord_chat')));
    await tester.pumpAndSettle();
    expect(
        tester.widget<CustomerChatPage>(find.byType(CustomerChatPage)).channel,
        'job:a1b2c3d4e5f6');
    await unmountOrder(tester, deps);
  });

  group('map notices', () {
    testWidgets('waiting for the courier until a position arrives',
        (tester) async {
      final deps = CustomerTestDeps();
      await pumpOrder(tester, deps, active);
      expect(find.byKey(const Key('ord_map_waiting')), findsOneWidget);

      deps.map.setCourier(30.055, 31.23);
      await tester.pump();
      expect(find.byKey(const Key('ord_map_waiting')), findsNothing);
      expect(find.byKey(const Key('ord_map_courier_emp-1')), findsOneWidget);
      await unmountOrder(tester, deps);
    });

    testWidgets('reconnecting while the socket is down', (tester) async {
      final deps = CustomerTestDeps();
      deps.map.isConnected = false;
      await pumpOrder(tester, deps, active);
      expect(find.byKey(const Key('ord_map_reconnecting')), findsOneWidget);
      await unmountOrder(tester, deps);
    });

    testWidgets('access refused', (tester) async {
      final deps = CustomerTestDeps();
      deps.map
        ..isConnected = false
        ..subscriptionError = 'forbidden';
      await pumpOrder(tester, deps, active);
      expect(find.byKey(const Key('ord_map_denied')), findsOneWidget);
      expect(find.byKey(const Key('ord_map_reconnecting')), findsNothing);
      await unmountOrder(tester, deps);
    });
  });

  testWidgets('pull to refresh refetches the job and the courier position',
      (tester) async {
    final deps = CustomerTestDeps();
    await pumpOrder(tester, deps, active);
    final fetches = deps.marketplace.statusCalls.length;
    await tester.fling(
        find.byKey(const Key('ord_list')), const Offset(0, 400), 1000);
    await tester.pumpAndSettle(const Duration(milliseconds: 100));
    expect(deps.marketplace.statusCalls.length, greaterThan(fetches));
    expect(deps.map.hydrateCalls, hasLength(2));
    await unmountOrder(tester, deps);
  });

  testWidgets('a failed refresh keeps the view and shows the banner',
      (tester) async {
    final deps = CustomerTestDeps();
    await pumpOrder(tester, deps, active);
    deps.marketplace.nextStatus = null;
    await tester.pump(const Duration(seconds: 5));
    await tester.pump();
    expect(find.byKey(const Key('ord_stale_banner')), findsOneWidget);
    expect(find.byKey(const Key('ord_view_active')), findsOneWidget);
    await unmountOrder(tester, deps);
  });

  testWidgets('TrackMap renders FakeAppMap with pickup, dropoff and courier',
      (tester) async {
    final deps = CustomerTestDeps();
    deps.map.setCourier(30.055, 31.23);
    await pumpOrder(tester, deps, active);

    expect(find.byType(FakeAppMap), findsOneWidget);
    expect(find.byKey(const Key('ord_map_pickup')), findsOneWidget);
    expect(find.byKey(const Key('ord_map_dropoff')), findsOneWidget);
    expect(find.byKey(const Key('ord_map_courier_emp-1')), findsOneWidget);

    await tester.tap(find.byKey(const Key('ord_map_recenter')));
    await tester.pump();
    expect(tester.takeException(), isNull);
    await unmountOrder(tester, deps);
  });

  testWidgets('TrackMap moves courier marker on live tracking update',
      (tester) async {
    final deps = CustomerTestDeps();
    deps.map.setCourier(30.055, 31.23);
    await pumpOrder(tester, deps, active);

    final markerBefore = tester
        .widget<FakeAppMap>(find.byType(FakeAppMap))
        .config
        .markers
        .firstWhere((m) => m.id == 'courier_emp-1');
    final offsetBefore =
        tester.getTopLeft(find.byKey(const Key('ord_map_courier_emp-1')));
    expect(markerBefore.position.latitude, closeTo(30.055, 1e-6));

    deps.map.setCourier(30.068, 31.245);
    await tester.pump();

    final markerAfter = tester
        .widget<FakeAppMap>(find.byType(FakeAppMap))
        .config
        .markers
        .firstWhere((m) => m.id == 'courier_emp-1');
    final offsetAfter =
        tester.getTopLeft(find.byKey(const Key('ord_map_courier_emp-1')));
    expect(markerAfter.position.latitude, closeTo(30.068, 1e-6));
    expect(markerAfter.position.longitude, closeTo(31.245, 1e-6));
    expect(offsetAfter, isNot(equals(offsetBefore)));
    await unmountOrder(tester, deps);
  });

  testWidgets('draws the road route once it is hydrated, nothing before',
      (tester) async {
    final deps = CustomerTestDeps();
    await pumpOrder(tester, deps, active);
    List<AppMapPolyline> lines() =>
        tester.widget<FakeAppMap>(find.byType(FakeAppMap)).config.polylines;
    expect(lines(), isEmpty);

    deps.map
      ..customerJobRoute = const [
        (latitude: 30.0444, longitude: 31.2357),
        (latitude: 30.0500, longitude: 31.2100),
        (latitude: 30.0600, longitude: 31.2200),
      ]
      ..setCourier(30.055, 31.23);
    await tester.pump();
    expect(lines().single.points, const [
      AppLatLng(30.0444, 31.2357),
      AppLatLng(30.0500, 31.2100),
      AppLatLng(30.0600, 31.2200),
    ]);
    await unmountOrder(tester, deps);
  });

  testWidgets('the remaining distance follows the courier along the road',
      (tester) async {
    final deps = CustomerTestDeps();
    final job =
        orderJob(status: 'active', employeeId: 'emp-1', subStatus: 'picked_up');
    deps.map.customerJobRoute = const [
      (latitude: 30.05, longitude: 31.21),
      (latitude: 30.06, longitude: 31.21),
      (latitude: 30.06, longitude: 31.22),
    ];
    await pumpOrder(tester, deps, job);
    expect(find.byKey(const Key('ord_remaining')), findsNothing);

    deps.map.setCourier(30.05, 31.21);
    await tester.pump();
    expect(find.text('2.1 km left to the drop-off'), findsOneWidget);
    deps.map.setCourier(30.06, 31.215);
    await tester.pump();
    expect(find.text('0.48 km left to the drop-off'), findsOneWidget);

    // The marker's stand-in before the first position is not a position.
    deps.map.setCourier(job.location.latitude, job.location.longitude);
    await tester.pump();
    expect(find.byKey(const Key('ord_remaining')), findsNothing);
    await unmountOrder(tester, deps);
  });

  testWidgets('missing key shows map unavailable while chat and timeline work',
      (tester) async {
    final deps = CustomerTestDeps();
    await pumpOrder(tester, deps, active, hasMapsKey: false);

    expect(find.byType(FakeAppMap), findsNothing);
    expect(find.byKey(const Key('app_map_unavailable')), findsOneWidget);
    expect(find.text('Map unavailable'), findsOneWidget);
    expect(find.byKey(const Key('ord_timeline')), findsOneWidget);

    await tester.tap(find.byKey(const Key('ord_chat')));
    await tester.pumpAndSettle();
    expect(find.byType(CustomerChatPage), findsOneWidget);
    await unmountOrder(tester, deps);
  });
}
