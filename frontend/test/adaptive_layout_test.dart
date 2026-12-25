import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/features/courier/courier_shell.dart';
import 'package:frontend/features/courier/task_page.dart';
import 'package:frontend/features/customer/booking_page.dart';
import 'package:frontend/features/customer/customer_location.dart';
import 'package:frontend/features/customer/customer_shell.dart';
import 'package:frontend/features/owner/owner_shell.dart';

import 'features/courier/courier_harness.dart' as cour;
import 'features/customer/customer_harness.dart';
import 'features/customer/order/order_harness.dart';
import 'features/owner/owner_harness.dart' as own;

// STORE-2027: Google Play's adaptive quality baseline (Tier 3, enforced from
// April 2027). The three apps must fill the window and stay usable on a
// foldable, a tablet and in split screen, and a fold or rotation must not
// lose what the user typed or where they scrolled. Sizes are in dp.
const _windows = <String, Size>{
  'phone': Size(360, 800),
  'phone landscape': Size(800, 360),
  'foldable outer 10:16': Size(411, 658),
  'foldable inner 1:1': Size(884, 884),
  'foldable inner 4:3': Size(1024, 768),
  'tablet portrait': Size(768, 1024),
  'split screen': Size(360, 400),
};

void _resize(WidgetTester tester, Size size) {
  tester.view.physicalSize = size;
  tester.view.devicePixelRatio = 1.0;
}

/// Pumps once, then resizes the running app through every window, as a fold
/// or a rotation does (the activity is not recreated: `configChanges`).
Future<void> _throughEveryWindow(
  WidgetTester tester,
  Future<void> Function() pump,
  Finder page,
) async {
  addTearDown(tester.view.reset);
  _resize(tester, _windows['phone']!);
  await pump();
  await tester.pumpAndSettle();
  for (final MapEntry(key: name, value: size) in _windows.entries) {
    _resize(tester, size);
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull, reason: name);
    expect(tester.getSize(page), size, reason: '$name: not letterboxed');
  }
}

void main() {
  setUpAll(loadPlexFont);

  for (final locale in bothLocales) {
    final lang = locale.languageCode;

    testWidgets('customer app fits every window [$lang]', (tester) async {
      await _throughEveryWindow(
        tester,
        () => tester.pumpWidget(customerApp(
            CustomerTestDeps(), CustomerShell(now: () => fixedNow),
            locale: locale)),
        find.byType(CustomerShell),
      );
    });

    testWidgets('console app fits every window [$lang]', (tester) async {
      await _throughEveryWindow(
        tester,
        () => own.pumpOwner(tester, own.OwnerTestDeps(), const OwnerShell(),
            locale: locale),
        find.byType(OwnerShell),
      );
    });

    testWidgets('employees app fits every window [$lang]', (tester) async {
      await _throughEveryWindow(
        tester,
        () => tester.pumpWidget(cour.courierApp(
            cour.CourierTestDeps(), const CourierShell(),
            locale: locale, withController: false)),
        find.byType(CourierShell),
      );
    });
  }

  testWidgets('typed text and scroll survive fold, unfold and rotation',
      (tester) async {
    addTearDown(tester.view.reset);
    _resize(tester, _windows['foldable outer 10:16']!);
    await tester.pumpWidget(customerApp(
      CustomerTestDeps(),
      CustomerBookingPage(
        service: service(),
        pickup: const PickedPlace(latitude: 30.05, longitude: 31.24),
      ),
    ));
    await tester.pumpAndSettle();
    final field = find.byKey(const Key('cust_book_package_notes'));
    await tester.scrollUntilVisible(field, 200,
        scrollable: find.byType(Scrollable).first);
    await tester.enterText(field, 'Fragile, call first');
    await tester.pumpAndSettle();
    final scrolled =
        tester.state<ScrollableState>(find.byType(Scrollable).first);
    final before = scrolled.position.pixels;
    expect(before, greaterThan(0));

    for (final name in ['foldable inner 4:3', 'tablet portrait']) {
      _resize(tester, _windows[name]!);
      await tester.pumpAndSettle();
      expect(
          find.text('Fragile, call first', skipOffstage: false), findsOneWidget,
          reason: name);
    }
    _resize(tester, _windows['foldable outer 10:16']!);
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(field, 200,
        scrollable: find.byType(Scrollable).first);
    expect(find.text('Fragile, call first'), findsOneWidget);
    expect(tester.state<ScrollableState>(find.byType(Scrollable).first),
        same(scrolled));
    expect(tester.takeException(), isNull);
  });

  for (final name in ['phone landscape', 'split screen']) {
    testWidgets('courier can answer a price offer: $name', (tester) async {
      addTearDown(tester.view.reset);
      _resize(tester, _windows[name]!);
      final deps = cour.CourierTestDeps();
      deps.jobs.seed([cour.courierJob(status: 'awaiting_price_response')]);
      await cour.pumpCourier(tester, deps, const CourierTaskPage());
      await tester.pumpAndSettle();
      final list = tester.getSize(find.byKey(const Key('courier_active_list')));
      expect(list.height, greaterThan(80));
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('order tracking leaves room under the map on a short window',
      (tester) async {
    final deps = CustomerTestDeps();
    await pumpOrder(tester, deps, job(status: 'active'));
    for (final name in ['phone landscape', 'split screen']) {
      _resize(tester, _windows[name]!);
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull, reason: name);
      expect(tester.getSize(find.byKey(const Key('ord_list'))).height,
          greaterThan(100),
          reason: name);
    }
  });
}
