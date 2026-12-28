import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/app_client.dart';
import 'package:frontend/features/auth/flight/auth_stage.dart';
import 'package:frontend/features/auth/login_page.dart';
import 'package:frontend/features/auth/otp_page.dart';
import 'package:frontend/features/auth/signup_page.dart';
import 'package:frontend/services/social_sign_in.dart';

import '../customer/customer_harness.dart' show loadPlexFont;
import 'auth_harness.dart';

Future<void> _pump(WidgetTester tester, AuthTestDeps deps, Widget page,
    {Locale locale = en}) async {
  usePhone(tester);
  await tester.pumpWidget(authApp(deps, page, locale: locale));
  await tester.pumpAndSettle();
}

Future<void> _fillLogin(WidgetTester tester,
    {String email = 'mona@example.com',
    String password = 'secret-pass'}) async {
  await typeInto(tester, 'login_email', email);
  await typeInto(tester, 'login_password', password);
}

void main() {
  group('sign in', () {
    testWidgets('validates email and password before calling the server',
        (tester) async {
      final deps = AuthTestDeps();
      await _pump(tester, deps, const LoginPage());
      await tester.tap(find.byKey(const Key('login_submit')));
      await tester.pump();
      expect(find.text('Enter your email'), findsOneWidget);
      expect(find.text('Enter your password'), findsOneWidget);

      await typeInto(tester, 'login_email', 'not-an-email');
      await tester.tap(find.byKey(const Key('login_submit')));
      await tester.pump();
      expect(find.text('Enter an email like name@example.com'), findsOneWidget);
      expect(deps.auth.calls, isEmpty);
    });

    testWidgets('2FA account: opens the code page with the dev code',
        (tester) async {
      final deps = AuthTestDeps();
      await _pump(tester, deps, const LoginPage());
      await _fillLogin(tester);
      await tester.tap(find.byKey(const Key('login_submit')));
      await tester.pumpAndSettle();
      expect(deps.auth.calls, ['login:mona@example.com']);
      expect(find.byType(OtpPage), findsOneWidget);
      expect(find.text('mona@example.com'), findsOneWidget);
      expect(find.byKey(const Key('otp_dev_banner')), findsOneWidget);
      expect(deps.nav.homes, 0);
    });

    testWidgets('2FA challenge: "send again" resends the sign-in code',
        (tester) async {
      final deps = AuthTestDeps();
      await _pump(tester, deps, const LoginPage());
      await _fillLogin(tester);
      await tester.tap(find.byKey(const Key('login_submit')));
      await tester.pumpAndSettle();
      await tester.pump(const Duration(seconds: 60));
      await tester.tap(find.byKey(const Key('otp_resend')));
      await tester.pump();
      // POST /auth/resend-otp for the challenge's email (USER-AUTH-BE
      // item 6 resends a pending login challenge, not only a sign-up).
      expect(deps.auth.calls,
          ['login:mona@example.com', 'resendOtp:mona@example.com']);
      expect(find.text('We sent you a new code.'), findsOneWidget);
      await tester.pump(const Duration(seconds: 60));
    });

    testWidgets('no second step: goes home', (tester) async {
      final deps = AuthTestDeps()..auth.loginAuthenticates = true;
      await _pump(tester, deps, const LoginPage());
      await _fillLogin(tester);
      await tester.tap(find.byKey(const Key('login_submit')));
      await tester.pumpAndSettle();
      expect(deps.nav.homes, 1);
      expect(find.byType(OtpPage), findsNothing);
    });

    testWidgets('loading, then a server error banner with retry',
        (tester) async {
      final deps = AuthTestDeps();
      deps.auth.gates['login'] = Completer<void>();
      deps.auth.failNext['login'] =
          const AuthFailure('invalid email or password', status: 401);
      await _pump(tester, deps, const LoginPage());
      await _fillLogin(tester);
      await tester.tap(find.byKey(const Key('login_submit')));
      await tester.pump();
      expect(find.byType(CircularProgressIndicator), findsOneWidget);
      // A second tap while in flight is ignored.
      await tester.tap(find.byKey(const Key('login_submit')));
      deps.auth.gates.remove('login')!.complete();
      await tester.pumpAndSettle();
      expect(deps.auth.calls.length, 1);
      expect(find.text('invalid email or password'), findsOneWidget);

      await tester.tap(find.text('Retry'));
      await tester.pumpAndSettle();
      expect(deps.auth.calls.length, 2);
      expect(find.byKey(const Key('login_error')), findsNothing);
    });

    testWidgets('language pill switches to Arabic, theme icon cycles',
        (tester) async {
      final deps = AuthTestDeps();
      await _pump(tester, deps, const LoginPage());
      await tester.tap(find.byKey(const Key('login_language')));
      await tester.pumpAndSettle();
      expect(deps.locale.set, [ar]);
      expect(find.text('أهلاً بيك'), findsOneWidget);
      expect(find.text('English'), findsOneWidget);

      await tester.tap(find.byKey(const Key('login_theme')));
      await tester.pumpAndSettle();
      expect(deps.theme.themeMode, ThemeMode.dark);
      await tester.tap(find.byKey(const Key('login_theme')));
      await tester.pumpAndSettle();
      expect(deps.theme.themeMode, ThemeMode.system);
      await tester.tap(find.byKey(const Key('login_theme')));
      await tester.pumpAndSettle();
      expect(deps.theme.themeMode, ThemeMode.light);
    });

    testWidgets(
        'forgot password hands over the typed email and prefills '
        'the email the reset ended with', (tester) async {
      final deps = AuthTestDeps()..nav.resetResult = 'new@example.com';
      await _pump(tester, deps, const LoginPage());
      await typeInto(tester, 'login_email', ' mona@example.com ');
      await tester.tap(find.byKey(const Key('login_forgot')));
      await tester.pumpAndSettle();
      expect(deps.nav.resets, ['mona@example.com']);
      expect(find.text('new@example.com'), findsOneWidget);
    });

    testWidgets('the staff apps start at the form, with no line above it',
        (tester) async {
      addTearDown(() => AppClient.debugOverride = null);
      for (final client in [AppClient.console, AppClient.employees]) {
        AppClient.debugOverride = client;
        await _pump(tester, AuthTestDeps(), LoginPage(key: ValueKey(client)));
        expect(find.byType(AuthNote), findsNothing);
        expect(find.byKey(const Key('login_email')), findsOneWidget);
      }
    });

    testWidgets('sign-up link opens sign-up, back returns', (tester) async {
      final deps = AuthTestDeps();
      await _pump(tester, deps, const LoginPage());
      await tester.tap(find.text('Create one'));
      await tester.pumpAndSettle();
      expect(find.byType(SignupPage), findsOneWidget);
      await tester.tap(find.byKey(const Key('auth_back')));
      await tester.pumpAndSettle();
      expect(find.byType(LoginPage), findsOneWidget);
    });
  });

  group('sign up', () {
    testWidgets('customer app: no role picker, businesses go to the Console',
        (tester) async {
      final deps = AuthTestDeps();
      await _pump(tester, deps, const SignupPage());
      expect(find.byKey(const Key('signup_role_customer')), findsNothing);
      expect(find.byKey(const Key('signup_role_owner')), findsNothing);
      expect(
          find.text('Run a delivery, ride or shipping business? '
              'Sign up in Waddify Console.'),
          findsOneWidget);
      await typeInto(tester, 'signup_name', 'Mona Ali');
      await typeInto(tester, 'signup_email', 'mona@example.com');
      await typeInto(tester, 'signup_password', 'long-enough-1');
      await tester.tap(find.byKey(const Key('signup_submit')));
      await tester.pumpAndSettle();
      expect(deps.auth.calls, ['signup:mona@example.com|Mona Ali|user']);
      expect(find.byType(OtpPage), findsOneWidget);
    });

    testWidgets('back from the code page keeps the form', (tester) async {
      final deps = AuthTestDeps();
      await _pump(tester, deps, const SignupPage());
      await typeInto(tester, 'signup_name', 'Mona Ali');
      await typeInto(tester, 'signup_email', 'mona@exmaple.com');
      await typeInto(tester, 'signup_password', 'long-enough-1');
      await tester.tap(find.byKey(const Key('signup_submit')));
      await tester.pumpAndSettle();
      expect(find.byType(OtpPage), findsOneWidget);
      await tester.tap(find.byKey(const Key('auth_back')));
      await tester.pumpAndSettle();
      expect(find.byType(SignupPage), findsOneWidget);
      expect(find.text('Mona Ali'), findsOneWidget);
      expect(find.text('mona@exmaple.com'), findsOneWidget);
    });

    testWidgets('console app: signs up a business owner', (tester) async {
      AppClient.debugOverride = AppClient.console;
      addTearDown(() => AppClient.debugOverride = null);
      final deps = AuthTestDeps();
      await _pump(tester, deps, const SignupPage());
      expect(find.byKey(const Key('signup_role_owner')), findsNothing);
      expect(find.textContaining('Waddify Employees'), findsOneWidget);
      await typeInto(tester, 'signup_name', 'منى علي');
      await typeInto(tester, 'signup_email', 'mona@example.com');
      await typeInto(tester, 'signup_password', 'long-enough-1');
      await tester.tap(find.byKey(const Key('signup_submit')));
      await tester.pumpAndSettle();
      expect(deps.auth.calls.single, endsWith('|owner'));
    });

    testWidgets('client checks: name rules and password length',
        (tester) async {
      final deps = AuthTestDeps();
      await _pump(tester, deps, const SignupPage());
      await typeInto(tester, 'signup_name', 'Mo');
      await typeInto(tester, 'signup_email', 'mona@example.com');
      await typeInto(tester, 'signup_password', 'short');
      await tester.tap(find.byKey(const Key('signup_submit')));
      await tester.pump();
      expect(find.text('The name needs at least 3 letters'), findsOneWidget);
      expect(
          find.text('Password must be at least 8 characters'), findsOneWidget);

      await typeInto(tester, 'signup_name', 'Mona!');
      await tester.tap(find.byKey(const Key('signup_submit')));
      await tester.pump();
      expect(
          find.text('Use letters, numbers, spaces or _ only'), findsOneWidget);
      expect(deps.auth.calls, isEmpty);
    });

    for (final (reason, enText, arText) in [
      (
        'password is too common',
        "This password is too common — pick a less guessable one.",
        'الباسورد ده شائع أوي — اختار واحد صعب التخمين.'
      ),
      (
        'password must be at least 8 characters',
        'Password must be at least 8 characters',
        'الباسورد لازم يكون 8 حروف على الأقل'
      ),
    ]) {
      for (final locale in bothLocales) {
        testWidgets('server weak_password "$reason" is localized [$locale]',
            (tester) async {
          final deps = AuthTestDeps();
          // The provider's banner text is English; the page localizes.
          deps.auth.failNext['signup'] = AuthFailure(
              'This password is too common — pick a less guessable one.',
              status: 400,
              code: 'weak_password',
              reason: reason);
          await _pump(tester, deps, const SignupPage(), locale: locale);
          await typeInto(tester, 'signup_name', 'Mona Ali');
          await typeInto(tester, 'signup_email', 'mona@example.com');
          await typeInto(tester, 'signup_password', 'password123');
          await tester.tap(find.byKey(const Key('signup_submit')));
          await tester.pumpAndSettle();
          final banner = find.byKey(const Key('signup_error'));
          expect(
              find.descendant(
                  of: banner,
                  matching: find.text(locale == ar ? arText : enText)),
              findsOneWidget);
          expect(find.byType(OtpPage), findsNothing);
        });
      }
    }
  });

  for (final restored in [true, false]) {
    testWidgets('direct sign-in, account restored: $restored', (tester) async {
      final deps = AuthTestDeps()
        ..auth.loginAuthenticates = true
        ..auth.accountRestored = restored;
      await _pump(tester, deps, const LoginPage());
      await typeInto(tester, 'login_email', 'mona@example.com');
      await typeInto(tester, 'login_password', 'Mona-pass-1');
      await tester.tap(find.byKey(const Key('login_submit')));
      await tester.pump();
      await tester.pump(const Duration(seconds: 1));
      expect(find.text("Welcome back. Your account won't be deleted."),
          restored ? findsOneWidget : findsNothing);
      expect(deps.nav.homes, 1);
    });
  }

  group('the drawing takes the room that the form leaves', () {
    /// The sign-in page with a Google button, on a phone with the
    /// three-button bar.
    Future<void> open(WidgetTester tester, AppClient app, Size size) async {
      AppClient.debugOverride = app;
      addTearDown(() => AppClient.debugOverride = null);
      FakeSocialSignIn.install([SocialProvider.google]);
      tester.view
        ..physicalSize = size
        ..devicePixelRatio = 1
        ..padding = const FakeViewPadding(top: 28, bottom: 48)
        ..viewPadding = const FakeViewPadding(top: 28, bottom: 48);
      addTearDown(tester.view.reset);
      await loadPlexFont();
      await tester.pumpWidget(
          authApp(AuthTestDeps(), LoginPage(key: ValueKey(size)), locale: ar));
      await tester.pumpAndSettle();
    }

    double scroll(WidgetTester tester) => tester
        .state<ScrollableState>(find.byType(Scrollable).first)
        .position
        .maxScrollExtent;
    double scale(WidgetTester tester) => AuthStage.snapshotOf(
            tester.element(find.byKey(const Key('login_email'))))!
        .cam
        .scale;

    for (final app in AppClient.values) {
      testWidgets('${app.displayName}: no scrolling from 360x720 up',
          (tester) async {
        for (final size in const [
          Size(360, 720),
          Size(360, 800),
          Size(393, 851),
        ]) {
          await open(tester, app, size);
          expect(scroll(tester), 0, reason: '$size');
        }
      });
    }

    testWidgets('smaller on a short phone, and a message does not resize it',
        (tester) async {
      await open(tester, AppClient.console, const Size(360, 800));
      final tall = scale(tester);
      await open(tester, AppClient.console, const Size(360, 720));
      final short = scale(tester);
      expect(short, lessThan(tall));

      await tester.tap(find.byKey(const Key('login_submit')));
      await tester.pumpAndSettle();
      expect(scale(tester), short);
    });

    testWidgets('the keyboard does not resize it', (tester) async {
      await open(tester, AppClient.console, const Size(360, 720));
      final before = scale(tester);
      // The keyboard covers the bar at the bottom.
      tester.view
        ..padding = const FakeViewPadding(top: 28)
        ..viewInsets = const FakeViewPadding(bottom: 300);
      await tester.pumpAndSettle();
      expect(scale(tester), before);
    });
  });
}
