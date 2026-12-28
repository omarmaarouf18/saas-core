import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/api_client.dart';
import 'package:frontend/providers/auth_provider.dart';
import 'package:frontend/services/social_sign_in.dart';

import 'helpers/mock_http_harness.dart';
import 'helpers/secure_storage_mock.dart';

void main() {
  final storage = SecureStorageMock();

  Future<void> pump([int turns = 8]) async {
    for (var i = 0; i < turns; i++) {
      await Future<void>.delayed(Duration.zero);
    }
  }

  // ORDERING CONTRACT (same as the other provider suites): install mocks and
  // seed storage BEFORE constructing AuthProvider — its constructor captures
  // the HTTP client and fires async auto-login immediately.
  (AuthProvider, ApiClient) makeAuth({
    required MockHttpHandler handler,
    Map<String, String> seededSession = const {},
  }) {
    storage.reset();
    storage.install();
    storage.store.addAll(seededSession);
    installMockHttp(handler);
    final api = ApiClient(baseUrl: 'https://ci.local/api/v1');
    return (AuthProvider(api), api);
  }

  const seededSession = {
    'jwt_token': 'jwt-s',
    'user_id': 'u-s',
    'user_email': 's@x.dev',
    'user_username': 'seeded',
    'user_role': 'customer',
    'user_kyc': 'unverified',
  };

  test("the home screen joins the restored session's profile request",
      () async {
    var gets = 0;
    MockHttpResponse answer(TestHttpRequest req, int status) {
      if (req.uri.path.endsWith('/auth/user')) gets++;
      return MockHttpResponse(status, jsonBody: {
        'id': 'u-s',
        'email': 's@x.dev',
        'username': 'seeded',
        'role': 'customer',
      });
    }

    final (auth, _) = makeAuth(
        seededSession: seededSession, handler: (req) => answer(req, 200));
    await pump();
    await auth.refreshProfileOnOpen();
    expect(gets, 1);
    await auth.refreshProfileOnOpen();
    expect(gets, 2, reason: 'opened again: a fresh request');

    // The launch request failed: the home screen tries again.
    gets = 0;
    final (offline, _) = makeAuth(
        seededSession: seededSession, handler: (req) => answer(req, 500));
    await pump();
    await offline.refreshProfileOnOpen();
    expect(gets, 2);
  });

  test('auto-login hydrates a session from secure storage', () async {
    late MockHttpOverrides o;
    AuthProvider? auth;
    storage.reset();
    storage.install();
    storage.store.addAll(seededSession);
    o = installMockHttp((req) {
      expect(req.uri.path, endsWith('/auth/user'));
      return MockHttpResponse(200, jsonBody: {
        // Server truth replaces the locally cached display name after hydration.
        'id': 'u-s',
        'email': 's@x.dev',
        'username': 'seeded-server',
        'role': 'customer',
      });
    });
    auth = AuthProvider(ApiClient(baseUrl: 'https://ci.local/api/v1'));
    await pump();

    expect(auth.isAuthenticated, isTrue);
    expect(auth.token, 'jwt-s');
    expect(auth.user!.username, 'seeded-server');
    expect(o.requests.single.uri.queryParameters['user_token'], 'jwt-s');
  });

  test('a stored session the server refuses: signed out without an error',
      () async {
    final (auth, _) = makeAuth(
        seededSession: seededSession,
        handler: (_) =>
            MockHttpResponse(401, jsonBody: {'error': 'invalid session'}));
    await pump(20);

    expect(auth.isAuthenticated, isFalse);
    expect(storage.store, isEmpty);
    // It used to open the sign-in page with "Incorrect login details."
    expect(auth.error, isNull);
    expect(auth.lastErrorStatusCode, isNull);
  });

  test('no stored session stays unauthenticated without requests', () async {
    final (auth, _) = makeAuth(handler: (req) => MockHttpResponse.ok());
    await pump();

    expect(auth.isAuthenticated, isFalse);
    expect(auth.user, isNull);
  });

  test('login with direct token stores the session and persists it', () async {
    final (auth, api) = makeAuth(
        handler: (req) => MockHttpResponse(200, jsonBody: {
              'token': 'jwt-123',
              'user_id': 'u1',
              'username': 'omar',
              'role': 'employee',
              'kyc_status': 'unverified',
            }));
    await pump();

    final otp = await auth.login('e@x.dev', 'pw');

    expect(otp, isNull); // employee login bypasses 2FA
    expect(auth.isAuthenticated, isTrue);
    expect(auth.token, 'jwt-123');
    expect(auth.user!.role, 'employee');
    expect(api.currentToken, 'jwt-123');
    expect(storage.store['jwt_token'], 'jwt-123');
    expect(storage.store['user_id'], 'u1');
    expect(storage.store['user_role'], 'employee');
    expect(auth.isLoading, isFalse);
  });

  test('2FA login returns dev_otp and does NOT authenticate', () async {
    final (auth, _) = makeAuth(
        handler: (req) =>
            MockHttpResponse(200, jsonBody: {'dev_otp': '424242'}));
    await pump();

    final otp = await auth.login('e@x.dev', 'pw');

    expect(otp, '424242');
    expect(auth.isAuthenticated, isFalse);
    expect(auth.user, isNull);
  });

  test('failed login preserves the backend message and clears loading',
      () async {
    final (auth, _) = makeAuth(
        handler: (req) => MockHttpResponse(401,
            jsonBody: {'error': 'invalid email or password'}));
    await pump();

    final otp = await auth.login('e@x.dev', 'wrong');

    expect(otp, isNull);
    // Backend messages on auth endpoints carry no tenant/balance disclosure;
    // passing them verbatim is intentional per the friendly-error policy.
    expect(auth.error, contains('invalid email or password'));
    expect(auth.isLoading, isFalse);
  });

  test('verifyOtp authenticates on a token-bearing response', () async {
    final (auth, _) = makeAuth(handler: (req) {
      expect(req.uri.path, endsWith('/auth/verify-otp'));
      return MockHttpResponse(200, jsonBody: {
        'token': 'jwt-after-otp',
        'user_id': 'u9',
        'email': 'e@x.dev',
        'username': 'nine',
        'role': 'customer',
      });
    });
    await pump();

    final ok = await auth.verifyOtp('e@x.dev', '123456');

    expect(ok, isTrue);
    expect(auth.isAuthenticated, isTrue);
    expect(auth.token, 'jwt-after-otp');
    expect(auth.user!.username, 'nine');
    expect(storage.store['jwt_token'], 'jwt-after-otp');
  });

  test(
      'login with two_factor_enabled: false correctly persists 2FA disabled state',
      () async {
    final (auth, _) = makeAuth(
        handler: (req) => MockHttpResponse(200, jsonBody: {
              'token': 'jwt-no-2fa',
              'user_id': 'u-no-2fa',
              'username': 'alice',
              'role': 'user',
              'two_factor_enabled': false,
            }));
    await pump();

    final otp = await auth.login('alice@x.dev', 'pw');

    expect(otp, isNull);
    expect(auth.isAuthenticated, isTrue);
    expect(auth.user!.twoFactorEnabled, isFalse);
  });

  test('fetchUserProfile preserves two_factor_enabled: false from /auth/user',
      () async {
    final (auth, _) = makeAuth(
        seededSession: {
          'jwt_token': 'jwt-session',
          'user_id': 'u1',
          'user_email': 'alice@x.dev',
          'user_username': 'alice',
          'user_role': 'user',
        },
        handler: (req) => MockHttpResponse(200, jsonBody: {
              'id': 'u1',
              'email': 'alice@x.dev',
              'username': 'alice',
              'role': 'user',
              'two_factor_enabled': false,
            }));
    await pump();

    expect(auth.isAuthenticated, isTrue);
    expect(auth.user!.twoFactorEnabled, isFalse);
  });

  test('verifyOtp persists two_factor_enabled: true into user profile',
      () async {
    final (auth, _) = makeAuth(handler: (req) {
      expect(req.uri.path, endsWith('/auth/verify-otp'));
      return MockHttpResponse(200, jsonBody: {
        'token': 'jwt-after-otp',
        'user_id': 'u9',
        'email': 'e@x.dev',
        'username': 'nine',
        'role': 'customer',
        'two_factor_enabled': true,
      });
    });
    await pump();

    final ok = await auth.verifyOtp('e@x.dev', '123456');

    expect(ok, isTrue);
    expect(auth.isAuthenticated, isTrue);
    expect(auth.user!.twoFactorEnabled, isTrue);
  });

  test('signup surfaces dev_otp; duplicate email maps to a friendly error',
      () async {
    var call = 0;
    final (auth, _) = makeAuth(handler: (req) {
      call++;
      if (call == 1) {
        return MockHttpResponse(200, jsonBody: {'dev_otp': '700001'});
      }
      return MockHttpResponse(409,
          jsonBody: {'error': 'email already registered'});
    });
    await pump();

    final otp = await auth.signup('new@x.dev', 'newbie', 'secret1', 'owner');
    expect(otp, '700001');

    final dup = await auth.signup('new@x.dev', 'newbie', 'secret1', 'owner');
    expect(dup, isNull);
    // BEHAVIORAL CONTRACT (discovered during this audit): unlike every other
    // provider (which routes through friendlyErrorMessage), ALL auth flows
    // surface ApiClientException.message VERBATIM because auth endpoints
    // return safe, user-facing strings by contract. Documented in STATUS.md.
    expect(auth.error, 'email already registered');
  });

  test('forgotPassword / verifyResetCode / resetPassword round-trip', () async {
    final (auth, _) = makeAuth(handler: (req) {
      if (req.uri.path.endsWith('/auth/resend-otp')) {
        return MockHttpResponse(200, jsonBody: {'dev_otp': '555000'});
      }
      if (req.uri.path.endsWith('/auth/forgot-password')) {
        return MockHttpResponse(200, jsonBody: {'dev_otp': '321321'});
      }
      if (req.uri.path.endsWith('/auth/reset-password/verify-code')) {
        expect(jsonDecode(req.body!), {
          'email': 'e@x.dev',
          'otp': '321321',
        });
        return MockHttpResponse(200, jsonBody: {
          'status': 'success',
          'message': 'ok',
          'reset_token': 'tok-possession-9',
        });
      }
      expect(req.uri.path, endsWith('/auth/reset-password'));
      expect(jsonDecode(req.body!), {
        'email': 'e@x.dev',
        'reset_token': 'tok-possession-9',
        'new_password': 'brandNew9',
      });
      return MockHttpResponse(200, jsonBody: {'message': 'ok'});
    });
    await pump();

    expect(await auth.resendOtp('e@x.dev'), '555000');
    expect(await auth.forgotPassword('e@x.dev'), '321321');
    expect(await auth.verifyResetCode('e@x.dev', '321321'), 'tok-possession-9');
    expect(auth.resetToken, 'tok-possession-9');
    expect(await auth.resetPassword('e@x.dev', 'tok-possession-9', 'brandNew9'),
        isTrue);
    expect(auth.resetToken, isNull);
  });

  test('resetPassword failure returns false with the backend reason', () async {
    final (auth, _) = makeAuth(
        handler: (req) => MockHttpResponse(401,
            jsonBody: {'error': 'invalid or expired OTP code'}));
    await pump();

    final ok = await auth.resetPassword('e@x.dev', 'tok-1', 'whatever1');

    expect(ok, isFalse);
    expect(auth.error, contains('invalid or expired OTP code'));
  });

  test('verifyResetCode failure records the status code for 429 UX', () async {
    final (auth, _) = makeAuth(
        handler: (req) => MockHttpResponse(429,
            jsonBody: {'error': 'too many attempts for this email.'}));
    await pump();

    final token = await auth.verifyResetCode('e@x.dev', '000000');

    expect(token, isNull);
    expect(auth.lastErrorStatusCode, 429);
  });

  test('logout calls the backend, wipes secure storage, clears state',
      () async {
    var call = 0;
    final (auth, api) = makeAuth(handler: (req) {
      call++;
      if (call == 1) {
        return MockHttpResponse(200, jsonBody: {
          'token': 'jwt-live',
          'user_id': 'u2',
          'role': 'owner',
        });
      }
      expect(req.uri.path, endsWith('/auth/logout'));
      return MockHttpResponse.ok();
    });
    await pump();
    await auth.login('o@x.dev', 'pw');
    expect(auth.isAuthenticated, isTrue);

    await auth.logout();

    expect(auth.isAuthenticated, isFalse);
    expect(auth.token, isNull);
    expect(auth.user, isNull);
    expect(api.currentToken, isNull);
    expect(storage.deleteAllCalls, greaterThanOrEqualTo(1));
    expect(call, greaterThanOrEqualTo(2)); // login + logout
  });

  test('forceLogout clears locally without any backend call', () async {
    final (auth, api) =
        makeAuth(handler: (req) => MockHttpResponse.ok(), seededSession: {
      ...seededSession,
    });
    await pump();
    expect(auth.isAuthenticated, isTrue);

    await auth.forceLogout();

    expect(auth.isAuthenticated, isFalse);
    expect(api.currentToken, isNull);
  });

  test('updateOwnProfile applies the returned user envelope', () async {
    var call = 0;
    final (auth, _) = makeAuth(
        handler: (req) {
          call++;
          if (call == 1) {
            return MockHttpResponse(200, jsonBody: {
              'id': 'u-s',
              'email': 's@x.dev',
              'role': 'customer'
            });
          }
          expect(req.method, 'PATCH');
          expect(jsonDecode(req.body!), {
            'username': 'renamed',
            'phone': '+201000000000',
            'frequent_addresses': ['Home', 'Work'],
          });
          return MockHttpResponse(200, jsonBody: {
            'user': {
              'id': 'u-s',
              'email': 's@x.dev',
              'username': 'renamed',
              'phone': '+201000000000',
              'role': 'customer',
              'frequent_addresses': ['Home', 'Work'],
            },
          });
        },
        seededSession: {...seededSession});
    await pump(); // auto-login consumes call 1

    final ok = await auth.updateOwnProfile(
      username: 'renamed',
      phone: '+201000000000',
      frequentAddresses: const ['Home', 'Work'],
    );

    expect(ok, isTrue);
    expect(auth.user!.username, 'renamed');
    expect(auth.user!.frequentAddresses, ['Home', 'Work']);
    expect(storage.store['user_username'], 'renamed');
  });

  test('uploadDocument rejects unauthenticated callers before any request',
      () async {
    final (auth, api) = makeAuth(handler: (req) => MockHttpResponse.ok());
    await pump();

    await expectLater(
      auth.uploadDocument(docType: 'id_front', fileBytes: [1], filename: 'a'),
      throwsA(isA<ApiClientException>()),
    );
  });

  test('uploadDocument rejects customer-role accounts', () async {
    final (auth, api) = makeAuth(
        handler: (req) => MockHttpResponse.ok(),
        seededSession: {...seededSession});
    await pump();

    await expectLater(
      auth.uploadDocument(docType: 'id_front', fileBytes: [1], filename: 'a'),
      throwsA(isA<ApiClientException>()),
    );
  });
  group('HOTFIX-LOGIN isRestoringSession', () {
    test('is true from construction until the stored-session restore ends',
        () async {
      final (auth, _) = makeAuth(
          handler: (req) => MockHttpResponse(200, jsonBody: {
                'id': 'u-s',
                'email': 's@x.dev',
                'username': 'seeded',
                'role': 'customer',
              }),
          seededSession: {...seededSession});

      // The restore starts in the constructor, before the first frame.
      expect(auth.isRestoringSession, isTrue);
      expect(auth.isLoading, isTrue);

      await pump();
      expect(auth.isRestoringSession, isFalse);
      expect(auth.isLoading, isFalse);
      expect(auth.isAuthenticated, isTrue);
    });

    test('clears when no session is stored', () async {
      final (auth, _) = makeAuth(handler: (req) => MockHttpResponse.ok());
      expect(auth.isRestoringSession, isTrue);

      await pump();
      expect(auth.isRestoringSession, isFalse);
      expect(auth.isAuthenticated, isFalse);
    });

    test('stays false during auth requests while isLoading is true', () async {
      final (auth, _) = makeAuth(
          handler: (req) =>
              MockHttpResponse(200, jsonBody: {'dev_otp': '424242'}));
      await pump();

      final calls = <String, Future<Object?> Function()>{
        'login': () => auth.login('e@x.dev', 'pw'),
        'signup': () => auth.signup('e@x.dev', 'e', 'secret1', 'user'),
        'verifyOtp': () => auth.verifyOtp('e@x.dev', '424242'),
        'resendOtp': () => auth.resendOtp('e@x.dev'),
        'forgotPassword': () => auth.forgotPassword('e@x.dev'),
      };
      for (final MapEntry(:key, :value) in calls.entries) {
        final restoreSeen = <bool>[];
        void listener() => restoreSeen.add(auth.isRestoringSession);
        auth.addListener(listener);
        final pending = value();
        // isLoading semantics are unchanged for every other caller.
        expect(auth.isLoading, isTrue, reason: key);
        expect(auth.isRestoringSession, isFalse, reason: key);
        await pending;
        auth.removeListener(listener);
        expect(auth.isLoading, isFalse, reason: key);
        expect(restoreSeen, isNotEmpty, reason: key);
        expect(restoreSeen, everyElement(isFalse), reason: key);
      }
    });
  });

  group('account deletion', () {
    Future<(AuthProvider, MockHttpOverrides)> signedIn(
        MockHttpResponse Function(TestHttpRequest) onDelete) async {
      storage.reset();
      storage.install();
      storage.store.addAll(seededSession);
      final http = installMockHttp((req) => req.method == 'DELETE'
          ? onDelete(req)
          : req.uri.path.endsWith('/auth/refresh')
              ? MockHttpResponse(401, jsonBody: {'error': 'invalid session'})
              : MockHttpResponse(200, jsonBody: {
                  'id': 'u-s',
                  'email': 's@x.dev',
                  'username': 'seeded',
                  'role': 'user',
                }));
      final auth = AuthProvider(ApiClient(baseUrl: 'https://ci.local/api/v1'));
      await pump();
      http.requests.clear();
      return (auth, http);
    }

    test('success clears the phone and calls nothing else', () async {
      final (auth, http) = await signedIn((_) => MockHttpResponse(200,
              jsonBody: {
                'status': 'scheduled',
                'delete_after': '2027-01-24T12:00:00Z'
              }));
      final result = await auth.deleteAccount(password: 'pass-1');
      await pump();

      expect(result.outcome, AccountDeletionOutcome.scheduled);
      expect(result.deleteAfter, DateTime.utc(2027, 1, 24, 12));
      expect(http.requests.single.uri.path, endsWith('/auth/user'));
      expect(jsonDecode(http.requests.single.body!), {'password': 'pass-1'});
      expect(http.requests.single.header('Authorization'), 'Bearer jwt-s');
      expect(auth.isAuthenticated, isFalse);
      expect(auth.user, isNull);
      expect(auth.isLoading, isFalse);
      expect(storage.store, isEmpty);
    });

    test('wrong password is sent once and keeps the session', () async {
      final (auth, http) = await signedIn((_) =>
          MockHttpResponse(401, jsonBody: {'error': 'invalid password'}));
      final result = await auth.deleteAccount(password: 'nope');
      await pump();

      expect(result.outcome, AccountDeletionOutcome.failed);
      expect(auth.lastErrorStatusCode, 401);
      expect(http.requests, hasLength(1));
      expect(auth.isAuthenticated, isTrue);
      expect(storage.store['jwt_token'], 'jwt-s');
    });

    test('blockers are handed over and the session stays', () async {
      final (auth, _) = await signedIn((_) => MockHttpResponse(409, jsonBody: {
            'error': 'account_deletion_blocked',
            'message': 'x',
            'blockers': [
              {'code': 'open_jobs', 'count': 3},
              {'code': 'wallet_balance', 'count': 1},
            ],
          }));
      final result = await auth.deleteAccount(password: 'pass-1');
      await pump();

      expect(result.outcome, AccountDeletionOutcome.blocked);
      expect(result.blockers, {'open_jobs': 3, 'wallet_balance': 1});
      expect(auth.isAuthenticated, isTrue);
    });

    test('a session that is already gone signs the phone out', () async {
      final (auth, _) = await signedIn(
          (_) => MockHttpResponse(401, jsonBody: {'error': 'invalid session'}));
      final result = await auth.deleteAccount(password: 'pass-1');
      await pump();

      expect(result.outcome, AccountDeletionOutcome.failed);
      expect(auth.isAuthenticated, isFalse);
      expect(storage.store, isEmpty);
    });

    const proof =
        SocialCredential(provider: SocialProvider.google, idToken: 'id-1');

    test('a Google confirmation replaces the password', () async {
      final (auth, http) = await signedIn((_) => MockHttpResponse(200,
          jsonBody: {'status': 'success', 'message': 'ok', 'user': {}}));
      await auth.toggleTwoFactor(false, social: proof);
      await auth.requestEmailChange('n@x.dev', social: proof);
      await auth.deleteAccount(social: proof);
      const social = {'provider': 'google', 'id_token': 'id-1'};
      expect([
        for (final r in http.requests)
          if (r.body?.isNotEmpty ?? false) jsonDecode(r.body!)
      ], [
        {'two_factor_enabled': false, 'social': social},
        {'new_email': 'n@x.dev', 'social': social},
        {'social': social},
      ]);
    });

    for (final code in ['social_not_linked', 'social_token_invalid']) {
      test('$code is sent once and keeps the session', () async {
        final (auth, http) = await signedIn((_) => MockHttpResponse(401,
            jsonBody: {'error': 'this is not the account', 'code': code}));
        await auth.deleteAccount(social: proof);
        await pump();
        expect(auth.lastErrorCode, code);
        expect(http.requests, hasLength(1));
        expect(auth.isAuthenticated, isTrue);
      });
    }

    for (final path in ['login', 'verify-otp']) {
      test('$path says once that the account came back', () async {
        final (auth, _) = makeAuth(
            handler: (_) => MockHttpResponse(200, jsonBody: {
                  'token': 'jwt',
                  'user_id': 'u',
                  'role': 'user',
                  'account_restored': true,
                }));
        await pump();
        path == 'login'
            ? await auth.login('a@x.dev', 'p')
            : await auth.verifyOtp('a@x.dev', '123456');
        expect(auth.takeAccountRestored(), isTrue);
        expect(auth.takeAccountRestored(), isFalse);
      });
    }
  });

  group('social sign-in', () {
    const apple = SocialCredential(
        provider: SocialProvider.apple,
        idToken: 'id-1',
        authorizationCode: 'code-1',
        name: 'Mona Ali');

    test('signs in with the email the server knows', () async {
      Object? sent;
      final (auth, _) = makeAuth(handler: (r) {
        if (!r.uri.path.endsWith('/auth/social/login')) {
          return MockHttpResponse(200, jsonBody: {});
        }
        sent = jsonDecode(r.body!);
        return MockHttpResponse(200, jsonBody: {
          'status': 'success',
          'token': 'jwt',
          'user_id': 'u',
          'email': 'mona@example.com',
          'username': 'Mona',
          'role': 'user',
          'two_factor_enabled': false,
          'account_restored': true,
        });
      });
      await pump();
      expect(await auth.socialLogin(apple), isA<SocialSignedIn>());
      expect(sent, {
        'provider': 'apple',
        'id_token': 'id-1',
        'authorization_code': 'code-1',
        'name': 'Mona Ali',
      });
      expect(auth.user!.email, 'mona@example.com');
      expect(auth.user!.twoFactorEnabled, isFalse);
      expect(storage.store['jwt_token'], 'jwt');
      expect(auth.takeAccountRestored(), isTrue);
    });

    test('a new customer: ticket, then name and phone', () async {
      final bodies = <Object?>[];
      final (auth, _) = makeAuth(handler: (r) {
        if (!r.uri.path.contains('/auth/social/')) {
          return MockHttpResponse(200, jsonBody: {});
        }
        bodies.add(jsonDecode(r.body!));
        return bodies.length == 1
            ? MockHttpResponse(200, jsonBody: {
                'status': 'signup_required',
                'ticket': 't-1',
                'email': 'x@privaterelay.appleid.com',
                'private_email': true,
                'suggested_username': 'Mona Ali',
              })
            : MockHttpResponse(200, jsonBody: {
                'status': 'success',
                'token': 'jwt',
                'user_id': 'u',
                'email': 'x@privaterelay.appleid.com',
                'username': 'Mona',
                'role': 'user',
              });
      });
      await pump();
      final need = await auth.socialLogin(apple) as SocialSignupNeeded;
      expect((need.ticket, need.privateEmail, need.suggestedName),
          ('t-1', true, 'Mona Ali'));
      expect(auth.isAuthenticated, isFalse);
      expect(
          await auth.completeSocialSignup('t-1',
              username: 'Mona', phone: '01001234567'),
          isTrue);
      expect(bodies.last,
          {'ticket': 't-1', 'username': 'Mona', 'phone': '01001234567'});
      expect(auth.isAuthenticated, isTrue);
    });

    test('an existing account: ticket, then the code; refusals keep the code',
        () async {
      var answer = MockHttpResponse(200, jsonBody: {
        'status': 'code_required',
        'ticket': 't-2',
        'email': 'mona@example.com',
        'dev_otp': '482913',
      });
      var calls = 0;
      final (auth, _) = makeAuth(handler: (r) {
        calls++;
        return answer;
      });
      await pump();
      calls = 0;
      final need = await auth.socialLogin(apple) as SocialCodeNeeded;
      expect((need.ticket, need.devOtp), ('t-2', '482913'));
      answer = MockHttpResponse(401, jsonBody: {
        'error': 'the sign-in took too long',
        'code': 'social_ticket_invalid'
      });
      expect(await auth.completeSocialLink('t-2', '482913'), isFalse);
      expect(auth.lastErrorCode, 'social_ticket_invalid');
      expect(auth.lastErrorStatusCode, 401);
      // No refresh was tried.
      expect(calls, 2);
    });
  });
}
