import 'dart:async';

import 'package:firebase_core/firebase_core.dart';
import 'package:firebase_messaging/firebase_messaging.dart';
import 'package:flutter/foundation.dart';

/// Enables Firebase Messaging on iOS when built with
/// `--dart-define=IOS_PUSH=true` (docs/PUSH.md, "iOS later").
const bool kIosPush = bool.fromEnvironment('IOS_PUSH');

/// Platforms where Firebase starts at app launch (Android and iOS).
/// Desktop and web have neither App Check nor push.
bool get pushPlatformSupported =>
    !kIsWeb &&
    (defaultTargetPlatform == TargetPlatform.android ||
        defaultTargetPlatform == TargetPlatform.iOS);

/// Whether Firebase Messaging (push) is enabled on this platform. Android
/// always; iOS only with [iosPush]; desktop and web never.
bool pushMessagingSupported({bool iosPush = kIosPush}) =>
    pushPlatformSupported &&
    (defaultTargetPlatform != TargetPlatform.iOS || iosPush);

/// Runs in a background isolate for each push that arrives while the
/// app is in the background or killed. Must stay top-level (or static).
///
/// Every push the server sends has a `notification` part, so the system
/// shows it itself on `qd_default` and a tap opens the app
/// (`getInitialMessage` / `onMessageOpenedApp` → the role-checked links).
/// Nothing to do here; it is registered so a later data-only push has a
/// place to land, and must not touch the UI or app state.
@pragma('vm:entry-point')
Future<void> pushBackgroundHandler(RemoteMessage message) async {}

/// Starts Firebase (for App Check and, where enabled, push) in the
/// background of the app's start: nothing on screen may wait for it
/// (PERF-START). Returns whether Firebase started.
///
/// Guarded: a build without `google-services.json` (or, on iOS,
/// `GoogleService-Info.plist`), an unsupported platform or any Firebase
/// error leaves Firebase off with exactly one log line; the app works the
/// same otherwise. [initializeApp], [registerBackgroundHandler],
/// [supported] and [messaging] are for tests.
Future<bool> initPushFirebase({
  Future<Object?> Function()? initializeApp,
  void Function()? registerBackgroundHandler,
  bool? supported,
  bool? messaging,
  Duration timeout = const Duration(seconds: 20),
}) async {
  if (!(supported ?? pushPlatformSupported)) {
    debugPrint('[PUSH] push disabled: not supported on this platform');
    return false;
  }
  try {
    await (initializeApp ?? Firebase.initializeApp)().timeout(timeout);
    if (messaging ?? pushMessagingSupported()) {
      final register = registerBackgroundHandler ??
          () => FirebaseMessaging.onBackgroundMessage(pushBackgroundHandler);
      register();
      debugPrint('[PUSH] push enabled');
    } else {
      debugPrint('[PUSH] Firebase started; push is off on this platform');
    }
    return true;
  } catch (e) {
    debugPrint('[PUSH] push disabled: Firebase not configured in this build '
        '($e)');
    return false;
  }
}
