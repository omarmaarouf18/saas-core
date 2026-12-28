import 'dart:math' as math;
import 'dart:ui' as ui;

import 'package:flutter/material.dart';

import '../../../ui/tokens.dart';

/// Shared drawing of the sign-in journey (AUTH-FLIGHT): the loop line, the
/// white circle's place, and the pigeon in flight.
///
/// Everything is measured around the circle's centre, with the ring at
/// radius [kRing] and the circle at [kDisc]; a [StageCam] places and scales
/// it on the screen.
const double kRing = 100;
const double kDisc = 80;

/// Length of the straight dive after the loop, and the pigeon's size on it.
const double kDive = 84;
const double kBird = 76;

/// The pigeon's size on a field, and its resting angle (the brand mark's
/// fixed 55 degrees, WADDIFY_BRAND.md). It turns only in flight.
const double kPerchedBird = 40;
const double kRestAngle = 55;

double clamp01(double v) => v.clamp(0.0, 1.0);
double smooth(double v) {
  final x = clamp01(v);
  return x * x * (3 - 2 * x);
}

double mix(double a, double b, double t) => a + (b - a) * t;

/// Ends a little over 1 and settles back.
double overshoot(double v) {
  final x = clamp01(v) - 1;
  return 1 + 2.1 * x * x * x + 1.1 * x * x;
}

/// From [a] to [b] degrees the short way round.
double turn(double a, double b, double t) =>
    a + (((b - a) % 360 + 540) % 360 - 180) * t;

/// Where the circle is on the screen, and its scale.
@immutable
class StageCam {
  const StageCam(this.center, this.scale);

  final Offset center;
  final double scale;

  static StageCam lerp(StageCam a, StageCam b, double t) =>
      StageCam(Offset.lerp(a.center, b.center, t)!, mix(a.scale, b.scale, t));

  Offset place(Offset p) => center + p * scale;
}

/// Where the pigeon is: its centre, direction in degrees (55 at rest) and
/// size.
@immutable
class BirdPose {
  const BirdPose(this.at, this.angle, this.size);

  final Offset at;
  final double angle;
  final double size;

  static BirdPose lerp(BirdPose a, BirdPose b, double t) => BirdPose(
      Offset.lerp(a.at, b.at, t)!,
      turn(a.angle, b.angle, t),
      mix(a.size, b.size, t));
}

/// The one line of the journey: in from the top right, once around the
/// circle, then out at the mark's 55 degree dive.
abstract final class LoopLine {
  static const double _rest = kRestAngle * math.pi / 180;
  static final Offset _exit =
      Offset(kRing * math.cos(_rest), kRing * math.sin(_rest));

  /// Unit direction of the dive.
  static final Offset dive = Offset(-math.sin(_rest), math.cos(_rest));

  static Path _entry() => Path()
    ..moveTo(150, -330)
    ..cubicTo(128, -210, 100, -100, 100, 0);

  static final Path path = () {
    final ring = Rect.fromCircle(center: Offset.zero, radius: kRing);
    final end = _exit + dive * kDive;
    return _entry()
      ..arcTo(ring, 0, math.pi, false)
      ..arcTo(ring, math.pi, math.pi, false)
      ..arcTo(ring, 0, _rest, false)
      ..lineTo(end.dx, end.dy);
  }();

  static final ui.PathMetric _metric = path.computeMetrics().single;

  static final double length = _metric.length;
  static final double entry = _entry().computeMetrics().single.length;

  /// Length at which the ring closes.
  static final double closed = entry + 2 * math.pi * kRing;

  static Path upTo(double l) => _metric.extractPath(0, l.clamp(0, length));

  /// The pigeon at length [l], in circle space.
  static BirdPose at(double l, {double size = kBird}) {
    final t = _metric.getTangentForOffset(l.clamp(0, length))!;
    return BirdPose(t.position,
        math.atan2(t.vector.dy, t.vector.dx) * 180 / math.pi - 90, size);
  }

  /// The pigeon at the end of the dive, on the screen.
  static BirdPose resting(StageCam cam) =>
      BirdPose(cam.place(_exit + dive * kDive), kRestAngle, kBird * cam.scale);

  static const int _steps = 400;

  /// Time to length: slower while it climbs, and braking at the end.
  static final List<double> _times = () {
    final out = <double>[0];
    var sum = 0.0;
    for (var i = 1; i <= _steps; i++) {
      final u = i / _steps;
      final y = _metric.getTangentForOffset(length * u)!.position.dy;
      sum += 1 /
          (math.sqrt(150 + math.max(0, y * 1.35 + 420)) *
              (1 - 0.78 * smooth((u - 0.9) / 0.1)));
      out.add(sum);
    }
    return out;
  }();

  /// Length flown after the fraction [f] of the flight.
  static double flown(double f) {
    final v = clamp01(f) * _times.last;
    var a = 0, b = _steps;
    while (b - a > 1) {
      final m = (a + b) >> 1;
      _times[m] <= v ? a = m : b = m;
    }
    return length * (a + (v - _times[a]) / (_times[b] - _times[a])) / _steps;
  }

  /// Fraction of the flight at which the ring closes.
  static final double closesAt = () {
    var f = 0.0;
    while (flown(f) < closed) {
      f += 0.002;
    }
    return f;
  }();
}

/// Draws [path] (in circle space) at [cam].
void paintLine(Canvas canvas, StageCam cam, Path path, Color color) {
  canvas
    ..save()
    ..translate(cam.center.dx, cam.center.dy)
    ..scale(cam.scale)
    ..drawPath(
        path,
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeWidth = 4
          ..strokeCap = StrokeCap.round
          ..strokeJoin = StrokeJoin.round
          ..color = color)
    ..restore();
}

/// The pigeon of docs/design/waddify/mark.svg at [pose]. [flap] narrows the
/// wings (1 is the mark itself). [onDark] is the white pigeon.
void paintPigeon(Canvas canvas, BirdPose pose,
    {double flap = 1, bool onDark = true, bool edge = true}) {
  final body = onDark ? Colors.white : QdColors.light.navy;
  final tail = onDark ? QdColors.dark.gold : QdColors.light.gold;
  final tailPath = Path()
    ..moveTo(54, 50)
    ..lineTo(50, 15)
    ..quadraticBezierTo(60, 9, 70, 15)
    ..lineTo(66, 50)
    ..close();
  final wings = (Path()
        ..moveTo(6, 28)
        ..quadraticBezierTo(22, 88, 48, 68)
        ..quadraticBezierTo(60, 60, 72, 68)
        ..quadraticBezierTo(98, 88, 114, 28)
        ..quadraticBezierTo(94, 62, 72, 50)
        ..quadraticBezierTo(60, 44, 48, 50)
        ..quadraticBezierTo(26, 62, 6, 28)
        ..close())
      .transform((Matrix4.translationValues(60, 0, 0)
            ..multiply(Matrix4.diagonal3Values(flap, 1, 1))
            ..multiply(Matrix4.translationValues(-60, 0, 0)))
          .storage);
  final head = Path()
    ..addOval(Rect.fromCircle(center: const Offset(60, 74), radius: 9));
  final beak = Path()
    ..moveTo(55, 81)
    ..lineTo(60, 92)
    ..lineTo(65, 81)
    ..close();
  canvas
    ..save()
    ..translate(pose.at.dx, pose.at.dy)
    ..rotate(pose.angle * math.pi / 180)
    ..scale(pose.size / 120 * 0.92)
    ..translate(-60, -52);
  if (onDark && edge) {
    // An Ink edge: not seen on the page, and it keeps the white pigeon
    // visible while it crosses a white field.
    final ink = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = 13
      ..strokeJoin = StrokeJoin.round
      ..color = QdColors.dark.surface;
    for (final part in [tailPath, wings, head, beak]) {
      canvas.drawPath(part, ink);
    }
  }
  canvas
    ..drawPath(tailPath, Paint()..color = tail)
    ..drawPath(wings, Paint()..color = body)
    ..drawPath(head, Paint()..color = body)
    ..drawPath(beak, Paint()..color = QdColors.light.sun)
    ..restore();
}

/// What one screen of the journey hands to the next, so the circle, its text
/// and the pigeon go on from where they were.
@immutable
class FlightSnapshot {
  const FlightSnapshot({
    required this.cam,
    required this.bird,
    required this.title,
    required this.titleSize,
  });

  final StageCam cam;
  final BirdPose bird;
  final String title;
  final double titleSize;
}

/// Carries a [FlightSnapshot] into the next page.
class FlightFrom extends InheritedWidget {
  const FlightFrom({super.key, required this.snapshot, required super.child});

  final FlightSnapshot? snapshot;

  static FlightSnapshot? of(BuildContext context) =>
      context.getInheritedWidgetOfExactType<FlightFrom>()?.snapshot;

  @override
  bool updateShouldNotify(FlightFrom oldWidget) => false;
}
