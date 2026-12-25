import 'dart:async';
import 'dart:io';

import 'package:flutter_client_sse/constants/sse_request_type_enum.dart';
import 'package:flutter_client_sse/flutter_client_sse.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/api_client.dart';
import 'package:frontend/providers/notifications_provider.dart';

/// Issue #25: the app returns the last SSE event id as `Last-Event-ID`, so the
/// server replays the notifications missed while the stream was down.

class _FakeSource {
  final List<Map<String, String>> headers = [];
  final List<StreamController<SSEModel>> controllers = [];

  Stream<SSEModel> call({
    required SSERequestType method,
    required String url,
    required Map<String, String> header,
  }) {
    headers.add(header);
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

  // Against the real flutter_client_sse, whose own retry (5 s after a network
  // error) must pick up the current id. An upgrade that copies the headers
  // would break the resume silently; this fails instead.
  test('the SSE client reconnects with the current id', () async {
    final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    final received = <String?>[];
    server.listen((request) async {
      received.add(request.headers.value('Last-Event-ID'));
      final first = received.length == 1;
      final socket = await request.response.detachSocket(writeHeaders: false);
      final body = first
          ? 'event: connected\nid: 100\ndata: {}\n\n'
              'event: notification\nid: 200.n-1\n'
              'data: ${_notification('n-1')}\n\n'
          : 'event: connected\ndata: {}\n\n'
              'event: notification\nid: 300.n-2\n'
              'data: ${_notification('n-2')}\n\n';
      // The length promises more than is sent, so closing is a broken
      // connection and not a normal end.
      socket.write('HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\n'
          'Content-Length: 100000\r\n\r\n$body');
      await socket.flush();
      if (first) {
        await Future<void>.delayed(const Duration(milliseconds: 200));
        socket.destroy();
      }
    });

    final provider = NotificationsProvider(
      ApiClient(),
      sseStreamSource: ({required method, required url, required header}) =>
          SSEClient.subscribeToSSE(
        method: method,
        url: 'http://127.0.0.1:${server.port}/',
        header: header,
      ),
    );
    addTearDown(() async {
      provider.unsubscribe();
      await server.close(force: true);
    });

    provider.initSse('token');
    final deadline = DateTime.now().add(const Duration(seconds: 15));
    while (provider.notifications.length < 2 &&
        DateTime.now().isBefore(deadline)) {
      await Future<void>.delayed(const Duration(milliseconds: 50));
    }

    expect(received, [null, '200.n-1']);
    expect(provider.notifications.map((n) => n.id), ['n-2', 'n-1']);
  });
}
