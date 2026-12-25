import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/api_client.dart';
import 'package:frontend/core/error_messages.dart';
import 'package:frontend/providers/employee_jobs_provider.dart';

import 'helpers/mock_http_harness.dart';

/// IMPORTANT ORDERING CONTRACT: ApiClient captures its underlying HttpClient
/// at construction time (via HttpOverrides.global). Every test must therefore
/// installMockHttp(...) FIRST and only then construct its own provider.
(EmployeeJobsProvider, MockHttpOverrides) _makeProvider(
  MockHttpHandler handler, {
  String? token,
}) {
  final overrides = installMockHttp(handler);
  final api = ApiClient(baseUrl: 'https://ci.local/api/v1');
  if (token != null) api.setToken(token);
  return (EmployeeJobsProvider(api), overrides);
}

void main() {
  test('fetchAssignedJobs parses a plain list response', () async {
    final (provider, overrides) = _makeProvider((req) {
      expect(req.uri.path, endsWith('/users/jobs/get'));
      return MockHttpResponse(200, jsonBody: [
        {'id': 'job-1', 'status': 'active', 'payment_method': 'cod'},
      ]);
    });

    await provider.fetchAssignedJobs('emp-token');

    expect(provider.jobs.length, 1);
    expect(provider.jobs.first.id, 'job-1');
    expect(provider.jobs.first.status, 'active');
    expect(provider.error, isNull);
    final req = overrides.requests.single;
    expect(req.uri.queryParameters['requester_token'], 'emp-token');
    // IDOR-safe contract: token travels as requester_token, never as user_id.
    expect(req.uri.queryParameters.containsKey('user_id'), isFalse);
  });

  test('fetchJobRoute asks for one job with the session token', () async {
    final (provider, overrides) = _makeProvider(
        (req) => MockHttpResponse(200, jsonBody: {
              'id': 'job-1',
              'route_points': [
                [30.0, 31.0],
                [30.1, 31.1]
              ],
            }),
        token: 'emp-token');

    expect(await provider.fetchJobRoute('job-1'), const [
      (latitude: 30.0, longitude: 31.0),
      (latitude: 30.1, longitude: 31.1),
    ]);
    final uri = overrides.requests.single.uri;
    expect(uri.path, endsWith('/users/jobs/get'));
    expect(uri.queryParameters, {'id': 'job-1'});
  });

  test('fetchJobRoute failure is no route and no page error', () async {
    final (provider, _) = _makeProvider(
        (req) => MockHttpResponse(500, jsonBody: {'error': 'boom'}),
        token: 't');
    expect(await provider.fetchJobRoute('job-1'), isEmpty);
    expect(provider.error, isNull);
    expect(provider.lastErrorStatusCode, isNull);
  });

  test('fetchAssignedJobs parses the {"jobs": [...]} wrapper variant',
      () async {
    final (provider, _) =
        _makeProvider((req) => MockHttpResponse(200, jsonBody: {
              'jobs': [
                {'id': 'job-w'}
              ]
            }));

    await provider.fetchAssignedJobs('t');

    expect(provider.jobs.single.id, 'job-w');
  });

  test('fetchAssignedJobs falls back to a single-job map payload', () async {
    final (provider, _) =
        _makeProvider((req) => MockHttpResponse(200, jsonBody: {'id': 'solo'}));

    await provider.fetchAssignedJobs('t');

    expect(provider.jobs.single.id, 'solo');
  });

  test('fetchAssignedJobs surfaces friendly errors and clears loading',
      () async {
    final (provider, _) = _makeProvider(
        (req) => MockHttpResponse(429, jsonBody: {'error': 'rate limited'}));

    await provider.fetchAssignedJobs('t');

    expect(provider.isLoading, isFalse);
    expect(provider.error,
        friendlyErrorMessage(ApiClientException('x', statusCode: 429)));
  });

  test(
      'completeJob posts cash_collected=true for COD jobs and completes locally',
      () async {
    var seenGet = false;
    final (provider, overrides) = _makeProvider((req) {
      if (req.uri.path.endsWith('/users/jobs/get')) {
        seenGet = true;
        return MockHttpResponse(200, jsonBody: [
          {'id': 'job-cod', 'status': 'active', 'payment_method': 'cod'}
        ]);
      }
      return MockHttpResponse.ok();
    }, token: 'emp-jwt-token');

    await provider.fetchAssignedJobs('emp-jwt-token');
    expect(seenGet, isTrue);

    await provider.completeJob('job-cod', cashCollected: true);

    final posted = overrides.requests
        .lastWhere((r) => r.uri.path.endsWith('/users/jobs/complete'));
    expect(jsonDecode(posted.body!), {
      'job_id': 'job-cod',
      'cash_collected': true,
      'requester_token': 'emp-jwt-token',
    });
    expect(provider.jobs.first.status, 'completed');
    expect(provider.isLoading, isFalse);
  });

  test('completeJob posts cash_collected=false when cash was not collected',
      () async {
    final (provider, overrides) = _makeProvider((req) {
      if (req.uri.path.endsWith('/users/jobs/get')) {
        return MockHttpResponse(200, jsonBody: [
          {'id': 'j', 'status': 'active'}
        ]);
      }
      return MockHttpResponse.ok();
    }, token: 'tk');

    await provider.fetchAssignedJobs('tk');
    await provider.completeJob('j');

    final posted = overrides.requests
        .lastWhere((r) => r.uri.path.endsWith('/users/jobs/complete'));
    expect(jsonDecode(posted.body!)['cash_collected'], isFalse);
  });

  test('completeJob omits requester_token when no token is set', () async {
    final (provider, overrides) = _makeProvider((req) {
      if (req.uri.path.endsWith('/users/jobs/get')) {
        return MockHttpResponse(200, jsonBody: [
          {'id': 'j', 'status': 'active'}
        ]);
      }
      return MockHttpResponse.ok();
    });

    await provider.fetchAssignedJobs('');
    await provider.completeJob('j');

    final posted = overrides.requests
        .lastWhere((r) => r.uri.path.endsWith('/users/jobs/complete'));
    expect(jsonDecode(posted.body!).containsKey('requester_token'), isFalse);
  });

  test('completeJob on an unknown job id does not crash', () async {
    final (provider, _) =
        _makeProvider((req) => MockHttpResponse(200, jsonBody: []));

    await provider.fetchAssignedJobs('tk');
    await provider.completeJob('does-not-exist');

    expect(provider.jobs, isEmpty);
    expect(provider.error, isNull);
  });

  test('completeJob failure rethrows, sets friendly error, clears loading',
      () async {
    final (provider, _) = _makeProvider((req) {
      if (req.uri.path.endsWith('/users/jobs/get')) {
        return MockHttpResponse(200, jsonBody: [
          {'id': 'job-1', 'status': 'active'}
        ]);
      }
      return MockHttpResponse(500, jsonBody: {'error': 'db down'});
    });

    await provider.fetchAssignedJobs('tk');
    await expectLater(
      provider.completeJob('job-1'),
      throwsA(isA<ApiClientException>()),
    );
    expect(provider.isLoading, isFalse);
    expect(provider.error,
        friendlyErrorMessage(ApiClientException('x', statusCode: 500)));
  });

  test('simulateAction posts email + action and rethrows failures', () async {
    var failNext = false;
    final (provider, overrides) = _makeProvider((req) {
      if (failNext) {
        return MockHttpResponse(403, jsonBody: {'error': 'account_frozen'});
      }
      return MockHttpResponse.ok();
    });

    await provider.simulateAction(email: 'e@x.dev', action: 'ARRIVED_PICKUP');
    final posted = overrides.requests.last;
    expect(posted.uri.path, endsWith('/auth/employee/action'));
    expect(jsonDecode(posted.body!),
        {'email': 'e@x.dev', 'action': 'ARRIVED_PICKUP'});

    failNext = true;
    await expectLater(
      provider.simulateAction(email: 'e@x.dev', action: 'X'),
      throwsA(isA<ApiClientException>()),
    );
    expect(provider.error,
        friendlyErrorMessage(ApiClientException('x', statusCode: 403)));
  });

  test(
      'acceptJobOffer fallback preserves destination and request state on activation',
      () async {
    final (provider, _) = _makeProvider((req) {
      if (req.uri.path.endsWith('/users/jobs/get')) {
        return MockHttpResponse(200, jsonBody: [
          {
            'id': 'job-offer-1',
            'status': 'pending_dispatch',
            'payment_method': 'cod',
            'destination': {'latitude': 30.1, 'longitude': 31.1},
            'proposed_price': 85.5,
            'cancellation_request_status': 'rejected',
            'offer_expires_at': DateTime.now()
                .add(const Duration(seconds: 50))
                .toIso8601String(),
          }
        ]);
      }
      // No 'job' object in the accept response -> local fallback path.
      return MockHttpResponse.ok();
    }, token: 'emp-jwt-token');

    await provider.fetchAssignedJobs('emp-jwt-token');
    await provider.acceptJobOffer('job-offer-1');

    final updated = provider.jobs.firstWhere((j) => j.id == 'job-offer-1');
    expect(updated.status, 'active');
    // Previously dropped by the local rebuild (Issue-1 chain integrity):
    // the destination mini-map and request state survive activation.
    expect(updated.destination?.latitude, 30.1);
    expect(updated.destination?.longitude, 31.1);
    expect(updated.proposedPrice, 85.5);
    expect(updated.cancellationRequestStatus, 'rejected');
    expect(updated.offerExpiresAt, isNull);
  });

  test(
      'respondPrice posts job_id + decision + requester_token and activates on accept',
      () async {
    const jobEnvelope = {
      'id': 'job-price-1',
      'status': 'active',
      'payment_method': 'cod',
      'owner_id': 'owner-1',
      'user_id': 'cust-1',
      'service_id': 'svc-t',
      'agreed_price': 85.5,
    };
    final (provider, overrides) = _makeProvider((req) {
      if (req.uri.path.endsWith('/users/jobs/get')) {
        return MockHttpResponse(200, jsonBody: [
          {
            'id': 'job-price-1',
            'status': 'awaiting_price_response',
            'payment_method': 'cod',
            'suggested_price': 90.0,
            'proposed_price': 85.5,
            'destination': {'latitude': 30.1, 'longitude': 31.1},
          }
        ]);
      }
      if (req.uri.path.endsWith('/users/jobs/respond-price')) {
        return MockHttpResponse(200, jsonBody: {'job': jobEnvelope});
      }
      return MockHttpResponse.ok();
    });

    await provider.fetchAssignedJobs('emp-jwt-token');
    final updated = await provider.respondPrice(
      jobId: 'job-price-1',
      decision: 'accept',
      employeeToken: 'emp-jwt-token',
    );

    // Same request shape as MarketplaceProvider.respondPrice (one endpoint).
    final posted = overrides.requests
        .lastWhere((r) => r.uri.path.endsWith('/users/jobs/respond-price'));
    expect(jsonDecode(posted.body!), {
      'job_id': 'job-price-1',
      'decision': 'accept',
      'requester_token': 'emp-jwt-token',
    });
    expect(updated!.status, 'active');
    expect(provider.jobs.singleWhere((j) => j.id == 'job-price-1').status,
        'active');
    expect(provider.error, isNull);
    expect(provider.lastErrorStatusCode, isNull);
    expect(provider.isLoading, isFalse);
  });

  test('respondPrice decline marks the job cancelled with price_disagreement',
      () async {
    final (provider, _) = _makeProvider((req) {
      if (req.uri.path.endsWith('/users/jobs/get')) {
        return MockHttpResponse(200, jsonBody: [
          {'id': 'job-price-2', 'status': 'awaiting_price_response'}
        ]);
      }
      return MockHttpResponse(200, jsonBody: {
        'job': {
          'id': 'job-price-2',
          'status': 'cancelled',
          'cancellation_reason': 'price_disagreement',
        }
      });
    });

    await provider.fetchAssignedJobs('t');
    final updated = await provider.respondPrice(
      jobId: 'job-price-2',
      decision: 'decline',
      employeeToken: 't',
    );

    expect(updated!.status, 'cancelled');
    expect(updated.cancellationReason, 'price_disagreement');
  });

  test('respondPrice failure rethrows, stores friendly error + status code',
      () async {
    final (provider, _) = _makeProvider((req) {
      if (req.uri.path.endsWith('/users/jobs/get')) {
        return MockHttpResponse(200, jsonBody: [
          {'id': 'job-price-3', 'status': 'awaiting_price_response'}
        ]);
      }
      return MockHttpResponse(429,
          jsonBody: {'error': 'too many requests, locked out'});
    });

    await provider.fetchAssignedJobs('t');
    await expectLater(
      provider.respondPrice(
          jobId: 'job-price-3', decision: 'accept', employeeToken: 't'),
      throwsA(isA<ApiClientException>()),
    );
    expect(provider.isLoading, isFalse);
    expect(provider.lastErrorStatusCode, 429);
    expect(provider.error,
        friendlyErrorMessage(ApiClientException('x', statusCode: 429)));
  });

  test(
      'proposePrice posts job_id + proposed_price + requester_token and stores the proposal',
      () async {
    const jobEnvelope = {
      'id': 'job-propose-1',
      'status': 'awaiting_price_response',
      'payment_method': 'cod',
      'owner_id': 'owner-1',
      'user_id': 'cust-1',
      'service_id': 'svc-t',
      'suggested_price': 90.0,
      'proposed_price': 85.5,
      'proposed_by': 'employee',
    };
    final (provider, overrides) = _makeProvider((req) {
      if (req.uri.path.endsWith('/users/jobs/get')) {
        return MockHttpResponse(200, jsonBody: [
          {
            'id': 'job-propose-1',
            'status': 'awaiting_price_response',
            'payment_method': 'cod',
            'suggested_price': 90.0,
          }
        ]);
      }
      if (req.uri.path.endsWith('/users/jobs/propose-price')) {
        return MockHttpResponse(200, jsonBody: {'job': jobEnvelope});
      }
      return MockHttpResponse.ok();
    });

    await provider.fetchAssignedJobs('emp-jwt-token');
    final updated = await provider.proposePrice(
      jobId: 'job-propose-1',
      proposedPrice: 85.5,
      employeeToken: 'emp-jwt-token',
    );

    // Same request shape as MarketplaceProvider.proposePrice (one endpoint).
    final posted = overrides.requests
        .lastWhere((r) => r.uri.path.endsWith('/users/jobs/propose-price'));
    expect(jsonDecode(posted.body!), {
      'job_id': 'job-propose-1',
      'proposed_price': 85.5,
      'requester_token': 'emp-jwt-token',
    });
    expect(updated!.status, 'awaiting_price_response');
    expect(updated.proposedPrice, 85.5);
    expect(updated.proposedBy, 'employee');
    expect(provider.jobs.singleWhere((j) => j.id == 'job-propose-1').proposedBy,
        'employee');
    expect(provider.error, isNull);
    expect(provider.lastErrorStatusCode, isNull);
    expect(provider.isLoading, isFalse);
  });

  test('proposePrice failure rethrows, stores friendly error + status code',
      () async {
    final (provider, _) = _makeProvider((req) {
      if (req.uri.path.endsWith('/users/jobs/get')) {
        return MockHttpResponse(200, jsonBody: [
          {'id': 'job-propose-2', 'status': 'awaiting_price_response'}
        ]);
      }
      return MockHttpResponse(400,
          jsonBody: {'error': 'proposal_already_submitted'});
    });

    await provider.fetchAssignedJobs('t');
    await expectLater(
      provider.proposePrice(
          jobId: 'job-propose-2', proposedPrice: 80.0, employeeToken: 't'),
      throwsA(isA<ApiClientException>()),
    );
    expect(provider.isLoading, isFalse);
    expect(provider.lastErrorStatusCode, 400);
    expect(provider.error,
        friendlyErrorMessage(ApiClientException('x', statusCode: 400)));
  });
}
