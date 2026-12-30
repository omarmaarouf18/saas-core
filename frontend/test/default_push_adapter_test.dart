import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/api_client.dart';
import 'package:frontend/services/push_notification_service.dart';

import 'helpers/fake_push.dart';

class _RecordingApi extends ApiClient {
  _RecordingApi() : super(baseUrl: 'https://ci.local/api/v1');

  int registerCalls = 0;

  @override
  Future<dynamic> registerDeviceToken({
    required String token,
    String platform = 'android',
    String? action,
    String? locale,
  }) async {
    registerCalls++;
    return {'message': 'ok'};
  }
}

void main() {
  // Regression guard for the FCM stub fix: with Firebase NOT initialized
  // (a build without google-services.json: Firebase.initializeApp() failed
  // at startup, PUSH-FCM), the default adapter must degrade to safe no-ops
  // and must NEVER fabricate a device token.
  group('DefaultPushMessagingAdapter without initialized Firebase', () {
    final adapter = DefaultPushMessagingAdapter();

    test('getToken returns null instead of a fake token', () async {
      final token = await adapter.getToken();
      expect(token, isNull);
    });

    test('deleteToken completes without throwing', () async {
      await expectLater(adapter.deleteToken(), completes);
    });

    test('reports push unavailable (PUSH-FCM)', () async {
      expect(adapter.available, isFalse);
      expect(await adapter.permissionStatus(), PushPermission.unavailable);
      expect(await adapter.requestPermission(), PushPermission.unavailable);
    });

    test('onTokenRefresh is a safe no-op', () {
      expect(() => adapter.onTokenRefresh((_) {}), returnsNormally);
    });
  });

  group('DefaultPushMessagingAdapter with Firebase started', () {
    test('on iOS by default, push stays unavailable and no-op', () async {
      debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
      addTearDown(() => debugDefaultTargetPlatformOverride = null);
      final adapter = DefaultPushMessagingAdapter(firebaseStarted: () => true);

      expect(adapter.available, isFalse);
      expect(await adapter.getToken(), isNull);
      expect(await adapter.permissionStatus(), PushPermission.unavailable);
      expect(await adapter.requestPermission(), PushPermission.unavailable);
    });

    test('on iOS with messaging enabled, available is true', () {
      debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
      addTearDown(() => debugDefaultTargetPlatformOverride = null);
      final adapter = DefaultPushMessagingAdapter(
        firebaseStarted: () => true,
        messaging: true,
      );

      expect(adapter.available, isTrue);
    });

    test('on Android, available is true', () {
      debugDefaultTargetPlatformOverride = TargetPlatform.android;
      addTearDown(() => debugDefaultTargetPlatformOverride = null);
      final adapter = DefaultPushMessagingAdapter(firebaseStarted: () => true);

      expect(adapter.available, isTrue);
    });

    test('PushNotificationService.onSignedIn stays quiet on iOS by default',
        () async {
      debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
      addTearDown(() => debugDefaultTargetPlatformOverride = null);
      final api = _RecordingApi();
      final adapter = DefaultPushMessagingAdapter(firebaseStarted: () => true);
      final push = PushNotificationService(
        apiClient: api,
        adapter: adapter,
        promptMemory: MemoryPromptMemory(),
      );

      await push.onSignedIn();

      expect(push.available, isFalse);
      expect(push.shouldOfferPrompt, isFalse);
      expect(api.registerCalls, 0);
    });
  });
}
