import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../../core/app_client.dart';
import '../../providers/auth_provider.dart';
import '../../ui/motion.dart';
import 'flight/arrival.dart';
import 'flight/flight_paint.dart';
import 'launch_splash.dart';
import 'login_page.dart';
import 'role_home.dart';

/// Launch router (UX-17): [LaunchWait] while the stored session is read
/// (AuthProvider.isRestoringSession), then the intro. It leads a signed-in
/// user into the role's home ([RoleHome]), which loads behind it
/// ([ArrivalPage.launch]), and a signed-out one to [LoginPage].
/// AuthProvider.isLoading
/// is also true during every sign-in request; keying the splash off it would
/// unmount the sign-in page mid-request, so a sign-in that needs a code
/// would never reach the code page (HOTFIX-LOGIN).
class AuthGate extends StatefulWidget {
  const AuthGate({super.key, this.splash});

  /// Replaces [LaunchWait] and leaves out the intro (tests).
  final Widget? splash;

  @override
  State<AuthGate> createState() => _AuthGateState();
}

class _AuthGateState extends State<AuthGate> {
  bool _introDone = false;
  FlightSnapshot? _from;

  /// The sign-in page is showing: its own navigation opens the home screen.
  bool _signingIn = false;

  /// The name that this launch greets; null when home opened without it.
  String? _greeted;

  @override
  Widget build(BuildContext context) {
    final auth = context.watch<AuthProvider>();
    if (auth.isRestoringSession) return widget.splash ?? const LaunchWait();
    if (auth.isAuthenticated || widget.splash != null) {
      final user = auth.user;
      final name = user?.username.trim() ?? '';
      if (!_introDone &&
          widget.splash == null &&
          name.isNotEmpty &&
          AppClient.current.allows(user?.role) &&
          !QdMotion.off(context)) {
        _greeted = name;
      }
      // Signed out later, the sign-in page opens without the intro.
      _introDone = true;
    }
    if (!_introDone) {
      return LaunchSplash(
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
      final name = _greeted;
      // The same widget for as long as home is here: it keeps its state.
      return name == null
          ? const RoleHome()
          : ArrivalPage.launch(name: name, child: const RoleHome());
    }
    _signingIn = true;
    _greeted = null;
    return FlightFrom(snapshot: _from, child: const LoginPage());
  }
}
