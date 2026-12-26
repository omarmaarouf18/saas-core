import 'package:flutter/material.dart';
import '../core/api_client.dart';
import '../core/error_messages.dart';
import '../models/marketplace_service.dart';
import '../models/job.dart';

class MarketplaceProvider extends ChangeNotifier {
  final ApiClient apiClient;

  List<MarketplaceService> _services = [];
  List<Job> _customerJobs = [];
  bool _isLoading = false;
  String? _error;
  Job? _bookedJob;

  List<MarketplaceService> get services => _services;
  List<Job> get customerJobs => _customerJobs;
  bool get isLoading => _isLoading;
  String? get error => _error;
  Job? get bookedJob => _bookedJob;

  MarketplaceProvider(this.apiClient);

  Future<void> fetchServices({
    bool nearBy = true,
    double lat = 30.0444,
    double lon = 31.2357,
    double radius = 50.0,
    String sortBy = 'price',
  }) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final res = await apiClient.get(
        '/users/services',
        queryParams: {
          'near_by': nearBy.toString(),
          'lat': lat.toString(),
          'lon': lon.toString(),
          'radius': radius.toString(),
          'sort_by': sortBy,
        },
      );

      if (res is Map && res.containsKey('services')) {
        final list = res['services'] as List<dynamic>? ?? [];
        _services = list
            .map((s) => MarketplaceService.fromJson(s as Map<String, dynamic>))
            .toList();
      } else {
        _services = [];
      }
    } catch (e) {
      debugPrint('Error fetching marketplace services: $e');
      _error = friendlyErrorMessage(e);
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  Future<Job?> bookJob({
    required String serviceId,
    required String userId, // JWT token
    required double latitude,
    required double longitude,
    required double destinationLatitude,
    required double destinationLongitude,
    required String paymentMethod,
    // Option C: optional landmark notes typed in the booking flow.
    // Sent only when non-empty (backend omitempty symmetry).
    String? pickupAddressNote,
    String? destinationAddressNote,
  }) =>
      bookJobWithDetails(
        serviceId: serviceId,
        userId: userId,
        latitude: latitude,
        longitude: longitude,
        destinationLatitude: destinationLatitude,
        destinationLongitude: destinationLongitude,
        paymentMethod: paymentMethod,
        pickupAddressNote: pickupAddressNote,
        destinationAddressNote: destinationAddressNote,
      );

  /// [bookJob] plus the job model v2 inputs (ADR-0028, FE-V2-CONSUME):
  /// optional address text, recipient and package details. Each is sent
  /// only when it carries a non-empty value, so a booking without them is
  /// the old request. A separate method keeps [bookJob]'s signature, which
  /// existing test doubles override.
  Future<Job?> bookJobWithDetails({
    required String serviceId,
    required String userId, // JWT token
    required double latitude,
    required double longitude,
    required double destinationLatitude,
    required double destinationLongitude,
    required String paymentMethod,
    String? pickupAddressNote,
    String? destinationAddressNote,
    String? pickupAddress,
    String? pickupBuilding,
    String? pickupFloor,
    String? pickupApartment,
    String? destinationAddress,
    String? destinationBuilding,
    String? destinationFloor,
    String? destinationApartment,
    JobRecipient? recipient,
    JobPackageDetails? packageDetails,
  }) async {
    _isLoading = true;
    _error = null;
    _bookedJob = null;
    notifyListeners();

    try {
      final res = await apiClient.post('/users/jobs/track', {
        'service_id': serviceId,
        'user_token': userId, // Customer JWT token
        'location': {
          'latitude': latitude,
          'longitude': longitude,
          if (pickupAddressNote != null && pickupAddressNote.trim().isNotEmpty)
            'address_note': pickupAddressNote.trim(),
          if (pickupAddress != null && pickupAddress.trim().isNotEmpty)
            'address': pickupAddress.trim(),
          if (pickupBuilding != null && pickupBuilding.trim().isNotEmpty)
            'building': pickupBuilding.trim(),
          if (pickupFloor != null && pickupFloor.trim().isNotEmpty)
            'floor': pickupFloor.trim(),
          if (pickupApartment != null && pickupApartment.trim().isNotEmpty)
            'apartment': pickupApartment.trim(),
        },
        'destination': {
          'latitude': destinationLatitude,
          'longitude': destinationLongitude,
          if (destinationAddressNote != null &&
              destinationAddressNote.trim().isNotEmpty)
            'address_note': destinationAddressNote.trim(),
          if (destinationAddress != null &&
              destinationAddress.trim().isNotEmpty)
            'address': destinationAddress.trim(),
          if (destinationBuilding != null &&
              destinationBuilding.trim().isNotEmpty)
            'building': destinationBuilding.trim(),
          if (destinationFloor != null && destinationFloor.trim().isNotEmpty)
            'floor': destinationFloor.trim(),
          if (destinationApartment != null &&
              destinationApartment.trim().isNotEmpty)
            'apartment': destinationApartment.trim(),
        },
        'payment_method': paymentMethod,
        if (_recipientJson(recipient) case final r?) 'recipient': r,
        if (_packageJson(packageDetails) case final p?) 'package_details': p,
      });

      if (res is Map && res.containsKey('job')) {
        _bookedJob = Job.fromJson(res['job'] as Map<String, dynamic>);
        return _bookedJob;
      }
      return null;
    } catch (e) {
      debugPrint('Error booking job: $e');
      _error = friendlyErrorMessage(e);
      rethrow;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  /// `recipient` body: the non-empty, trimmed fields; null when none.
  static Map<String, String>? _recipientJson(JobRecipient? r) {
    if (r == null) return null;
    final m = <String, String>{
      for (final (k, v) in [
        ('name', r.name),
        ('phone', r.phone),
        ('notes', r.notes)
      ])
        if (v != null && v.trim().isNotEmpty) k: v.trim(),
    };
    return m.isEmpty ? null : m;
  }

  /// `package_details` body: the non-empty, trimmed fields; null when none.
  static Map<String, String>? _packageJson(JobPackageDetails? p) {
    if (p == null) return null;
    final m = <String, String>{
      for (final (k, v) in [('size', p.size), ('notes', p.notes)])
        if (v != null && v.trim().isNotEmpty) k: v.trim(),
    };
    return m.isEmpty ? null : m;
  }

  Future<Job?> fetchJobStatus(String jobId, String userToken) async {
    _error = null;
    try {
      final res = await apiClient.get(
        '/users/jobs/get',
        queryParams: {
          'id': jobId,
          'requester_token': userToken,
        },
      );
      if (res is Map) {
        final job = Job.fromJson(res as Map<String, dynamic>);
        _bookedJob = job;
        _updateListed(job);
        return job;
      }
      return null;
    } catch (e) {
      debugPrint('Error fetching job status: $e');
      _error = friendlyErrorMessage(e);
      return null;
    }
  }

  /// Puts a fresher copy of a job into [customerJobs], so the lists say the
  /// same as the order page. Listeners hear only about visible changes: the
  /// order page asks every few seconds.
  void _updateListed(Job job) {
    final i = _customerJobs.indexWhere((j) => j.id == job.id);
    if (i == -1) return;
    final old = _customerJobs[i];
    _customerJobs = List.of(_customerJobs)..[i] = job;
    if (old.status != job.status ||
        old.subStatus != job.subStatus ||
        old.cancellationRequestStatus != job.cancellationRequestStatus) {
      notifyListeners();
    }
  }

  /// Jobs the customer rated in this session. The API has no "did I rate
  /// this job" read; it answers "already rated" on a second try, which counts
  /// as rated.
  final Set<String> _ratedJobs = {};

  bool isRated(String jobId) => _ratedJobs.contains(jobId);

  void setRated(String jobId, {required bool rated}) {
    final changed = rated ? _ratedJobs.add(jobId) : _ratedJobs.remove(jobId);
    if (changed) notifyListeners();
  }

  /// Forgets the previous account's orders and ratings without telling
  /// listeners: a new signed-in home starts empty. The caller fetches right
  /// after.
  void resetCustomerSession() {
    _customerJobs = [];
    _ratedJobs.clear();
  }

  Future<Map<String, dynamic>> rateJob({
    required String jobId,
    required String ratedByToken,
    required String ratedUserId,
    required int stars,
    required String comment,
  }) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final res = await apiClient.post('/users/jobs/rate', {
        'job_id': jobId,
        'rated_by_token': ratedByToken,
        'rated_user': ratedUserId,
        'stars': stars,
        'comment': comment,
      });
      return Map<String, dynamic>.from(res);
    } catch (e) {
      debugPrint('Error rating job: $e');
      _error = friendlyErrorMessage(e);
      rethrow;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  Future<Map<String, dynamic>> fetchRatings(String userTokenOrId) async {
    try {
      final res = await apiClient.get('/users/ratings', queryParams: {
        'user_token': userTokenOrId,
      });
      return Map<String, dynamic>.from(res);
    } catch (e) {
      debugPrint('Error fetching ratings: $e');
      rethrow;
    }
  }

  Future<Job?> proposePrice({
    required String jobId,
    required double proposedPrice,
    required String userToken,
  }) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final res = await apiClient.proposePrice(
        jobId: jobId,
        proposedPrice: proposedPrice,
        requesterToken: userToken,
      );

      if (res is Map && res.containsKey('job')) {
        _bookedJob = Job.fromJson(res['job'] as Map<String, dynamic>);
        return _bookedJob;
      }
      return null;
    } catch (e) {
      debugPrint('Error proposing price: $e');
      _error = friendlyErrorMessage(e);
      rethrow;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  Future<Job?> respondPrice({
    required String jobId,
    required String decision,
    required String userToken,
  }) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final res = await apiClient.respondPrice(
        jobId: jobId,
        decision: decision,
        requesterToken: userToken,
      );

      if (res is Map && res.containsKey('job')) {
        _bookedJob = Job.fromJson(res['job'] as Map<String, dynamic>);
        return _bookedJob;
      }
      return null;
    } catch (e) {
      debugPrint('Error responding to price proposal: $e');
      _error = friendlyErrorMessage(e);
      rethrow;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  Future<Map<String, dynamic>> cancelJob({
    required String jobId,
    required String reason,
    required String userToken,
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
        'requester_token': userToken,
      });

      if (res is Map) {
        if (_bookedJob != null && _bookedJob!.id == jobId) {
          _bookedJob = Job(
            id: _bookedJob!.id,
            ownerId: _bookedJob!.ownerId,
            employeeId: _bookedJob!.employeeId,
            userId: _bookedJob!.userId,
            serviceId: _bookedJob!.serviceId,
            status: 'cancelled',
            location: _bookedJob!.location,
            currentLocation: _bookedJob!.currentLocation,
            paymentMethod: _bookedJob!.paymentMethod,
            cancellationReason: trimmedReason,
            lockedEscrowAmount: _bookedJob!.lockedEscrowAmount,
            suggestedPrice: _bookedJob!.suggestedPrice,
            tripPrice: _bookedJob!.tripPrice,
            proposedPrice: _bookedJob!.proposedPrice,
            proposedBy: _bookedJob!.proposedBy,
            agreedPrice: _bookedJob!.agreedPrice,
            priceProposalExpiresAt: _bookedJob!.priceProposalExpiresAt,
            createdAt: _bookedJob!.createdAt,
            updatedAt: DateTime.now(),
          );
        }
        return Map<String, dynamic>.from(res);
      }
      return {};
    } catch (e) {
      debugPrint('Error cancelling job: $e');
      _error = friendlyErrorMessage(e);
      rethrow;
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  Future<List<Job>> fetchCustomerJobs([String? userToken]) async {
    _isLoading = true;
    _error = null;
    notifyListeners();

    try {
      final queryParams = <String, String>{};
      if (userToken != null && userToken.isNotEmpty) {
        queryParams['requester_token'] = userToken;
      }
      final res = await apiClient.get(
        '/users/jobs/mine',
        queryParams: queryParams.isNotEmpty ? queryParams : null,
      );

      if (res is List) {
        _customerJobs =
            res.map((j) => Job.fromJson(j as Map<String, dynamic>)).toList();
      } else {
        _customerJobs = [];
      }
      return _customerJobs;
    } catch (e) {
      debugPrint('Error fetching customer jobs: $e');
      // The last good list stays (UX_PATTERNS §19); the error says it is old.
      _error = friendlyErrorMessage(e);
      return [];
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  void clearError() {
    _error = null;
    notifyListeners();
  }
}
