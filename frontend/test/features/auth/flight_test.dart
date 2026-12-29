import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/features/auth/auth_gate.dart';
import 'package:frontend/features/auth/flight/arrival.dart';
import 'package:frontend/features/auth/flight/auth_error.dart';
import 'package:frontend/features/auth/flight/auth_stage.dart';
import 'package:frontend/features/auth/flight/flight_paint.dart';
import 'package:frontend/features/auth/login_page.dart';
import 'package:frontend/features/auth/otp_page.dart';
import 'package:frontend/features/courier/courier_shell.dart';
import 'package:frontend/features/customer/customer_shell.dart';
import 'package:frontend/features/owner/owner_shell.dart';

import '../courier/courier_harness.dart' show CourierTestDeps, courierApp;
import '../owner/owner_harness.dart' show OwnerTestDeps, ownerApp;
import 'auth_harness.dart';
import 'journey_harness.dart';

// The sign-in journey (AUTH-FLIGHT): intro, pigeon on the fields, welcome.

const _splash = Key('auth_splash_screen');
const _wait = Key('auth_launch_wait');

Future<void> _run(WidgetTester tester, int ms) async {
  for (var t = 0; t < ms; t += 50) {
    await tester.pump(const Duration(milliseconds: 50));
  }
}

FlightSnapshot _stageOf(WidgetTester tester, Type page) =>
    AuthStage.snapshotOf(tester.element(find.descendant(
        of: find.byType(page), matching: find.byType(AuthStage))))!;

/// The opacity the [name] is shown with on the home screen.
double _nameOpacity(WidgetTester tester, [String name = 'Mona']) => tester
    .widget<Opacity>(find
        .ancestor(of: find.text(name), matching: find.byType(Opacity))
        .first)
    .opacity;

Finder _button(String key) => find.byKey(Key(key));

void main() {
  group('intro', () {
    testWidgets('plays once, then the sign-in page', (tester) async {
      usePhone(tester);
      await tester.pumpWidget(JourneyDeps().app(const AuthGate()));
      await _run(tester, 1500);
      expect(find.byKey(_splash), findsOneWidget);
      await _run(tester, 400);
      expect(find.byKey(_splash), findsNothing);
      expect(find.byType(LoginPage), findsOneWidget);
      await tester.pumpAndSettle();
    });

    testWidgets('a tap skips it', (tester) async {
      usePhone(tester);
      await tester.pumpWidget(JourneyDeps().app(const AuthGate()));
      await _run(tester, 200);
      await tester.tapAt(const Offset(180, 400));
      await tester.pump();
      await tester.pump();
      expect(find.byType(LoginPage), findsOneWidget);
      await tester.pumpAndSettle();
    });

    testWidgets('waits for the session, then plays', (tester) async {
      usePhone(tester);
      final deps = JourneyDeps();
      deps.auth.auth.isRestoringSession = true;
      await tester.pumpWidget(deps.app(const AuthGate()));
      await _run(tester, 500);
      expect(find.byKey(_wait), findsOneWidget);
      expect(find.byType(CircularProgressIndicator), findsNothing);
      await _run(tester, 1000);
      expect(find.byType(CircularProgressIndicator), findsOneWidget);
      deps.auth.auth
        ..isRestoringSession = false
        ..notifyListeners();
      await tester.pump();
      expect(find.byKey(_wait), findsNothing);
      expect(find.byKey(_splash), findsOneWidget);
      await tester.pumpAndSettle();
      expect(find.byType(LoginPage), findsOneWidget);
    });

    testWidgets('signed in: greets, and home loads behind it', (tester) async {
      usePhone(tester);
      final deps = JourneyDeps(
          auth: FakeAuthFlow(user: FakeAuthFlow.customer(), token: 'jwt'));
      deps.auth.auth.isRestoringSession = true;
      await tester.pumpWidget(deps.app(const AuthGate()));
      expect(find.byKey(_wait), findsOneWidget);
      deps.auth.auth
        ..isRestoringSession = false
        ..notifyListeners();
      await tester.pump();
      expect(find.byKey(_splash), findsOneWidget);
      // There from the first frame, so its data loads meanwhile.
      final home = find.byType(CustomerShell, skipOffstage: false);
      expect(home, findsOneWidget);
      final state = tester.state(home);

      await _run(tester, 1400);
      expect(find.text('أهلاً يا Mona'), findsOneWidget);
      await _run(tester, 1000);
      expect(find.byKey(_splash), findsNothing);
      expect(find.byType(CustomerShell), findsOneWidget);
      expect(_nameOpacity(tester), 0);
      // The location permission does not open over the welcome.
      expect(deps.customer.locator.calls, 0);

      await _run(tester, 1300);
      expect(_nameOpacity(tester), 1);
      expect(find.bySemanticsLabel('أهلاً يا Mona'), findsNothing);
      expect(tester.state(find.byType(CustomerShell)), state);
      expect(deps.customer.locator.calls, 1);
      await tester.pump(const Duration(seconds: 3));
    });

    testWidgets('signed in: a tap goes to the home screen', (tester) async {
      usePhone(tester);
      final deps = JourneyDeps(
          auth: FakeAuthFlow(user: FakeAuthFlow.customer(), token: 'jwt'));
      await tester.pumpWidget(deps.app(const AuthGate()));
      await _run(tester, 300);
      await tester.tapAt(const Offset(180, 400));
      await tester.pump();
      await tester.pump();
      expect(find.byKey(_splash), findsNothing);
      expect(_nameOpacity(tester), 1);
      expect(deps.customer.locator.calls, 1);
      await tester.pump(const Duration(seconds: 3));
    });

    testWidgets('signed in, motion off: the home screen at once',
        (tester) async {
      usePhone(tester);
      tester.platformDispatcher.accessibilityFeaturesTestValue =
          const FakeAccessibilityFeatures(disableAnimations: true);
      addTearDown(
          tester.platformDispatcher.clearAccessibilityFeaturesTestValue);
      final deps = JourneyDeps(
          auth: FakeAuthFlow(user: FakeAuthFlow.customer(), token: 'jwt'));
      await tester.pumpWidget(deps.app(const AuthGate()));
      expect(find.byKey(_splash), findsNothing);
      expect(find.byType(CustomerShell), findsOneWidget);
      expect(_nameOpacity(tester), 1);
      await tester.pump(const Duration(seconds: 3));
    });

    testWidgets('motion off: a still picture, then the page', (tester) async {
      usePhone(tester);
      tester.platformDispatcher.accessibilityFeaturesTestValue =
          const FakeAccessibilityFeatures(disableAnimations: true);
      addTearDown(
          tester.platformDispatcher.clearAccessibilityFeaturesTestValue);
      await tester.pumpWidget(JourneyDeps().app(const AuthGate()));
      await tester.pump();
      await tester.pump();
      expect(find.byType(LoginPage), findsOneWidget);
      // One more frame: the drawing takes its size from the laid-out form.
      await tester.pump();
      expect(tester.hasRunningAnimations, isFalse);
    });
  });

  testWidgets('the pigeon stands on the field in use, then on the button',
      (tester) async {
    usePhone(tester);
    await tester.pumpWidget(JourneyDeps().app(const LoginPage()));
    await tester.pumpAndSettle();
    final rest = _stageOf(tester, LoginPage).bird.at;
    expect(rest.dy, lessThan(tester.getTopLeft(_button('login_email')).dy));

    double above(String key) {
      final box =
          find.descendant(of: _button(key), matching: find.byType(TextField));
      return tester.getTopLeft(box).dy - _stageOf(tester, LoginPage).bird.at.dy;
    }

    await tester.tap(find.descendant(
        of: _button('login_email'), matching: find.byType(TextField)));
    await tester.pumpAndSettle();
    expect(above('login_email'), inInclusiveRange(5, 40));

    await typeInto(tester, 'login_email', 'mona@example.com');
    await tester.tap(find.descendant(
        of: _button('login_password'), matching: find.byType(TextField)));
    await tester.pumpAndSettle();
    expect(above('login_password'), inInclusiveRange(5, 40));

    await typeInto(tester, 'login_password', 'secret-pass');
    await tester.pumpAndSettle();
    final bird = _stageOf(tester, LoginPage).bird;
    expect(tester.getTopLeft(_button('login_submit')).dy - bird.at.dy,
        inInclusiveRange(5, 40));
    // The mark at rest: 55 degrees, wings down.
    expect(bird.angle, kRestAngle);
  });

  testWidgets('a refused field: the pigeon goes to the first one',
      (tester) async {
    usePhone(tester);
    await tester.pumpWidget(JourneyDeps().app(const LoginPage()));
    await typeInto(tester, 'login_email', 'mona');
    await typeInto(tester, 'login_password', 'secret-pass');
    await tester.pumpAndSettle();
    await tester.tap(_button('login_submit'));
    await tester.pumpAndSettle();
    final box = tester.getTopLeft(find.descendant(
        of: _button('login_email'), matching: find.byType(TextField)));
    expect(box.dy - _stageOf(tester, LoginPage).bird.at.dy,
        inInclusiveRange(5, 40));
  });

  testWidgets('a refused sign-in: a message with one action', (tester) async {
    usePhone(tester);
    final deps = JourneyDeps();
    deps.auth.auth.failNext['login'] =
        const AuthFailure('Wrong email or password', status: 401);
    await tester.pumpWidget(deps.app(const LoginPage(), locale: en));
    await typeInto(tester, 'login_email', 'mona@example.com');
    await typeInto(tester, 'login_password', 'secret-pass');
    await tester.tap(_button('login_submit'));
    await tester.pumpAndSettle();
    expect(find.byType(AuthError), findsOneWidget);
    expect(find.text('Wrong email or password'), findsOneWidget);
    await tester.tap(find.text('Retry'));
    await tester.pumpAndSettle();
    expect(find.byType(OtpPage), findsOneWidget);
    await tester.pump(const Duration(seconds: 61));
  });

  testWidgets('a wrong code: the pigeon goes with the button', (tester) async {
    usePhone(tester);
    final deps = JourneyDeps();
    deps.auth.auth.failNext['verifyOtp'] =
        const AuthFailure('wrong', status: 401);
    await tester.pumpWidget(
        deps.app(const OtpPage(email: 'mona@example.com', devOtp: '482913')));
    await tester.pumpAndSettle();
    await tester.tap(_button('otp_confirm'));
    await tester.pumpAndSettle();
    final bird = _stageOf(tester, OtpPage).bird.at;
    expect(tester.getTopLeft(_button('otp_confirm')).dy - bird.dy,
        inInclusiveRange(5, 40));
    await tester.pump(const Duration(seconds: 61));
  });

  group('after the code', () {
    Future<JourneyDeps> toCode(WidgetTester tester) async {
      usePhone(tester);
      final deps = JourneyDeps();
      await tester.pumpWidget(
          deps.app(const OtpPage(email: 'mona@example.com', devOtp: '482913')));
      await tester.pumpAndSettle();
      await tester.tap(_button('otp_confirm'));
      return deps;
    }

    testWidgets('greets by name and the name lands on the home screen',
        (tester) async {
      final deps = await toCode(tester);
      await _run(tester, 600);
      expect(find.bySemanticsLabel('أهلاً يا Mona'), findsOneWidget);
      expect(find.byType(OtpPage), findsNothing);

      await _run(tester, 900);
      expect(find.byType(CustomerShell), findsOneWidget);
      expect(_nameOpacity(tester), 0);
      // The location permission does not open over the welcome.
      expect(deps.customer.locator.calls, 0);

      await _run(tester, 1500);
      expect(_nameOpacity(tester), 1);
      expect(find.bySemanticsLabel('أهلاً يا Mona'), findsNothing);
      expect(deps.customer.locator.calls, 1);
      await tester.pump(const Duration(seconds: 3));
    });

    testWidgets('a tap skips it', (tester) async {
      final deps = await toCode(tester);
      await _run(tester, 500);
      await tester.tapAt(const Offset(180, 400));
      await tester.pump();
      await tester.pump();
      expect(_nameOpacity(tester), 1);
      expect(deps.customer.locator.calls, 1);
      await tester.pump(const Duration(seconds: 3));
    });
  });

  group('the name lands on the home screen of', () {
    const from = FlightSnapshot(
        cam: StageCam(Offset(180, 200), 1),
        bird: BirdPose(Offset(180, 600), kRestAngle, 40),
        title: 'Waddify',
        titleSize: 26);

    /// Hidden while the pigeon carries it to its line, shown when it lands.
    Future<void> lands(WidgetTester tester, String name) async {
      await _run(tester, 1500);
      expect(_nameOpacity(tester, name), 0);
      await _run(tester, 1500);
      expect(_nameOpacity(tester, name), 1);
      await tester.pump(const Duration(seconds: 3));
    }

    testWidgets('the owner, with the whole name', (tester) async {
      usePhone(tester);
      await tester.pumpWidget(ownerApp(
          OwnerTestDeps(),
          const ArrivalPage(
              from: from, name: 'Nile Express', child: OwnerShell()),
          locale: ar));
      await lands(tester, 'Nile Express');
    });

    testWidgets('the courier', (tester) async {
      usePhone(tester);
      await tester.pumpWidget(courierApp(CourierTestDeps(),
          const ArrivalPage(from: from, name: 'Karim', child: CourierShell()),
          locale: ar));
      await lands(tester, 'Karim');
    });

    testWidgets('the owner and the courier, at launch', (tester) async {
      usePhone(tester);
      await tester.pumpWidget(ownerApp(OwnerTestDeps(),
          const ArrivalPage.launch(name: 'Nile Express', child: OwnerShell()),
          locale: ar));
      await _run(tester, 1000);
      await lands(tester, 'Nile Express');

      await tester.pumpWidget(courierApp(CourierTestDeps(),
          const ArrivalPage.launch(name: 'Karim', child: CourierShell()),
          locale: ar));
      await _run(tester, 1000);
      await lands(tester, 'Karim');
    });
  });

  testWidgets('a direct sign-in from the launch page greets too',
      (tester) async {
    usePhone(tester);
    final deps = JourneyDeps();
    deps.auth.auth
      ..loginAuthenticates = true
      ..devOtp = null;
    await tester.pumpWidget(deps.app(const AuthGate()));
    await _run(tester, 3500);
    await typeInto(tester, 'login_email', 'mona@example.com');
    await typeInto(tester, 'login_password', 'secret-pass');
    await tester.pumpAndSettle();
    await tester.tap(_button('login_submit'));
    await _run(tester, 600);
    expect(find.bySemanticsLabel('أهلاً يا Mona'), findsOneWidget);
    await _run(tester, 2500);
    expect(find.byType(CustomerShell), findsOneWidget);
    expect(find.byType(LoginPage), findsNothing);
    await tester.pump(const Duration(seconds: 3));
  });

  testWidgets('large text on a small phone does not overflow', (tester) async {
    tester.view.physicalSize = const Size(320, 568);
    tester.view.devicePixelRatio = 1;
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.view.reset);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    for (final locale in bothLocales) {
      for (final page in [
        const LoginPage(),
        const OtpPage(email: 'mona@example.com', devOtp: '482913'),
      ]) {
        await tester.pumpWidget(const SizedBox());
        await tester.pumpWidget(JourneyDeps().app(page, locale: locale));
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
      }
    }
    await tester.pumpWidget(const SizedBox());
  });
}
