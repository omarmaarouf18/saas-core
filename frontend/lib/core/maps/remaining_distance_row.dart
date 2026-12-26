import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../../l10n/l10n.dart';
import '../../models/job.dart';
import '../../ui/qd_ui.dart';
import 'app_map_types.dart';
import 'route_progress.dart';

/// "2.4 km left to the drop-off", going down as the courier at [courier]
/// moves. To the drop-off it follows [route] when the server has the road;
/// to the pickup, and without a road, it is the straight line and marked "~".
class RemainingDistanceRow extends StatelessWidget {
  const RemainingDistanceRow({
    super.key,
    required this.job,
    required this.toPickup,
    required this.courier,
    required this.route,
  });

  final Job job;
  final bool toPickup;
  final AppLatLng courier;
  final List<AppLatLng> route;

  @override
  Widget build(BuildContext context) {
    final target = toPickup ? job.location : job.destination;
    if (target == null) return const SizedBox.shrink();
    final onRoad = !toPickup && route.isNotEmpty;
    final km = remainingRouteKm(courier,
        onRoad ? route : [AppLatLng(target.latitude, target.longitude)]);
    // Two decimals under a kilometre, so that a short move shows too.
    final number = NumberFormat(km < 1 ? '0.##' : '#,##0.#', 'en').format(km);
    final label = onRoad ? number : '~$number';
    final l10n = context.l10n;
    final c = QdColors.of(context);
    return Padding(
      padding: const EdgeInsets.only(top: QdSpace.x1),
      child: Text(
        toPickup
            ? l10n.remainingToPickup(label)
            : l10n.remainingToDropoff(label),
        style: QdText.secondary.copyWith(color: c.textSecondary),
      ),
    );
  }
}
