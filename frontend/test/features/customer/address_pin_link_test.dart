import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/geo/geo_models.dart';
import 'package:frontend/core/geo/geo_service.dart';
import 'package:frontend/core/maps/app_map.dart';
import 'package:frontend/features/account/saved_addresses_page.dart';
import 'package:frontend/features/customer/customer_location.dart';
import 'package:frontend/features/customer/picker_page.dart';
import 'package:frontend/models/saved_address.dart';
import 'package:frontend/ui/qd_ui.dart';

import '../../helpers/fake_geo_service.dart';
import '../account/account_harness.dart' as acct;
import 'customer_harness.dart';

/// ADDR-PIN-LINK: the address text and the pin cannot disagree while the
/// address lookup works.
const _down = GeoException(GeoFailureKind.unavailable,
    statusCode: 503, errorCode: 'geo_unavailable');

const _home = SavedAddress(
  id: 'addr-home',
  label: 'Home',
  address: '10 Tahrir Square, Cairo',
  latitude: 30.0444,
  longitude: 31.2357,
);

final _address = find.byKey(const Key('cust_picker_address'));
final _confirm = find.byKey(const Key('cust_picker_confirm'));
final _unlinked = find.byKey(const Key('cust_picker_unlinked'));

bool _enabled(WidgetTester tester) =>
    tester.widget<QdButton>(_confirm).onPressed != null;

Future<List<PickedPlace?>> _open(
  WidgetTester tester,
  FakeGeoService geo, {
  PickedPlace? initial = const PickedPlace(latitude: 30.1, longitude: 31.3),
  bool lookUpInitial = false,
  bool showNote = true,
  CustomerTestDeps? deps,
}) async {
  usePhone(tester);
  final results = <PickedPlace?>[];
  await tester.pumpWidget(GeoScope(
    service: geo,
    child: customerApp(
      deps ?? CustomerTestDeps(),
      Builder(
        builder: (context) => Scaffold(
          body: TextButton(
            onPressed: () async => results.add(await CustomerPickerPage.open(
              context,
              title: 'Drop-off place',
              initial: initial,
              lookUpInitial: lookUpInitial,
              showNote: showNote,
              reverseAddress: !showNote,
            )),
            child: const Text('open'),
          ),
        ),
      ),
    ),
  ));
  await tester.tap(find.text('open'));
  await tester.pumpAndSettle();
  return results;
}

Future<void> _type(WidgetTester tester, Finder field, String text) async {
  await tester.enterText(field, text);
  await tester.pump(const Duration(milliseconds: 450));
  await tester.pumpAndSettle();
}

Future<void> _drag(WidgetTester tester) async {
  await tester.drag(find.byType(AppMap), const Offset(-100, 60));
  await tester.pumpAndSettle();
}

void main() {
  group('picker', () {
    testWidgets('typed text alone cannot be confirmed; a suggestion can',
        (tester) async {
      final geo = FakeGeoService();
      final results = await _open(tester, geo);
      // A new drop-off starts on the pickup: nothing is chosen yet.
      expect(_enabled(tester), isFalse);

      await _type(tester, _address, 'A far away street');
      expect(_enabled(tester), isFalse);
      expect(_unlinked, findsOneWidget);
      await tester.tap(_confirm);
      await tester.pumpAndSettle();
      expect(results, isEmpty);

      await tester.tap(find.byKey(const Key('addr_suggestion_0')));
      await tester.pumpAndSettle();
      expect(_unlinked, findsNothing);
      await tester.tap(_confirm);
      await tester.pumpAndSettle();
      expect(results.single!.address, '15 Tahrir Square, Abdeen');
      expect(results.single!.latitude, closeTo(30.0444, 1e-6));
    });

    testWidgets('editing the address of the pin blocks until it is put back',
        (tester) async {
      await _open(tester, FakeGeoService(),
          initial: const PickedPlace(
              latitude: 30.1, longitude: 31.3, address: '4 Tahrir St'));
      expect(_enabled(tester), isTrue);
      await _type(tester, _address, '4 Tahrir St, Alexandria');
      expect(_enabled(tester), isFalse);
      await _type(tester, _address, '4 Tahrir St');
      expect(_enabled(tester), isTrue);
    });

    testWidgets('a small nudge brings the address of the pin back',
        (tester) async {
      final geo = FakeGeoService();
      await _open(tester, geo);
      await _drag(tester);
      await _type(tester, _address, 'Somewhere else');
      expect(_enabled(tester), isFalse);
      await tester.drag(find.byType(AppMap), const Offset(-2, 0));
      await tester.pumpAndSettle();
      expect(geo.reverseCalls, hasLength(1));
      expect(find.text('26 July Corridor, Zamalek'), findsOneWidget);
      expect(_enabled(tester), isTrue);
    });

    testWidgets('no confirming the old address while the new one is looked up',
        (tester) async {
      final geo = FakeGeoService()..reverseGate = Completer<void>();
      await _open(tester, geo,
          initial: const PickedPlace(
              latitude: 30.1, longitude: 31.3, address: '4 Tahrir St'));
      await tester.drag(find.byType(AppMap), const Offset(-100, 60));
      await tester.pump();
      expect(_enabled(tester), isFalse);
      geo.reverseGate!.complete();
      await tester.pumpAndSettle();
      expect(find.text('26 July Corridor, Zamalek'), findsOneWidget);
      expect(_enabled(tester), isTrue);
    });

    testWidgets('lookup down: the old address goes and typing takes over',
        (tester) async {
      final geo = FakeGeoService()
        ..reverseError = _down
        ..autocompleteError = _down;
      final results = await _open(tester, geo,
          initial: const PickedPlace(
              latitude: 30.1, longitude: 31.3, address: '4 Tahrir St'));
      await _drag(tester);
      expect(find.text('4 Tahrir St'), findsNothing);
      await _type(tester, _address, '99 El Hegaz St');
      await tester.tap(_confirm);
      await tester.pumpAndSettle();
      expect(results.single!.address, '99 El Hegaz St');
    });

    testWidgets('my location replaces the address of another place',
        (tester) async {
      final results = await _open(
        tester,
        FakeGeoService(),
        initial: const PickedPlace(
            latitude: 30.1, longitude: 31.3, address: '4 Tahrir St'),
        deps: CustomerTestDeps(
            locator: FakeLocator(const LocateResult.found(29.9, 31.1))),
      );
      await tester.tap(find.byKey(const Key('cust_picker_my_location')));
      await tester.pumpAndSettle();
      await tester.tap(_confirm);
      await tester.pumpAndSettle();
      expect(results.single!.address, '26 July Corridor, Zamalek');
      expect(results.single!.latitude, closeTo(29.9, 1e-6));
    });

    testWidgets('a pickup without an address gets it on opening',
        (tester) async {
      final geo = FakeGeoService();
      await _open(tester, geo, lookUpInitial: true);
      expect(geo.reverseCalls, hasLength(1));
      expect(find.text('26 July Corridor, Zamalek'), findsOneWidget);
      expect(_enabled(tester), isTrue);
    });

    testWidgets('a saved place is ready; an old one without a pin is not',
        (tester) async {
      final deps = CustomerTestDeps();
      deps.auth.user = deps.auth.user!.copyWith(
        savedAddresses: const [_home],
        frequentAddresses: [_home.address, 'Gym, Nasr City'],
      );
      await _open(tester, FakeGeoService(), deps: deps);
      await tester.tap(find.byKey(const Key('cust_picker_saved_0')));
      await tester.pumpAndSettle();
      expect(_enabled(tester), isTrue);
      await tester.tap(find.byKey(const Key('cust_picker_legacy_0')));
      await tester.pumpAndSettle();
      expect(_enabled(tester), isFalse);
    });
  });

  group('saved address editor', () {
    Future<acct.AccountTestDeps> openEditor(
        WidgetTester tester, FakeGeoService geo, PickedPlace pin) async {
      usePhone(tester);
      final deps = acct.AccountTestDeps(
        auth: acct.FakeAuthFlow(
            user: acct.FakeAuthFlow.customer(
                saved: const [_home], addresses: const [])),
      );
      await tester.pumpWidget(GeoScope(
        service: geo,
        child: acct.accountApp(
            deps, SavedAddressesPage(pickPin: (_, __) async => pin)),
      ));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('address_0')));
      await tester.pumpAndSettle();
      return deps;
    }

    final field = find.byKey(const Key('address_input'));
    Future<void> tapPin(WidgetTester tester) async {
      await tester.drag(
          find.byKey(const Key('address_editor_list')), const Offset(0, -400));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('address_pin')));
      await tester.pumpAndSettle();
    }

    Future<void> save(WidgetTester tester) async {
      await tester.tap(find.byKey(const Key('address_save')));
      await tester.pumpAndSettle();
    }

    testWidgets('edited text is not saved with the old pin', (tester) async {
      final deps = await openEditor(
          tester,
          FakeGeoService(nextSuggestions: const []),
          const PickedPlace(
              latitude: 29.9, longitude: 31.1, address: 'Road 9, Maadi'));
      await _type(tester, field, 'Another city');
      await save(tester);
      expect(find.byKey(const Key('address_editor')), findsOneWidget);
      expect(
          find.text(
              'Choose the address from the list, or set its place on the map'),
          findsOneWidget);

      await tapPin(tester);
      await save(tester);
      final sent = deps.auth.lastProfileUpdate?['saved_addresses'] as List;
      expect(sent.single['address'], 'Road 9, Maadi');
      expect(sent.single['latitude'], 29.9);
    });

    testWidgets('a new pin without an address drops the old text',
        (tester) async {
      final deps = await openEditor(tester, FakeGeoService(),
          const PickedPlace(latitude: 29.9, longitude: 31.1));
      await tapPin(tester);
      await save(tester);
      expect(find.byKey(const Key('address_editor')), findsOneWidget);
      expect(deps.auth.lastProfileUpdate, isNull);
    });
  });
}
