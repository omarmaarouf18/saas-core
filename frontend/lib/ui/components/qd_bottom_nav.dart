import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../../l10n/l10n.dart';
import '../motion.dart';
import '../tokens.dart';

class QdNavItem {
  const QdNavItem({required this.icon, required this.label, this.activeIcon});

  final IconData icon;
  final IconData? activeIcon;
  final String label;
}

/// Bottom navigation: 3–4 items, a 20×3 gold bar under the active one that
/// slides to the item that is picked.
class QdBottomNav extends StatelessWidget {
  const QdBottomNav({
    super.key,
    required this.items,
    required this.currentIndex,
    required this.onTap,
  }) : assert(items.length >= 3 && items.length <= 4,
            'QdBottomNav takes 3 or 4 items');

  final List<QdNavItem> items;
  final int currentIndex;
  final ValueChanged<int> onTap;

  @override
  Widget build(BuildContext context) {
    final c = QdColors.of(context);
    return Semantics(
      container: true,
      explicitChildNodes: true,
      label: context.l10n.qdMainNavigation,
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: c.surface,
          border: Border(top: BorderSide(color: c.border)),
        ),
        child: SafeArea(
          top: false,
          minimum: const EdgeInsets.only(bottom: QdSpace.x3),
          child: Padding(
            padding: const EdgeInsets.fromLTRB(
                QdSpace.x2, 6, QdSpace.x2, QdSpace.x1),
            child: Row(
              children: [
                for (var i = 0; i < items.length; i++)
                  Expanded(child: _item(context, c, i)),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _item(BuildContext context, QdColors c, int i) {
    final item = items[i];
    final active = i == currentIndex;
    final color = active ? c.textPrimary : c.textSecondary;
    return Semantics(
      button: true,
      selected: active,
      label: item.label,
      excludeSemantics: true,
      onTap: () => onTap(i),
      child: InkWell(
        onTap: () => onTap(i),
        borderRadius: BorderRadius.circular(QdRadius.sm),
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 52),
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            mainAxisSize: MainAxisSize.min,
            children: [
              _BumpOnActive(
                active: active,
                child: Icon(
                  active ? (item.activeIcon ?? item.icon) : item.icon,
                  size: QdSize.iconLg,
                  color: color,
                ),
              ),
              const SizedBox(height: QdSpace.x1),
              Text(
                item.label,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: QdText.caption.copyWith(
                  color: color,
                  fontWeight: active ? FontWeight.w600 : FontWeight.w400,
                ),
              ),
              const SizedBox(height: QdSpace.x1),
              // Every item has the bar's place; the one bar is drawn by the
              // first item and slides over by whole items.
              i == 0 ? _bar(context, c) : const SizedBox(height: 3),
            ],
          ),
        ),
      ),
    );
  }

  Widget _bar(BuildContext context, QdColors c) => SizedBox(
        height: 3,
        width: double.infinity,
        child: AnimatedSlide(
          offset: Offset(
              currentIndex *
                  (Directionality.of(context) == TextDirection.rtl ? -1.0 : 1),
              0),
          duration: QdMotion.of(context, QdMotion.short),
          curve: Curves.easeInOutCubic,
          child: Center(
            child: Container(
              width: 20,
              height: 3,
              decoration: BoxDecoration(
                color: c.gold,
                borderRadius: BorderRadius.circular(2),
              ),
            ),
          ),
        ),
      );
}

/// A small hop when the item becomes the active one.
class _BumpOnActive extends StatefulWidget {
  const _BumpOnActive({required this.active, required this.child});

  final bool active;
  final Widget child;

  @override
  State<_BumpOnActive> createState() => _BumpOnActiveState();
}

class _BumpOnActiveState extends State<_BumpOnActive>
    with SingleTickerProviderStateMixin {
  late final AnimationController _c =
      AnimationController(vsync: this, duration: QdMotion.short * 1.4);

  @override
  void didUpdateWidget(_BumpOnActive old) {
    super.didUpdateWidget(old);
    if (widget.active && !old.active && !QdMotion.off(context)) {
      _c.forward(from: 0);
    }
  }

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AnimatedBuilder(
        animation: _c,
        child: widget.child,
        builder: (_, child) {
          final hop = math.sin(math.pi * _c.value);
          return Transform.translate(
            offset: Offset(0, -3 * hop),
            child: Transform.scale(scale: 1 + 0.12 * hop, child: child),
          );
        },
      );
}
