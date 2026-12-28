import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../../../core/error_messages.dart';
import '../../../core/haptics.dart';
import '../../../l10n/l10n.dart';
import '../../../models/job.dart';
import '../../../ui/optimistic.dart';
import '../../../ui/qd_ui.dart';
import 'job_v2_sections.dart';
import 'order_controller.dart';
import 'order_sections.dart';
import 'rating_page.dart';

/// completed: what was paid, the timeline when the job has a history, the
/// route, and a rate button until the customer rated (then a thank-you
/// line), as in the old screen.
class OrderCompletedView extends StatelessWidget {
  const OrderCompletedView({super.key, required this.job});

  final Job job;

  Future<void> _rate(BuildContext context) async {
    final ctl = context.read<OrderController>();
    final l10n = context.l10n;
    final messenger = ScaffoldMessenger.maybeOf(context);
    final ratedUser = ratedPartyOf(job);
    final rating = await CustomerRatingPage.open(context,
        job: job, courierName: ctl.courierName, initial: ctl.ratingDraft);
    if (rating == null || ratedUser == null) return;
    Haptics.done();
    // The thank-you line shows now; the server hears about it meanwhile.
    await runOptimistic(
      messenger: messenger,
      retryLabel: l10n.retry,
      apply: () => ctl.setRated(rated: true),
      send: () => ctl.sendRating(ratedUser, rating),
      undo: () => ctl
        ..ratingDraft = rating
        ..setRated(rated: false),
      alreadyDone: (e) {
        final text = e.toString().toLowerCase();
        return text.contains('already rated') || text.contains('conflict');
      },
      failed: (e) => l10n.rateFailed(friendlyErrorMessage(e)),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final c = QdColors.of(context);
    final ctl = context.watch<OrderController>();
    final name = ctl.courierName;
    final ratesCourier = (job.employeeId?.trim() ?? '').isNotEmpty;
    final rateLabel = !ratesCourier
        ? l10n.ordRateCompany
        : name == null
            ? l10n.ordRateCourierNoName
            : l10n.ordRateCourier(name);
    return OrderLayout(
      key: const Key('ord_view_completed'),
      footer: ctl.rated
          ? null
          : QdButton(
              key: const Key('ord_rate'),
              label: rateLabel,
              icon: Icons.star_outline,
              fullWidth: true,
              onPressed: () => _rate(context),
            ),
      children: [
        OrderRefRow(job: job),
        OrderDeliveredHeader(job: job, now: ctl.now()),
        if (ctl.rated) ...[
          const SizedBox(height: QdSpace.x3),
          Row(
            key: const Key('ord_rated'),
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Icon(Icons.check_circle, size: 18, color: c.success),
              const SizedBox(width: QdSpace.x2),
              Flexible(
                child: Text(l10n.ordRatedThanks,
                    style: QdText.bodyStrong.copyWith(color: c.success)),
              ),
            ],
          ),
        ],
        if (jobHistoryTimeline(context, job,
                key: const Key('ord_timeline'),
                now: ctl.now(),
                ride: orderIsRide(context, job),
                courierName: name)
            case final timeline?) ...[
          const SizedBox(height: QdSpace.x5),
          timeline,
        ],
        const SizedBox(height: QdSpace.x5),
        OrderRouteCard(job: job, priceMode: OrderPriceMode.paid),
      ],
    );
  }
}
