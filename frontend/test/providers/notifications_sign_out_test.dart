import 'dart:async';

import 'package:flutter_client_sse/flutter_client_sse.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/api_client.dart';
import 'package:frontend/providers/notifications_provider.dart';

/// Every request waits for the test to answer or refuse it.
class _GatedApi extends ApiClient {
  _GatedApi() : super(baseUrl: 'http://localhost:3002');

  final List<Completer<dynamic>> requests = [];

  Future<dynamic> _next() {
    final request = Completer<dynamic>();
    requests.add(request);
    return request.future;
  }

  @override
  Future<dynamic> get(String path,
          {Map<String, String>? queryParams,
          Map<String, String>? headers,
          bool isRetry = false}) =>
      _next();

  @override
  Future<dynamic> post(String path, Map<String, dynamic> body,
          {Map<String, String>? queryParams,
          Map<String, String>? headers,
          bool isRetry = false}) =>
      _next();

  @override
  Future<dynamic> delete(String path,
          {Map<String, dynamic>? body,
          Map<String, String>? queryParams,
          Map<String, String>? headers,
          bool isRetry = false}) =>
      _next();
}

Map<String, dynamic> _history(String id, {bool hasMore = false}) => {
      'notifications': [
        {
          'id': id,
          'type': 'job_accepted',
          'title': id,
          'message': id,
          'is_read': false,
          'created_at': '2026-12-25T10:00:00Z',
        }
      ],
      'has_more': hasMore,
    };

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  late _GatedApi api;
  late NotificationsProvider provider;

  setUp(() {
    api = _GatedApi();
    provider = NotificationsProvider(
      api,
      sseStreamSource: ({required method, required url, required header}) =>
          StreamController<SSEModel>().stream,
    );
    addTearDown(provider.dispose);
  });

  List<String> ids() => [for (final n in provider.notifications) n.id];

  Future<void> signInWith(String id) async {
    provider.initSse('token-$id');
    api.requests.last.complete(_history(id, hasMore: true));
    await pumpEventQueue();
    expect(ids(), contains(id));
  }

  test('signing out empties the list, and the next account sees only its own',
      () async {
    await signInWith('first');
    provider.unsubscribe();
    expect(provider.notifications, isEmpty);
    expect(provider.unreadCount, 0);
    expect(provider.hasMore, isFalse);

    await signInWith('second');
    expect(ids(), ['second']);
  });

  test('a history answer for the signed-out account is ignored', () async {
    provider.initSse('token-first');
    final late = api.requests.last;
    provider.unsubscribe();

    provider.initSse('token-second');
    expect(api.requests, hasLength(2), reason: 'the new account loads its own');
    late.complete(_history('first'));
    await pumpEventQueue();
    expect(provider.notifications, isEmpty);
    expect(provider.isLoadingHistory, isTrue);

    api.requests.last.complete(_history('second'));
    await pumpEventQueue();
    expect(ids(), ['second']);
    expect(provider.isLoadingHistory, isFalse);
  });

  test('an older page for the signed-out account is ignored', () async {
    await signInWith('first');
    unawaited(provider.loadMore());
    final late = api.requests.last;
    provider.unsubscribe();
    late.complete(_history('older'));
    await pumpEventQueue();
    expect(provider.notifications, isEmpty);
    expect(provider.isLoadingMore, isFalse);
  });

  for (final (name, act) in <(String, Future<void> Function())>[
    ('clear all', () => provider.clearAll()),
    ('dismiss', () => provider.dismiss('first')),
    ('mark all read', () => provider.markAllAsRead()),
    ('mark read', () => provider.markAsRead('first')),
  ]) {
    test('$name refused after signing out brings nothing back', () async {
      await signInWith('first');
      unawaited(act());
      final late = api.requests.last;
      provider.unsubscribe();
      late.completeError(ApiClientException('down', statusCode: 503));
      await pumpEventQueue();
      expect(provider.notifications, isEmpty);
      expect(provider.error, isNull);
    });
  }
}
