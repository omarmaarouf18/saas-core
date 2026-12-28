import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../../../models/job.dart';
import '../../../ui/qd_ui.dart';
import 'job_timeline.dart';

/// Which orders already had their delivered moment since the app started.
final Set<String> _celebrated = {};

/// Whether to play the delivered moment for [job]: once per order, and only
/// for one delivered within the last hour, so opening an old order (also
/// after an app restart) stays quiet.
bool takeDeliveredMoment(Job job, DateTime now) {
  final at = jobCompletedAt(job);
  if (at == null || now.difference(at).abs() > const Duration(hours: 1)) {
    return false;
  }
  return _celebrated.add(job.id);
}

@visibleForTesting
void resetDeliveredMoments() => _celebrated.clear();

/// The success disc of a delivered order. When its moment is due (see
/// [takeDeliveredMoment]; never without [now]) it pops in, the
/// check is drawn and a few brand-colored pieces fly out, once. Ends as the
/// plain disc; a tap is never blocked.
class DeliveredMoment extends StatefulWidget {
  const DeliveredMoment({super.key, required this.job, this.now});

  final Job job;
  final DateTime? now;

  @override
  State<DeliveredMoment> createState() => _DeliveredMomentState();
}

class _DeliveredMomentState extends State<DeliveredMoment>
    with SingleTickerProviderStateMixin {
  late final AnimationController _c =
      AnimationController(vsync: this, duration: QdMotion.long, value: 1);
  bool _started = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (_started) return;
    _started = true;
    final now = widget.now;
    if (now != null &&
        takeDeliveredMoment(widget.job, now) &&
        !QdMotion.off(context)) {
      _c.forward(from: 0);
    }
  }

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final c = QdColors.of(context);
    return ExcludeSemantics(
      child: AnimatedBuilder(
        animation: _c,
        builder: (_, child) {
          double part(double a, double b, Curve curve) =>
              curve.transform(((_c.value - a) / (b - a)).clamp(0.0, 1.0));
          return CustomPaint(
            painter: _PiecesPainter(
                t: part(0.2, 1, Curves.easeOut),
                colors: [c.sun, c.gold, c.navy]),
            child: Transform.scale(
              scale: part(0, 0.4, QdMotion.pop),
              child: Container(
                width: 64,
                height: 64,
                decoration:
                    BoxDecoration(color: c.successBg, shape: BoxShape.circle),
                // The check appears from its short stroke to its long one,
                // left to right in both languages.
                child: ClipRect(
                  clipper: _Reveal(part(0.25, 0.65, Curves.easeInOut)),
                  child: child,
                ),
              ),
            ),
          );
        },
        child: Icon(Icons.check, size: 30, color: c.success),
      ),
    );
  }
}

class _Reveal extends CustomClipper<Rect> {
  const _Reveal(this.t);

  final double t;

  @override
  Rect getClip(Size size) => Rect.fromLTWH(0, 0, size.width * t, size.height);

  @override
  bool shouldReclip(_Reveal old) => old.t != t;
}

/// Twelve pieces from behind the disc outwards; nothing at 0 and 1.
class _PiecesPainter extends CustomPainter {
  _PiecesPainter({required this.t, required this.colors});

  final double t;
  final List<Color> colors;

  static const int _count = 12;

  @override
  void paint(Canvas canvas, Size size) {
    if (t <= 0 || t >= 1) return;
    final r = size.shortestSide / 2;
    for (var i = 0; i < _count; i++) {
      final long = i.isEven;
      canvas
        ..save()
        ..translate(size.width / 2, size.height / 2)
        ..rotate(2 * math.pi * i / _count)
        ..translate(0, -r * (0.8 + (long ? 1.0 : 0.7) * t));
      canvas.drawRRect(
        RRect.fromRectAndRadius(
            Rect.fromCenter(
                center: Offset.zero, width: 5, height: long ? 10 : 5),
            const Radius.circular(2.5)),
        Paint()
          ..color = colors[i % colors.length]
              .withValues(alpha: t < 0.5 ? 1 : 2 * (1 - t)),
      );
      canvas.restore();
    }
  }

  @override
  bool shouldRepaint(_PiecesPainter old) => old.t != t || old.colors != colors;
}
