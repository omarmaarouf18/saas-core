import 'dart:async';
import 'dart:convert';
import 'package:flutter/foundation.dart';
import 'package:web_socket_channel/io.dart';
import 'package:web_socket_channel/web_socket_channel.dart';
import '../core/api_client.dart';
import '../core/constants.dart';
import '../core/error_messages.dart';
import '../models/employee_marker.dart';
import '../models/job.dart';

class MapTrackingProvider extends ChangeNotifier {
  final ApiClient apiClient;

  WebSocketChannel? _webSocketChannel;
  StreamSubscription? _webSocketSubscription;

  final Map<String, EmployeeMarkerData> _employeeMarkers = {};
  JobLocation? _customerJobLocation;
  JobLocation? _customerJobDestination;
  List<JobRoutePoint> _customerJobRoute = const [];
  String? _assignedEmployeeId;

  // Owner-roster name lookup (employeeId -> username), supplied by UI scopes
  // that hold the OwnerProvider employees list. Markers keep a resolved
  // employeeName snapshot; this lookup backfills existing markers and is
  // applied to every marker created afterwards, so names also resolve when
  // the roster fetch completes AFTER markers already rendered (no permanent
  // ID fallback from a creation-vs-fetch race).
  Map<String, String> _employeeNames = const {};

  bool _isLoading = false;
  bool _isConnected = false;
  bool _isConnecting = false;
  String? _error;
  String? _subscriptionError;

  // Reconnection state
  Timer? _reconnectTimer;
  int _reconnectDelaySeconds = 2;
  String? _currentChannel;
  String? _currentToken;

  // A6: guards notifyListeners() after disposal — the screen-level teardown
  // mixin defers disconnect() to the end of the frame, which can land AFTER
  // an ancestor ChangeNotifierProvider has disposed this provider (same-frame
  // unmount, e.g. logout swapping the whole tree).
  bool _isDisposed = false;

  Map<String, EmployeeMarkerData> get employeeMarkers => _employeeMarkers;
  List<EmployeeMarkerData> get markersList => _employeeMarkers.values.toList();
  JobLocation? get customerJobLocation => _customerJobLocation;
  JobLocation? get customerJobDestination => _customerJobDestination;

  /// Road route of the hydrated job, see [Job.routePoints].
  List<JobRoutePoint> get customerJobRoute => _customerJobRoute;
  String? get assignedEmployeeId => _assignedEmployeeId;

  bool get isLoading => _isLoading;
  bool get isConnected => _isConnected;
  bool get isConnecting => _isConnecting;
  String? get error => _error;
  String? get subscriptionError => _subscriptionError;

  MapTrackingProvider(this.apiClient);

  /// Replaces the roster name lookup and re-resolves every stored marker.
  /// No-op (no notify) when the lookup is unchanged, so UI scopes may call
  /// this on every build without scheduling rebuild loops.
  void setEmployeeNameLookup(Map<String, String> lookup) {
    if (mapEquals(_employeeNames, lookup)) return;
    _employeeNames = Map<String, String>.of(lookup);
    for (final entry in _employeeMarkers.entries) {
      final current = entry.value;
      final resolved = _employeeNames[current.employeeId];
      if (current.employeeName != resolved) {
        _employeeMarkers[entry.key] = EmployeeMarkerData(
          employeeId: current.employeeId,
          employeeName: resolved,
          jobId: current.jobId,
          latitude: current.latitude,
          longitude: current.longitude,
          updatedAt: current.updatedAt,
        );
      }
    }
    notifyListeners();
  }

  /// Hydrate initial fleet positions for tenant owner via GET /users/jobs/owner
  /// Stale-while-revalidate: retains existing markers while revalidating (audit E16).
  Future<void> hydrateOwnerFleet(String ownerToken) async {
    _isLoading = true;
    _error = null;
    _subscriptionError = null;
    notifyListeners();

    try {
      final Map<String, EmployeeMarkerData> freshMarkers = {};

      // 1. Fetch available/idle employees reporting fresh locations
      try {
        final availableRes = await apiClient.get(
          '/users/employees/available',
          queryParams: {'owner_token': ownerToken},
        );
        if (availableRes is Map<String, dynamic> &&
            availableRes['employees'] is List) {
          final now = DateTime.now();
          for (final item in availableRes['employees']) {
            if (item is Map<String, dynamic>) {
              final empId = item['employee_id']?.toString();
              final lat = (item['latitude'] as num?)?.toDouble();
              final lon = (item['longitude'] as num?)?.toDouble();
              final updatedAtStr = item['updated_at']?.toString();
              final updatedAt = updatedAtStr != null
                  ? DateTime.tryParse(updatedAtStr) ?? now
                  : now;

              if (empId != null &&
                  empId.isNotEmpty &&
                  lat != null &&
                  lon != null) {
                freshMarkers[empId] = EmployeeMarkerData(
                  employeeId: empId,
                  employeeName: _employeeNames[empId],
                  jobId: null,
                  latitude: lat,
                  longitude: lon,
                  updatedAt: updatedAt,
                );
              }
            }
          }
        }
      } catch (e) {
        debugPrint(
            'Error fetching available employees during fleet hydration: $e');
        if (_employeeMarkers.isEmpty && freshMarkers.isEmpty) {
          _error = friendlyErrorMessage(e);
        }
      }

      // 2. Overlay active/recent jobs from owner jobs list
      final res = await apiClient.get(
        '/users/jobs/owner',
        queryParams: {'owner_token': ownerToken},
      );

      if (res is List) {
        final now = DateTime.now();
        for (final item in res) {
          if (item is Map<String, dynamic>) {
            final job = Job.fromJson(item);
            final empId = job.employeeId;
            if (empId == null || empId.isEmpty) continue;

            // Include employees with active jobs or recent updates (within 15 minutes)
            final isRecent = job.updatedAt == null ||
                now.difference(job.updatedAt!).inMinutes <= 15;
            final isActiveStatus = job.status == 'active';

            if (isActiveStatus || isRecent) {
              final loc = job.currentLocation ?? job.location;
              freshMarkers[empId] = EmployeeMarkerData(
                employeeId: empId,
                employeeName: _employeeNames[empId],
                jobId: job.id,
                latitude: loc.latitude,
                longitude: loc.longitude,
                updatedAt: job.updatedAt ?? now,
              );
            }
          }
        }
      }

      _employeeMarkers
        ..clear()
        ..addAll(freshMarkers);
    } catch (e) {
      debugPrint('Error hydrating owner fleet: $e');
      _error = friendlyErrorMessage(e);
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  /// Hydrate initial position for assigned employee for a customer job via GET /users/jobs/get
  Future<void> hydrateCustomerJob(String jobId, String userToken) async {
    _isLoading = true;
    _error = null;
    _subscriptionError = null;
    _employeeMarkers.clear();
    _customerJobLocation = null;
    _customerJobDestination = null;
    _customerJobRoute = const [];
    _assignedEmployeeId = null;
    notifyListeners();

    try {
      // requester_token (not the legacy user_token alias): the backend resolves
      // the job ID solely from `id` and requires requester_token for party
      // authorization. Sending user_token here previously caused 404s because
      // it was once preferred as the job-ID parameter.
      final res = await apiClient.get(
        '/users/jobs/get',
        queryParams: {'id': jobId, 'requester_token': userToken},
      );

      Map<String, dynamic>? jobMap;
      if (res is Map<String, dynamic>) {
        jobMap = res;
      } else if (res is List && res.isNotEmpty) {
        jobMap = res.first as Map<String, dynamic>;
      }

      if (jobMap != null) {
        final job = Job.fromJson(jobMap);
        _customerJobLocation = job.location;
        _customerJobDestination = job.destination;
        _customerJobRoute = job.routePoints;
        _assignedEmployeeId = job.employeeId;

        if (job.employeeId != null && job.employeeId!.isNotEmpty) {
          final loc = job.currentLocation ?? job.location;
          _employeeMarkers[job.employeeId!] = EmployeeMarkerData(
            employeeId: job.employeeId!,
            employeeName: _employeeNames[job.employeeId!],
            jobId: job.id,
            latitude: loc.latitude,
            longitude: loc.longitude,
            updatedAt: job.updatedAt ?? DateTime.now(),
          );
        }
      }
    } catch (e) {
      debugPrint('Error hydrating customer job: $e');
      _error = friendlyErrorMessage(e);
    } finally {
      _isLoading = false;
      notifyListeners();
    }
  }

  /// Connect to chat-service WebSocket hub and subscribe to channel ("fleet:<owner_id>" or "job:<job_id>")
  void connectAndSubscribe(String channel, String token,
      {WebSocketChannel? customChannel}) {
    _currentChannel = channel;
    _currentToken = token;
    _reconnectTimer?.cancel();

    if (customChannel != null) {
      _webSocketChannel = customChannel;
      _isConnecting = false;
      _isConnected = true;
      _webSocketSubscription?.cancel();
      _webSocketSubscription = _webSocketChannel!.stream.listen(
        (data) => _handleIncomingData(data),
        onError: (err) {
          _isConnected = false;
          _isConnecting = false;
          _error = err.toString();
          notifyListeners();
        },
        onDone: () {
          _isConnected = false;
          _isConnecting = false;
          notifyListeners();
        },
      );
      notifyListeners();
      return;
    }

    _connect();
  }

  void _connect() {
    if (_currentToken == null || _currentChannel == null) return;

    _isConnecting = true;
    _isConnected = false;
    _error = null;
    _subscriptionError = null;
    notifyListeners();

    final baseWs = apiClient.baseUrl
        .replaceFirst('https://', 'wss://')
        .replaceFirst('http://', 'ws://');
    final wsUrl = '$baseWs/chat/ws?token=$_currentToken';

    try {
      _webSocketSubscription?.cancel();
      _webSocketChannel?.sink.close();

      _webSocketChannel = IOWebSocketChannel.connect(
        Uri.parse(wsUrl),
        headers: {
          if (chatWsOrigin.isNotEmpty) 'Origin': chatWsOrigin,
          ...apiClient.appCheckHeaders(),
        },
      );

      // Immediately send subscribe action on connection
      _subscribe(_currentChannel!);

      _webSocketSubscription = _webSocketChannel!.stream.listen(
        (data) {
          _handleIncomingData(data);
        },
        onError: (err) {
          _isConnected = false;
          _isConnecting = false;
          _error = err.toString();
          notifyListeners();
          _scheduleReconnect();
        },
        onDone: () {
          _isConnected = false;
          _isConnecting = false;
          notifyListeners();
          _scheduleReconnect();
        },
      );
    } catch (e) {
      debugPrint('Error establishing map WebSocket: $e');
      _isConnecting = false;
      _isConnected = false;
      _error = friendlyErrorMessage(e);
      notifyListeners();
      _scheduleReconnect();
    }
  }

  void _handleIncomingData(dynamic data) {
    try {
      final Map<String, dynamic> map = jsonDecode(data.toString());
      final type = map['type'];

      if (type == 'subscribed') {
        _isConnected = true;
        _isConnecting = false;
        _reconnectDelaySeconds = 2; // Reset reconnect delay on success
        _subscriptionError = null;
        notifyListeners();
      } else if (type == 'error') {
        final errorVal = map['error'];

        // B2: backend WS error text never reaches the UI. The auth-failure
        // branch keeps its reconnect-cancel behavior with localized copy.
        if (errorVal == 'not authorized for this channel') {
          _subscriptionError = ErrorMessages.forbidden;
          _reconnectTimer?.cancel();
        } else {
          _error = ErrorMessages.connectionError;
        }
        _isConnecting = false;
        notifyListeners();
      } else if (type == 'location_update' ||
          (map['latitude'] != null && map['longitude'] != null)) {
        final empId = map['employee_id']?.toString() ??
            map['sender_id']?.toString() ??
            _assignedEmployeeId;
        final lat = (map['latitude'] as num?)?.toDouble();
        final lon = (map['longitude'] as num?)?.toDouble();

        if (empId != null && empId.isNotEmpty && lat != null && lon != null) {
          final existing = _employeeMarkers[empId];
          final incomingJobId = map['job_id']?.toString();
          final String? resolvedJobId;
          if (incomingJobId != null && incomingJobId.isNotEmpty) {
            resolvedJobId = incomingJobId;
          } else if (map['type'] == 'job_completed' ||
              map['status'] == 'completed') {
            resolvedJobId = null;
          } else {
            // Heartbeat or location update without job context:
            // Preserve existing active-job association so busy couriers are not marked Idle (F-02).
            resolvedJobId = existing?.jobId;
          }

          _employeeMarkers[empId] = EmployeeMarkerData(
            employeeId: empId,
            employeeName: _employeeNames[empId] ?? existing?.employeeName,
            jobId: resolvedJobId,
            latitude: lat,
            longitude: lon,
            updatedAt: DateTime.now(),
          );
          notifyListeners();
        }
      }
    } catch (e) {
      debugPrint("Failed to parse websocket map data: $e");
    }
  }

  void _subscribe(String channel) {
    _webSocketChannel?.sink.add(jsonEncode({
      'action': 'subscribe',
      'channel': channel,
    }));
  }

  void updateMarkerManually(EmployeeMarkerData marker) {
    _employeeMarkers[marker.employeeId] = marker;
    notifyListeners();
  }

  void _scheduleReconnect() {
    _reconnectTimer?.cancel();
    _reconnectTimer = Timer(Duration(seconds: _reconnectDelaySeconds), () {
      if (_reconnectDelaySeconds < 30) {
        _reconnectDelaySeconds *= 2;
      }
      _connect();
    });
  }

  void disconnect() {
    // A6: safe against post-dispose invocation (see _isDisposed note).
    if (_isDisposed) return;
    _teardownConnection();
    notifyListeners();
  }

  @visibleForTesting
  void handleIncomingDataForTest(dynamic data) => _handleIncomingData(data);

  /// Releases the socket, subscription, and reconnect timer without
  /// notifying listeners (used both by [disconnect] and [dispose]).
  void _teardownConnection() {
    _reconnectTimer?.cancel();
    _webSocketSubscription?.cancel();
    _webSocketChannel?.sink.close();
    _webSocketChannel = null;
    _isConnected = false;
    _isConnecting = false;
    _currentChannel = null;
    _currentToken = null;
    _employeeMarkers.clear();
    _customerJobLocation = null;
    _customerJobDestination = null;
    _customerJobRoute = const [];
    _assignedEmployeeId = null;
  }

  @override
  void dispose() {
    _isDisposed = true;
    _teardownConnection();
    super.dispose();
  }
}
