import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:http/http.dart' as http;

/// The proof that this is our own app, signed with one of our keys, which the
/// server asks for (APP-CHECK, issue #28). Google or Apple issues it; the app
/// only passes it on. See docs/runbooks/APP-CHECK.md in the repo root.
///
/// Requests do not wait for it: a server that does not ask for it must not make
/// the app slower. A server that does ask answers 403 [refusedCode], and
/// [AppCheckHttpClient] then waits for the proof and repeats the request.
class AppCheckTokens {
  /// [fetch] asks Firebase for a token; `fresh` skips Firebase's own cache.
  AppCheckTokens(this._fetch, {DateTime Function()? now})
      : _now = now ?? DateTime.now;

  final Future<String?> Function({required bool fresh}) _fetch;
  final DateTime Function() _now;

  static const tokenHeader = 'X-Firebase-AppCheck';
  static const stateHeader = 'X-App-Check-State';
  static const refusedCode = 'app_not_recognized';

  /// After a failure: Google limits how many tokens can be asked for in a day.
  static const _retryAfter = Duration(seconds: 30);

  String? _token;
  DateTime? _expires;
  DateTime? _failedAt;
  Future<String?>? _running;

  bool _lasts(Duration time) =>
      _expires != null && _now().add(time).isBefore(_expires!);

  /// The headers for a request made now: the token, or why there is none yet.
  Map<String, String> get headers {
    if (!_lasts(const Duration(minutes: 5))) unawaited(refresh());
    final token = _token;
    return token != null && _lasts(const Duration(seconds: 10))
        ? {tokenHeader: token}
        : {stateHeader: _failedAt == null ? 'starting' : 'failed'};
  }

  /// Gets a token, once for all who ask at the same time. [refused] is a token
  /// that the server did not accept. Null when there is none; never throws.
  Future<String?> refresh({String? refused}) {
    if (_token != null &&
        _token != refused &&
        _lasts(const Duration(minutes: 5))) {
      return Future.value(_token);
    }
    final failedAt = _failedAt;
    if (_running == null &&
        failedAt != null &&
        _now().difference(failedAt) < _retryAfter) {
      return Future.value(null);
    }
    return _running ??= _run(fresh: refused != null && refused == _token)
        .whenComplete(() => _running = null);
  }

  Future<String?> _run({required bool fresh}) async {
    try {
      final token = await _fetch(fresh: fresh);
      if (token == null || token.isEmpty) throw StateError('no token');
      _token = token;
      _expires = _expiryOf(token) ?? _now().add(const Duration(minutes: 30));
      _failedAt = null;
      return token;
    } catch (e) {
      debugPrint('[APP-CHECK] no token: $e');
      _failedAt = _now();
      return null;
    }
  }

  static DateTime? _expiryOf(String token) {
    try {
      final payload = utf8
          .decode(base64Url.decode(base64Url.normalize(token.split('.')[1])));
      final exp = (jsonDecode(payload) as Map)['exp'] as num;
      return DateTime.fromMillisecondsSinceEpoch(exp.toInt() * 1000);
    } catch (_) {
      return null;
    }
  }
}

/// Adds the proof to the requests that go to our server, and repeats a request
/// that the server refused for lack of it. The gateway refuses before anything
/// is done with the request, so repeating is safe for bookings too.
class AppCheckHttpClient extends http.BaseClient {
  AppCheckHttpClient(this._inner, this._tokens, String baseUrl)
      : _server = Uri.parse(baseUrl);

  final http.Client _inner;
  final AppCheckTokens _tokens;
  final Uri _server;

  /// The server asked for the proof once, so later requests wait for it.
  bool _required = false;

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    if (request.url.origin != _server.origin) return _inner.send(request);
    if (_required) await _tokens.refresh();

    final headers = _tokens.headers;
    // A request can be sent only once. An upload cannot be copied; by then an
    // earlier request has already found out that the proof is required.
    final again = request is http.Request ? _copy(request) : null;
    request.headers.addAll(headers);
    final response = await _inner.send(request);
    if (response.statusCode != 403) return response;

    final body = await response.stream.toBytes();
    if (!_isRefusal(body)) return _withBody(response, body);
    _required = true;
    if (again == null) return _withBody(response, body);
    final token =
        await _tokens.refresh(refused: headers[AppCheckTokens.tokenHeader]);
    if (token == null) return _withBody(response, body);
    again.headers[AppCheckTokens.tokenHeader] = token;
    return _inner.send(again);
  }

  static http.Request _copy(http.Request request) =>
      http.Request(request.method, request.url)
        ..headers.addAll(request.headers)
        ..bodyBytes = request.bodyBytes;

  static bool _isRefusal(List<int> body) {
    try {
      final json = jsonDecode(utf8.decode(body));
      return json is Map && json['code'] == AppCheckTokens.refusedCode;
    } catch (_) {
      return false;
    }
  }

  static http.StreamedResponse _withBody(
          http.StreamedResponse r, List<int> body) =>
      http.StreamedResponse(Stream.value(body), r.statusCode,
          contentLength: body.length,
          request: r.request,
          headers: r.headers,
          isRedirect: r.isRedirect,
          reasonPhrase: r.reasonPhrase);

  @override
  void close() => _inner.close();
}
