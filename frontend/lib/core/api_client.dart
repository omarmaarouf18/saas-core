import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'package:flutter/foundation.dart';
import 'package:http/http.dart' as http;
import 'package:http/io_client.dart' as io_client;

import 'app_check.dart';
import 'app_client.dart';

class ApiClientException implements Exception {
  final int? statusCode;
  final String message;

  /// Machine error code from the JSON body (`{"error": {"code": ..., ...}}`
  /// or `{"code": ...}`) when the backend supplied one. Callers branch on
  /// this for policy-specific messaging (e.g. SEC-03's `weak_password`).
  final String? errorCode;

  /// The server's human text (`message`, else a string `error`), for
  /// showing an error whose code the app does not know (FE-BE-GAPS).
  final String? serverMessage;

  /// The decoded JSON body, when the answer carried an object: for refusals
  /// that list details (e.g. `blockers` of DELETE /auth/user).
  final Map<String, dynamic>? body;

  ApiClientException(this.message,
      {this.statusCode, this.errorCode, this.serverMessage, this.body});

  @override
  String toString() =>
      "ApiClientException: $message (status: $statusCode, code: $errorCode)";
}

/// A multipart request that reports how many body bytes have been handed
/// to the connection.
class _ProgressMultipartRequest extends http.MultipartRequest {
  _ProgressMultipartRequest(super.method, super.url, this.onProgress);

  final void Function(int sent, int total) onProgress;

  @override
  http.ByteStream finalize() {
    final stream = super.finalize();
    final total = contentLength;
    var sent = 0;
    return http.ByteStream(stream.transform(
      StreamTransformer<List<int>, List<int>>.fromHandlers(
        handleData: (chunk, sink) {
          sent += chunk.length;
          onProgress(sent, total);
          sink.add(chunk);
        },
      ),
    ));
  }
}

bool bypassBadCertificate(X509Certificate cert, String host, int port) {
  // Strictly gate self-signed trust to local development / debug builds
  return kDebugMode &&
      (host == 'localhost' ||
          host == '127.0.0.1' ||
          host == '10.0.2.2' ||
          host == '10.0.3.2');
}

class ApiClient {
  final String baseUrl;
  late final http.Client _client;
  String? _jwtToken;
  String _appVersion = '1.0.0+1';

  /// Per-request ceiling (QA audit A5): without it a hung backend leaves
  /// every caller's loading state unresolved forever. Injectable so tests
  /// can exercise the expiry deterministically.
  final Duration requestTimeout;

  /// Callback fired when a token is successfully refreshed during HTTP 401 retry.
  Future<void> Function(String newToken)? onTokenRefreshed;

  /// Callback fired when token refresh fails or session is expired (>7 days / frozen).
  Future<void> Function()? onAuthFailed;

  /// Callback fired when backend returns HTTP 426 Upgrade Required.
  Future<void> Function(Map<String, dynamic>? info)? onUpdateRequired;

  Completer<String?>? _refreshCompleter;

  ApiClient({
    this.baseUrl = const String.fromEnvironment(
      'API_BASE_URL',
      defaultValue: 'https://localhost:8080/api/v1',
    ),
    String? appVersion,
    this.requestTimeout = const Duration(seconds: 30),
    http.Client? client,
    AppClient? appClient,
    this.appCheck,
  }) : appClient = appClient ?? AppClient.current {
    if (appVersion != null && appVersion.isNotEmpty) {
      _appVersion = appVersion;
    }
    final http.Client inner;
    if (client != null) {
      inner = client;
    } else {
      // Setup security overrides for local developer self-signed certificates.
      final httpClient = HttpClient();
      httpClient.badCertificateCallback = bypassBadCertificate;
      // Fail fast when nothing is listening at all (QA audit A5).
      httpClient.connectionTimeout = const Duration(seconds: 15);
      inner = io_client.IOClient(httpClient);
    }
    final appCheck = this.appCheck;
    _client =
        appCheck == null ? inner : AppCheckHttpClient(inner, appCheck, baseUrl);
  }

  void setToken(String? token) {
    _jwtToken = token;
  }

  void setAppVersion(String version) {
    if (version.isNotEmpty) {
      _appVersion = version;
    }
  }

  String get appVersion => _appVersion;

  /// The app sending the requests, as `X-App-Client` (ADR-0030). The
  /// backend ignores it today; it lets logs and a later per-client version
  /// gate tell the three apps apart.
  final AppClient appClient;

  /// The proof that this is our own app (APP-CHECK); null in tests.
  final AppCheckTokens? appCheck;

  /// That proof for what is opened outside this client: the chat socket, the
  /// notification stream and the chat images. Empty for another server.
  Map<String, String> appCheckHeaders([String? url]) {
    if (url != null) {
      final to = Uri.tryParse(url);
      final ours = Uri.parse(baseUrl);
      if (to?.scheme != ours.scheme || to?.authority != ours.authority) {
        return const {};
      }
    }
    return appCheck?.headers ?? const {};
  }

  String? get currentToken => _jwtToken;

  Map<String, String> _getHeaders(
      {String? overrideToken, Map<String, String>? extraHeaders}) {
    final headers = {
      'Content-Type': 'application/json',
      'Accept': 'application/json',
      'X-App-Version': _appVersion,
      'X-App-Client': appClient.name,
    };
    final tokenToUse = overrideToken ?? _jwtToken;
    if (tokenToUse != null && tokenToUse.isNotEmpty) {
      headers['Authorization'] = 'Bearer $tokenToUse';
    }
    if (extraHeaders != null) {
      headers.addAll(extraHeaders);
    }
    return headers;
  }

  Future<dynamic> post(
    String path,
    Map<String, dynamic> body, {
    Map<String, String>? queryParams,
    Map<String, String>? headers,
    bool isRetry = false,
  }) async {
    try {
      var uri = Uri.parse('$baseUrl$path');
      if (queryParams != null && queryParams.isNotEmpty) {
        uri = uri.replace(queryParameters: queryParams);
      }
      final response = await _client
          .post(
            uri,
            headers: _getHeaders(extraHeaders: headers),
            body: jsonEncode(body),
          )
          .timeout(requestTimeout);
      return await _handleResponse(
        response,
        onRetry: isRetry
            ? null
            : () => post(path, body,
                queryParams: queryParams, headers: headers, isRetry: true),
        path: path,
      );
    } on TimeoutException {
      rethrow; // friendlyErrorMessage maps this to the connectivity copy.
    } catch (e) {
      if (e is ApiClientException) rethrow;
      throw ApiClientException(
          "Network error: Please check your internet connection.");
    }
  }

  Future<dynamic> put(
    String path,
    Map<String, dynamic> body, {
    Map<String, String>? queryParams,
    Map<String, String>? headers,
    bool isRetry = false,
  }) async {
    try {
      var uri = Uri.parse('$baseUrl$path');
      if (queryParams != null && queryParams.isNotEmpty) {
        uri = uri.replace(queryParameters: queryParams);
      }
      final response = await _client
          .put(
            uri,
            headers: _getHeaders(extraHeaders: headers),
            body: jsonEncode(body),
          )
          .timeout(requestTimeout);
      return await _handleResponse(
        response,
        onRetry: isRetry
            ? null
            : () => put(path, body,
                queryParams: queryParams, headers: headers, isRetry: true),
        path: path,
      );
    } on TimeoutException {
      rethrow; // friendlyErrorMessage maps this to the connectivity copy.
    } catch (e) {
      if (e is ApiClientException) rethrow;
      throw ApiClientException(
          "Network error: Please check your internet connection.");
    }
  }

  Future<dynamic> patch(
    String path,
    Map<String, dynamic> body, {
    Map<String, String>? queryParams,
    Map<String, String>? headers,
    bool isRetry = false,
  }) async {
    try {
      var uri = Uri.parse('$baseUrl$path');
      if (queryParams != null && queryParams.isNotEmpty) {
        uri = uri.replace(queryParameters: queryParams);
      }
      final response = await _client
          .patch(
            uri,
            headers: _getHeaders(extraHeaders: headers),
            body: jsonEncode(body),
          )
          .timeout(requestTimeout);
      return await _handleResponse(
        response,
        onRetry: isRetry
            ? null
            : () => patch(path, body,
                queryParams: queryParams, headers: headers, isRetry: true),
        path: path,
      );
    } on TimeoutException {
      rethrow; // friendlyErrorMessage maps this to the connectivity copy.
    } catch (e) {
      if (e is ApiClientException) rethrow;
      throw ApiClientException(
          "Network error: Please check your internet connection.");
    }
  }

  Future<dynamic> get(
    String path, {
    Map<String, String>? queryParams,
    Map<String, String>? headers,
    bool isRetry = false,
  }) async {
    try {
      var uri = Uri.parse('$baseUrl$path');
      if (queryParams != null) {
        uri = uri.replace(queryParameters: queryParams);
      }
      final response = await _client
          .get(
            uri,
            headers: _getHeaders(extraHeaders: headers),
          )
          .timeout(requestTimeout);
      return await _handleResponse(
        response,
        onRetry: isRetry
            ? null
            : () => get(path,
                queryParams: queryParams, headers: headers, isRetry: true),
        path: path,
      );
    } on TimeoutException {
      rethrow; // friendlyErrorMessage maps this to the connectivity copy.
    } catch (e) {
      if (e is ApiClientException) rethrow;
      throw ApiClientException(
          "Network error: Please check your internet connection.");
    }
  }

  Future<dynamic> delete(
    String path, {
    Map<String, dynamic>? body,
    Map<String, String>? queryParams,
    Map<String, String>? headers,
    bool isRetry = false,
  }) async {
    try {
      var uri = Uri.parse('$baseUrl$path');
      if (queryParams != null) {
        uri = uri.replace(queryParameters: queryParams);
      }
      final response = await _client
          .delete(
            uri,
            headers: _getHeaders(extraHeaders: headers),
            body: body == null ? null : jsonEncode(body),
          )
          .timeout(requestTimeout);
      return await _handleResponse(
        response,
        onRetry: isRetry
            ? null
            : () => delete(path,
                body: body,
                queryParams: queryParams,
                headers: headers,
                isRetry: true),
        path: path,
      );
    } on TimeoutException {
      rethrow; // friendlyErrorMessage maps this to the connectivity copy.
    } catch (e) {
      if (e is ApiClientException) rethrow;
      throw ApiClientException(
          "Network error: Please check your internet connection.");
    }
  }

  Future<Uint8List> getBytes(
    String pathOrUrl, {
    Map<String, String>? queryParams,
    Map<String, String>? headers,
    bool isRetry = false,
  }) async {
    try {
      Uri uri;
      if (pathOrUrl.startsWith('http://') || pathOrUrl.startsWith('https://')) {
        uri = Uri.parse(pathOrUrl);
      } else {
        uri = Uri.parse('$baseUrl$pathOrUrl');
      }
      if (queryParams != null && queryParams.isNotEmpty) {
        final existingParams = Map<String, String>.from(uri.queryParameters);
        existingParams.addAll(queryParams);
        uri = uri.replace(queryParameters: existingParams);
      }
      final response = await _client
          .get(
            uri,
            headers: _getHeaders(extraHeaders: headers),
          )
          .timeout(requestTimeout);
      if (response.statusCode == 200) {
        return response.bodyBytes;
      }
      throw ApiClientException(
          'Failed to load document (status: ${response.statusCode})',
          statusCode: response.statusCode);
    } on TimeoutException {
      rethrow; // friendlyErrorMessage maps this to the connectivity copy.
    } catch (e) {
      if (e is ApiClientException) rethrow;
      throw ApiClientException('Network error: Unable to load document.');
    }
  }

  Future<dynamic> postMultipart(
    String path, {
    required String fieldName,
    required List<int> fileBytes,
    required String filename,
    Map<String, String>? fields,
    Map<String, String>? headers,
    bool isRetry = false,

    /// Called with (bytes sent, total bytes) while the body is streamed
    /// (FE-BE-GAPS: service photo upload progress). Optional.
    void Function(int sent, int total)? onProgress,
  }) async {
    try {
      final uri = Uri.parse('$baseUrl$path');
      final request = onProgress == null
          ? http.MultipartRequest('POST', uri)
          : _ProgressMultipartRequest('POST', uri, onProgress);
      final reqHeaders = _getHeaders(extraHeaders: headers);
      reqHeaders.remove('Content-Type');
      reqHeaders.remove('content-type');
      request.headers.addAll(reqHeaders);
      if (fields != null) {
        request.fields.addAll(fields);
      }
      request.files.add(
        http.MultipartFile.fromBytes(
          fieldName,
          fileBytes,
          filename: filename,
        ),
      );
      final streamedResponse =
          await _client.send(request).timeout(requestTimeout);
      final response = await http.Response.fromStream(streamedResponse).timeout(
        requestTimeout,
      );
      return await _handleResponse(
        response,
        onRetry: isRetry
            ? null
            : () => postMultipart(
                  path,
                  fieldName: fieldName,
                  fileBytes: fileBytes,
                  filename: filename,
                  fields: fields,
                  headers: headers,
                  isRetry: true,
                  onProgress: onProgress,
                ),
        path: path,
      );
    } on TimeoutException {
      rethrow; // friendlyErrorMessage maps this to the connectivity copy.
    } catch (e) {
      if (e is ApiClientException) rethrow;
      throw ApiClientException(
          "Network error: Please check your internet connection.");
    }
  }

  /// Internal response handler with HTTP 401 token refresh interception logic.
  Future<dynamic> _handleResponse(
    http.Response response, {
    Future<dynamic> Function()? onRetry,
    required String path,
  }) async {
    dynamic body;
    try {
      if (response.body.isNotEmpty) {
        body = jsonDecode(response.body);
      }
    } catch (_) {
      // Body not decodable
    }

    if (response.statusCode >= 200 && response.statusCode < 300) {
      return body;
    }

    // Intercept HTTP 401 Unauthorized for silent token refresh
    final isAuthEndpoint = path.startsWith('/auth/login') ||
        path.startsWith('/auth/social/') ||
        path.startsWith('/auth/signup') ||
        path.startsWith('/auth/refresh') ||
        path.startsWith('/auth/logout') ||
        path.startsWith('/auth/forgot-password') ||
        path.startsWith('/auth/reset-password');

    if (response.statusCode == 426) {
      final info = body is Map<String, dynamic> ? body : null;
      onUpdateRequired?.call(info);
      String? errorMsg;
      if (body is Map) {
        errorMsg = body['message'] ?? body['error'];
      }
      throw ApiClientException(
        errorMsg ?? 'App update required',
        statusCode: 426,
      );
    }

    // A wrong password, one-time code or Google/Apple confirmation is not an
    // expired session: refreshing and repeating the call would count one
    // mistake twice towards the server's lockout. A 401 for the token itself
    // has another message.
    final isWrongCredential = (body is Map &&
            const {'invalid password', 'invalid or expired OTP code'}
                .contains(body['error'])) ||
        const {'social_token_invalid', 'social_not_linked'}
            .contains(_extractErrorCode(body));

    if (response.statusCode == 401 &&
        !isAuthEndpoint &&
        !isWrongCredential &&
        onRetry != null) {
      final refreshedToken = await _attemptTokenRefresh();
      if (refreshedToken != null) {
        return await onRetry();
      } else {
        // The server ended the session -> trigger auth failure callback.
        onAuthFailed?.call();
      }
    }

    String? errorMsg;
    if (body is Map) {
      errorMsg = body['error'] ?? body['message'];
    }
    throw ApiClientException(
      errorMsg ?? 'Request failed',
      statusCode: response.statusCode,
      errorCode: _extractErrorCode(body),
      serverMessage: _extractServerMessage(body),
      body: body is Map<String, dynamic> ? body : null,
    );
  }

  /// Normalizes the JSON body's machine error code. Backend shapes seen in
  /// the wild: `{"error": {"code": "...", ...}}`, `{"code": "..."}`, and a
  /// plain string `error` (which is a message, not a code).
  static String? _extractErrorCode(dynamic body) {
    if (body is Map) {
      final errorField = body['error'];
      if (errorField is Map<String, dynamic>) {
        final code = errorField['code'];
        if (code is String) return code;
      }
      final code = body['code'];
      if (code is String) return code;
    }
    return null;
  }

  static String? _extractServerMessage(dynamic body) {
    if (body is! Map) return null;
    for (final k in const ['message', 'error']) {
      final v = body[k];
      if (v is String && v.trim().isNotEmpty) return v.trim();
    }
    return null;
  }

  /// Single-flight token refresh (POST /auth/refresh). Returns the new token,
  /// or null when the session is over: there is no token, or the server refused
  /// it. A server or network that does not answer throws instead, so the caller
  /// reports a passing error and the user stays signed in.
  Future<String?> _attemptTokenRefresh() async {
    final running = _refreshCompleter;
    if (running != null) return running.future;

    final completer = _refreshCompleter = Completer<String?>();
    // Usually nobody else waits for it, and the caller gets the error itself.
    completer.future.ignore();
    try {
      final newToken = await _refreshToken();
      completer.complete(newToken);
      return newToken;
    } catch (e, stack) {
      debugPrint('[ApiClient] Token refresh attempt error: $e');
      completer.completeError(e, stack);
      rethrow;
    } finally {
      _refreshCompleter = null;
    }
  }

  Future<String?> _refreshToken() async {
    if (_jwtToken == null || _jwtToken!.isEmpty) return null;

    final response = await _client
        .post(
          Uri.parse('$baseUrl/auth/refresh'),
          headers: _getHeaders(),
          body: jsonEncode({'token': _jwtToken}),
        )
        .timeout(requestTimeout);

    if (const {400, 401, 403}.contains(response.statusCode)) return null;
    if (response.statusCode != 200) {
      throw ApiClientException('Session refresh failed',
          statusCode: response.statusCode);
    }
    final body = jsonDecode(response.body);
    if (body is! Map || body['token'] is! String) {
      throw const FormatException('refresh answered without a token');
    }
    final newToken = body['token'] as String;
    setToken(newToken);
    await onTokenRefreshed?.call(newToken);
    return newToken;
  }

  Future<dynamic> proposePrice({
    required String jobId,
    required double proposedPrice,
    String? requesterToken,
  }) async {
    return post('/users/jobs/propose-price', {
      'job_id': jobId,
      'proposed_price': proposedPrice,
      if (requesterToken != null && requesterToken.isNotEmpty)
        'requester_token': requesterToken,
    });
  }

  Future<dynamic> respondPrice({
    required String jobId,
    required String decision,
    String? requesterToken,
  }) async {
    return post('/users/jobs/respond-price', {
      'job_id': jobId,
      'decision': decision,
      if (requesterToken != null && requesterToken.isNotEmpty)
        'requester_token': requesterToken,
    });
  }

  /// [locale] is the app language on this device (`ar` / `en`): the
  /// server sends this token's pushes in it (PUSH-L10N). Without it the
  /// server keeps the English text, as for builds without PUSH-L10N.
  Future<dynamic> registerDeviceToken({
    required String token,
    String platform = 'android',
    String? action,
    String? locale,
  }) async {
    return post('/auth/device-token', {
      'token': token,
      'platform': platform,
      if (action != null) 'action': action,
      if (locale != null) 'locale': locale,
    });
  }

  Future<dynamic> unregisterDeviceToken({String? token}) async {
    return post('/auth/device-token', {
      'token': token ?? '',
      'action': 'unregister',
    });
  }

  Future<dynamic> getCustomerTickets({
    int page = 1,
    int limit = 20,
  }) async {
    return get(
      '/chat/tickets/mine',
      queryParams: {
        'page': page.toString(),
        'limit': limit.toString(),
      },
    );
  }
}
