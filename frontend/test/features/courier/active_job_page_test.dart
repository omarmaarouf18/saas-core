import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/maps/app_map.dart';
import 'package:frontend/features/courier/task_page.dart';
import 'package:frontend/models/job.dart';
import 'package:frontend/providers/employee_location_provider.dart';
import 'package:frontend/ui/qd_ui.dart';

import '../../helpers/fake_app_map.dart';
import 'courier_harness.dart';

String _money(num v) => QdMoney.format(courierEn(), v);

Future<CourierTestDeps> _pump(WidgetTester tester, Job job,
    {CourierTestDeps? deps, bool hasMapsKey = true, Locale locale = en}) async {
  usePhone(tester);
  final d = deps ?? CourierTestDeps();
  d.jobs.seed([job]);
  await pumpCourier(tester, d, const CourierTaskPage(),
      locale: locale, hasMapsKey: hasMapsKey);
  await tester.pumpAndSettle();
  return d;
}

/// Captures Clipboard.setData calls.
List<String> _mockClipboard(WidgetTester tester) {
  final copied = <String>[];
  tester.binding.defaultBinaryMessenger
      .setMockMethodCallHandler(SystemChannels.platform, (call) async {
    if (call.method == 'Clipboard.setData') {
      copied.add((call.arguments as Map)['text'] as String);
    }
    return null;
  });
  addTearDown(() => tester.binding.defaultBinaryMessenger
      .setMockMethodCallHandler(SystemChannels.platform, null));
  return copied;
}

Future<void> _tapVisible(WidgetTester tester, Finder f) async {
  await tester.ensureVisible(f);
  await tester.pumpAndSettle();
  await tester.tap(f);
  await tester.pumpAndSettle();
}

void main() {
  group('one primary action by phase', () {
    testWidgets('heading to pickup: confirm the pickup', (tester) async {
      final deps =
          await _pump(tester, courierJob(subStatus: 'heading_to_pickup'));
      expect(find.byKey(const Key('courier_action_pickup')), findsOneWidget);
      expect(find.byKey(const Key('courier_action_deliver')), findsNothing);
      expect(find.text('Going to pickup'), findsOneWidget);

      deps.jobs.jobsAfterAction = [courierJob(subStatus: 'picked_up')];
      await tester.tap(find.byKey(const Key('courier_action_pickup')));
      await tester.pumpAndSettle();
      expect(deps.jobs.calls.single.name, 'pickup');
      expect(
          find.text('Pickup recorded. Head to the drop-off.'), findsOneWidget);
      expect(deps.jobs.fetchCalls, 2);
      expect(find.byKey(const Key('courier_action_deliver')), findsOneWidget);
    });

    testWidgets('the notice does not cover the next button', (tester) async {
      final deps =
          await _pump(tester, courierJob(subStatus: 'heading_to_pickup'));
      deps.jobs.jobsAfterAction = [courierJob(subStatus: 'picked_up')];
      await tester.tap(find.byKey(const Key('courier_action_pickup')));
      await tester.pumpAndSettle();
      final notice = tester.getRect(find.descendant(
          of: find.byType(SnackBar), matching: find.byType(Material)));
      final button =
          tester.getRect(find.byKey(const Key('courier_action_deliver')));
      expect(notice.bottom, lessThanOrEqualTo(button.top));
    });

    testWidgets('pickup 409: already picked up, then the server state',
        (tester) async {
      final deps =
          await _pump(tester, courierJob(subStatus: 'heading_to_pickup'));
      deps.jobs.nextActionError = courierApiError(409, 'job already picked up');
      deps.jobs.nextJobs = [courierJob(subStatus: 'picked_up')];
      await tester.tap(find.byKey(const Key('courier_action_pickup')));
      await tester.pumpAndSettle();
      expect(find.text('This order is already marked as picked up.'),
          findsOneWidget);
      expect(deps.jobs.fetchCalls, 2);
      expect(find.byKey(const Key('courier_action_deliver')), findsOneWidget);
    });

    testWidgets('pickup 403: no longer yours', (tester) async {
      final deps =
          await _pump(tester, courierJob(subStatus: 'heading_to_pickup'));
      deps.jobs.nextActionError = courierApiError(403, 'access denied');
      await tester.tap(find.byKey(const Key('courier_action_pickup')));
      await tester.pumpAndSettle();
      expect(find.text('This order is no longer assigned to you.'),
          findsOneWidget);
    });

    testWidgets('picked up, cash order: delivered with the amount',
        (tester) async {
      await _pump(tester, courierJob(subStatus: 'picked_up', agreed: 40));
      expect(find.text('Delivered, collected ${_money(40)}'), findsOneWidget);
      expect(find.text('Picked up'), findsOneWidget);
    });

    testWidgets('an older job without a phase delivers too', (tester) async {
      await _pump(tester, courierJob());
      expect(find.byKey(const Key('courier_action_deliver')), findsOneWidget);
      expect(find.text('In progress'), findsOneWidget);
    });

    testWidgets('awaiting a price: no primary action', (tester) async {
      await _pump(
          tester,
          courierJob(
              status: 'awaiting_price_response',
              proposalExpiresAt: courierNow.add(const Duration(minutes: 3))));
      expect(find.byKey(const Key('courier_action_deliver')), findsNothing);
      expect(find.byKey(const Key('courier_action_pickup')), findsNothing);
      expect(find.byKey(const Key('courier_negotiation_none')), findsOneWidget);
    });
  });

  group('complete', () {
    testWidgets('cash order: confirm collects the cash at the price',
        (tester) async {
      final deps = await _pump(tester, courierJob(subStatus: 'picked_up'));
      await tester.tap(find.byKey(const Key('courier_action_deliver')));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('courier_complete_sheet')), findsOneWidget);
      expect(
          find.text(
              'Confirm you handed it over and collected ${_money(42)} cash.'),
          findsOneWidget);

      deps.jobs.jobsAfterAction = [courierJob(status: 'completed')];
      await tester.tap(find.byKey(const Key('courier_complete_confirm')));
      await tester.pumpAndSettle();
      final call = deps.jobs.calls.single;
      expect(call.name, 'complete');
      expect(call.args['cash'], isTrue);
      expect(call.args['amount'], 42);
      expect(deps.location.calls.map((c) => c.name), contains('stop'));
      expect(find.text('Order delivered. Well done!'), findsOneWidget);
      expect(find.byKey(const Key('courier_task_idle')), findsOneWidget);
    });

    testWidgets('delivery order: the trip fare is shown and sent',
        (tester) async {
      final deps = await _pump(
          tester, courierJob(subStatus: 'picked_up', price: null, trip: 57.5));
      expect(find.text('Delivered, collected ${_money(57.5)}'), findsOneWidget);
      await tester.tap(find.byKey(const Key('courier_action_deliver')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('courier_complete_confirm')));
      await tester.pumpAndSettle();
      expect(deps.jobs.calls.single.args['amount'], 57.5);
    });

    testWidgets('cash order without a known price: no amount is made up',
        (tester) async {
      final deps =
          await _pump(tester, courierJob(subStatus: 'picked_up', price: null));
      await tester.tap(find.byKey(const Key('courier_action_deliver')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('courier_complete_confirm')));
      await tester.pumpAndSettle();
      expect(deps.jobs.calls.single.args['cash'], isTrue);
      expect(deps.jobs.calls.single.args['amount'], isNull);
    });

    testWidgets('delivered: confirmed on the page that follows',
        (tester) async {
      final deps = await _pump(tester, courierJob(subStatus: 'picked_up'));
      deps.location.restartDelay = const Duration(milliseconds: 300);
      deps.jobs.jobsAfterAction = [courierJob(status: 'completed')];
      await tester.tap(find.byKey(const Key('courier_action_deliver')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('courier_complete_confirm')));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));
      expect(find.byKey(const Key('courier_task_idle')), findsOneWidget);
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pumpAndSettle();
      expect(find.text(courierEn().courDelivered), findsOneWidget);
    });

    testWidgets('a different amount is sent; a bad one is refused',
        (tester) async {
      final deps = await _pump(tester, courierJob(subStatus: 'picked_up'));
      await tester.tap(find.byKey(const Key('courier_action_deliver')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('courier_complete_different')));
      await tester.pumpAndSettle();

      await tester.tap(find.byKey(const Key('courier_complete_confirm')));
      await tester.pumpAndSettle();
      expect(find.text('Enter the amount you collected, like 42.'),
          findsOneWidget);
      expect(deps.jobs.calls, isEmpty);

      await tester.enterText(
          find.descendant(
              of: find.byKey(const Key('courier_complete_amount')),
              matching: find.byType(EditableText)),
          '45.5');
      await tester.tap(find.byKey(const Key('courier_complete_confirm')));
      await tester.pumpAndSettle();
      expect(deps.jobs.calls.single.args['amount'], 45.5);
      expect(deps.jobs.calls.single.args['cash'], isTrue);
    });

    testWidgets('a failure keeps the sheet open with the error',
        (tester) async {
      final deps = await _pump(tester, courierJob(subStatus: 'picked_up'));
      deps.jobs.nextActionError = courierApiError(503, 'down');
      await tester.tap(find.byKey(const Key('courier_action_deliver')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('courier_complete_confirm')));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('courier_complete_sheet')), findsOneWidget);
      expect(find.byKey(const Key('courier_complete_error')), findsOneWidget);
      expect(deps.location.calls.map((c) => c.name), isNot(contains('stop')));
    });

    testWidgets('non-cash order: delivered only, no cash flag', (tester) async {
      final deps = await _pump(
          tester, courierJob(subStatus: 'picked_up', payment: 'wallet'));
      expect(find.text('Delivered'), findsOneWidget);
      await tester.tap(find.byKey(const Key('courier_action_deliver')));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('courier_complete_different')), findsNothing);
      await tester.tap(find.byKey(const Key('courier_complete_confirm')));
      await tester.pumpAndSettle();
      expect(deps.jobs.calls.single.args['cash'], isFalse);
      expect(deps.jobs.calls.single.args['amount'], isNull);
    });
  });

  group('cancellation request', () {
    testWidgets('reason required, sent, then the pending banner',
        (tester) async {
      final deps = await _pump(tester, courierJob(subStatus: 'picked_up'));
      await tester.tap(find.byKey(const Key('courier_request_cancel')));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('courier_cancel_sheet')), findsOneWidget);

      await tester.tap(find.byKey(const Key('courier_cancel_confirm')));
      await tester.pumpAndSettle();
      expect(deps.jobs.calls, isEmpty);

      await tester.enterText(
          find.descendant(
              of: find.byKey(const Key('courier_cancel_reason')),
              matching: find.byType(EditableText)),
          'Bike broke down');
      await tester.pump();
      deps.jobs.jobsAfterAction = [
        courierJob(subStatus: 'picked_up', requestStatus: 'pending')
      ];
      await tester.tap(find.byKey(const Key('courier_cancel_confirm')));
      await tester.pumpAndSettle();
      expect(deps.jobs.calls.single.name, 'requestCancellation');
      expect(deps.jobs.calls.single.args['reason'], 'Bike broke down');
      expect(find.text('Request sent to your company owner.'), findsOneWidget);
      expect(find.byKey(const Key('courier_cancel_pending')), findsOneWidget);
      expect(find.byKey(const Key('courier_request_cancel')), findsNothing);
    });

    for (final status in ['pending', 'rejected']) {
      testWidgets('$status request shows the reason given', (tester) async {
        await _pump(
            tester,
            courierJob(
                subStatus: 'picked_up',
                requestStatus: status,
                requestReason: 'Bike broke down'));
        expect(find.textContaining('Your reason: Bike broke down'),
            findsOneWidget);
      });
    }

    testWidgets('a rejected request is shown and can be asked again',
        (tester) async {
      await _pump(tester,
          courierJob(subStatus: 'picked_up', requestStatus: 'rejected'));
      expect(find.byKey(const Key('courier_cancel_rejected')), findsOneWidget);
      expect(find.byKey(const Key('courier_request_cancel')), findsOneWidget);
    });
  });

  group('recipient and map', () {
    testWidgets('recipient with phone: call, copy when no phone app, chat',
        (tester) async {
      final copied = _mockClipboard(tester);
      final deps = await _pump(
          tester,
          courierJob(
            subStatus: 'picked_up',
            recipient: const JobRecipient(
                name: 'Mahmoud', phone: '+201012345678', notes: 'Ring twice'),
          ));
      expect(find.text('Mahmoud'), findsOneWidget);
      expect(find.text('Notes: Ring twice'), findsOneWidget);
      expect(find.text('+201012345678'), findsOneWidget);
      await _tapVisible(
          tester, find.byKey(const Key('courier_recipient_call')));
      expect(deps.launcher.tried, [Uri.parse('tel:+201012345678')]);
      expect(copied, ['+201012345678']);
      expect(find.byKey(const Key('courier_phone_copied')), findsOneWidget);
      expect(
          find.text("Couldn't open the phone app. "
              'Number copied: +201012345678.'),
          findsOneWidget);

      // The phone app opens: nothing is copied.
      deps.launcher.opens = (_) => true;
      await _tapVisible(
          tester, find.byKey(const Key('courier_recipient_call')));
      expect(copied, ['+201012345678']);
      await _tapVisible(
          tester, find.byKey(const Key('courier_recipient_chat')));
      expect(deps.nav.opened, ['chat:a1b2c3d4e5f6']);
    });

    testWidgets('no phone: no call button, generic name', (tester) async {
      await _pump(tester, courierJob(subStatus: 'picked_up'));
      expect(find.byKey(const Key('courier_recipient_call')), findsNothing);
      expect(find.text('Customer'), findsOneWidget);
    });

    testWidgets('open in maps: a maps app opens the next stop', (tester) async {
      final copied = _mockClipboard(tester);
      final deps = CourierTestDeps(launcher: FakeLauncher(opens: (_) => true));
      await _pump(tester, courierJob(subStatus: 'heading_to_pickup'),
          deps: deps);
      await tester.tap(find.byKey(const Key('courier_open_maps')));
      await tester.pumpAndSettle();
      expect(deps.launcher.tried, hasLength(1));
      expect(deps.launcher.tried.single.toString(),
          contains('30.044400,31.235700'));
      expect(copied, isEmpty);
      expect(find.byKey(const Key('courier_coords_copied')), findsNothing);
    });

    testWidgets('open in maps: no maps app, the next stop is copied',
        (tester) async {
      final copied = _mockClipboard(tester);
      final deps = await _pump(tester, courierJob(subStatus: 'picked_up'));
      await tester.tap(find.byKey(const Key('courier_open_maps')));
      await tester.pumpAndSettle();
      expect(deps.launcher.tried, isNotEmpty);
      expect(copied, ['30.060000,31.220000']);
      expect(find.byKey(const Key('courier_coords_copied')), findsOneWidget);
    });

    testWidgets('customer sees your location while the job is tracked',
        (tester) async {
      final deps = CourierTestDeps();
      await _pump(tester, courierJob(id: 'job-7', subStatus: 'picked_up'),
          deps: deps);
      // The controller started tracking this job on refresh.
      expect(deps.location.activeJobId, 'job-7');
      expect(find.byKey(const Key('courier_sharing_live')), findsOneWidget);
    });

    testWidgets('location denied: chip and settings banner', (tester) async {
      final deps = CourierTestDeps();
      deps.location.status = LocationSharingStatus.permissionDenied;
      await _pump(tester, courierJob(subStatus: 'picked_up'), deps: deps);
      expect(find.byKey(const Key('courier_sharing_off')), findsOneWidget);
      expect(
          find.byKey(const Key('courier_active_permission')), findsOneWidget);
    });

    testWidgets('ETA snapshot by phase, package details', (tester) async {
      final j = Job(
        id: 'eta',
        ownerId: 'o',
        userId: 'u',
        serviceId: 's',
        status: 'active',
        subStatus: 'heading_to_pickup',
        estimatedDurationMinutes: 9,
        location: JobLocation(latitude: 30.04, longitude: 31.23),
        paymentMethod: 'cod',
        suggestedPrice: 42,
        packageDetails: const JobPackageDetails(size: 'large'),
      );
      await _pump(tester, j);
      expect(find.text('Estimate: about 9 min to the pickup'), findsOneWidget);
      expect(find.text('Package: Large'), findsOneWidget);
    });

    testWidgets('several running tasks: switch between them', (tester) async {
      usePhone(tester);
      final deps = CourierTestDeps();
      deps.jobs.seed([
        courierJob(id: 'job-a', subStatus: 'picked_up'),
        courierJob(
            id: 'job-b',
            status: 'awaiting_price_response',
            dropNote: 'Dokki',
            proposalExpiresAt: courierNow.add(const Duration(minutes: 3))),
      ]);
      await pumpCourier(tester, deps, const CourierTaskPage());
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('courier_other_jobs')), findsOneWidget);
      await tester.tap(find.text('Show'));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('courier_running_job-b')));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('courier_negotiation_none')), findsOneWidget);
    });
  });

  group('CourierMap wrapper & key resilience', () {
    testWidgets(
        'renders CourierMap with FakeAppMap and pickup, dropoff and self markers',
        (tester) async {
      final deps = CourierTestDeps();
      deps.location.lastKnownPosition = position(30.0500, 31.2400);
      await _pump(tester, courierJob(subStatus: 'heading_to_pickup'),
          deps: deps);

      expect(find.byType(FakeAppMap), findsOneWidget);
      expect(find.byKey(const Key('courier_map_pickup')), findsOneWidget);
      expect(find.byKey(const Key('courier_map_dropoff')), findsOneWidget);
      expect(find.byKey(const Key('courier_map_self')), findsOneWidget);

      await tester.tap(find.byKey(const Key('courier_map_recenter')));
      await tester.pump();
      expect(tester.takeException(), isNull);
    });

    testWidgets('missing key shows map unavailable while pickup action works',
        (tester) async {
      final deps = await _pump(
          tester, courierJob(subStatus: 'heading_to_pickup'),
          hasMapsKey: false);

      expect(find.byType(FakeAppMap), findsNothing);
      expect(find.byKey(const Key('app_map_unavailable')), findsOneWidget);
      expect(find.text('Map unavailable'), findsOneWidget);

      deps.jobs.jobsAfterAction = [courierJob(subStatus: 'picked_up')];
      await tester.tap(find.byKey(const Key('courier_action_pickup')));
      await tester.pumpAndSettle();
      expect(deps.jobs.calls.single.name, 'pickup');
      expect(find.byKey(const Key('courier_action_deliver')), findsOneWidget);
    });

    testWidgets('renders active job markers in RTL [ar]', (tester) async {
      final deps = CourierTestDeps();
      deps.location.lastKnownPosition = position(30.0500, 31.2400);
      await _pump(tester, courierJob(subStatus: 'picked_up'),
          deps: deps, locale: ar);

      final ctx = tester.element(find.byType(FakeAppMap));
      expect(Directionality.of(ctx), TextDirection.rtl);
      expect(find.byKey(const Key('courier_map_pickup')), findsOneWidget);
      expect(find.byKey(const Key('courier_map_dropoff')), findsOneWidget);
      expect(find.byKey(const Key('courier_map_self')), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    AppMapPolyline line(WidgetTester tester) => tester
        .widget<FakeAppMap>(find.byType(FakeAppMap))
        .config
        .polylines
        .single;
    const straight = [AppLatLng(30.0444, 31.2357), AppLatLng(30.0600, 31.2200)];

    testWidgets('draws the road route of a road-priced job', (tester) async {
      final deps = CourierTestDeps();
      deps.jobs.routes['a1b2c3d4e5f6'] = const [
        (latitude: 30.0444, longitude: 31.2357),
        (latitude: 30.0500, longitude: 31.2100),
        (latitude: 30.0600, longitude: 31.2200),
      ];
      await _pump(tester,
          courierJob(subStatus: 'heading_to_pickup', distanceSource: 'road'),
          deps: deps);

      expect(line(tester).points, const [
        AppLatLng(30.0444, 31.2357),
        AppLatLng(30.0500, 31.2100),
        AppLatLng(30.0600, 31.2200),
      ]);

      deps.location.lastKnownPosition = position(30.0620, 31.2510);
      deps.location.notifyListeners();
      await tester.pump();
      expect(deps.jobs.routeCalls, ['a1b2c3d4e5f6'],
          reason: 'a rebuild must not fetch the route again');
    });

    testWidgets('the remaining distance goes down along the road',
        (tester) async {
      final deps = CourierTestDeps();
      // North 0.01 degrees (1.11 km), then east 0.01 degrees (0.96 km).
      deps.jobs.routes['a1b2c3d4e5f6'] = const [
        (latitude: 30.05, longitude: 31.21),
        (latitude: 30.06, longitude: 31.21),
        (latitude: 30.06, longitude: 31.22),
      ];
      deps.location.lastKnownPosition = position(30.05, 31.21);
      await _pump(
          tester, courierJob(subStatus: 'picked_up', distanceSource: 'road'),
          deps: deps);
      Future<void> moveTo(double lat, double lng) async {
        deps.location.lastKnownPosition = position(lat, lng);
        deps.location.notifyListeners();
        await tester.pump();
      }

      expect(find.text('2.1 km left to the drop-off'), findsOneWidget);
      await moveTo(30.055, 31.21);
      expect(find.text('1.5 km left to the drop-off'), findsOneWidget);
      await moveTo(30.06, 31.215);
      expect(find.text('0.48 km left to the drop-off'), findsOneWidget);
      expect(deps.jobs.routeCalls, hasLength(1),
          reason: 'moving must never ask the server for the route again');
    });

    testWidgets('before the pickup the remaining distance is to the pickup',
        (tester) async {
      final deps = CourierTestDeps();
      deps.location.lastKnownPosition = position(30.0544, 31.2357);
      await _pump(tester, courierJob(subStatus: 'heading_to_pickup'),
          deps: deps);
      expect(find.text('~1.1 km left to the pickup'), findsOneWidget);
    });

    testWidgets('keeps the straight line when the server has no route',
        (tester) async {
      final deps = await _pump(tester,
          courierJob(subStatus: 'heading_to_pickup', distanceSource: 'road'));
      expect(deps.jobs.routeCalls, hasLength(1));
      expect(line(tester).points, straight);
    });

    testWidgets('no Google key: straight line and no route request',
        (tester) async {
      for (final source in ['estimate', null]) {
        final deps = await _pump(
            tester, courierJob(subStatus: 'picked_up', distanceSource: source));
        expect(deps.jobs.routeCalls, isEmpty);
        expect(line(tester).points, straight);
      }
    });

    testWidgets('live location updates move courier_map_self marker',
        (tester) async {
      final deps = CourierTestDeps();
      deps.location.lastKnownPosition = position(30.0500, 31.2400);
      await _pump(tester, courierJob(subStatus: 'picked_up'), deps: deps);

      final markerBefore = tester
          .widget<FakeAppMap>(find.byType(FakeAppMap))
          .config
          .markers
          .firstWhere((m) => m.id == 'self');
      final posBefore =
          tester.getTopLeft(find.byKey(const Key('courier_map_self')));
      expect(markerBefore.position.latitude, closeTo(30.0500, 1e-6));

      deps.location.lastKnownPosition = position(30.0620, 31.2510);
      deps.location.notifyListeners();
      await tester.pump();

      final markerAfter = tester
          .widget<FakeAppMap>(find.byType(FakeAppMap))
          .config
          .markers
          .firstWhere((m) => m.id == 'self');
      final posAfter =
          tester.getTopLeft(find.byKey(const Key('courier_map_self')));
      expect(markerAfter.position.latitude, closeTo(30.0620, 1e-6));
      expect(markerAfter.position.longitude, closeTo(31.2510, 1e-6));
      expect(posAfter, isNot(equals(posBefore)));
    });
  });
}
