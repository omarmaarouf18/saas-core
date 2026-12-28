import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/app_client.dart';
import 'package:frontend/features/account/delete_account_page.dart';
import 'package:frontend/features/account/email_change_sheet.dart';
import 'package:frontend/features/account/security_page.dart';
import 'package:frontend/features/auth/auth_forms.dart';
import 'package:frontend/features/auth/login_page.dart';
import 'package:frontend/features/auth/signup_page.dart';
import 'package:frontend/features/auth/social_code_page.dart';
import 'package:frontend/features/auth/social_signup_page.dart';
import 'package:frontend/providers/auth_provider.dart';
import 'package:frontend/services/social_sign_in.dart';

import '../account/account_harness.dart';

// SOCIAL-SIGN-IN (issue #12): Google and Apple.

const _signup = SocialSignupNeeded(
    ticket: 't-1', email: 'mona@example.com', suggestedName: 'Mona Ali');
const _code =
    SocialCodeNeeded(ticket: 't-2', email: 'mona@work.com', devOtp: null);

Future<void> _pump(WidgetTester tester, AuthTestDeps deps, Widget page,
    {Locale locale = en}) async {
  usePhone(tester);
  await tester.pumpWidget(authApp(deps, page, locale: locale));
  await tester.pumpAndSettle();
}

Future<void> _tap(WidgetTester tester, String key) async {
  await tester.ensureVisible(find.byKey(Key(key)));
  await tester.pumpAndSettle();
  await tester.tap(find.byKey(Key(key)));
  await tester.pumpAndSettle();
}

AccountTestDeps _passwordless([List<String> methods = const ['google']]) =>
    AccountTestDeps(
        auth: FakeAuthFlow(
            token: 'jwt',
            user: FakeAuthFlow.customer().copyWith(signInMethods: methods)));

void main() {
  group('offered', () {
    List<SocialProvider> offered(TargetPlatform platform,
            {AppClient client = AppClient.customer, bool apple = true}) =>
        SocialSignIn.offered(
            client: client,
            platform: platform,
            googleServerId: 'server',
            googleIosId: 'ios',
            apple: apple);

    test('Google on Android, both on iPhone, never without Apple there', () {
      expect(offered(TargetPlatform.android), [SocialProvider.google]);
      expect(offered(TargetPlatform.iOS),
          [SocialProvider.apple, SocialProvider.google]);
      expect(offered(TargetPlatform.iOS, apple: false), isEmpty);
      expect(offered(TargetPlatform.linux), isEmpty);
    });

    test('Console on Android only, never in Employees', () {
      expect(offered(TargetPlatform.android, client: AppClient.console),
          [SocialProvider.google]);
      expect(offered(TargetPlatform.iOS, client: AppClient.console), isEmpty);
      for (final platform in [TargetPlatform.android, TargetPlatform.iOS]) {
        expect(offered(platform, client: AppClient.employees), isEmpty);
      }
    });

    test('only in builds with the IDs', () {
      expect(
          SocialSignIn.offered(
              client: AppClient.customer, platform: TargetPlatform.android),
          isEmpty);
      expect(SocialSignIn.instance.available, isEmpty);
    });
  });

  test('phone numbers: Arabic digits and separators', () {
    expect(normalizePhone(' ٠١٠٠ ١٢٣-٤٥٦٧ '), '01001234567');
    expect(normalizePhone('+20 (100) 123 4567'), '+201001234567');
  });

  testWidgets('without providers the pages look as before', (tester) async {
    FakeSocialSignIn.install(const []);
    await _pump(tester, AuthTestDeps(), const LoginPage());
    expect(find.byKey(const Key('social_google')), findsNothing);
    expect(find.text('or'), findsNothing);
  });

  for (final (name, page) in [
    ('sign-in', const LoginPage() as Widget),
    ('sign-up', const SignupPage()),
  ]) {
    testWidgets('$name: a known account goes home', (tester) async {
      FakeSocialSignIn.install();
      final deps = AuthTestDeps();
      await _pump(tester, deps, page);
      await _tap(tester, 'social_google');
      expect(deps.auth.calls, ['socialLogin:google']);
      expect(deps.nav.homes, 1);
    });
  }

  testWidgets('closing the sheet does nothing', (tester) async {
    FakeSocialSignIn.install().cancel = true;
    final deps = AuthTestDeps();
    await _pump(tester, deps, const LoginPage());
    await _tap(tester, 'social_apple');
    expect(deps.auth.calls, isEmpty);
    expect(find.byKey(const Key('social_error')), findsNothing);
  });

  testWidgets('failures: one banner, retry opens the same provider',
      (tester) async {
    final sheets = FakeSocialSignIn.install()..fail = true;
    final deps = AuthTestDeps();
    await _pump(tester, deps, const LoginPage());
    await _tap(tester, 'social_google');
    expect(find.text("We couldn't open Google sign-in. Try again."),
        findsOneWidget);

    sheets.fail = false;
    deps.auth.failNext['socialLogin'] = const AuthFailure("You're not allowed.",
        status: 403, code: 'social_no_account');
    await tester.ensureVisible(find.text('Retry'));
    await tester.tap(find.text('Retry'));
    await tester.pumpAndSettle();
    expect(sheets.opened, 2);
    expect(
        find.text(
            'No staff account uses this email. Ask your company to add you.'),
        findsOneWidget);
    expect(find.byKey(const Key('login_error')), findsNothing);

    // Submitting the form drops it.
    deps.auth.failNext['login'] = const AuthFailure('Incorrect login details.');
    await typeInto(tester, 'login_email', 'mona@example.com');
    await typeInto(tester, 'login_password', 'x');
    await _tap(tester, 'login_submit');
    expect(find.byKey(const Key('social_error')), findsNothing);
    expect(find.byKey(const Key('login_error')), findsOneWidget);
  });

  testWidgets('one request at a time', (tester) async {
    final sheets = FakeSocialSignIn.install();
    final deps = AuthTestDeps();
    final gate = deps.auth.gates['socialLogin'] = Completer<void>();
    await _pump(tester, deps, const LoginPage());
    await typeInto(tester, 'login_email', 'mona@example.com');
    await typeInto(tester, 'login_password', 'x');
    for (final key in ['social_google', 'social_apple', 'login_submit']) {
      await tester.ensureVisible(find.byKey(Key(key)));
      await tester.tap(find.byKey(Key(key)));
      await tester.pump();
    }
    expect(sheets.opened, 1);
    expect(deps.auth.calls, ['socialLogin:google']);
    gate.complete();
    await tester.pumpAndSettle();
    expect(deps.nav.homes, 1);
  });

  group('new customer', () {
    testWidgets('name is filled in, phone is asked, then home', (tester) async {
      FakeSocialSignIn.install();
      final deps = AuthTestDeps()..auth.socialResults = [_signup];
      await _pump(tester, deps, const LoginPage());
      await _tap(tester, 'social_google');
      expect(find.byType(SocialSignupPage), findsOneWidget);
      expect(find.text('mona@example.com'), findsOneWidget);

      await _tap(tester, 'social_signup_submit');
      expect(find.text('Enter your phone number'), findsOneWidget);
      await typeInto(tester, 'social_signup_phone', '123');
      await _tap(tester, 'social_signup_submit');
      expect(find.text('Enter a number like 01xxxxxxxxx'), findsOneWidget);
      await typeInto(tester, 'social_signup_phone', '٠١٠٠١٢٣٤٥٦٧');
      await _tap(tester, 'social_signup_submit');
      expect(deps.auth.calls.last,
          'completeSocialSignup:t-1|Mona Ali|01001234567');
      expect(deps.nav.homes, 1);
    });

    testWidgets('the console app talks about the business', (tester) async {
      AppClient.debugOverride = AppClient.console;
      addTearDown(() => AppClient.debugOverride = null);
      await _pump(
          tester, AuthTestDeps(), const SocialSignupPage(signup: _signup));
      expect(
          find.textContaining('finish your business account'), findsOneWidget);
      expect(find.textContaining('courier'), findsNothing);
    });

    for (final (code, shown) in [
      ('username_taken', 'This name is taken. Try another one.'),
      ('phone_taken', 'This number is already on another account.'),
    ]) {
      testWidgets('$code is shown at its field', (tester) async {
        final deps = AuthTestDeps()
          ..auth.failNext['completeSocialSignup'] =
              AuthFailure('x', status: 409, code: code);
        await _pump(tester, deps, const SocialSignupPage(signup: _signup));
        await typeInto(tester, 'social_signup_phone', '01001234567');
        await _tap(tester, 'social_signup_submit');
        expect(find.text(shown), findsOneWidget);
        expect(find.byKey(const Key('social_signup_error')), findsNothing);
      });
    }

    testWidgets('an expired sign-in goes back to the start', (tester) async {
      FakeSocialSignIn.install();
      final deps = AuthTestDeps()
        ..auth.socialResults = [_signup]
        ..auth.failNext['completeSocialSignup'] =
            const AuthFailure('x', status: 401, code: 'social_ticket_invalid');
      await _pump(tester, deps, const LoginPage());
      await _tap(tester, 'social_google');
      await typeInto(tester, 'social_signup_phone', '01001234567');
      await _tap(tester, 'social_signup_submit');
      await tester.tap(find.text('Start again'));
      await tester.pumpAndSettle();
      expect(find.byType(LoginPage), findsOneWidget);
      expect(find.byKey(const Key('login_error')), findsNothing);
    });

    testWidgets('a hidden Apple address is explained, not shown',
        (tester) async {
      await _pump(
          tester,
          AuthTestDeps(),
          const SocialSignupPage(
              signup: SocialSignupNeeded(
                  ticket: 't',
                  email: 'x@privaterelay.appleid.com',
                  privateEmail: true)));
      expect(find.textContaining('Your email stays hidden'), findsOneWidget);
      expect(find.text('x@privaterelay.appleid.com'), findsNothing);
    });
  });

  group('existing account', () {
    testWidgets('the code connects it', (tester) async {
      FakeSocialSignIn.install();
      final deps = AuthTestDeps()..auth.socialResults = [_code];
      await _pump(tester, deps, const LoginPage());
      await _tap(tester, 'social_google');
      expect(find.byType(SocialCodePage), findsOneWidget);
      expect(find.text('mona@work.com'), findsOneWidget);
      await tester.enterText(
          find.descendant(
              of: find.byKey(const Key('otp_boxes')),
              matching: find.byType(EditableText)),
          '482913');
      await tester.pumpAndSettle();
      expect(deps.auth.calls.last, 'completeSocialLink:t-2|482913');
      expect(deps.nav.homes, 1);
      await tester.pumpWidget(const SizedBox());
    });

    testWidgets('sending again uses the new ticket', (tester) async {
      final sheets = FakeSocialSignIn.install();
      final deps = AuthTestDeps()
        ..auth.socialResults = [
          const SocialCodeNeeded(
              ticket: 't-3', email: 'mona@work.com', devOtp: '111222')
        ];
      await _pump(tester, deps,
          const SocialCodePage(provider: SocialProvider.google, first: _code));
      for (var i = 0; i < 61; i++) {
        await tester.pump(const Duration(seconds: 1));
      }
      sheets.cancel = true;
      await _tap(tester, 'otp_resend');
      expect(find.byKey(const Key('otp_resend_error')), findsOneWidget);
      sheets.cancel = false;
      await _tap(tester, 'otp_resend');
      await _tap(tester, 'otp_confirm');
      expect(deps.auth.calls.last, 'completeSocialLink:t-3|111222');
      await tester.pumpWidget(const SizedBox());
    });
  });

  group('account without a password', () {
    testWidgets('deletion is confirmed with Google', (tester) async {
      final sheets = FakeSocialSignIn.install()..cancel = true;
      final deps = _passwordless();
      await pumpAccount(tester, deps, const DeleteAccountPage());
      expect(find.byKey(const Key('delete_account_password')), findsNothing);
      await _tap(tester, 'delete_account_confirm');
      expect(deps.auth.calls, isEmpty);

      sheets.cancel = false;
      deps.auth.failNext['deleteAccount'] =
          const AuthFailure('x', status: 401, code: 'social_not_linked');
      await _tap(tester, 'delete_account_confirm');
      expect(find.textContaining("not the account you sign in with"),
          findsOneWidget);

      await tester
          .ensureVisible(find.byKey(const Key('delete_account_confirm')));
      await tester.tap(find.byKey(const Key('delete_account_confirm')));
      await tester.pump();
      await tester.pump(const Duration(seconds: 1));
      // Every try carries a new proof.
      expect([for (final p in deps.auth.socialProofs) p.idToken],
          ['id-2', 'id-3']);
      expect(deps.auth.deletePasswords, isEmpty);
      expect(deps.nav.signedOut, 1);
    });

    testWidgets('Apple only, on Android: says how to get a password',
        (tester) async {
      FakeSocialSignIn.install(const [SocialProvider.google]);
      final deps = _passwordless(const ['apple']);
      await pumpAccount(tester, deps, const DeleteAccountPage());
      expect(
          find.textContaining("isn't available on this phone"), findsOneWidget);
      await _tap(tester, 'delete_account_confirm');
      expect(deps.auth.calls, isEmpty);
    });

    testWidgets('an account that has both keeps its password', (tester) async {
      FakeSocialSignIn.install();
      await pumpAccount(tester, _passwordless(const ['password', 'google']),
          const DeleteAccountPage());
      expect(find.byKey(const Key('delete_account_password')), findsOneWidget);
    });

    testWidgets('2-step verification off', (tester) async {
      FakeSocialSignIn.install();
      final deps = _passwordless();
      await pumpAccount(tester, deps, const SecurityPage());
      await tester.tap(find.byType(Switch));
      await tester.pumpAndSettle();
      await _tap(tester, 'two_factor_off_confirm');
      expect(find.byKey(const Key('two_factor_password')), findsNothing);
      await _tap(tester, 'two_factor_password_confirm');
      expect(deps.auth.twoFactorCalls, [(false, null)]);
      expect(deps.auth.socialProofs, hasLength(1));
    });

    testWidgets('email change, and a resend with a new proof', (tester) async {
      FakeSocialSignIn.install();
      final deps = _passwordless()..auth.devOtp = null;
      await pumpAccount(tester, deps, const Scaffold(body: EmailChangeSheet()));
      expect(find.byKey(const Key('email_change_password')), findsNothing);
      await typeInto(tester, 'email_change_input', 'new@example.com');
      await _tap(tester, 'email_change_send');
      for (var i = 0; i < 61; i++) {
        await tester.pump(const Duration(seconds: 1));
      }
      await _tap(tester, 'otp_resend');
      expect(deps.auth.calls, [
        'requestEmailChange:new@example.com',
        'requestEmailChange:new@example.com'
      ]);
      expect([for (final p in deps.auth.socialProofs) p.idToken],
          ['id-1', 'id-2']);
      await tester.pumpWidget(const SizedBox());
    });
  });
}
