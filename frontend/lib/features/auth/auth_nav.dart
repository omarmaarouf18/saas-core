import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../../l10n/l10n.dart';
import '../../core/app_client.dart';
import '../../providers/auth_provider.dart';
import '../../ui/motion.dart';
import 'flight/arrival.dart';
import 'flight/auth_stage.dart';
import 'login_page.dart';
import 'reset_password_page.dart';
import 'role_home.dart';

/// Navigation out of the redesigned auth pages. Swappable through
/// [AuthNavScope] so tests do not build the whole signed-in app.
class AuthNav {
  const AuthNav();

  /// After a successful sign-in: the role's home screen, replacing the
  /// whole stack so back never returns to the sign-in pages (the old
  /// OtpScreen did the same). The circle of the sign-in page greets the user
  /// by name and opens into it ([ArrivalPage]).
  Future<void> goHome(BuildContext context) {
    final user = context.read<AuthProvider>().user;
    final name = user?.username.trim() ?? '';
    final from = AuthStage.snapshotOf(context);
    final greets = from != null &&
        name.isNotEmpty &&
        AppClient.current.allows(user?.role) &&
        !QdMotion.off(context);
    return Navigator.of(context).pushAndRemoveUntil<void>(
      greets
          ? PageRouteBuilder<void>(
              transitionDuration: QdMotion.short,
              pageBuilder: (_, __, ___) =>
                  ArrivalPage(from: from, name: name, child: const RoleHome()),
              transitionsBuilder: (_, animation, __, child) =>
                  FadeTransition(opacity: animation, child: child),
            )
          : MaterialPageRoute<void>(builder: (_) => const RoleHome()),
      (route) => false,
    );
  }

  /// Password reset from the sign-in page. Completes with the email the
  /// reset ended with (to prefill sign-in), or null.
  Future<String?> openPasswordReset(BuildContext context, {String? email}) =>
      Navigator.of(context).push<String>(authRoute<String>(
          context, (_) => ResetPasswordPage(initialEmail: email)));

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
