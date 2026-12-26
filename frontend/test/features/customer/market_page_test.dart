import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/models/job.dart';
import 'package:frontend/features/customer/customer_location.dart';
import 'package:frontend/features/customer/market_page.dart';

import 'customer_harness.dart';

const _home = PickedPlace(latitude: 30.07, longitude: 31.28, note: 'Office');

Future<void> _pumpMarket(WidgetTester tester, CustomerTestDeps deps,
    {String? category = 'delivery',
    PickedPlace? pickup = _home,
    Locale locale = en,
    bool settle = true}) async {
  usePhone(tester);
  await tester.pumpWidget(customerApp(
    deps,
    CustomerMarketPage(category: category, pickup: pickup, now: () => fixedNow),
    locale: locale,
  ));
  if (settle) await tester.pumpAndSettle();
}

void main() {
  final open = service(id: 'open', name: 'Nile Express', distanceKm: 2.4);
  final far = service(
      id: 'far', name: 'Delta Couriers', distanceKm: 7.5, finalPrice: 60);
  final closed = service(
    id: 'closed',
    name: 'Night Owl',
    distanceKm: 1.1,
    open: false,
    reopensAt: DateTime(2026, 10, 20, 9),
  );
  final ride = service(id: 'ride', name: 'Cairo Rides', category: 'transport');

  testWidgets('loads near the pickup and lists the category', (tester) async {
    final deps = CustomerTestDeps();
    deps.marketplace.nextServices = [far, closed, ride, open];
    await _pumpMarket(tester, deps);

    expect(deps.locator.calls, 0);
    final call = deps.marketplace.serviceCalls.single;
    expect(call['nearBy'], isTrue);
    expect(call['lat'], 30.07);
    expect(call['lon'], 31.28);
    expect(call['radius'], kDefaultMarketRadiusKm);
    // The backend ignores sort_by=distance; "none" + client distance sort.
    expect(call['sortBy'], 'none');

    expect(find.text('Deliver an order'), findsOneWidget); // title
    expect(find.text('Near Office · up to 50 km'), findsOneWidget);
    expect(find.text('3 companies available'), findsOneWidget);
    expect(find.text('Cairo Rides'), findsNothing);
    // Tariff (opening fee + per km), never the server final_price.
    expect(find.text('From EGP 25 + EGP 5/km'), findsNWidgets(2));
    expect(find.textContaining('37'), findsNothing);
    expect(find.textContaining('About'), findsNothing);
    expect(find.text('2.4 km from you'), findsOneWidget);
    expect(find.text('Open'), findsNWidgets(2));
    expect(find.text('Closed'), findsOneWidget);
    expect(find.textContaining('Opens '), findsOneWidget);
    // No ratings and no "top rated" sort (a rating needs a request per row).
    expect(find.text('Top rated'), findsNothing);

    // Nearest first, closed last.
    double y(String t) => tester.getTopLeft(find.text(t)).dy;
    expect(y('Nile Express'), lessThan(y('Delta Couriers')));
    expect(y('Delta Couriers'), lessThan(y('Night Owl')));
  });

  testWidgets('closed companies are visible but not bookable', (tester) async {
    final deps = CustomerTestDeps();
    deps.marketplace.nextServices = [closed];
    await _pumpMarket(tester, deps);
    await tester.tap(find.text('Night Owl'));
    await tester.pumpAndSettle();
    expect(find.text('Confirm order'), findsNothing);
  });

  testWidgets('tapping an open company opens the booking page', (tester) async {
    final deps = CustomerTestDeps();
    deps.marketplace.nextServices = [open];
    await _pumpMarket(tester, deps);
    await tester.tap(find.text('Nile Express'));
    await tester.pumpAndSettle();
    expect(find.text('Confirm order'), findsOneWidget);
    expect(find.text('Office'), findsOneWidget); // pickup carried over
  });

  testWidgets('cheapest sort is client-side by tariff (sort_by=none)',
      (tester) async {
    final deps = CustomerTestDeps();
    deps.marketplace.nextServices = [
      service(id: 'dear', name: 'Dear Co', tenantBase: 40, finalPrice: 1),
      service(id: 'cheap', name: 'Cheap Co', tenantBase: 10, finalPrice: 99),
    ];
    await _pumpMarket(tester, deps);
    await tester.tap(find.text('Cheapest'));
    await tester.pumpAndSettle();
    expect(deps.marketplace.serviceCalls.last['sortBy'], 'none');
    final cheapTop = tester.getTopLeft(find.text('Cheap Co')).dy;
    final dearTop = tester.getTopLeft(find.text('Dear Co')).dy;
    expect(cheapTop, lessThan(dearTop));
  });

  testWidgets('loading, then error with retry', (tester) async {
    final deps = CustomerTestDeps();
    deps.marketplace.servicesGate = Completer<void>();
    deps.marketplace.nextServicesError = 'Service unavailable';
    await _pumpMarket(tester, deps, settle: false);
    await tester.pump();
    expect(find.byKey(const Key('cust_market_loading')), findsOneWidget);

    deps.marketplace.servicesGate!.complete();
    deps.marketplace.servicesGate = null;
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('cust_market_error')), findsOneWidget);

    deps.marketplace.nextServicesError = null;
    deps.marketplace.nextServices = [open];
    await tester.tap(find.text('Retry'));
    await tester.pumpAndSettle();
    expect(deps.marketplace.serviceCalls, hasLength(2));
    expect(find.text('Nile Express'), findsOneWidget);
  });

  testWidgets('empty state offers the filters', (tester) async {
    final deps = CustomerTestDeps();
    await _pumpMarket(tester, deps);
    expect(find.byKey(const Key('cust_market_empty')), findsOneWidget);
    await tester.tap(find.text('Change filters'));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('cust_market_filter_sheet')), findsOneWidget);
  });

  testWidgets('filter sheet changes the radius', (tester) async {
    final deps = CustomerTestDeps();
    deps.marketplace.nextServices = [open];
    await _pumpMarket(tester, deps);
    await tester.tap(find.byKey(const Key('cust_market_filters')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('10 km'));
    await tester.pump();
    await tester.tap(find.text('Show results'));
    await tester.pumpAndSettle();
    expect(deps.marketplace.serviceCalls.last['radius'], 10);
    expect(find.text('Near Office · up to 10 km'), findsOneWidget);
  });

  testWidgets('without a pickup: locating state, then device location',
      (tester) async {
    final deps = CustomerTestDeps(
        locator: FakeLocator(const LocateResult.found(29.95, 31.1)));
    deps.locator.gate = Completer<void>();
    deps.marketplace.nextServices = [open];
    await _pumpMarket(tester, deps, pickup: null, settle: false);
    await tester.pump();
    expect(find.byKey(const Key('cust_market_locating')), findsOneWidget);
    expect(find.text('Finding your location…'), findsOneWidget);

    deps.locator.gate!.complete();
    await tester.pumpAndSettle();
    expect(deps.marketplace.serviceCalls.single['lat'], 29.95);
    expect(find.text('Near you · up to 50 km'), findsOneWidget);
  });

  testWidgets('location denied: default area and a pick-area banner',
      (tester) async {
    final deps =
        CustomerTestDeps(locator: FakeLocator(const LocateResult.denied()));
    deps.marketplace.nextServices = [open];
    await _pumpMarket(tester, deps, pickup: null);
    expect(find.byKey(const Key('cust_market_location_off')), findsOneWidget);
    expect(deps.marketplace.serviceCalls.single['lat'], kDefaultLatitude);
    await tester.tap(find.text('Pick area on map'));
    await tester.pumpAndSettle();
    expect(find.text('Search area'), findsOneWidget);
    await tester.tap(find.byKey(const Key('cust_picker_confirm')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('cust_market_location_off')), findsNothing);
    expect(deps.marketplace.serviceCalls, hasLength(2));
  });

  testWidgets('all services when no category is given', (tester) async {
    final deps = CustomerTestDeps();
    deps.marketplace.nextServices = [open, ride];
    await _pumpMarket(tester, deps, category: null);
    expect(find.text('All services'), findsOneWidget);
    expect(find.text('Cairo Rides'), findsOneWidget);
  });

  for (final locale in bothLocales) {
    testWidgets('renders without overflow [$locale]', (tester) async {
      final deps = CustomerTestDeps();
      deps.marketplace.nextServices = [open, far, closed];
      await _pumpMarket(tester, deps, locale: locale);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('sorting does not load again', (tester) async {
    final deps = CustomerTestDeps();
    deps.marketplace.nextServices = [open, far];
    await _pumpMarket(tester, deps);
    await tester.tap(find.text('Cheapest'));
    await tester.pump();
    expect(find.byKey(const Key('cust_market_list')), findsOneWidget);
    await tester.pumpAndSettle();
    expect(deps.marketplace.serviceCalls, hasLength(1));
  });

  testWidgets('pull to refresh keeps the list, also when it fails',
      (tester) async {
    final deps = CustomerTestDeps();
    deps.marketplace.nextServices = [open];
    await _pumpMarket(tester, deps);
    deps.marketplace.servicesGate = Completer<void>();
    deps.marketplace.nextServicesError = 'offline';
    await tester.fling(find.text('Nile Express'), const Offset(0, 400), 1000);
    await tester.pump(const Duration(seconds: 1));
    await tester.pump(const Duration(seconds: 1));
    expect(deps.marketplace.serviceCalls, hasLength(2));
    expect(find.text('Nile Express'), findsOneWidget);
    deps.marketplace.servicesGate!.complete();
    await tester.pumpAndSettle();
    expect(find.text('Nile Express'), findsOneWidget);
    expect(find.widgetWithText(SnackBarAction, 'Retry'), findsOneWidget);
  });

  testWidgets('no location: near the last pickup, not the default area',
      (tester) async {
    final deps =
        CustomerTestDeps(locator: FakeLocator(const LocateResult.denied()));
    deps.marketplace.customerJobs = [
      Job(
        id: 'j1',
        ownerId: 'o',
        userId: 'user-1',
        serviceId: 'svc-1',
        status: 'completed',
        location: JobLocation(
            latitude: 31.2, longitude: 29.9, address: '3 Corniche, Alexandria'),
        paymentMethod: 'cod',
        createdAt: fixedNow,
      ),
    ];
    deps.marketplace.nextServices = [open];
    await _pumpMarket(tester, deps, pickup: null);
    expect(deps.marketplace.serviceCalls.single['lat'], 31.2);
    expect(find.byKey(const Key('cust_market_location_off')), findsOneWidget);
    expect(find.textContaining('last pickup place'), findsOneWidget);
  });

  testWidgets('changing the company keeps what was filled in', (tester) async {
    final deps = CustomerTestDeps();
    deps.marketplace.nextServices = [open, far];
    await _pumpMarket(tester, deps);
    await tester.tap(find.text('Nile Express'));
    await tester.pumpAndSettle();
    // The button itself asks for the missing drop-off.
    await tester.tap(find.byKey(const Key('cust_book_submit')));
    await tester.pumpAndSettle();
    await tester.enterText(
        find.byKey(const Key('cust_picker_address')), '15 Kasr El Nil St');
    await tester.tap(find.byKey(const Key('cust_picker_confirm')));
    await tester.pumpAndSettle();
    expect(find.text('15 Kasr El Nil St'), findsOneWidget);
    await tester.ensureVisible(find.text('Someone else'));
    await tester.tap(find.text('Someone else'));
    await tester.pumpAndSettle();
    await tester.enterText(
        find.byKey(const Key('cust_book_recipient_name')), 'Sara');
    await tester
        .ensureVisible(find.byKey(const Key('cust_book_change_service')));
    await tester.tap(find.byKey(const Key('cust_book_change_service')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Delta Couriers'));
    await tester.pumpAndSettle();
    expect(find.text('15 Kasr El Nil St'), findsOneWidget);
    expect(find.text('Sara'), findsOneWidget);
    expect(find.text('Order now'), findsOneWidget);
    await tester.pump(const Duration(seconds: 1));
  });
}
