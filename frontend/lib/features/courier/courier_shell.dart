import 'dart:async';

import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../../core/haptics.dart';
import '../../l10n/l10n.dart';
import '../../providers/auth_provider.dart';
import '../../providers/employee_jobs_provider.dart';
import '../../providers/employee_location_provider.dart';
import '../../providers/notifications_provider.dart';
import '../../ui/qd_ui.dart';
import '../account/account_page.dart';
import '../account/notifications/notification_rules.dart';
import '../account/notifications/push_permission_prompt.dart';
import '../account/notifications/push_tap_handler.dart';
import 'blocked_page.dart';
import 'courier_controller.dart';
import 'courier_rules.dart';
import 'courier_widgets.dart';
import 'jobs_page.dart';
import 'task_page.dart';

/// Redesigned courier shell (FE-COURIER): Task / My jobs / Account with a
/// [QdBottomNav], or the blocked screen while the
/// account is suspended or paused. A job offer or alert refreshes the
/// jobs, vibrates, and shows a notice unless the offer itself is on screen.
/// Coming back to the app refreshes the jobs too.
class CourierShell extends StatefulWidget {
  const CourierShell({super.key, this.initialIndex = 0, this.now});

  final int initialIndex;

  /// Clock for countdowns and "today" (tests).
  final DateTime Function()? now;

  @override
  State<CourierShell> createState() => _CourierShellState();
}

class _CourierShellState extends State<CourierShell> {
  late int _index = widget.initialIndex;
  late final Set<int> _visited = {_index};
  late final CourierController _ctl;
  NotificationsProvider? _notifications;
  String? _lastAlertId;
  late final AppLifecycleListener _lifecycle;
  Timer? _buzz;

  @override
  void initState() {
    super.initState();
    _ctl = CourierController(
      jobsProvider: context.read<EmployeeJobsProvider>(),
      location: context.read<EmployeeLocationProvider>(),
      auth: context.read<AuthProvider>(),
      now: widget.now,
    );
    _lifecycle = AppLifecycleListener(onShow: _ctl.refresh);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      _ctl.refresh();
      final n = context.read<NotificationsProvider>();
      // Only alerts that arrive from now on.
      _lastAlertId = _firstAlertId(n);
      n.addListener(_onNotifications);
      _notifications = n;
    });
  }

  @override
  void dispose() {
    _buzz?.cancel();
    _lifecycle.dispose();
    _notifications?.removeListener(_onNotifications);
    _ctl.dispose();
    super.dispose();
  }

  String? _firstAlertId(NotificationsProvider n) {
    final list = n.notifications;
    if (list.isEmpty ||
        !kCourierTaskNotificationTypes.contains(list.first.type)) {
      return null;
    }
    return list.first.id;
  }

  Future<void> _onNotifications() async {
    if (!mounted || _notifications == null) return;
    final id = _firstAlertId(_notifications!);
    if (id == null || id == _lastAlertId) return;
    _lastAlertId = id;
    final isOffer = _notifications!.notifications.first.type == 'job_offer';
    // Not refresh(): one already in flight may predate this offer.
    await _ctl.reload();
    if (!mounted) return;
    // The history loads after the shell opens: its newest offer may be long
    // gone.
    if (isOffer && _ctl.offer == null) return;
    _vibrate();
    // The offer page says it all, and a notice there would cover Accept and
    // Decline while the offer's countdown runs.
    if (_index == 0 && _ctl.offer != null) return;
    showCourierNotice(context, context.l10n.newDispatchAlertMessage,
        key: const Key('job_alert_dispatch_snackbar'));
  }

  /// Three pulses: the phone may be in a pocket or on a holder, and the offer
  /// runs out.
  void _vibrate() {
    _buzz?.cancel();
    Haptics.attention();
    var left = 2;
    _buzz = Timer.periodic(const Duration(milliseconds: 400), (t) {
      Haptics.attention();
      if (--left == 0) t.cancel();
    });
  }

  /// What notification links can show here: the Task tab (offer or
  /// current job) and My jobs.
  late final NotificationShellLinks _links = NotificationShellLinks(
    showTask: () => _select(0),
    showJobs: () => _select(1),
    openJob: _openJob,
  );

  /// A job link: the offer or a current job opens Task, a finished one My
  /// jobs (it has no page of its own); a job that is not in the courier's
  /// list (taken by someone else, expired, not theirs) opens My jobs with
  /// a notice.
  Future<void> _openJob(String jobId) async {
    await _ctl.refresh();
    if (!mounted) return;
    final job = _ctl.jobs.where((j) => j.id == jobId).firstOrNull;
    if (job == null) {
      _select(1);
      showJobNotFoundNotice(context);
      return;
    }
    final onTask =
        _ctl.offer?.id == jobId || _ctl.running.any((j) => j.id == jobId);
    _select(onTask ? 0 : 1);
  }

  void _select(int i) {
    if (i == _index) return;
    setState(() {
      _index = i;
      _visited.add(i);
    });
    // Back on a jobs tab: pick up changes (joins a refresh in flight).
    if (i != 2) _ctl.refresh();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final blocked = isBlocked(context.watch<AuthProvider>().user);
    Widget lazy(int i, Widget Function() build) =>
        _visited.contains(i) ? build() : const SizedBox.shrink();

    return ChangeNotifierProvider<CourierController>.value(
      value: _ctl,
      child: blocked
          ? const CourierBlockedPage()
          : NotificationShellScope(
              links: _links,
              child: PushTapHandler(
                child: PushPermissionPrompt(
                  child: Builder(
                    builder: (context) => Scaffold(
                      key: const Key('courier_shell'),
                      backgroundColor: QdColors.of(context).surface,
                      body: IndexedStack(
                        index: _index,
                        children: [
                          lazy(0, () => const CourierTaskPage()),
                          lazy(1, () => const CourierJobsPage()),
                          lazy(2, () => const AccountPage()),
                        ],
                      ),
                      bottomNavigationBar: QdBottomNav(
                        key: const Key('courier_shell_nav'),
                        currentIndex: _index,
                        onTap: _select,
                        items: [
                          QdNavItem(
                              icon: Icons.inventory_2_outlined,
                              activeIcon: Icons.inventory_2,
                              label: l10n.courNavTask),
                          QdNavItem(
                              icon: Icons.format_list_bulleted,
                              label: l10n.courNavJobs),
                          QdNavItem(
                              icon: Icons.person_outline,
                              activeIcon: Icons.person,
                              label: l10n.courNavAccount),
                        ],
                      ),
                    ),
                  ),
                ),
              ),
            ),
    );
  }
}
