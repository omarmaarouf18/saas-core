import 'dart:async';
import 'dart:io';

import 'package:flutter_client_sse/constants/sse_request_type_enum.dart';
import 'package:flutter_client_sse/flutter_client_sse.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/api_client.dart';
import 'package:frontend/core/sse_stream.dart';

/// The notification stream over real HTTP connections: whatever ends one, the
/// app connects again, except after sign-out or a refused token.

const _connected = 'event: connected\nid: 100\ndata: {}\n\n';

/// Answers connection n with replies[n], and later ones with the last reply.
class _Server {
  _Server(this._server, this._replies) {
    _server.listen((request) async {
      lastEventIds.add(request.headers.value('Last-Event-ID'));
      final n = lastEventIds.length - 1;
      final socket = await request.response.detachSocket(writeHeaders: false);
      unawaited(socket.done.catchError((_) {}));
      socket.listen((_) {}, onDone: () => closed++, onError: (_) {});
      await _replies[n < _replies.length ? n : _replies.length - 1](socket);
    });
  }

  final HttpServer _server;
  final List<Future<void> Function(Socket)> _replies;
  final List<String?> lastEventIds = [];
  int closed = 0;

  static Future<_Server> start(
      List<Future<void> Function(Socket)> replies) async {
    final server = _Server(
        await HttpServer.bind(InternetAddress.loopbackIPv4, 0), replies);
    addTearDown(() => server._server.close(force: true));
    return server;
  }

  String get url => 'http://127.0.0.1:${_server.port}/';
}

Future<void> _open(Socket s, String body,
    {bool end = false, int? heartbeat}) async {
  s.write('HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\n'
      '${heartbeat == null ? '' : 'X-Heartbeat-Seconds: $heartbeat\r\n'}'
      'Transfer-Encoding: chunked\r\n\r\n'
      '${body.length.toRadixString(16)}\r\n$body\r\n${end ? '0\r\n\r\n' : ''}');
  await s.flush();
}

Future<void> _status(Socket s, String status) async {
  s.write('HTTP/1.1 $status\r\nContent-Length: 0\r\n\r\n');
  await s.flush();
}

Future<void> _keepOpen(Socket s) => _open(s, _connected);

Stream<SSEModel> _stream(_Server server, Map<String, String> header) =>
    openSseStream(
      method: SSERequestType.GET,
      url: server.url,
      header: header,
      firstRetry: const Duration(milliseconds: 20),
      maxRetry: const Duration(milliseconds: 40),
    );

Future<void> _until(bool Function() condition, {int seconds = 5}) async {
  final deadline = DateTime.now().add(Duration(seconds: seconds));
  while (!condition() && DateTime.now().isBefore(deadline)) {
    await Future<void>.delayed(const Duration(milliseconds: 5));
  }
  expect(condition(), isTrue, reason: 'timed out');
}

void main() {
  final endings = <String, Future<void> Function(Socket)>{
    'the server ends the stream normally': (s) =>
        _open(s, _connected, end: true),
    'the connection breaks': (s) async {
      await _open(s, _connected);
      await Future<void>.delayed(const Duration(milliseconds: 20));
      s.destroy();
    },
  };
  for (final MapEntry(key: name, value: ending) in endings.entries) {
    test('reconnects with the current id after $name', () async {
      final server = await _Server.start([
        ending,
        // The service is still restarting on the first attempts.
        (s) => _status(s, '502 Bad Gateway'),
        (s) => _status(s, '503 Service Unavailable'),
        _keepOpen,
      ]);
      final header = <String, String>{};
      final events = <SSEModel>[];
      final sub = _stream(server, header).listen((e) {
        events.add(e);
        header['Last-Event-ID'] = e.id!;
      });
      addTearDown(sub.cancel);

      await _until(() => events.length == 2);
      expect(server.lastEventIds, [null, '100', '100', '100']);
    });
  }

  test('reconnects when the heartbeats stop', () async {
    final watch = Stopwatch()..start();
    final server = await _Server.start([
      (s) async {
        await _open(s, _connected, heartbeat: 1);
        // Heartbeats keep it open past the limit of 3 s, then it goes silent.
        for (var i = 0; i < 2; i++) {
          await Future<void>.delayed(const Duration(seconds: 1));
          s.write('c\r\n: heartbeat\n\r\n');
        }
      },
      _keepOpen,
    ]);
    final events = <SSEModel>[];
    final sub = _stream(server, {}).listen(events.add);
    addTearDown(sub.cancel);

    await _until(() => events.length == 2, seconds: 10);
    expect(watch.elapsed, greaterThan(const Duration(seconds: 4)));
    expect(server.lastEventIds, hasLength(2));
  });

  for (final status in ['401 Unauthorized', '403 Forbidden']) {
    test('$status ends the stream with the status', () async {
      final server = await _Server.start([(s) => _status(s, status)]);
      final errors = <Object>[];
      var done = false;
      _stream(server, {})
          .listen((_) {}, onError: errors.add, onDone: () => done = true);

      await _until(() => done);
      await Future<void>.delayed(const Duration(milliseconds: 100));
      expect((errors.single as ApiClientException).statusCode,
          int.parse(status.substring(0, 3)));
      expect(server.lastEventIds, hasLength(1));
    });
  }

  test('cancelling closes the connection and does not reconnect', () async {
    final server = await _Server.start([_keepOpen]);
    final events = <SSEModel>[];
    final sub = _stream(server, {}).listen(events.add);
    await _until(() => events.isNotEmpty);

    await sub.cancel();
    await _until(() => server.closed == 1);
    await Future<void>.delayed(const Duration(milliseconds: 100));
    expect(server.lastEventIds, hasLength(1));
  });

  test('cancelling while waiting to retry does not reconnect', () async {
    final server = await _Server.start([(s) => _status(s, '502 Bad Gateway')]);
    final sub = _stream(server, {}).listen((_) {});
    await _until(() => server.lastEventIds.isNotEmpty);

    await sub.cancel();
    await Future<void>.delayed(const Duration(milliseconds: 20));
    final attempts = server.lastEventIds.length;
    await Future<void>.delayed(const Duration(milliseconds: 150));
    expect(server.lastEventIds, hasLength(attempts));
  });

  test('parses fields, comments and multi-line data', () async {
    final server = await _Server.start([
      (s) => _open(
          s,
          ': comment\n\n'
          'event: notification\nid: 1.a:b\ndata: {"a":\ndata: "x: y"}\n'
          'retry: 10\nunknown\n\n'
          'data:no-space\n\n'),
    ]);
    final events = await _stream(server, {}).take(2).toList();
    expect(events[0].event, 'notification');
    expect(events[0].id, '1.a:b');
    expect(events[0].data, '{"a":\n"x: y"}');
    expect(events[1].id, '');
    expect(events[1].data, 'no-space');
  });
}
