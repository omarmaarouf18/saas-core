import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/geo/geo_models.dart';
import 'package:frontend/core/geo/geo_service.dart';
import 'package:frontend/core/maps/app_map.dart';
import 'package:frontend/core/pricing/trip_quote.dart';
import 'package:frontend/features/customer/booking_page.dart';
import 'package:frontend/features/customer/customer_location.dart';

import '../../helpers/fake_geo_service.dart';
import 'customer_harness.dart';

class _FakeQuoteService extends TripQuoteService {
  final List<({double fromLat, double fromLng, double toLat, double toLng})>
      calls = [];
  TripQuote nextQuote = const TripQuote(
    price: 92.0,
    distanceKm: 13.4,
    durationMin: 27,
    distanceSource: 'road',
  );

  @override
  Future<TripQuote> quote({
    required String serviceId,
    required double fromLat,
    required double fromLng,
    required double toLat,
    required double toLng,
  }) async {
    calls.add((
      fromLat: fromLat,
      fromLng: fromLng,
      toLat: toLat,
      toLng: toLng,
    ));
    return nextQuote;
  }
}

const _pickup = PickedPlace(
  latitude: 30.0444,
  longitude: 31.2357,
  address: '15 Kasr El Nil St, Downtown',
);

Future<void> _pumpBookingFlow(
  WidgetTester tester, {
  required CustomerTestDeps deps,
  required FakeGeoService geo,
  required _FakeQuoteService quoteSvc,
}) async {
  usePhone(tester);
  await tester.pumpWidget(
    GeoScope(
      service: geo,
      child: TripQuoteScope(
        service: quoteSvc,
        child: customerApp(
          deps,
          CustomerBookingPage(
            service: service(),
            pickup: _pickup,
          ),
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  testWidgets(
      'E2E Flow A: search -> tap suggestion -> placeDetails -> confirm -> quote -> book',
      (tester) async {
    final deps = CustomerTestDeps();
    deps.marketplace.nextBookedJob = job(
      id: 'e2e-search-job',
      status: 'pending_dispatch',
      price: 92.0,
    );
    final geo = FakeGeoService(
      nextSuggestions: const [
        GeoSuggestion(
          placeId: 'ChIJ_maadi_1',
          primary: '9 Road 9, Maadi',
          secondary: 'Maadi, Cairo',
        ),
      ],
      nextPlace: const GeoPlace(
        lat: 29.9602,
        lng: 31.2569,
        address: '9 Road 9, Maadi, Cairo',
        area: 'Maadi',
      ),
    );
    final quoteSvc = _FakeQuoteService();

    await _pumpBookingFlow(
      tester,
      deps: deps,
      geo: geo,
      quoteSvc: quoteSvc,
    );

    // Open drop-off picker.
    await tester.tap(find.text('Choose the drop-off place'));
    await tester.pumpAndSettle();

    // Type query -> select autocomplete suggestion -> triggers placeDetails.
    await tester.enterText(
      find.byKey(const Key('cust_picker_address')),
      'Road 9 Maadi',
    );
    await tester.pump(const Duration(milliseconds: 450));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('addr_suggestion_0')), findsOneWidget);

    await tester.tap(find.byKey(const Key('addr_suggestion_0')));
    await tester.pumpAndSettle();
    expect(geo.autocompleteCalls, hasLength(1));
    expect(geo.placeCalls.single.placeId, 'ChIJ_maadi_1');
    expect(find.text('9 Road 9, Maadi, Cairo'), findsOneWidget);

    // Confirm picked drop-off -> triggers server road quote after debounce.
    await tester.tap(find.byKey(const Key('cust_picker_confirm')));
    await tester.pumpAndSettle();
    await tester.pump(const Duration(milliseconds: 650));
    await tester.pumpAndSettle();

    expect(quoteSvc.calls, hasLength(1));
    expect(quoteSvc.calls.single.toLat, closeTo(29.9602, 1e-6));
    expect(quoteSvc.calls.single.toLng, closeTo(31.2569, 1e-6));
    expect(find.byKey(const Key('cust_book_distance_eta')), findsOneWidget);
    expect(find.text('13.4 km · 27 min'), findsOneWidget);
    expect(find.text('EGP 92'), findsOneWidget);

    // Submit booking -> passes selected address + coords and opens order view.
    await tester.tap(find.byKey(const Key('cust_book_submit')));
    await tester.pumpAndSettle();

    expect(deps.marketplace.bookCalls, hasLength(1));
    final args = deps.marketplace.bookCalls.single.args;
    expect(args['destinationLatitude'], closeTo(29.9602, 1e-6));
    expect(args['destinationLongitude'], closeTo(31.2569, 1e-6));
    expect(args['destinationAddress'], '9 Road 9, Maadi, Cairo');
    expect(deps.nav.openedOrders.single.$1.id, 'e2e-search-job');
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'E2E Flow B: pin move -> reverseGeocode -> confirm -> quote -> book',
      (tester) async {
    final deps = CustomerTestDeps();
    deps.marketplace.nextBookedJob = job(
      id: 'e2e-pin-job',
      status: 'pending_dispatch',
      price: 68.0,
    );
    final geo = FakeGeoService(
      nextReverse: const GeoReverseResult(
        address: '20 Hassan Sabry St, Zamalek',
        area: 'Zamalek',
      ),
    );
    final quoteSvc = _FakeQuoteService()
      ..nextQuote = const TripQuote(
        price: 68.0,
        distanceKm: 8.6,
        durationMin: 19,
        distanceSource: 'road',
      );

    await _pumpBookingFlow(
      tester,
      deps: deps,
      geo: geo,
      quoteSvc: quoteSvc,
    );

    // Open drop-off picker and move pin -> calls reverseGeocode.
    await tester.tap(find.text('Choose the drop-off place'));
    await tester.pumpAndSettle();
    await tester.drag(find.byType(AppMap), const Offset(-120, 90));
    await tester.pumpAndSettle();

    expect(geo.reverseCalls, hasLength(1));
    expect(find.text('20 Hassan Sabry St, Zamalek'), findsOneWidget);

    // Confirm picked drop-off -> triggers server road quote after debounce.
    await tester.tap(find.byKey(const Key('cust_picker_confirm')));
    await tester.pumpAndSettle();
    await tester.pump(const Duration(milliseconds: 650));
    await tester.pumpAndSettle();

    expect(quoteSvc.calls, hasLength(1));
    expect(find.text('8.6 km · 19 min'), findsOneWidget);
    expect(find.text('EGP 68'), findsOneWidget);

    // Submit booking -> passes reversed address + moved coordinates.
    await tester.tap(find.byKey(const Key('cust_book_submit')));
    await tester.pumpAndSettle();

    expect(deps.marketplace.bookCalls, hasLength(1));
    final args = deps.marketplace.bookCalls.single.args;
    expect(args['destinationAddress'], '20 Hassan Sabry St, Zamalek');
    expect(
      args['destinationLatitude'],
      closeTo(geo.reverseCalls.single.latitude, 1e-6),
    );
    expect(
      args['destinationLongitude'],
      closeTo(geo.reverseCalls.single.longitude, 1e-6),
    );
    expect(deps.nav.openedOrders.single.$1.id, 'e2e-pin-job');
    expect(tester.takeException(), isNull);
  });
}
