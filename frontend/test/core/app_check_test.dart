import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/api_client.dart';
import 'package:frontend/core/app_check.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

const _base = 'https://ci.local/api/v1';

String _token(String name, DateTime expires) {
  String part(Object json) =>
      base64Url.encode(utf8.encode(jsonEncode(json))).replaceAll('=', '');
  return '${part({'alg': 'RS256'})}.'
      '${part({'exp': expires.millisecondsSinceEpoch ~/ 1000, 'n': name})}.sig';
}

http.Response _refused() => http.Response(
    jsonEncode({'error': 'x', 'code': AppCheckTokens.refusedCode}), 403);

void main() {
  final inAnHour = DateTime.now().add(const Duration(hours: 1));
  final good = _token('good', inAnHour);

  /// A server that asks for [good]; it records the requests.
  (ApiClient, List<http.Request>) enforcing(AppCheckTokens tokens) {
    final seen = <http.Request>[];
    final client = MockClient((r) async {
      seen.add(r);
      return r.headers[AppCheckTokens.tokenHeader] == good
          ? http.Response('{"ok":true}', 200)
          : _refused();
    });
    return (ApiClient(baseUrl: _base, client: client, appCheck: tokens), seen);
  }

  test('a request does not wait for the token when nobody asks for it',
      () async {
    final never = Completer<String?>();
    http.Request? seen;
    final api = ApiClient(
        baseUrl: _base,
        appCheck: AppCheckTokens(({required fresh}) => never.future),
        client: MockClient((r) async {
          seen = r;
          return http.Response('{}', 200);
        }));

    await api.get('/users/services');

    expect(seen!.headers[AppCheckTokens.tokenHeader], isNull);
    expect(seen!.headers[AppCheckTokens.stateHeader], 'starting');
  });

  test('a refused booking waits for the token and is sent once more, whole',
      () async {
    final (api, seen) =
        enforcing(AppCheckTokens(({required fresh}) async => good));

    final res = await api.post('/users/jobs/book', {'price': 70});

    expect(res['ok'], true);
    expect(seen, hasLength(2));
    expect(seen.last.method, 'POST');
    expect(seen.last.url, seen.first.url);
    expect(jsonDecode(seen.last.body), {'price': 70});
    expect(seen.last.headers['X-App-Version'],
        seen.first.headers['X-App-Version']);

    await api.get('/users/services');
    expect(seen, hasLength(3), reason: 'the token is kept');
  });

  test('without a token the refusal reaches the caller, and once', () async {
    var fetches = 0;
    final (api, seen) = enforcing(AppCheckTokens(({required fresh}) async {
      fetches++;
      throw Exception('not our app');
    }));

    for (var i = 0; i < 3; i++) {
      await expectLater(
          api.get('/users/services'),
          throwsA(isA<ApiClientException>()
              .having((e) => e.statusCode, 'status', 403)
              .having((e) => e.errorCode, 'code', AppCheckTokens.refusedCode)));
    }
    expect(seen, hasLength(3));
    expect(fetches, 1, reason: 'Google limits how often it may be asked');
    expect(seen.last.headers[AppCheckTokens.stateHeader], 'failed');
  });

  test('a token the server does not accept is replaced by a fresh one',
      () async {
    final asked = <bool>[];
    final (api, seen) = enforcing(AppCheckTokens(({required fresh}) async {
      asked.add(fresh);
      return fresh ? good : _token('old', inAnHour);
    }));
    await api.appCheck!.refresh();

    await api.get('/users/services');

    expect(asked, [false, true]);
    expect(seen, hasLength(2));
  });

  test('a refused session refresh does not sign the user out', () async {
    var signedOut = false;
    final api = ApiClient(
        baseUrl: _base,
        appCheck: AppCheckTokens(({required fresh}) async => good),
        client: MockClient((r) async {
          final ours = r.headers[AppCheckTokens.tokenHeader] == good;
          if (r.url.path.endsWith('/auth/refresh')) {
            return ours ? http.Response('{"token":"new"}', 200) : _refused();
          }
          return r.headers['Authorization'] == 'Bearer new'
              ? http.Response('{"ok":true}', 200)
              : http.Response('{"error":"expired"}', 401);
        }))
      ..setToken('old')
      ..onAuthFailed = () async => signedOut = true;

    expect((await api.get('/users/wallet'))['ok'], true);
    expect(signedOut, false);
  });

  test('another 403 is passed on unchanged', () async {
    var calls = 0;
    final api = ApiClient(
        baseUrl: _base,
        appCheck: AppCheckTokens(({required fresh}) async => good),
        client: MockClient((r) async {
          calls++;
          return http.Response('{"error":"kyc required"}', 403);
        }));
    await expectLater(
        api.get('/users/jobs/mine'),
        throwsA(isA<ApiClientException>()
            .having((e) => e.message, 'message', 'kyc required')));
    expect(calls, 1);
  });

  test('an upload waits for the token once the server asked for it', () async {
    final (api, seen) =
        enforcing(AppCheckTokens(({required fresh}) async => good));
    await api.get('/users/services');
    await api.postMultipart('/users/photo',
        fieldName: 'f', fileBytes: [1, 2, 3], filename: 'a.png');
    expect(seen, hasLength(3));
  });

  test('many requests share one token request', () async {
    var fetches = 0;
    final tokens = AppCheckTokens(({required fresh}) async {
      fetches++;
      await Future<void>.delayed(const Duration(milliseconds: 10));
      return good;
    });
    await Future.wait([for (var i = 0; i < 5; i++) tokens.refresh()]);
    expect(fetches, 1);
  });

  test('an expired token is not sent; a failure is tried again later',
      () async {
    var now = DateTime.now();
    var fail = false;
    var fetches = 0;
    final tokens = AppCheckTokens(({required fresh}) async {
      fetches++;
      if (fail) throw Exception('offline');
      return _token('t$fetches', now.add(const Duration(hours: 1)));
    }, now: () => now);
    await tokens.refresh();
    expect(tokens.headers, contains(AppCheckTokens.tokenHeader));

    now = now.add(const Duration(hours: 2));
    fail = true;
    expect(tokens.headers, isNot(contains(AppCheckTokens.tokenHeader)));
    expect(await tokens.refresh(), isNull);
    expect(fetches, 2);

    fail = false;
    expect(await tokens.refresh(), isNull, reason: 'too soon');
    now = now.add(const Duration(minutes: 1));
    expect(await tokens.refresh(), isNotNull);
  });

  test('the proof goes to our server only', () async {
    final tokens = AppCheckTokens(({required fresh}) async => good);
    await tokens.refresh();
    final seen = <http.Request>[];
    final api = ApiClient(
        baseUrl: _base,
        appCheck: tokens,
        client: MockClient((r) async {
          seen.add(r);
          return http.Response('x', 200);
        }));

    await api.getBytes('https://elsewhere.example/a.png');
    expect(seen.single.headers, isNot(contains(AppCheckTokens.tokenHeader)));

    expect(api.appCheckHeaders(), {AppCheckTokens.tokenHeader: good});
    expect(api.appCheckHeaders('$_base/chat/attachments/view?x=1'),
        {AppCheckTokens.tokenHeader: good});
    expect(api.appCheckHeaders('https://elsewhere.example/a.png'), isEmpty);
    expect(api.appCheckHeaders('/relative'), isEmpty);
    expect(
        ApiClient(baseUrl: _base, client: MockClient((_) async => _refused()))
            .appCheckHeaders(),
        isEmpty);
  });
}
