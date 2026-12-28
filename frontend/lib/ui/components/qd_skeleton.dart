import 'package:flutter/material.dart';

import '../../l10n/l10n.dart';
import '../motion.dart';
import '../tokens.dart';
import 'qd_card.dart';

/// Placeholder cards in the shape of the company cards while a list loads,
/// with a light that sweeps over them in the reading direction. Screen
/// readers hear "loading".
class QdCardListSkeleton extends StatelessWidget {
  const QdCardListSkeleton({super.key, this.count = 4});

  final int count;

  @override
  Widget build(BuildContext context) {
    final c = QdColors.of(context);
    final rtl = Directionality.of(context) == TextDirection.rtl;
    return Semantics(
      label: context.l10n.qdLoading,
      liveRegion: true,
      container: true,
      child: ExcludeSemantics(
        child: QdBeat(
          beat: const Duration(milliseconds: 1100),
          builder: (_, t, child) => ShaderMask(
            blendMode: BlendMode.srcATop,
            shaderCallback: (rect) {
              // From fully before the cards to fully after them.
              final x = (rtl ? 1 - t : t) * 4 - 2;
              return LinearGradient(
                begin: Alignment(x - 1, 0),
                end: Alignment(x + 1, 0),
                colors: [
                  c.surface.withValues(alpha: 0),
                  c.surface.withValues(alpha: t == 0 || t == 1 ? 0 : 0.65),
                  c.surface.withValues(alpha: 0),
                ],
              ).createShader(rect);
            },
            child: child,
          ),
          child: ListView.separated(
            physics: const NeverScrollableScrollPhysics(),
            padding: const EdgeInsetsDirectional.fromSTEB(
                QdSpace.gutter, QdSpace.x1, QdSpace.gutter, QdSpace.x5),
            itemCount: count + 1,
            separatorBuilder: (_, __) => const SizedBox(height: QdSpace.x3),
            itemBuilder: (_, i) => i == 0
                ? const _Bar(width: 96, height: 14)
                : const _SkeletonCard(),
          ),
        ),
      ),
    );
  }
}

class _SkeletonCard extends StatelessWidget {
  const _SkeletonCard();

  @override
  Widget build(BuildContext context) {
    final c = QdColors.of(context);
    return QdCard(
      padding: const EdgeInsets.all(14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Container(
                width: 52,
                height: 52,
                decoration: BoxDecoration(
                  color: c.fillMuted,
                  borderRadius: BorderRadius.circular(QdRadius.sm),
                ),
              ),
              const SizedBox(width: QdSpace.x3),
              const Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  _Bar(width: 128, height: 14),
                  SizedBox(height: QdSpace.x2),
                  _Bar(width: 72, height: 12),
                ],
              ),
            ],
          ),
          const SizedBox(height: QdSpace.x3),
          Container(height: 1, color: c.fillMuted),
          const SizedBox(height: QdSpace.x3),
          const _Bar(width: 160, height: 14),
        ],
      ),
    );
  }
}

class _Bar extends StatelessWidget {
  const _Bar({required this.width, required this.height});

  final double width;
  final double height;

  @override
  Widget build(BuildContext context) => Align(
        alignment: AlignmentDirectional.centerStart,
        widthFactor: 1,
        child: Container(
          width: width,
          height: height,
          decoration: BoxDecoration(
            color: QdColors.of(context).border,
            borderRadius: BorderRadius.circular(QdSpace.x1),
          ),
        ),
      );
}
