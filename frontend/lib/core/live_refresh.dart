import 'package:flutter/widgets.dart';

import '../models/notification_model.dart';
import '../providers/notifications_provider.dart';

/// Keeps a shell's data fresh without the user pulling or switching tabs:
///
/// - [onJobEvent] runs when a notification whose type is in [types] arrives
///   (live stream or push). Older items (a history page, the next item after
///   a dismissal) do not count.
/// - [onReturn] runs when the app comes back to the screen after being
///   hidden. Pulling the notification shade down or answering a permission
///   dialog is not a return.
///
/// Create it in `initState` and [dispose] it with the state.
class LiveRefresh {
  LiveRefresh({
    required this.notifications,
    required this.types,
    required this.onJobEvent,
    required VoidCallback onReturn,
  }) {
    _last = _newest();
    notifications.addListener(_onNotifications);
    _lifecycle = AppLifecycleListener(onShow: onReturn);
  }

  final NotificationsProvider notifications;
  final Set<String> types;
  final VoidCallback onJobEvent;

  late final AppLifecycleListener _lifecycle;
  NotificationModel? _last;

  NotificationModel? _newest() => notifications.notifications
      .where((n) => types.contains(n.type))
      .firstOrNull;

  void _onNotifications() {
    final newest = _newest();
    if (newest == null) return;
    final last = _last;
    if (last != null &&
        (newest.id == last.id || newest.timestamp.isBefore(last.timestamp))) {
      return;
    }
    _last = newest;
    onJobEvent();
  }

  void dispose() {
    notifications.removeListener(_onNotifications);
    _lifecycle.dispose();
  }
}
