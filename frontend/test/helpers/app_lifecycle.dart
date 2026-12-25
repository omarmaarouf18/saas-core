import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';

void _go(WidgetTester tester, List<AppLifecycleState> states) {
  for (final s in states) {
    tester.binding.handleAppLifecycleStateChanged(s);
  }
}

/// The notification shade or a permission dialog over the app, then gone.
Future<void> coverApp(WidgetTester tester) async {
  _go(tester, [AppLifecycleState.inactive, AppLifecycleState.resumed]);
  await tester.pump();
}

/// The user opens another app, then comes back.
Future<void> leaveAndReturn(WidgetTester tester) async {
  _go(tester, [
    AppLifecycleState.inactive,
    AppLifecycleState.hidden,
    AppLifecycleState.paused,
    AppLifecycleState.hidden,
    AppLifecycleState.inactive,
    AppLifecycleState.resumed,
  ]);
  await tester.pump();
}
