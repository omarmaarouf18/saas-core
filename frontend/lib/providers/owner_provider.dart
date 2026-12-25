import 'package:flutter/material.dart';
import '../core/api_client.dart';
import '../core/error_messages.dart';
import '../models/job.dart';
import '../models/payout_request.dart';

class OwnerProvider extends ChangeNotifier {
  final ApiClient apiClient;

  double _walletBalance = 0.0;
  double _escrowBalance = 0.0;
  double _withdrawableBalance = 0.0;
  String _subscriptionTier = 'free';
  List<dynamic> _ledgerEntries = [];
  List<Job> _ownerJobs = [];
  List<dynamic> _employees = [];
  List<PayoutRequest> _payoutRequests = [];
  bool _isLoading = false;
  String? _error;

  /// Audit S1/S16: true once [fetchDashboardData] has completed successfully
  /// at least once. Screens use it to distinguish "never hydrated" (render a
  /// loader, never defaults-as-fact) from "hydrated and refreshing".
  bool _dashboardHydrated = false;

  /// PAY-COD-ONLY: whether the backend accepts non-COD payments (wallet
  /// top-up, payouts). Read from `digital_payments_enabled` on
  /// `GET /users/platform/config`; false until fetched and on any error, so
  /// the app never offers a flow the server would refuse.
  bool _digitalPaymentsEnabled = false;

  double get walletBalance => _walletBalance;
  double get escrowBalance => _escrowBalance;
  double get withdrawableBalance => _withdrawableBalance;
  String get subscriptionTier => _subscriptionTier;
  List<dynamic> get ledgerEntries => _ledgerEntries;
  List<Job> get ownerJobs => _ownerJobs;
  List<dynamic> get employees => _employees;
  List<PayoutRequest> get payoutRequests => _payoutRequests;
  bool get isLoading => _isLoading;
  String? get error => _error;
  bool get isDashboardHydrated => _dashboardHydrated;
  bool get digitalPaymentsEnabled => _digitalPaymentsEnabled;

  /// FE-OWNER-1: raw JSON of the jobs from the last successful
  /// [fetchOwnerJobs], by job id. The shared [Job] model drops owner-only
  /// fields (`actual_cash_amount`, `distance_review`); the redesigned owner
  /// pages read them from here.
  Map<String, Map<String, dynamic>> _ownerJobsJson = {};
  Map<String, dynamic>? ownerJobJson(String jobId) => _ownerJobsJson[jobId];

  /// FE-OWNER-1: the error of the last [fetchOwnerJobs] call alone (null
  /// after a success). [error] is shared by every call of this provider, so
  /// another call can clear it before a page reads it.
  String? _ownerJobsError;
  String? get ownerJobsError => _ownerJobsError;

  /// FE-OWNER-1: the error of the last [fetchEmployees] call alone (null
  /// after a success); see [ownerJobsError].
  String? _employeesError;
  String? get employeesError => _employeesError;

  /// FE-OWNER-2: the error of the last [fetchDashboardData] call alone
  /// (wallet, subscription and ledger; null after a success). The previous
  /// values are kept on a failure.
  String? _dashboardError;
  String? get dashboardError => _dashboardError;

  /// FE-OWNER-2b: when the subscription ends (`expires_at` of
  /// `GET /users/subscription`); null when there is none. The server sends
  /// Go's zero time for "no expiry", which is treated as none.
  DateTime? _subscriptionExpiresAt;
  DateTime? get subscriptionExpiresAt => _subscriptionExpiresAt;

  /// FE-OWNER-2b: the error of the last [fetchPayoutRequests] call alone
  /// (null after a success); see [ownerJobsError].
  String? _payoutRequestsError;
  String? get payoutRequestsError => _payoutRequestsError;

  OwnerProvider(this.apiClient);

  Future<void> fetchDashboardData(String tenantId) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      // 1. Fetch Wallet Balance
      final walletRes = await apiClient
          .get('/users/wallet', queryParams: {'tenant_token': tenantId});
      _walletBalance = (walletRes['total_balance'] as num?)?.toDouble() ?? 0.0;
      _escrowBalance = (walletRes['escrow_balance'] as num?)?.toDouble() ?? 0.0;
      _withdrawableBalance =
          (walletRes['withdrawable_balance'] as num?)?.toDouble() ?? 0.0;

      // 2. Fetch Subscription status
      final subRes = await apiClient
          .get('/users/subscription', queryParams: {'tenant_token': tenantId});
      _subscriptionTier = subRes['tier'] ?? 'free';
      _subscriptionExpiresAt = _expiryOf(subRes['expires_at']);

      // 3. Fetch Ledger entries
      final ledgerRes = await apiClient
          .get('/users/ledger', queryParams: {'tenant_token': tenantId});
      _ledgerEntries = ledgerRes['entries'] as List<dynamic>? ?? [];
      _dashboardHydrated = true;
      _dashboardError = null;
    } catch (e) {
      debugPrint('Error fetching owner dashboard data: $e');
      _error = friendlyErrorMessage(e);
      _dashboardError = _error;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  /// Refreshes [digitalPaymentsEnabled]. Never sets [error]: a failure just
  /// keeps the COD-only default.
  Future<void> fetchPaymentAvailability() async {
    bool enabled = false;
    try {
      final res = await apiClient.get('/users/platform/config');
      enabled = res is Map && res['digital_payments_enabled'] == true;
    } catch (e) {
      debugPrint('Error fetching payment availability: $e');
    }
    if (enabled != _digitalPaymentsEnabled) {
      _digitalPaymentsEnabled = enabled;
      notifyListeners();
    }
  }

  Future<void> deposit(String token, double amount) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      await apiClient.post('/users/wallet/deposit', {
        'tenant_token': token,
        'amount': amount,
      });
      // Re-fetch wallet and ledger data on success
      await fetchDashboardData(token);
    } catch (e) {
      debugPrint('Error processing owner deposit: $e');
      _error = friendlyErrorMessage(e);
      rethrow;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  List<dynamic> _auditLogEntries = [];
  List<dynamic> get auditLogEntries => _auditLogEntries;

  /// FE-OWNER-2: the error of the last [fetchAuditLog] call alone (null
  /// after a success); the entries are kept on a failure.
  String? _auditLogError;
  String? get auditLogError => _auditLogError;

  /// Entries asked for per page of the audit log (the server allows 200).
  static const int auditLogPageSize = 50;

  /// Resumes after the last loaded entry; empty when there are no older ones
  /// (also on a server without paging, which sends the whole log at once).
  String _auditLogCursor = '';
  bool get auditLogHasMore => _auditLogCursor.isNotEmpty;

  bool _auditLogLoadingMore = false;
  bool get auditLogLoadingMore => _auditLogLoadingMore;

  /// The error of the last [fetchOlderAuditLog] call alone.
  String? _auditLogMoreError;
  String? get auditLogMoreError => _auditLogMoreError;

  // ---------------------------------------------------------------------------
  // API Call: Register Employee
  // Convention: Uses RAW owner ID (ownerId) in 'owner_id' JSON body parameter.
  // Why: /auth/signup validates the owner's existence via direct GetByID lookup.
  // ---------------------------------------------------------------------------
  Future<Map<String, dynamic>> registerEmployee({
    required String email,
    required String username,
    required String password,
    required String ownerId,
  }) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final res = await apiClient.post('/auth/signup', {
        'email': email,
        'username': username,
        'password': password,
        'role': 'employee',
        'owner_id': ownerId, // RAW ID convention
      });
      return res;
    } catch (e) {
      debugPrint('Error registering employee: $e');
      _error = friendlyErrorMessage(e);
      rethrow;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  // ---------------------------------------------------------------------------
  // API Call: Toggle Employee Status (Freeze/Activate)
  // Convention: Uses owner email and owner password (re-auth) in JSON body.
  // Why: /auth/employee/toggle re-verifies the owner password via bcrypt.
  // ---------------------------------------------------------------------------
  Future<Map<String, dynamic>> toggleEmployee({
    required String employeeEmail,
    required String ownerEmail,
    required String ownerPassword,
    required bool setActive,
  }) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final res = await apiClient.post('/auth/employee/toggle', {
        'employee_email': employeeEmail,
        'owner_email': ownerEmail,
        'owner_password': ownerPassword, // Password re-auth convention
        'set_active': setActive,
      });
      return res;
    } catch (e) {
      debugPrint('Error toggling employee status: $e');
      _error = friendlyErrorMessage(e);
      rethrow;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  // ---------------------------------------------------------------------------
  // API Call: Fetch Registered Employees
  // GET /auth/employees
  // ---------------------------------------------------------------------------
  Future<List<dynamic>> fetchEmployees([String? ownerToken]) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final res = await apiClient.get(
        '/auth/employees',
        queryParams: ownerToken != null ? {'owner_token': ownerToken} : null,
      );

      if (res is List) {
        _employees = List<dynamic>.from(res);
      } else {
        _employees = [];
      }
      _employeesError = null;
      return _employees;
    } catch (e) {
      debugPrint('Error fetching employees list: $e');
      _error = friendlyErrorMessage(e);
      _employeesError = _error;
      _employees = [];
      return [];
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  // ---------------------------------------------------------------------------
  // API Call: Fetch Tenant Audit Log
  // Convention: Paired query parameters: tenant_id (RAW ID) and requester_token (JWT).
  // Why: auth-service verifies the requester identity (JWT) matches tenant_id.
  // Loads the newest page and replaces the list; see fetchOlderAuditLog.
  // ---------------------------------------------------------------------------
  Future<void> fetchAuditLog({
    required String tenantId,
    required String requesterToken,
  }) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final res = await apiClient.get('/auth/audit-log', queryParams: {
        'tenant_id': tenantId, // RAW ID convention
        'requester_token': requesterToken, // JWT token convention
        'limit': '$auditLogPageSize',
      });
      _auditLogEntries = res['entries'] as List<dynamic>? ?? [];
      _auditLogCursor = res['next_cursor'] as String? ?? '';
      _auditLogError = null;
      _auditLogMoreError = null;
    } catch (e) {
      debugPrint('Error fetching audit log: $e');
      _error = friendlyErrorMessage(e);
      _auditLogError = _error;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  /// Adds the next page of older entries to [auditLogEntries].
  Future<void> fetchOlderAuditLog({
    required String tenantId,
    required String requesterToken,
  }) async {
    if (_auditLogLoadingMore || !auditLogHasMore) return;
    final before = _auditLogEntries;
    _auditLogLoadingMore = true;
    _auditLogMoreError = null;
    notifyListeners();

    try {
      final res = await apiClient.get('/auth/audit-log', queryParams: {
        'tenant_id': tenantId,
        'requester_token': requesterToken,
        'limit': '$auditLogPageSize',
        'cursor': _auditLogCursor,
      });
      // A refresh that finished meanwhile replaced the list, so this page
      // may no longer follow it.
      if (identical(before, _auditLogEntries)) {
        _auditLogEntries = [
          ...before,
          ...res['entries'] as List<dynamic>? ?? [],
        ];
        _auditLogCursor = res['next_cursor'] as String? ?? '';
      }
    } catch (e) {
      debugPrint('Error fetching older audit log entries: $e');
      _auditLogMoreError = friendlyErrorMessage(e);
    } finally {
      _auditLogLoadingMore = false;
      notifyListeners();
    }
  }

  List<dynamic> _services = [];
  List<dynamic> get services => _services;

  /// FE-OWNER-2: the error of the last [fetchServices] call alone (null
  /// after a success); see [ownerJobsError]. The list is kept on a failure.
  String? _servicesError;
  String? get servicesError => _servicesError;

  // ---------------------------------------------------------------------------
  // API Call: Fetch All Services
  // ---------------------------------------------------------------------------
  Future<void> fetchServices() async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final res = await apiClient.get('/users/services');
      _services = res['services'] as List<dynamic>? ?? [];
      _servicesError = null;
    } catch (e) {
      debugPrint('Error fetching services: $e');
      _error = friendlyErrorMessage(e);
      _servicesError = _error;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  // ---------------------------------------------------------------------------
  // API Call: Create Service (KYC Gated on backend)
  // USER-AUTH-BE item 2: POST persists every field PUT does (address,
  // coverage radius, working hours, photo key, structured schedule), so a
  // new service is saved in one request. Optional fields are sent only
  // when given; an empty schedule mode means "no schedule" and is omitted.
  // ---------------------------------------------------------------------------
  Future<Map<String, dynamic>> createService({
    required String name,
    required String category,
    required double tenantBasePrice,
    required double tenantPricePerKM,
    required double latitude,
    required double longitude,
    required String ownerId,
    String? address,
    String? workingHours,
    double? coverageRadiusKm,
    String? photoUrl,
    String? scheduleMode,
    String? openTime,
    String? closeTime,
    List<Map<String, dynamic>>? perDaySchedule,
    String? timezone,
  }) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final res = await apiClient.post('/users/services', {
        'owner_id': ownerId,
        'name': name,
        'category': category,
        'tenant_base_price': tenantBasePrice,
        'tenant_price_per_km': tenantPricePerKM,
        'latitude': latitude,
        'longitude': longitude,
        if (address != null && address.isNotEmpty) 'address': address,
        if (workingHours != null && workingHours.isNotEmpty)
          'working_hours': workingHours,
        if (coverageRadiusKm != null) 'coverage_radius_km': coverageRadiusKm,
        if (photoUrl != null && photoUrl.isNotEmpty) 'photo_url': photoUrl,
        if (scheduleMode != null && scheduleMode.isNotEmpty) ...{
          'schedule_mode': scheduleMode,
          if (openTime != null) 'open_time': openTime,
          if (closeTime != null) 'close_time': closeTime,
          if (perDaySchedule != null) 'per_day_schedule': perDaySchedule,
        },
        if (timezone != null && timezone.isNotEmpty) 'timezone': timezone,
      });
      await fetchServices();
      return res;
    } catch (e) {
      debugPrint('Error creating service: $e');
      _error = friendlyErrorMessage(e);
      rethrow;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  // ---------------------------------------------------------------------------
  // API Call: Update Owner Service Configuration (PUT /users/services)
  // ---------------------------------------------------------------------------
  Future<Map<String, dynamic>> updateOwnerServiceConfig({
    required String serviceId,
    required String ownerId,
    String? name,
    String? category,
    double? tenantBasePrice,
    double? tenantPricePerKM,
    String? photoUrl,
    String? address,
    String? workingHours,
    double? coverageRadiusKm,
    double? latitude,
    double? longitude,
    String? scheduleMode,
    String? openTime,
    String? closeTime,
    List<Map<String, dynamic>>? perDaySchedule,
    String? timezone,
  }) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final body = <String, dynamic>{
        'service_id': serviceId,
        'owner_id': ownerId,
      };
      if (name != null) body['name'] = name;
      if (category != null) body['category'] = category;
      if (tenantBasePrice != null) body['tenant_base_price'] = tenantBasePrice;
      if (tenantPricePerKM != null) {
        body['tenant_price_per_km'] = tenantPricePerKM;
      }
      if (photoUrl != null) body['photo_url'] = photoUrl;
      if (address != null) body['address'] = address;
      if (workingHours != null) body['working_hours'] = workingHours;
      if (coverageRadiusKm != null) {
        body['coverage_radius_km'] = coverageRadiusKm;
      }
      if (latitude != null) body['latitude'] = latitude;
      if (longitude != null) body['longitude'] = longitude;
      if (scheduleMode != null) body['schedule_mode'] = scheduleMode;
      if (openTime != null) body['open_time'] = openTime;
      if (closeTime != null) body['close_time'] = closeTime;
      if (perDaySchedule != null) {
        body['per_day_schedule'] = perDaySchedule;
      }
      if (timezone != null) body['timezone'] = timezone;

      final res = await apiClient.put('/users/services', body);
      await fetchServices();
      return Map<String, dynamic>.from(res is Map ? res : {});
    } catch (e) {
      debugPrint('Error updating service configuration: $e');
      _error = friendlyErrorMessage(e);
      rethrow;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  // ---------------------------------------------------------------------------
  // API Call: Update Subscription
  // ---------------------------------------------------------------------------
  Future<Map<String, dynamic>> updateSubscription({
    required String tenantId,
    required String tier,
  }) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final res = await apiClient.post('/users/subscription', {
        'tenant_token': tenantId,
        'tier': tier,
        'requester_token': tenantId,
      });

      if (res is Map) {
        if (res.containsKey('tier')) {
          _subscriptionTier = res['tier'] ?? 'free';
        } else if (res.containsKey('status')) {
          _subscriptionTier = res['status'] ?? 'pending_payment';
        }
      }
      return Map<String, dynamic>.from(res);
    } catch (e) {
      debugPrint('Error updating subscription: $e');
      _error = friendlyErrorMessage(e);
      rethrow;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  Future<void> fetchOwnerJobs(String ownerToken) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final res = await apiClient.get('/users/jobs/owner', queryParams: {
        'owner_token': ownerToken,
      });

      if (res is List) {
        _ownerJobs =
            res.map((j) => Job.fromJson(j as Map<String, dynamic>)).toList();
        _ownerJobsJson = {
          for (final j in res)
            if (j is Map<String, dynamic>) '${j['id'] ?? ''}': j,
        };
      } else {
        _ownerJobs = [];
        _ownerJobsJson = {};
      }
      _ownerJobsError = null;
    } catch (e) {
      debugPrint('Error fetching owner jobs: $e');
      _error = friendlyErrorMessage(e);
      _ownerJobsError = _error;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  Future<Map<String, dynamic>> cancelJob({
    required String jobId,
    required String reason,
    required String ownerToken,
  }) async {
    final trimmedReason = reason.trim();
    if (trimmedReason.isEmpty) {
      const msg = 'cancel_reason_required';
      _error = msg;
      notifyListeners();
      throw ApiClientException(msg, statusCode: 400);
    }

    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final res = await apiClient.post('/users/jobs/cancel', {
        'job_id': jobId,
        'reason': trimmedReason,
        'requester_token': ownerToken,
      });

      final index = _ownerJobs.indexWhere((j) => j.id == jobId);
      if (index != -1) {
        final existing = _ownerJobs[index];
        _ownerJobs[index] = Job(
          id: existing.id,
          ownerId: existing.ownerId,
          employeeId: existing.employeeId,
          userId: existing.userId,
          serviceId: existing.serviceId,
          status: 'cancelled',
          location: existing.location,
          currentLocation: existing.currentLocation,
          paymentMethod: existing.paymentMethod,
          cancellationReason: trimmedReason,
          lockedEscrowAmount: existing.lockedEscrowAmount,
          suggestedPrice: existing.suggestedPrice,
          tripPrice: existing.tripPrice,
          proposedPrice: existing.proposedPrice,
          proposedBy: existing.proposedBy,
          agreedPrice: existing.agreedPrice,
          priceProposalExpiresAt: existing.priceProposalExpiresAt,
          createdAt: existing.createdAt,
          updatedAt: DateTime.now(),
        );
      }
      return Map<String, dynamic>.from(res is Map ? res : {});
    } catch (e) {
      debugPrint('Error cancelling job as owner: $e');
      _error = friendlyErrorMessage(e);
      rethrow;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  /// Responds to an employee's pending cancellation request (ADR-0027):
  /// [decision] is "accept" (job is cancelled via the shared backend path)
  /// or "decline" (job continues with the employee assigned). Refreshes the
  /// owner jobs list so the resolved request state is visible.
  Future<Map<String, dynamic>> respondCancellation({
    required String jobId,
    required String decision,
    required String ownerToken,
  }) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final res = await apiClient.post('/users/jobs/respond-cancellation', {
        'job_id': jobId,
        'decision': decision,
        'requester_token': ownerToken,
      });

      await fetchOwnerJobs(ownerToken);

      if (res is Map<String, dynamic>) return res;
      return {'message': 'cancellation request resolved', 'job_id': jobId};
    } catch (e) {
      debugPrint('Error responding to cancellation request: $e');
      _error = friendlyErrorMessage(e);
      rethrow;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  void clearError() {
    _error = null;
    notifyListeners();
  }

  // ---------------------------------------------------------------------------
  // API Call: Request Payout (POST /users/wallet/payout/request)
  // ---------------------------------------------------------------------------
  Future<PayoutRequest> requestPayout({
    required double amount,
    required String payoutMethod,
    required String accountDetails,
  }) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final res = await apiClient.post('/users/wallet/payout/request', {
        'amount': amount,
        'payout_method': payoutMethod,
        'account_details': accountDetails,
      });

      final payoutReq = PayoutRequest.fromJson(
          Map<String, dynamic>.from(res is Map ? res : {}));
      _payoutRequests.insert(0, payoutReq);
      return payoutReq;
    } catch (e) {
      debugPrint('Error requesting payout: $e');
      _error = friendlyErrorMessage(e);
      rethrow;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  // ---------------------------------------------------------------------------
  // API Call: Fetch Payout Requests (GET /users/wallet/payout/requests)
  // ---------------------------------------------------------------------------
  Future<List<PayoutRequest>> fetchPayoutRequests() async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final res = await apiClient.get('/users/wallet/payout/requests');
      if (res is List) {
        _payoutRequests = res
            .map((item) =>
                PayoutRequest.fromJson(Map<String, dynamic>.from(item as Map)))
            .toList();
      } else {
        _payoutRequests = [];
      }
      _payoutRequestsError = null;
      return _payoutRequests;
    } catch (e) {
      debugPrint('Error fetching payout requests: $e');
      // Audit S6: keep the last-good list on failure — the banner + retry
      // is the sole error signal, never a contradictory wiped empty state
      // with an active withdraw CTA on possibly stale balances.
      _error = friendlyErrorMessage(e);
      _payoutRequestsError = _error;
      return _payoutRequests;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  static DateTime? _expiryOf(Object? raw) {
    final t = raw is String ? DateTime.tryParse(raw) : null;
    // Go's zero time (0001-01-01) means "no expiry".
    return t == null || t.year <= 1 ? null : t;
  }
}
