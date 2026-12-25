import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/features/account/delete_account_page.dart';
import 'package:frontend/features/account/security_page.dart';
import 'package:frontend/providers/auth_provider.dart';

import 'account_harness.dart';

// ACCOUNT-DELETE (issue #61): the app side of DELETE /auth/user.

AccountTestDeps _deps({String role = 'user'}) => AccountTestDeps(
    auth: FakeAuthFlow(user: FakeAuthFlow.customer(role: role), token: 'jwt'));

Future<void> _tap(WidgetTester tester, String key) async {
  await tester.ensureVisible(find.byKey(Key(key)));
  await tester.pump();
  await tester.tap(find.byKey(Key(key)));
}

/// Not pumpAndSettle: once the account is closed the button keeps its spinner
/// (the fake navigation leaves this page up).
Future<void> _settle(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
}

Future<void> _submit(WidgetTester tester, String password) async {
  await tester.ensureVisible(find.byKey(const Key('delete_account_password')));
  await typeInto(tester, 'delete_account_password', password);
  await _tap(tester, 'delete_account_confirm');
  await _settle(tester);
}

void main() {
  testWidgets('security opens it; nothing is sent without a password',
      (tester) async {
    final deps = _deps();
    await pumpAccount(tester, deps, const SecurityPage());
    await _tap(tester, 'delete_account_open');
    await tester.pumpAndSettle();
    expect(find.byType(DeleteAccountPage), findsOneWidget);
    expect(find.byKey(const Key('delete_account_owner_note')), findsNothing);

    await _tap(tester, 'delete_account_confirm');
    await tester.pump();
    expect(find.text('Enter your password'), findsOneWidget);
    expect(deps.auth.calls, isEmpty);
  });

  testWidgets('an owner is told about services and staff', (tester) async {
    await pumpAccount(tester, _deps(role: 'owner'), const DeleteAccountPage());
    expect(find.byKey(const Key('delete_account_owner_note')), findsOneWidget);
  });

  testWidgets('success: date shown, stream stopped, signed-out screen',
      (tester) async {
    final deps = _deps();
    await pumpAccount(tester, deps, const DeleteAccountPage());
    await _submit(tester, 'Mona-pass-1');
    expect(deps.auth.deletePasswords, ['Mona-pass-1']);
    expect(deps.auth.calls, isNot(contains('logout:')));
    expect(deps.notifications.unsubscribes, 1);
    expect(deps.nav.signedOut, 1);
    expect(
        find.text('Your account is closed and will be erased on Jan 24, 2027. '
            'Sign in before then to keep it.'),
        findsOneWidget);
  });

  testWidgets('blockers say what to do and allow another try', (tester) async {
    final deps = _deps();
    deps.auth.nextDeletion = const AccountDeletion(
        AccountDeletionOutcome.blocked,
        blockers: {'open_jobs': 2, 'wallet_balance': 1, 'pending_payout': 1});
    await pumpAccount(tester, deps, const DeleteAccountPage());
    await _submit(tester, 'Mona-pass-1');
    expect(find.byKey(const Key('delete_account_blocked')), findsOneWidget);
    for (final text in [
      'You have 2 open orders. Finish or cancel them first.',
      "Your wallet isn't empty. Withdraw the money or contact support first.",
      "A withdrawal is still being processed. Wait until it's done.",
    ]) {
      expect(find.textContaining(text), findsOneWidget);
    }
    expect(deps.nav.signedOut, 0);

    deps.auth.nextDeletion =
        const AccountDeletion(AccountDeletionOutcome.scheduled);
    await _tap(tester, 'delete_account_confirm');
    await _settle(tester);
    expect(
        find.text('Your account is closed. Sign in within 30 days to keep it.'),
        findsOneWidget);
    expect(deps.nav.signedOut, 1);
  });

  testWidgets('one open order in Arabic', (tester) async {
    final deps = _deps();
    deps.auth.nextDeletion = const AccountDeletion(
        AccountDeletionOutcome.blocked,
        blockers: {'open_jobs': 1});
    await pumpAccount(tester, deps, const DeleteAccountPage(), locale: ar);
    await _submit(tester, 'Mona-pass-1');
    expect(
        find.text('عندك طلب لسه مفتوح. خلصه أو الغيه الأول.'), findsOneWidget);
  });

  for (final (status, serverText, shown) in [
    (401, 'Incorrect login details.', "That password isn't right."),
    (
      429,
      'too many attempts. Please try again in 60 seconds.',
      'too many attempts. Please try again in 60 seconds.'
    ),
    (503, 'x', "We couldn't finish closing your account. Try again."),
  ]) {
    testWidgets('error [$status] stays on the page', (tester) async {
      final deps = _deps();
      deps.auth.failNext['deleteAccount'] =
          AuthFailure(serverText, status: status, reason: serverText);
      await pumpAccount(tester, deps, const DeleteAccountPage());
      await _submit(tester, 'Mona-pass-1');
      expect(find.text(shown), findsOneWidget);
      expect(deps.nav.signedOut, 0);
    });
  }

  testWidgets('a session lost on the way leads to the signed-out screen',
      (tester) async {
    final deps = _deps();
    deps.auth.failNext['deleteAccount'] =
        const AuthFailure('Incorrect login details.', status: 401);
    deps.auth.gates['deleteAccount'] = Completer<void>();
    await pumpAccount(tester, deps, const DeleteAccountPage());
    await typeInto(tester, 'delete_account_password', 'Mona-pass-1');
    await _tap(tester, 'delete_account_confirm');
    await tester.pump();
    // Locked while the request runs.
    expect(
        tester.widget<PopScope>(find.byType(PopScope).first).canPop, isFalse);
    deps.auth.token = null;
    deps.auth.gates.remove('deleteAccount')!.complete();
    await _settle(tester);
    expect(deps.nav.signedOut, 1);
    expect(find.text("That password isn't right."), findsNothing);
  });
}
