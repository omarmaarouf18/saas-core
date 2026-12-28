import 'package:flutter/material.dart';

import '../motion.dart';
import '../tokens.dart';

/// Three concentric gold discs around an icon (A-Searching "looking for a
/// courier"). Decorative: excluded from semantics, the state title next to it
/// says what is happening. [pulsing] sends waves out from the icon while
/// the search runs.
class QdRings extends StatelessWidget {
  const QdRings(
      {super.key,
      this.icon = Icons.search,
      this.size = 112,
      this.pulsing = false});

  final IconData icon;

  /// Outer diameter; the inner discs keep the mockup proportions
  /// (112 / 76 / 44).
  final double size;
  final bool pulsing;

  @override
  Widget build(BuildContext context) {
    final c = QdColors.of(context);
    Widget disc(double d, Color color, Widget? child) => Container(
          width: d,
          height: d,
          alignment: Alignment.center,
          decoration: BoxDecoration(color: color, shape: BoxShape.circle),
          child: child,
        );
    final core = disc(
      size * 44 / 112,
      c.gold,
      Icon(icon, size: size * 22 / 112, color: c.onGold),
    );
    final rings = disc(
      size,
      c.goldTint,
      disc(
        size * 76 / 112,
        Color.lerp(c.goldTint, c.gold, 0.5)!,
        core,
      ),
    );
    if (!pulsing) return ExcludeSemantics(child: rings);
    return ExcludeSemantics(
      child: RepaintBoundary(
        child: QdBeat(
          beat: const Duration(milliseconds: 2200),
          rest: const Duration(milliseconds: 150),
          // The waves run outside the layout size, over the free space
          // around the rings.
          builder: (_, t, child) => CustomPaint(
              foregroundPainter: _WavesPainter(t: t, color: c.gold),
              child: child),
          child: rings,
        ),
      ),
    );
  }
}

/// Two waves, half a beat apart, from the icon disc outwards. Nothing at
/// the start and the end of a beat.
class _WavesPainter extends CustomPainter {
  _WavesPainter({required this.t, required this.color});

  final double t;
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final d = size.shortestSide;
    for (final start in const [0.0, 0.35]) {
      final p = (t - start) / 0.65;
      if (p <= 0 || p >= 1) continue;
      final eased = Curves.easeOut.transform(p);
      canvas.drawCircle(
        size.center(Offset.zero),
        d * (22 / 112 + 0.5 * eased),
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeWidth = d * 6 / 112 * (1 - p) + 1
          ..color = color.withValues(alpha: 0.6 * (1 - p)),
      );
    }
  }

  @override
  bool shouldRepaint(_WavesPainter old) => old.t != t || old.color != color;
}
