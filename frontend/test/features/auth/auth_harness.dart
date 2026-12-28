import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/ui/qd_theme.dart';
import 'package:frontend/features/auth/auth_nav.dart';
import 'package:frontend/l10n/app_localizations.dart';
import 'package:frontend/models/saved_address.dart';
import 'package:frontend/models/user_profile.dart';
import 'package:frontend/providers/auth_provider.dart';
import 'package:frontend/providers/locale_provider.dart';
import 'package:frontend/providers/theme_provider.dart';
import 'package:frontend/services/social_sign_in.dart';
import 'package:provider/provider.dart';
import 'package:provider/single_child_widget.dart';

/// Shared fakes for the FE-AUTH-ACCOUNT page tests.

const ar = Locale('ar');
const en = Locale('en');
const bothLocales = [ar, en];

/// A scripted failure for one [FakeAuthFlow] method.
class AuthFailure {
  const AuthFailure(this.message, {this.status, this.code, this.reason});

  final String message;
  final int? status;
  final String? code;
  final String? reason;
}

/// AuthProvider fake. Each method records its call in [calls], holds on
/// [gates] (method name → completer) when set, then fails with
/// [failNext] (consumed once; [failAlways] keeps failing) or succeeds with
/// the scripted values below. Error fields behave like the real provider:
/// cleared at the start of a call, set on failure.
class FakeAuthFlow extends ChangeNotifier implements AuthProvider {
  FakeAuthFlow({this.user, this.token});

  @override
  UserProfile? user;

  @override
  String? token;

  @override
  bool isLoading = false;

  /// Passwords given to [requestEmailChange], in order.
  final List<String> emailChangePasswords = [];

  @override
  bool isRestoringSession = false;

  @override
  String? error;

  @override
  int? lastErrorStatusCode;

  @override
  String? lastErrorCode;

  @override
  String? lastErrorReason;

  @override
  String? resetToken;

  @override
  bool get isAuthenticated => token != null;

  final List<String> calls = [];
  final Map<String, AuthFailure> failNext = {};
  final Map<String, AuthFailure> failAlways = {};
  final Map<String, Completer<void>> gates = {};

  /// `dev_otp` returned by signup / login / resend / forgot / email change.
  String? devOtp = '123456';

  /// Login signs straight in (no 2FA) when true.
  bool loginAuthenticates = false;

  /// What verifyResetCode returns on success.
  String? nextResetToken = 'reset-token';

  /// Last profile PATCH body.
  Map<String, Object?>? lastProfileUpdate;
  final List<(bool, String?)> twoFactorCalls = [];

  static UserProfile customer({
    bool twoFactor = true,
    String? accountStatus,
    String? suspensionReason,
    List<String>? addresses,
    List<SavedAddress> saved = const [],
    String role = 'user',
  }) =>
      UserProfile(
        id: 'user-1',
        email: 'mona@example.com',
        username: 'Mona',
        phone: '01001234567',
        role: role,
        frequentAddresses: addresses ??
            (saved.isEmpty
                ? ['Home, 12 Tahrir St', 'Work']
                : [for (final s in saved) s.address]),
        savedAddresses: saved,
        twoFactorEnabled: twoFactor,
        accountStatus: accountStatus,
        suspensionReason: suspensionReason,
      );

  void _clear() {
    error = null;
    lastErrorStatusCode = null;
    lastErrorCode = null;
    lastErrorReason = null;
  }

  /// Runs a scripted call; returns false (with error fields set) on failure.
  Future<bool> _run(String name, String arg, {bool loading = true}) async {
    calls.add('$name:$arg');
    _clear();
    if (loading) isLoading = true;
    notifyListeners();
    final gate = gates[name];
    if (gate != null) await gate.future;
    if (loading) isLoading = false;
    final failure = failNext.remove(name) ?? failAlways[name];
    if (failure != null) {
      error = failure.message;
      lastErrorStatusCode = failure.status;
      lastErrorCode = failure.code;
      lastErrorReason = failure.reason;
      notifyListeners();
      return false;
    }
    notifyListeners();
    return true;
  }

  @override
  void clearError() {
    _clear();
    notifyListeners();
  }

  @override
  Future<String?> login(String email, String password) async {
    if (!await _run('login', email)) return null;
    if (loginAuthenticates) {
      token = 'jwt';
      user = customer();
      notifyListeners();
    }
    return devOtp;
  }

  @override
  Future<String?> signup(
      String email, String username, String password, String role) async {
    if (!await _run('signup', '$email|$username|$role')) return null;
    return devOtp;
  }

  @override
  Future<bool> verifyOtp(String email, String otp) async {
    if (!await _run('verifyOtp', '$email|$otp')) return false;
    token = 'jwt';
    user = customer();
    notifyListeners();
    return true;
  }

  @override
  Future<String?> resendOtp(String email) async {
    if (!await _run('resendOtp', email)) return null;
    return devOtp;
  }

  @override
  Future<String?> forgotPassword(String email) async {
    if (!await _run('forgotPassword', email)) return null;
    return devOtp;
  }

  @override
  Future<String?> verifyResetCode(String email, String otp) async {
    resetToken = null;
    if (!await _run('verifyResetCode', '$email|$otp')) return null;
    resetToken = nextResetToken;
    return resetToken;
  }

  @override
  Future<bool> resetPassword(
      String email, String resetToken, String newPassword) async {
    if (!await _run('resetPassword', '$email|$resetToken|$newPassword')) {
      return false;
    }
    this.resetToken = null;
    return true;
  }

  @override
  Future<void> fetchUserProfile() async {
    await _run('fetchUserProfile', '', loading: false);
  }

  @override
  Future<void> refreshProfileOnOpen() => fetchUserProfile();

  @override
  Future<bool> updateOwnProfile({
    String? username,
    String? phone,
    List<String>? frequentAddresses,
    List<SavedAddress>? savedAddresses,
    bool? twoFactorEnabled,
    String? password,
  }) async {
    lastProfileUpdate = {
      if (username != null) 'username': username,
      if (phone != null) 'phone': phone,
      if (frequentAddresses != null) 'frequent_addresses': frequentAddresses,
      if (savedAddresses != null)
        'saved_addresses': [for (final a in savedAddresses) a.toJson()],
    };
    if (!await _run('updateOwnProfile', '')) {
      throw Exception(error);
    }
    user = user?.copyWith(
      username: username,
      phone: phone,
      frequentAddresses: savedAddresses != null
          ? [for (final a in savedAddresses) a.address]
          : frequentAddresses,
      savedAddresses: savedAddresses == null
          ? null
          : [
              for (var i = 0; i < savedAddresses.length; i++)
                savedAddresses[i].id.isEmpty
                    ? savedAddresses[i].copyWith(id: 'addr_new_$i')
                    : savedAddresses[i],
            ],
    );
    notifyListeners();
    return true;
  }

  @override
  Future<bool> toggleTwoFactor(bool enabled,
      {String? password, SocialCredential? social}) async {
    if (social != null) socialProofs.add(social);
    twoFactorCalls.add((enabled, password));
    if (!await _run('toggleTwoFactor', '$enabled', loading: false)) {
      throw Exception(error);
    }
    user = user?.copyWith(twoFactorEnabled: enabled);
    notifyListeners();
    return true;
  }

  @override
  Future<String?> requestEmailChange(String newEmail,
      {String? password, SocialCredential? social}) async {
    if (social != null) socialProofs.add(social);
    if (password != null) emailChangePasswords.add(password);
    if (!await _run('requestEmailChange', newEmail)) throw Exception(error);
    return devOtp;
  }

  @override
  Future<bool> confirmEmailChange(String otp) async {
    if (!await _run('confirmEmailChange', otp)) throw Exception(error);
    return true;
  }

  /// The sign-in brought back an account that was waiting to be erased.
  bool accountRestored = false;

  @override
  bool takeAccountRestored() {
    final restored = accountRestored;
    accountRestored = false;
    return restored;
  }

  final List<String> deletePasswords = [];

  /// What [deleteAccount] answers when it is not scripted to fail.
  AccountDeletion nextDeletion = AccountDeletion(
      AccountDeletionOutcome.scheduled,
      deleteAfter: DateTime.utc(2027, 1, 24, 12));

  @override
  Future<AccountDeletion> deleteAccount(
      {String? password, SocialCredential? social}) async {
    if (social != null) socialProofs.add(social);
    if (password != null) deletePasswords.add(password);
    if (!await _run('deleteAccount', '')) {
      return const AccountDeletion(AccountDeletionOutcome.failed);
    }
    if (nextDeletion.outcome == AccountDeletionOutcome.scheduled) {
      token = null;
      user = null;
      notifyListeners();
    }
    return nextDeletion;
  }

  /// Credentials given in place of the password.
  final List<SocialCredential> socialProofs = [];

  /// What [socialLogin] answers, in order; the last one repeats.
  List<SocialLoginResult> socialResults = [const SocialSignedIn()];

  void _signedIn() {
    token = 'jwt';
    user = customer();
    notifyListeners();
  }

  @override
  Future<SocialLoginResult?> socialLogin(SocialCredential credential) async {
    if (!await _run('socialLogin', credential.provider.name)) return null;
    final result = socialResults.length > 1
        ? socialResults.removeAt(0)
        : socialResults.single;
    if (result is SocialSignedIn) _signedIn();
    return result;
  }

  @override
  Future<bool> completeSocialSignup(String ticket,
      {required String username, required String phone}) async {
    if (!await _run('completeSocialSignup', '$ticket|$username|$phone')) {
      return false;
    }
    _signedIn();
    return true;
  }

  @override
  Future<bool> completeSocialLink(String ticket, String otp) async {
    if (!await _run('completeSocialLink', '$ticket|$otp')) return false;
    _signedIn();
    return true;
  }

  @override
  Future<void> logout() async {
    calls.add('logout:');
    token = null;
    user = null;
    notifyListeners();
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

/// The phone's sign-in sheets, scripted.
class FakeSocialSignIn extends SocialSignIn {
  FakeSocialSignIn([this.available = SocialProvider.values]);

  /// Installs it for one test.
  factory FakeSocialSignIn.install(
      [List<SocialProvider> available = SocialProvider.values]) {
    final fake = FakeSocialSignIn(available);
    SocialSignIn.debugInstance = fake;
    addTearDown(() => SocialSignIn.debugInstance = null);
    return fake;
  }

  @override
  final List<SocialProvider> available;

  /// The user closes the sheet / the sheet fails, until reset.
  bool cancel = false;
  bool fail = false;
  int opened = 0;

  @override
  Future<SocialCredential?> signIn(SocialProvider provider) async {
    opened++;
    if (fail) throw SocialSignInFailed(provider);
    if (cancel) return null;
    return SocialCredential(provider: provider, idToken: 'id-$opened');
  }
}

class FakeThemeMode extends ChangeNotifier implements ThemeProvider {
  @override
  ThemeMode themeMode = ThemeMode.light;

  @override
  Future<void> setThemeMode(ThemeMode mode) async {
    themeMode = mode;
    notifyListeners();
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class FakeLocale extends ChangeNotifier implements LocaleProvider {
  FakeLocale([this.locale]);

  @override
  Locale? locale;

  final List<Locale?> set = [];

  @override
  Future<void> setLocale(Locale? newLocale) async {
    set.add(newLocale);
    locale = newLocale;
    notifyListeners();
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

/// Records hand-offs instead of building the signed-in app.
class RecordingAuthNav extends AuthNav {
  int homes = 0;
  int signedOut = 0;
  final List<String?> resets = [];

  /// What [openPasswordReset] completes with.
  String? resetResult;

  @override
  Future<void> goHome(BuildContext context) async => homes++;

  @override
  Future<void> goSignedOut(BuildContext context) async => signedOut++;

  @override
  Future<String?> openPasswordReset(BuildContext context,
      {String? email}) async {
    resets.add(email);
    return resetResult;
  }
}

class AuthTestDeps {
  AuthTestDeps({FakeAuthFlow? auth, RecordingAuthNav? nav})
      : auth = auth ?? FakeAuthFlow(),
        nav = nav ?? RecordingAuthNav();

  final FakeAuthFlow auth;
  final RecordingAuthNav nav;
  final FakeThemeMode theme = FakeThemeMode();
  late final FakeLocale locale = FakeLocale();

  /// Extra providers (customer pages).
  final List<SingleChildWidget> extra = [];
}

/// The app around an auth page: the app theme (redesign A, as in
/// main.dart), providers, the nav scope, and the locale from the
/// locale provider when one was set (language switch), else [locale]. [nav]
/// replaces the recording one.
Widget authApp(AuthTestDeps deps, Widget home,
    {Locale locale = en, AuthNav? nav}) {
  return MultiProvider(
    providers: [
      ChangeNotifierProvider<AuthProvider>.value(value: deps.auth),
      ChangeNotifierProvider<ThemeProvider>.value(value: deps.theme),
      ChangeNotifierProvider<LocaleProvider>.value(value: deps.locale),
      ...deps.extra,
    ],
    child: AuthNavScope(
      nav: nav ?? deps.nav,
      child: Consumer2<LocaleProvider, ThemeProvider>(
        builder: (context, l, t, _) => MaterialApp(
          debugShowCheckedModeBanner: false,
          theme: qdLightTheme,
          darkTheme: qdDarkTheme,
          themeMode: t.themeMode,
          locale: l.locale ?? locale,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          home: home,
        ),
      ),
    ),
  );
}

void usePhone(WidgetTester tester) {
  tester.view.physicalSize = const Size(360, 800);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
}

/// Types into the QdTextField with [key].
Future<void> typeInto(WidgetTester tester, String key, String text) =>
    tester.enterText(
        find.descendant(
            of: find.byKey(Key(key)), matching: find.byType(TextField)),
        text);
