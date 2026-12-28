import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/api_client.dart';
import 'package:frontend/main.dart' as app;
import 'package:frontend/providers/auth_provider.dart';
import 'package:frontend/providers/chat_provider.dart';
import 'package:frontend/providers/employee_jobs_provider.dart';
import 'package:frontend/providers/employee_location_provider.dart';
import 'package:frontend/providers/locale_provider.dart';
import 'package:frontend/providers/map_tracking_provider.dart';
import 'package:frontend/providers/marketplace_provider.dart';
import 'package:frontend/providers/notifications_provider.dart';
import 'package:frontend/providers/owner_provider.dart';
import 'package:frontend/providers/reconciliation_provider.dart';
import 'package:frontend/providers/theme_provider.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:provider/provider.dart';

/// PERF-START: what a cold start costs. A slow Firebase must not hold the
/// first frame, and a restored session must not ask the server for the same
/// thing twice.
void main() {
  const firebaseChannel =
      'dev.flutter.pigeon.firebase_core_platform_interface.FirebaseCoreHostApi.initializeCore';

  testWidgets('the first frame does not wait for Firebase', (tester) async {
    FlutterSecureStorage.setMockInitialValues({});
    tester.binding.defaultBinaryMessenger.setMockMessageHandler(firebaseChannel,
        (_) async {
      await Future<void>.delayed(const Duration(seconds: 4));
      return null;
    });
    addTearDown(() => tester.binding.defaultBinaryMessenger
        .setMockMessageHandler(firebaseChannel, null));

    app.main();
    var waited = 0;
    while (find.byType(app.MyApp).evaluate().isEmpty && waited < 6000) {
      await tester.pump(const Duration(milliseconds: 50));
      waited += 50;
    }
    debugPrint('MEASURE first frame after $waited ms (Firebase: 4000 ms)');
    expect(waited, lessThanOrEqualTo(100));
    await tester.pumpWidget(const SizedBox());
    await tester.pump(const Duration(seconds: 10));
  });

  testWidgets('a restored session asks for each thing once', (tester) async {
    FlutterSecureStorage.setMockInitialValues({
      'jwt_token': 'tok',
      'user_email': 'a@b.c',
      'user_username': 'Omar',
      'user_role': 'user',
      'user_id': 'u1',
    });
    final calls = <String, int>{};
    final api = ApiClient(client: MockClient((r) async {
      final p = r.url.path.replaceFirst('/api/v1', '');
      calls[p] = (calls[p] ?? 0) + 1;
      await Future<void>.delayed(const Duration(milliseconds: 200));
      final body = switch (p) {
        '/auth/user' => {
            'id': 'u1',
            'email': 'a@b.c',
            'username': 'Omar',
            'role': 'user'
          },
        '/notifications/history' => {'notifications': [], 'has_more': false},
        '/users/services' => {'services': []},
        _ => [],
      };
      return http.Response(jsonEncode(body), 200);
    }));
    await tester.pumpWidget(MultiProvider(
      providers: [
        ChangeNotifierProvider(create: (_) => ThemeProvider()),
        ChangeNotifierProvider(create: (_) => LocaleProvider()),
        ChangeNotifierProvider(create: (_) => AuthProvider(api)),
        ChangeNotifierProvider(create: (_) => OwnerProvider(api)),
        ChangeNotifierProvider(create: (_) => EmployeeJobsProvider(api)),
        ChangeNotifierProvider(create: (_) => MarketplaceProvider(api)),
        ChangeNotifierProvider(create: (_) => ChatProvider(api)),
        ChangeNotifierProvider(
            create: (_) => NotificationsProvider(api,
                sseStreamSource: (
                        {required method, required url, required header}) =>
                    const Stream.empty())),
        ChangeNotifierProvider(create: (_) => MapTrackingProvider(api)),
        ChangeNotifierProvider(create: (_) => ReconciliationProvider(api)),
        ChangeNotifierProvider(create: (_) => EmployeeLocationProvider(api)),
      ],
      child: const app.MyApp(),
    ));
    for (var i = 0; i < 60; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    debugPrint('MEASURE calls in the first 6 s: $calls');
    expect(find.byKey(const Key('customer_shell')), findsOneWidget);
    expect(calls['/auth/user'], 1);
    expect(calls['/notifications/history'], 1);
    await tester.pumpWidget(const SizedBox());
    await tester.pump(const Duration(seconds: 5));
  });
}
