import 'dart:async';
import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:flutter_client_sse/flutter_client_sse.dart';
import 'package:flutter_client_sse/constants/sse_request_type_enum.dart';
import '../core/api_client.dart';
import '../core/error_messages.dart';
import '../core/sse_stream.dart';
import '../models/notification_model.dart';

class NotificationsProvider extends ChangeNotifier {
  final ApiClient apiClient;

  /// Injectable SSE stream source (QA audit A6). Defaults to
  /// [openSseStream], which reconnects by itself; tests inject a fake stream to observe
  /// subscription lifecycle without network access.
  final Stream<SSEModel> Function({
    required SSERequestType method,
    required String url,
    required Map<String, String> header,
  }) _sseStreamSource;

  final List<NotificationModel> _notifications = [];
  bool _isConnected = false;
  String? _error;
  StreamSubscription<SSEModel>? _sseSubscription;

  /// Id of the last event received on the live stream, sent back as
  /// `Last-Event-ID` so the server replays what was missed while the
  /// connection was down (issue #25). Opaque; belongs to one session, so
  /// [unsubscribe] forgets it.
  String? _lastEventId;

  /// The token the current stream was opened with.
  String? _streamToken;

  /// How long to wait before offering a refused token again, see
  /// [_reopenAfterRefusal].
  final Duration _refusedRetryDelay;
  Timer? _refusedRetryTimer;

  bool _isLoadingHistory = false;
  bool _isLoadingMore = false;
  bool _hasMore = false;

  /// A6 follow-up: fetchHistory/loadMore must never call notifyListeners
  /// after dispose (this crashed once in the a6 SSE test run when a widget
  /// tree torn the provider down mid-fetch). Set in dispose() and checked
  /// after every await so the completion path stays silent post-teardown.
  bool _disposed = false;

  /// Counts sign-outs ([unsubscribe]). A request that was sent before one
  /// belongs to the previous account, so its answer is dropped.
  int _session = 0;

  bool _isOver(int session) => _disposed || session != _session;

  /// Broadcast stream of KYC/KYE rejection outcome notifications (ADR-0021).
  /// The app root listens to this to present an immediate in-app dialog with
  /// the rejection reason; the notification also lands in the normal list.
  final StreamController<NotificationModel> _kycRejectionController =
      StreamController<NotificationModel>.broadcast();

  Stream<NotificationModel> get kycRejectionStream =>
      _kycRejectionController.stream;

  /// Dismissed here but still undoable: not listed, not yet deleted on the
  /// server (see [hide]).
  final Set<String> _hidden = {};

  List<NotificationModel> get notifications => _hidden.isEmpty
      ? _notifications
      : [
          for (final n in _notifications)
            if (!_hidden.contains(n.id)) n
        ];
  bool get isConnected => _isConnected;
  bool get isLoadingHistory => _isLoadingHistory;
  bool get isLoadingMore => _isLoadingMore;
  bool get hasMore => _hasMore;

  /// Visible for tests: proves whether an underlying SSE subscription is
  /// currently held.
  bool get hasActiveSubscription => _sseSubscription != null;

  String? get error => _error;

  int get unreadCount => notifications.where((n) => !n.isRead).length;

  NotificationsProvider(
    this.apiClient, {
    Stream<SSEModel> Function({
      required SSERequestType method,
      required String url,
      required Map<String, String> header,
    })? sseStreamSource,
    Duration refusedRetryDelay = const Duration(seconds: 60),
  })  : _sseStreamSource = sseStreamSource ?? openSseStream,
        _refusedRetryDelay = refusedRetryDelay;

  void initSse(String token) {
    // Teardown already happened (post-dispose re-init from a stale
    // post-frame callback): stay inert.
    if (_disposed) return;

    // Cold-start fetch alongside SSE connection
    fetchHistory();

    // Already connected: nothing to do (guards against every MyApp rebuild
    // re-subscribing while healthy).
    if (_isConnected) return;

    try {
      final String sseUrl =
          '${apiClient.baseUrl}/notifications/stream?token=$token';

      // A6: the subscription is now stored and owned by this provider.
      // Previously the `.listen()` result was discarded, making it
      // impossible to cancel the stream; every re-init after a connection
      // error spawned a duplicate SSE HTTP connection that nothing could
      // ever close. Any stale subscription is cancelled BEFORE a new one is
      // created, so at most one underlying connection is ever held.
      _sseSubscription?.cancel();
      _refusedRetryTimer?.cancel();

      _streamToken = token;

      // The stream reconnects by itself and reads this same map again, so the
      // listener keeps the id up to date in it.
      final headers = <String, String>{
        "Accept": "text/event-stream",
        "Cache-Control": "no-cache",
        ...apiClient.appCheckHeaders(),
        if (_lastEventId != null) "Last-Event-ID": _lastEventId!,
      };
      _sseSubscription = _sseStreamSource(
        method: SSERequestType.GET,
        url: sseUrl,
        header: headers,
      ).listen(
        (event) {
          _isConnected = true;
          _error = null;

          final eventId = event.id;
          if (eventId != null && eventId.isNotEmpty) {
            _lastEventId = eventId;
            headers["Last-Event-ID"] = eventId;
          }

          if (event.event == 'notification' && event.data != null) {
            try {
              final Map<String, dynamic> rawData = jsonDecode(event.data!);
              final notif = NotificationModel.fromJson(rawData);

              // Prevent duplicate notification entries
              if (!_notifications.any((n) => n.id == notif.id)) {
                _notifications.insert(0, notif);
                notifyListeners();
              }

              // ADR-0021: surface rejections for the immediate in-app dialog.
              if (notif.type == 'kyc_rejected' &&
                  !_kycRejectionController.isClosed) {
                _kycRejectionController.add(notif);
              }
            } catch (e) {
              debugPrint('Error parsing notification JSON: $e');
            }
          } else if (event.event == 'connected') {
            debugPrint('SSE successfully connected: ${event.data}');
            notifyListeners();
          }
        },
        onError: (e) {
          debugPrint('SSE stream error: $e');
          _isConnected = false;
          if (e is ApiClientException) {
            unawaited(_reopenAfterRefusal(token));
            return;
          }
          _error = friendlyErrorMessage(e);
          notifyListeners();
        },
        onDone: () {
          _isConnected = false;
        },
      );
    } catch (e) {
      debugPrint('SSE connection error: $e');
      _isConnected = false;
      _error = friendlyErrorMessage(e);
      notifyListeners();
    }
  }

  /// The server refused the stream's token. The stream can outlive its token:
  /// the app may already hold a newer one, or the history request below
  /// refreshes it (or signs the user out). A newer token is used at once.
  ///
  /// The same token is offered again after [_refusedRetryDelay]: the server
  /// also answers 403 to a valid token while it cannot check it, for example
  /// during a Redis outage. Signing out stops this.
  Future<void> _reopenAfterRefusal(String refused) async {
    await fetchHistory();
    if (_disposed || _streamToken != refused) return;
    final current = apiClient.currentToken;
    if (current == null || current.isEmpty) return;
    if (current != refused) {
      initSse(current);
      return;
    }
    _refusedRetryTimer?.cancel();
    _refusedRetryTimer = Timer(_refusedRetryDelay, () {
      final token = apiClient.currentToken;
      if (token != null && token.isNotEmpty) initSse(token);
    });
  }

  void unsubscribe() {
    if (_disposed) return; // already torn down; nothing to cancel

    // A6: unconditional teardown. The previous early-return
    // (`if (!_isConnected) return`) skipped cleanup whenever the socket had
    // errored before its first event — exactly the state in which a stale
    // underlying connection most needs releasing. Cancel our own
    // subscription first so no late events can arrive afterwards.
    _sseSubscription?.cancel();
    _sseSubscription = null;
    _refusedRetryTimer?.cancel();
    _isConnected = false;
    _lastEventId = null;
    _streamToken = null;
    // Nothing of this account may show, or be acted on, for the next one.
    _session++;
    _notifications.clear();
    _hidden.clear();
    _hasMore = false;
    _isLoadingHistory = false;
    _isLoadingMore = false;
    _error = null;
    notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    _refusedRetryTimer?.cancel();
    _sseSubscription?.cancel();
    _sseSubscription = null;
    _kycRejectionController.close();
    super.dispose();
  }

  /// True once [dispose] ran; the async completion paths bail before any
  /// notifyListeners that would hit Flutter's disposed-ChangeNotifier
  /// assertion.
  @visibleForTesting
  bool get isDisposed => _disposed;

  Future<void> fetchHistory({bool refresh = false, int limit = 30}) async {
    if (_isLoadingHistory) return;
    final session = _session;
    _isLoadingHistory = true;
    _error = null;
    notifyListeners();

    try {
      final response = await apiClient.get(
        '/notifications/history',
        queryParams: {'limit': limit.toString()},
      );
      if (_isOver(session)) return; // done mid-fetch

      List<dynamic> rawList = [];
      if (response is Map && response['notifications'] is List) {
        rawList = response['notifications'] as List;
        _hasMore = response['has_more'] as bool? ?? (rawList.length == limit);
      } else if (response is List) {
        rawList = response;
        _hasMore = rawList.length == limit;
      }

      final fetched = rawList
          .map((item) =>
              NotificationModel.fromJson(item as Map<String, dynamic>))
          .toList();

      if (refresh) {
        _notifications.clear();
        _notifications.addAll(fetched);
      } else {
        for (final item in fetched) {
          final idx = _notifications.indexWhere((n) => n.id == item.id);
          if (idx == -1) {
            _notifications.add(item);
          } else {
            _notifications[idx].isRead = item.isRead;
          }
        }
      }
      _notifications.sort((a, b) => b.timestamp.compareTo(a.timestamp));
    } catch (e) {
      if (_isOver(session)) return; // mid-fetch: don't even record the error
      debugPrint('Error fetching notification history: $e');
      _error = friendlyErrorMessage(e);
    } finally {
      if (!_isOver(session)) {
        _isLoadingHistory = false;
        notifyListeners();
      }
    }
  }

  Future<void> loadMore({int limit = 30}) async {
    if (_isLoadingMore || !_hasMore || _notifications.isEmpty) return;
    final session = _session;
    _isLoadingMore = true;
    notifyListeners();

    try {
      final oldest = _notifications.last.timestamp.toUtc().toIso8601String();
      final response = await apiClient.get(
        '/notifications/history',
        queryParams: {
          'limit': limit.toString(),
          'before': oldest,
        },
      );
      if (_isOver(session)) return; // done mid-fetch

      List<dynamic> rawList = [];
      if (response is Map && response['notifications'] is List) {
        rawList = response['notifications'] as List;
        _hasMore = response['has_more'] as bool? ?? (rawList.length == limit);
      } else if (response is List) {
        rawList = response;
        _hasMore = rawList.length == limit;
      }

      final fetched = rawList
          .map((item) =>
              NotificationModel.fromJson(item as Map<String, dynamic>))
          .toList();

      for (final item in fetched) {
        if (!_notifications.any((n) => n.id == item.id)) {
          _notifications.add(item);
        }
      }
      _notifications.sort((a, b) => b.timestamp.compareTo(a.timestamp));
    } catch (e) {
      if (_isOver(session)) return; // done mid-fetch
      debugPrint('Error loading more notifications: $e');
      _error = friendlyErrorMessage(e);
    } finally {
      if (!_isOver(session)) {
        _isLoadingMore = false;
        notifyListeners();
      }
    }
  }

  /// A push that arrived while the app is open (PUSH-FCM): into the list
  /// and the unread badge at once. The live stream delivers the same id
  /// when it is connected, so a notification is never listed twice; one
  /// without an id is left to the stream and history.
  void addFromPush(NotificationModel n) {
    if (_disposed || n.id.isEmpty) return;
    if (_notifications.any((e) => e.id == n.id)) return;
    _notifications.insert(0, n);
    notifyListeners();
  }

  Future<void> markAsRead(String id) async {
    final idx = _notifications.indexWhere((n) => n.id == id);
    if (idx == -1) return;
    final session = _session;
    final prevRead = _notifications[idx].isRead;
    _notifications[idx].isRead = true;
    notifyListeners();

    try {
      await apiClient.post('/notifications/$id/read', {});
    } catch (e) {
      if (_isOver(session)) return; // done mid-write
      if (e is ApiClientException && e.statusCode == 404) {
        // Stale or already marked/removed on server; retain optimistic read state
        // and do not surface an intrusive error banner.
        return;
      }
      final rollIdx = _notifications.indexWhere((n) => n.id == id);
      if (rollIdx != -1) {
        _notifications[rollIdx].isRead = prevRead;
      }
      _error = friendlyErrorMessage(e);
      notifyListeners();
    }
  }

  /// Marks everything read. False when the server refused and the marks were
  /// taken back.
  Future<bool> markAllAsRead() async {
    final session = _session;
    final previousStates = {for (final n in _notifications) n.id: n.isRead};
    for (var n in _notifications) {
      n.isRead = true;
    }
    notifyListeners();

    try {
      await apiClient.post('/notifications/read-all', {});
      return true;
    } catch (e) {
      if (_isOver(session)) return true; // done mid-write
      for (final n in _notifications) {
        if (previousStates.containsKey(n.id)) {
          n.isRead = previousStates[n.id]!;
        }
      }
      _error = friendlyErrorMessage(e);
      notifyListeners();
      return false;
    }
  }

  /// Takes a notification off the list without deleting it, so it can come
  /// back with [unhide]. [dismiss] makes it final. A history refresh in
  /// between does not bring it back.
  void hide(String id) {
    if (_hidden.add(id)) notifyListeners();
  }

  void unhide(String id) {
    if (_hidden.remove(id)) notifyListeners();
  }

  bool isHidden(String id) => _hidden.contains(id);

  /// Deletes one. False when the server refused and it is back in the list.
  Future<bool> dismiss(String id) async {
    _hidden.remove(id);
    final idx = _notifications.indexWhere((n) => n.id == id);
    if (idx == -1) return true;
    final session = _session;
    final removed = _notifications.removeAt(idx);
    notifyListeners();

    try {
      await apiClient.delete('/notifications/$id');
      return true;
    } catch (e) {
      if (_isOver(session)) return true; // done mid-write
      if (e is ApiClientException && e.statusCode == 404) {
        // Stale or already removed on server; keep removed locally
        // and do not surface an intrusive error banner.
        return true;
      }
      _notifications.insert(idx.clamp(0, _notifications.length), removed);
      _error = friendlyErrorMessage(e);
      notifyListeners();
      return false;
    }
  }

  /// Deletes everything. False when the server refused and the list is back.
  Future<bool> clearAll() async {
    final session = _session;
    final backup = List<NotificationModel>.from(_notifications);
    _notifications.clear();
    notifyListeners();

    try {
      await apiClient.delete('/notifications');
      return true;
    } catch (e) {
      if (_isOver(session)) return true; // done mid-write
      _notifications.addAll(backup);
      _error = friendlyErrorMessage(e);
      notifyListeners();
      return false;
    }
  }
}
