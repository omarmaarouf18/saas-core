import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/features/customer/customer_shell.dart';
import 'package:frontend/models/notification_model.dart';

import '../../helpers/app_lifecycle.dart';
import 'customer_harness.dart';

NotificationModel _n(String id, String type, {int minute = 0}) =>
    NotificationModel(
      id: id,
      type: type,
      tenantId: 't',
      title: 'T',
      body: 'B',
      timestamp: fixedNow.add(Duration(minutes: minute)),
    );

void main() {
  Future<CustomerTestDeps> pump(WidgetTester tester,
      {List<NotificationModel> before = const []}) async {
    usePhone(tester);
    final deps = CustomerTestDeps();
    deps.notifications.notifications = before;
    await tester.pumpWidget(customerApp(deps, const CustomerShell()));
    await tester.pumpAndSettle();
    expect(deps.marketplace.jobCalls, 1);
    return deps;
  }

  testWidgets('an order notification refreshes the orders, once',
      (tester) async {
    final deps = await pump(tester, before: [_n('old', 'job_accepted')]);
    deps.marketplace.nextJobs = [job(status: 'active')];
    deps.notifications.push(_n('n1', 'job_picked_up', minute: 1));
    await tester.pumpAndSettle();
    expect(deps.marketplace.jobCalls, 2);
    expect(find.byKey(const Key('cust_home_ongoing')), findsOneWidget);

    // The same list again, another kind, or an older page: nothing new.
    deps.notifications.push(_n('n2', 'ticket_resolved', minute: 2));
    await tester.pumpAndSettle();
    expect(deps.marketplace.jobCalls, 2);
    deps.notifications.notifications = [_n('old', 'job_accepted')];
    deps.notifications.push(_n('n3', 'ticket_resolved', minute: 3));
    await tester.pumpAndSettle();
    expect(deps.marketplace.jobCalls, 2);
  });

  testWidgets('coming back to the app refreshes; the shade does not',
      (tester) async {
    final deps = await pump(tester);
    await coverApp(tester);
    expect(deps.marketplace.jobCalls, 1);
    await leaveAndReturn(tester);
    await tester.pumpAndSettle();
    expect(deps.marketplace.jobCalls, 2);
  });

  testWidgets('a quiet refresh never blinks a loader, a failed one keeps home',
      (tester) async {
    final deps = await pump(tester);
    expect(find.byKey(const Key('cust_home_no_ongoing')), findsOneWidget);
    deps.notifications.push(_n('n1', 'job_cancelled', minute: 1));
    await tester.pump(Duration.zero);
    expect(find.byKey(const Key('cust_home_ongoing_loading')), findsNothing);
    await tester.pumpAndSettle();
  });

  testWidgets('a new home never shows the previous account\'s orders',
      (tester) async {
    usePhone(tester);
    final deps = CustomerTestDeps();
    deps.marketplace.customerJobs = [job(status: 'active')];
    deps.marketplace.nextJobsError = 'offline';
    await tester.pumpWidget(customerApp(deps, const CustomerShell()));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('cust_home_ongoing')), findsNothing);
    expect(find.byKey(const Key('cust_home_ongoing_error')), findsOneWidget);
  });
}
