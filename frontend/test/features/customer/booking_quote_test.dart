import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/api_client.dart';
import 'package:frontend/core/maps/app_map.dart';
import 'package:frontend/core/pricing/trip_quote.dart';
import 'package:frontend/features/customer/booking_page.dart';
import 'package:frontend/features/customer/customer_location.dart';
import 'package:frontend/models/marketplace_service.dart';
import 'package:frontend/ui/qd_ui.dart';

import 'customer_harness.dart';

class _QuoteCall {
  _QuoteCall(
      this.serviceId, this.fromLat, this.fromLng, this.toLat, this.toLng);
  final String serviceId;
  final double fromLat;
  final double fromLng;
  final double toLat;
  final double toLng;
}

class _FakeQuoteService extends TripQuoteService {
  final List<_QuoteCall> calls = [];
  int inFlight = 0;
  int maxInFlight = 0;

  TripQuote nextQuote = const TripQuote(
    price: 87.0,
    distanceKm: 12.4,
    durationMin: 25,
    distanceSource: 'road',
  );
  Object? nextError;
  Completer<TripQuote>? pendingCompleter;

  @override
  Future<TripQuote> quote({
    required String serviceId,
    required double fromLat,
    required double fromLng,
    required double toLat,
    required double toLng,
  }) async {
    calls.add(_QuoteCall(serviceId, fromLat, fromLng, toLat, toLng));
    inFlight++;
    if (inFlight > maxInFlight) maxInFlight = inFlight;
    try {
      if (pendingCompleter != null) {
        final c = pendingCompleter!;
        pendingCompleter = null;
        return await c.future;
      }
      if (nextError != null) throw nextError!;
      return nextQuote;
    } finally {
      inFlight--;
    }
  }
}

const _pickup = PickedPlace(
  latitude: 30.0444,
  longitude: 31.2357,
  address: '15 Kasr El Nil St',
);

Future<void> _pumpBooking(
  WidgetTester tester,
  _FakeQuoteService quoteSvc, {
  MarketplaceService? svc,
  Locale locale = en,
  Duration quoteDebounce = const Duration(milliseconds: 600),
}) async {
  usePhone(tester);
  await tester.pumpWidget(
    TripQuoteScope(
      service: quoteSvc,
      child: customerApp(
        CustomerTestDeps(),
        CustomerBookingPage(
          service: svc ?? service(),
          pickup: _pickup,
          quoteDebounce: quoteDebounce,
        ),
        locale: locale,
      ),
    ),
  );
  await tester.pumpAndSettle();
}

Future<void> _pickDropoff(
  WidgetTester tester, {
  Offset dragOffset = const Offset(-150, 120),
  Locale locale = en,
  bool replaceExisting = false,
}) async {
  final chooseLabel = replaceExisting
      ? (locale == ar ? 'مكان على الخريطة' : 'Pinned location')
      : (locale == ar ? 'اختار مكان التسليم' : 'Choose the drop-off place');
  await tester.tap(find.text(chooseLabel));
  await tester.pumpAndSettle();
  await tester.drag(find.byType(AppMap), dragOffset);
  await tester.pumpAndSettle();
  await tester.tap(find.byKey(const Key('cust_picker_confirm')));
  await tester.pump();
}

void main() {
  testWidgets(
      'no quote call before drop-off is set; quotes after 600 ms once set',
      (tester) async {
    final quoteSvc = _FakeQuoteService();
    await _pumpBooking(tester, quoteSvc);

    // Waiting beyond debounce with no drop-off fires 0 quote requests.
    await tester.pump(const Duration(milliseconds: 800));
    expect(quoteSvc.calls, isEmpty);

    // Choose drop-off -> still debounced before 600 ms.
    await _pickDropoff(tester);
    await tester.pump(const Duration(milliseconds: 400));
    expect(quoteSvc.calls, isEmpty);

    // Fires after 600 ms and shows quoted price + "12.4 km · 25 min" + disclaimer.
    await tester.pump(const Duration(milliseconds: 250));
    await tester.pumpAndSettle();
    expect(quoteSvc.calls, hasLength(1));
    expect(find.text('12.4 km · 25 min'), findsOneWidget);
    expect(find.text('EGP 87'), findsOneWidget);
    expect(
      find.text(
          'Calculated by the road distance. For rides, the price may change only if a price offer is accepted.'),
      findsOneWidget,
    );
  });

  testWidgets('a hidden service is reported at the quote, before ordering',
      (tester) async {
    final quoteSvc = _FakeQuoteService()
      ..nextError = ApiClientException('service_not_offered',
          statusCode: 404, serverMessage: 'server text');
    await _pumpBooking(tester, quoteSvc, locale: ar);
    await _pickDropoff(tester, locale: ar);
    await tester.pump(const Duration(milliseconds: 650));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('cust_book_error')), findsOneWidget);
    expect(find.text('الخدمة دي مش متاحة دلوقتي. اختار خدمة تانية.'),
        findsOneWidget);
  });

  testWidgets('rapid drop-off updates debounce into a single quote call',
      (tester) async {
    final quoteSvc = _FakeQuoteService();
    await _pumpBooking(
      tester,
      quoteSvc,
      quoteDebounce: const Duration(milliseconds: 1500),
    );

    await _pickDropoff(tester, dragOffset: const Offset(-100, 80));
    await tester.pump(const Duration(milliseconds: 300));
    expect(quoteSvc.calls, isEmpty);

    // Changing drop-off before debounce expires cancels the first timer and restarts.
    await _pickDropoff(
      tester,
      dragOffset: const Offset(-200, 140),
      replaceExisting: true,
    );
    await tester.pump(const Duration(milliseconds: 600));
    expect(quoteSvc.calls, isEmpty);

    await tester.pump(const Duration(milliseconds: 1000));
    await tester.pumpAndSettle();
    expect(quoteSvc.calls, hasLength(1));
  });

  testWidgets(
      'loading hint is non-blocking and stale in-flight quote is ignored',
      (tester) async {
    final quoteSvc = _FakeQuoteService();
    final firstCompleter = Completer<TripQuote>();
    quoteSvc.pendingCompleter = firstCompleter;

    await _pumpBooking(tester, quoteSvc);
    await _pickDropoff(tester);

    // Trigger first quote after 600 ms; stays in flight.
    await tester.pump(const Duration(milliseconds: 650));
    expect(quoteSvc.calls, hasLength(1));
    expect(find.byKey(const Key('cust_book_quote_loading')), findsOneWidget);
    // Order button remains enabled while quote loads (non-blocking).
    expect(
      tester
          .widget<QdButton>(find.byKey(const Key('cust_book_submit')))
          .onPressed,
      isNotNull,
    );

    // Pick a different drop-off while first quote is in flight.
    quoteSvc.nextQuote = const TripQuote(
      price: 110.0,
      distanceKm: 17.0,
      durationMin: 34,
      distanceSource: 'road',
    );
    await _pickDropoff(
      tester,
      dragOffset: const Offset(-80, 60),
      replaceExisting: true,
    );
    await tester.pump(const Duration(milliseconds: 650));

    // Only 1 request in flight at a time (2nd waits until 1st completes).
    expect(quoteSvc.maxInFlight, 1);
    expect(quoteSvc.calls, hasLength(1));

    // Stale 1st quote completes with 87 / 12.4 km -> ignored, 2nd quote fires.
    firstCompleter.complete(const TripQuote(
      price: 87.0,
      distanceKm: 12.4,
      durationMin: 25,
      distanceSource: 'road',
    ));
    await tester.pumpAndSettle();

    expect(quoteSvc.calls, hasLength(2));
    expect(quoteSvc.maxInFlight, 1);
    expect(find.text('17 km · 34 min'), findsOneWidget);
    expect(find.text('EGP 110'), findsOneWidget);
    expect(find.text('12.4 km · 25 min'), findsNothing);
  });

  testWidgets('quote failure falls back to approximate straight-line estimate',
      (tester) async {
    final quoteSvc = _FakeQuoteService()
      ..nextError = apiError('Routes unavailable');
    await _pumpBooking(tester, quoteSvc);
    await _pickDropoff(tester);
    await tester.pump(const Duration(milliseconds: 650));
    await tester.pumpAndSettle();

    expect(quoteSvc.calls, hasLength(1));
    expect(find.text('Estimate'), findsOneWidget);
    expect(find.textContaining('About EGP'), findsOneWidget);
    expect(
      find.text(
          'Approximate estimate by straight-line distance — road distance unavailable. Final price is calculated by road distance at booking.'),
      findsOneWidget,
    );
  });

  testWidgets(
      'server estimate quote shows approx label and Arabic RTL renders cleanly',
      (tester) async {
    final quoteSvc = _FakeQuoteService()
      ..nextQuote = const TripQuote(
        price: 87.0,
        distanceKm: 12.4,
        durationMin: 25,
        distanceSource: 'estimate',
      );
    await _pumpBooking(tester, quoteSvc, locale: ar);
    await _pickDropoff(tester, locale: ar);
    await tester.pump(const Duration(milliseconds: 650));
    await tester.pumpAndSettle();

    expect(find.text('12.4 كم · 25 دقيقة · تقريباً'), findsOneWidget);
    expect(find.text('حوالي 87 ج.م'), findsOneWidget);
    expect(
      find.text(
          'السعر محسوب على مسافة الطريق. في المشاوير السعر ممكن يتغير بس لو اتقبل عرض سعر تاني.'),
      findsOneWidget,
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('narrow 320px Arabic RTL booking quote renders without overflow',
      (tester) async {
    final quoteSvc = _FakeQuoteService()
      ..nextQuote = const TripQuote(
        price: 124.0,
        distanceKm: 12.4,
        durationMin: 25,
        distanceSource: 'road',
      );
    await _pumpBooking(tester, quoteSvc, locale: ar);
    tester.view.physicalSize = const Size(320, 640);
    tester.view.devicePixelRatio = 1.0;
    await tester.pumpAndSettle();

    await _pickDropoff(tester, locale: ar);
    await tester.pump(const Duration(milliseconds: 650));
    await tester.pumpAndSettle();

    expect(find.byKey(const Key('cust_book_distance_eta')), findsOneWidget);
    expect(find.byKey(const Key('cust_book_price')), findsOneWidget);
    expect(find.text('12.4 كم · 25 دقيقة'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
