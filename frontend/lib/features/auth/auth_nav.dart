import 'package:flutter/material.dart';

import '../../l10n/l10n.dart';
import '../../providers/auth_provider.dart';
import 'login_page.dart';
import 'reset_password_page.dart';
import 'role_home.dart';

/// Navigation out of the redesigned auth pages. Swappable through
/// [AuthNavScope] so tests do not build the whole signed-in app.
class AuthNav {
  const AuthNav();

  /// After a successful sign-in: the role's home screen, replacing the
  /// whole stack so back never returns to the sign-in pages (the old
  /// OtpScreen did the same).
  Future<void> goHome(BuildContext context) =>
      Navigator.of(context).pushAndRemoveUntil<void>(
        MaterialPageRoute<void>(builder: (_) => const RoleHome()),
        (route) => false,
      );

  /// Password reset from the sign-in page. Completes with the email the
  /// reset ended with (to prefill sign-in), or null.
  Future<String?> openPasswordReset(BuildContext context, {String? email}) =>
      Navigator.of(context).push<String>(MaterialPageRoute<String>(
        builder: (_) => ResetPasswordPage(initialEmail: email),
      ));

  /// After signing out: the sign-in page, replacing the stack.
  Future<void> goSignedOut(BuildContext context) =>
      Navigator.of(context).pushAndRemoveUntil<void>(
        MaterialPageRoute<void>(builder: (_) => const LoginPage()),
        (route) => false,
      );
}

/// Says that this sign-in kept an account that was waiting to be erased.
/// Call it before leaving the sign-in pages: the notice belongs to the app's
/// messenger and stays up on the next screen.
void showAccountRestoredNotice(BuildContext context, AuthProvider auth) {
  if (!auth.takeAccountRestored()) return;
  ScaffoldMessenger.maybeOf(context)
    ?..hideCurrentSnackBar()
    ..showSnackBar(SnackBar(
      duration: const Duration(seconds: 8),
      content: Text(context.l10n.authAccountRestored),
    ));
}

class AuthNavScope extends InheritedWidget {
  const AuthNavScope({super.key, required this.nav, required super.child});

  final AuthNav nav;

  static AuthNav of(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<AuthNavScope>()?.nav ??
      const AuthNav();

  @override
  bool updateShouldNotify(AuthNavScope oldWidget) => nav != oldWidget.nav;
}
