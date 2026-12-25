import 'dart:async';

import 'package:flutter_client_sse/constants/sse_request_type_enum.dart';
import 'package:flutter_client_sse/flutter_client_sse.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/api_client.dart';
import 'package:frontend/providers/notifications_provider.dart';

/// Issue #25: the app returns the last SSE event id as `Last-Event-ID`, so the
/// server replays the notifications missed while the stream was down.

class _FakeSource {
  final List<Map<String, String>> headers = [];
  final List<String> urls = [];
  final List<StreamController<SSEModel>> controllers = [];

  Stream<SSEModel> call({
    required SSERequestType method,
    required String url,
    required Map<String, String> header,
  }) {
    headers.add(header);
    urls.add(url);
    final c = StreamController<SSEModel>.broadcast(sync: true);
    controllers.add(c);
    return c.stream;
  }
}

String _notification(String id) =>
    '{"id":"$id","type":"popup","title":"t","body":"b"}';

void main() {
  test('a new session sends no Last-Event-ID; a re-init sends the last one',
      () {
    final source = _FakeSource();
    final provider =
        NotificationsProvider(ApiClient(), sseStreamSource: source.call);

    provider.initSse('token');
    expect(source.headers.single, isNot(contains('Last-Event-ID')));

    source.controllers.last
      ..add(SSEModel(event: 'connected', id: '100', data: '{}'))
      ..add(SSEModel(
          event: 'notification', id: '200.n-1', data: _notification('n-1')))
      // A resumed stream's `connected` event has no id: it must not reset it.
      ..add(SSEModel(event: 'connected', id: '', data: '{}'))
      ..addError(Exception('connection dropped'));

    provider.initSse('token');
    expect(source.headers.last['Last-Event-ID'], '200.n-1');
  });

  test('signing out forgets the id', () {
    final source = _FakeSource();
    final provider =
        NotificationsProvider(ApiClient(), sseStreamSource: source.call);

    provider.initSse('token');
    source.controllers.last
        .add(SSEModel(event: 'connected', id: '100', data: '{}'));
    provider.unsubscribe();

    provider.initSse('other-token');
    expect(source.headers.last, isNot(contains('Last-Event-ID')));
  });

  test('a refused token: history first, then the refreshed token', () async {
    final source = _FakeSource();
    final api = _RefreshingApiClient();
    final provider = NotificationsProvider(api, sseStreamSource: source.call);
    await _signIn(provider, api, source);

    api.refreshTo = 'new-token';
    source.controllers.last
        .addError(ApiClientException('refused', statusCode: 403));
    await pumpEventQueue();

    expect(source.urls.last, endsWith('token=new-token'));
    expect(source.headers.last['Last-Event-ID'], '100');
    expect(provider.error, isNull);
  });

  test('a refused token that is still the current one is not repeated',
      () async {
    final source = _FakeSource();
    final api = _RefreshingApiClient();
    final provider = NotificationsProvider(api, sseStreamSource: source.call);
    await _signIn(provider, api, source);

    source.controllers.last
        .addError(ApiClientException('refused', statusCode: 403));
    await pumpEventQueue();

    expect(source.urls, hasLength(1));
    expect(provider.isConnected, isFalse);
  });

  test('signing out while the token is being replaced opens nothing', () async {
    final source = _FakeSource();
    final api = _RefreshingApiClient();
    final provider = NotificationsProvider(api, sseStreamSource: source.call);
    await _signIn(provider, api, source);

    api.refreshTo = 'new-token';
    source.controllers.last
        .addError(ApiClientException('refused', statusCode: 403));
    provider.unsubscribe();
    await pumpEventQueue();

    expect(source.urls, hasLength(1));
  });
}

Future<void> _signIn(
    NotificationsProvider provider, ApiClient api, _FakeSource source) async {
  api.setToken('old-token');
  provider.initSse('old-token');
  source.controllers.last
      .add(SSEModel(event: 'connected', id: '100', data: '{}'));
  await pumpEventQueue();
}

/// An API whose history request replaces the token, like the 401 refresh.
class _RefreshingApiClient extends ApiClient {
  String? refreshTo;

  @override
  Future<dynamic> get(String path,
      {Map<String, String>? queryParams,
      Map<String, String>? headers,
      bool isRetry = false}) async {
    if (refreshTo != null) setToken(refreshTo);
    return {'notifications': <dynamic>[], 'has_more': false};
  }
}
