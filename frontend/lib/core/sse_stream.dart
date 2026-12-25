import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_client_sse/constants/sse_request_type_enum.dart';
import 'package:flutter_client_sse/flutter_client_sse.dart';
import 'package:http/http.dart' as http;

import 'api_client.dart';

/// Opens a Server-Sent Events stream and keeps it open until the subscription
/// is cancelled.
///
/// It replaces `SSEClient.subscribeToSSE`, which reconnects only after a
/// network error. When the server ended the stream normally, or answered a
/// reconnect with an empty 502 during a restart, that client stayed
/// disconnected without telling anyone; and it reconnected after sign-out.
///
/// Whatever ends the connection, it is opened again after [firstRetry], and
/// the wait doubles up to [maxRetry] until an event arrives. [header] is read
/// again for every attempt, so the caller can update `Last-Event-ID` in it.
/// Interruptions are not reported. The one exception is 401 or 403: the token
/// may need replacing, which is the caller's to do, so the stream ends with an
/// [ApiClientException] carrying that status.
Stream<SSEModel> openSseStream({
  required SSERequestType method,
  required String url,
  required Map<String, String> header,
  Duration firstRetry = const Duration(seconds: 5),
  Duration maxRetry = const Duration(seconds: 60),
  Duration connectTimeout = const Duration(seconds: 30),
}) {
  late final StreamController<SSEModel> controller;
  final cancelled = Completer<void>();
  http.Client? client;
  Timer? retryTimer;

  Future<void> run() async {
    var retry = firstRetry;
    while (!cancelled.isCompleted) {
      final current = client = http.Client();
      try {
        final request = http.Request(
            method == SSERequestType.GET ? 'GET' : 'POST', Uri.parse(url))
          ..headers.addAll(header);
        final response = await current.send(request).timeout(connectTimeout);
        final status = response.statusCode;
        if (cancelled.isCompleted) return;
        if (status == 401 || status == 403) {
          controller.addError(
              ApiClientException('SSE stream refused', statusCode: status));
          unawaited(controller.close());
          return;
        }
        if (status == 200) {
          await for (final event in _parseEvents(response.stream)) {
            if (cancelled.isCompleted) return;
            retry = firstRetry;
            controller.add(event);
          }
        }
        debugPrint('SSE stream ended (HTTP $status)');
      } catch (e) {
        // Not the exception itself: its text has the URL, with the token.
        debugPrint('SSE stream interrupted: ${e.runtimeType}');
      } finally {
        current.close();
      }
      if (cancelled.isCompleted) return;
      final wait = Completer<void>();
      retryTimer = Timer(retry, wait.complete);
      await Future.any([cancelled.future, wait.future]);
      retry = retry * 2 > maxRetry ? maxRetry : retry * 2;
    }
  }

  controller = StreamController<SSEModel>(
    onListen: () => unawaited(run()),
    onCancel: () {
      if (!cancelled.isCompleted) cancelled.complete();
      retryTimer?.cancel();
      client?.close();
    },
  );
  return controller.stream;
}

/// Parses an event stream. Comments, `retry` and unknown fields are ignored,
/// and an event cut off before its blank line is dropped.
Stream<SSEModel> _parseEvents(Stream<List<int>> bytes) async* {
  var event = '', id = '';
  final data = <String>[];
  await for (final line
      in bytes.transform(utf8.decoder).transform(const LineSplitter())) {
    if (line.isEmpty) {
      if (event.isNotEmpty || id.isNotEmpty || data.isNotEmpty) {
        yield SSEModel(event: event, id: id, data: data.join('\n'));
      }
      event = id = '';
      data.clear();
      continue;
    }
    final colon = line.indexOf(':');
    final field = colon == -1 ? line : line.substring(0, colon);
    var value = colon == -1 ? '' : line.substring(colon + 1);
    if (value.startsWith(' ')) value = value.substring(1);
    switch (field) {
      case 'event':
        event = value;
      case 'id':
        id = value;
      case 'data':
        data.add(value);
    }
  }
}
