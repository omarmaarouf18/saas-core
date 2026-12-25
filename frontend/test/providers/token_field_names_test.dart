import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/api_client.dart';
import 'package:frontend/providers/employee_jobs_provider.dart';
import 'package:frontend/providers/map_tracking_provider.dart';
import 'package:frontend/providers/marketplace_provider.dart';
import 'package:frontend/providers/owner_provider.dart';

import '../helpers/mock_http_harness.dart';

// FE-DEEPLINK-IDS (issue #35): a session token travels in a `*_token`
// field, never in a legacy `*_id` one (or `rated_by`), so the server can
// drop the legacy names later.

const _jwt = 'session-jwt';

/// Every top-level field (query or JSON body) of [r].
Map<String, dynamic> _fields(TestHttpRequest r) => {
      ...r.uri.queryParameters,
      if ((r.body ?? '').isNotEmpty)
        ...jsonDecode(r.body!) as Map<String, dynamic>,
    };

void main() {
  /// Runs [call], then checks that each request to [path] carries the token
  /// in exactly [tokenFields].
  Future<void> expectTokenFields(
    String path,
    Set<String> tokenFields,
    Future<void> Function(ApiClient api) call,
  ) async {
    final http = installMockHttp((_) => MockHttpResponse(200, jsonBody: {}));
    final api = ApiClient(baseUrl: 'https://ci.local/api/v1')..setToken(_jwt);
    try {
      await call(api);
    } catch (_) {
      // Only the request matters here, not how the empty reply parses.
    }
    final sent = http.requests.where((r) => r.uri.path.endsWith(path));
    expect(sent, isNotEmpty, reason: '$path was not called');
    for (final r in sent) {
      final carrying = {
        for (final e in _fields(r).entries)
          if (e.value == _jwt) e.key,
      };
      expect(carrying, tokenFields, reason: path);
    }
  }

  test('owner requests', () async {
    for (final path in [
      '/users/wallet',
      '/users/subscription',
      '/users/ledger'
    ]) {
      await expectTokenFields(path, {'tenant_token'},
          (api) => OwnerProvider(api).fetchDashboardData(_jwt));
    }
    await expectTokenFields('/users/wallet/deposit', {'tenant_token'},
        (api) => OwnerProvider(api).deposit(_jwt, 10));
    await expectTokenFields(
        '/users/subscription',
        {'tenant_token', 'requester_token'},
        (api) => OwnerProvider(api)
            .updateSubscription(tenantId: _jwt, tier: 'paid'));
    await expectTokenFields(
        '/users/jobs/cancel',
        {'requester_token'},
        (api) => OwnerProvider(api)
            .cancelJob(jobId: 'j', reason: 'r', ownerToken: _jwt));
    await expectTokenFields(
        '/users/jobs/respond-cancellation',
        {'requester_token'},
        (api) => OwnerProvider(api).respondCancellation(
            jobId: 'j', decision: 'accept', ownerToken: _jwt));
  });

  test('audit log: the raw tenant id stays in tenant_id', () async {
    final http = installMockHttp((_) => MockHttpResponse(200, jsonBody: {}));
    await OwnerProvider(ApiClient(baseUrl: 'https://ci.local/api/v1'))
        .fetchAuditLog(tenantId: 'owner-1', requesterToken: _jwt);
    expect(http.requests.single.uri.queryParameters,
        {'tenant_id': 'owner-1', 'requester_token': _jwt, 'limit': '50'});
  });

  test('customer requests', () async {
    await expectTokenFields('/users/ratings', {'user_token'},
        (api) => MarketplaceProvider(api).fetchRatings(_jwt));
    await expectTokenFields('/users/jobs/get', {'requester_token'},
        (api) => MapTrackingProvider(api).hydrateCustomerJob('j', _jwt));
  });

  test('courier requests', () async {
    await expectTokenFields(
        '/users/employee/jobs/j/accept',
        {'requester_token'},
        (api) => EmployeeJobsProvider(api).acceptJobOffer('j'));
    await expectTokenFields(
        '/users/employee/jobs/j/decline',
        {'requester_token'},
        (api) => EmployeeJobsProvider(api).declineJobOffer('j'));
    await expectTokenFields(
        '/users/jobs/request-cancellation',
        {'requester_token'},
        (api) => EmployeeJobsProvider(api)
            .requestCancellation(jobId: 'j', reason: 'r', employeeToken: _jwt));
  });
}
