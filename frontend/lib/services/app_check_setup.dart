import 'package:firebase_app_check/firebase_app_check.dart';
import 'package:flutter/foundation.dart';

import '../core/app_check.dart';

/// A debug token registered in the Firebase console, for emulators: Google
/// vouches only for apps on real phones. A phone with a build signed with a
/// registered key needs none. Release builds ignore it.
const _debugToken = String.fromEnvironment('APP_CHECK_DEBUG_TOKEN');

/// The proof of our own app (APP-CHECK) from Firebase. [firebaseReady] is the
/// start of Firebase for push; without Firebase in the build there is no proof,
/// and a server that asks for it refuses the app.
AppCheckTokens firebaseAppCheck(Future<bool> firebaseReady) {
  var activated = false;
  return AppCheckTokens(({required bool fresh}) async {
    if (!await firebaseReady) throw StateError('no Firebase in this build');
    if (!activated) {
      final useDebug = !kReleaseMode && _debugToken.isNotEmpty;
      await FirebaseAppCheck.instance.activate(
        providerAndroid: useDebug
            ? const AndroidDebugProvider(debugToken: _debugToken)
            : const AndroidPlayIntegrityProvider(),
        // DeviceCheck, not App Attest: it needs no new entitlement in the
        // signing profiles, and a token already proves our Apple team.
        providerApple: useDebug
            ? const AppleDebugProvider(debugToken: _debugToken)
            : const AppleDeviceCheckProvider(),
      );
      activated = true;
    }
    return FirebaseAppCheck.instance
        .getToken(fresh)
        .timeout(const Duration(seconds: 20));
  });
}
