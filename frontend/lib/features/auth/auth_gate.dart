import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../../providers/auth_provider.dart';
import 'flight/arrival.dart';
import 'flight/flight_paint.dart';
import 'launch_splash.dart';
import 'login_page.dart';
import 'role_home.dart';

/// Launch router (UX-17): [LaunchSplash] (or [splash]) while the stored
/// session is restored (AuthProvider.isRestoringSession) and the intro runs,
/// then the role's home ([RoleHome]) or [LoginPage]. AuthProvider.isLoading
/// is also true during every sign-in request; keying the splash off it would
/// unmount the sign-in page mid-request, so a sign-in that needs a code
/// would never reach the code page (HOTFIX-LOGIN).
class AuthGate extends StatefulWidget {
  const AuthGate({super.key, this.splash});

  /// Replaces the intro (tests): shown only while the session is restored.
  final Widget? splash;

  @override
  State<AuthGate> createState() => _AuthGateState();
}

class _AuthGateState extends State<AuthGate> {
  bool _introDone = false;
  FlightSnapshot? _from;

  /// The sign-in page is showing: its own navigation opens the home screen.
  bool _signingIn = false;

  @override
  Widget build(BuildContext context) {
    final auth = context.watch<AuthProvider>();
    final splash = widget.splash;
    if (splash != null) {
      if (auth.isRestoringSession) return splash;
    } else if (!_introDone) {
      return LaunchSplash(
        waiting: auth.isRestoringSession,
        signedIn: auth.isAuthenticated,
        onDone: (from) => setState(() {
          _introDone = true;
          _from = from;
        }),
      );
    }
    // After a sign-in the home screen opens on top of this page; building a
    // second one here would show through while it does.
    final covered = ModalRoute.of(context)?.isCurrent == false;
    if (auth.isAuthenticated && !(_signingIn && covered)) {
      _signingIn = false;
      return ArrivalPage(from: _from, child: const RoleHome());
    }
    _signingIn = true;
    return FlightFrom(snapshot: _from, child: const LoginPage());
  }
}
