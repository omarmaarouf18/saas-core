import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../../../l10n/l10n.dart';
import '../../../ui/qd_ui.dart';
import 'flight_paint.dart';

/// Lets the home screen under an [ArrivalPage] take part: where its name
/// line is, when the name has landed, and when the moment is over.
class ArrivalScope extends InheritedNotifier<ValueNotifier<bool>> {
  const ArrivalScope._({
    required this.nameKey,
    required ValueNotifier<bool> landed,
    required this.settled,
    required super.child,
  }) : super(notifier: landed);

  /// Put on the name line of the home screen.
  final GlobalKey nameKey;

  /// Completes when the animation is over.
  final Future<void> settled;

  /// False while the pigeon carries the name.
  bool get landed => notifier!.value;

  static ArrivalScope? of(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<ArrivalScope>();

  /// Waits for the animation, if one runs. For what would open over it,
  /// such as a permission dialog.
  static Future<void> wait(BuildContext context) =>
      context.getInheritedWidgetOfExactType<ArrivalScope>()?.settled ??
      Future.value();
}

/// First word of a display name.
String firstName(String name) => name.trim().split(RegExp(r'\s+')).first;

/// From the last signed-out screen into the home screen [child]: the circle
/// says hello, grows into the page, and the pigeon pulls the name to its
/// place at the top of the home screen, then flies off.
///
/// Without a [name] (the app opened with a stored session) the circle only
/// grows. Without [from], or with motion off, [child] shows at once. A tap
/// skips it.
class ArrivalPage extends StatefulWidget {
  const ArrivalPage({super.key, required this.child, this.from, this.name});

  final Widget child;
  final FlightSnapshot? from;
  final String? name;

  @override
  State<ArrivalPage> createState() => _ArrivalPageState();
}

class _ArrivalPageState extends State<ArrivalPage>
    with SingleTickerProviderStateMixin {
  static const double _total = 2.6;
  static const double _openAt = 1.05;

  late final AnimationController _time = AnimationController(
      vsync: this, duration: Duration(milliseconds: (_total * 1000).round()))
    ..addListener(_tick);
  final ValueNotifier<bool> _landed = ValueNotifier(false);
  final Completer<void> _settled = Completer();
  final GlobalKey _name = GlobalKey();
  bool _started = false;
  bool _over = false;
  bool _build = false;

  double get _t => _time.value * _total;
  bool get _greets => widget.name != null;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (_started) return;
    _started = true;
    if (widget.from == null || QdMotion.off(context)) {
      _finish();
      return;
    }
    if (!_greets) _landed.value = true;
    _build = !_greets;
    _time.forward(from: _greets ? 0 : (_openAt - 0.05) / _total);
  }

  @override
  void dispose() {
    if (!_settled.isCompleted) _settled.complete();
    _time.dispose();
    _landed.dispose();
    super.dispose();
  }

  void _tick() {
    if (_over) return;
    // Built behind the circle, just before it opens.
    if (!_build && _t >= 0.85) setState(() => _build = true);
    if (_t >= 2.3) _landed.value = true;
    if (_time.isCompleted || (!_greets && _t >= 2.05)) setState(_finish);
  }

  void _finish() {
    _over = true;
    _build = true;
    _time.stop();
    _landed.value = true;
    if (!_settled.isCompleted) _settled.complete();
  }

  @override
  Widget build(BuildContext context) {
    final c = QdColors.of(context);
    return ArrivalScope._(
      nameKey: _name,
      landed: _landed,
      settled: _settled.future,
      child: Stack(
        children: [
          Positioned.fill(
              child: _build ? widget.child : const SizedBox.shrink()),
          if (!_over)
            Positioned.fill(
              child: GestureDetector(
                behavior: HitTestBehavior.opaque,
                onTap: () => setState(_finish),
                child: Semantics(
                  liveRegion: true,
                  label: _greets
                      ? context.l10n.authWelcomeName(firstName(widget.name!))
                      : null,
                  child: CustomPaint(
                    painter: _ArrivalPainter(
                      time: _time,
                      total: _total,
                      from: widget.from!,
                      greeting: _greets
                          ? context.l10n
                              .authWelcomeName(firstName(widget.name!))
                          : null,
                      name: _greets ? firstName(widget.name!) : '',
                      nameKey: _name,
                      surface: c.surface,
                      nameColor: c.gold,
                      dark: Theme.of(context).brightness == Brightness.dark,
                      direction: Directionality.of(context),
                      homeFont: MediaQuery.textScalerOf(context)
                          .scale(QdText.sheetTitle.fontSize!),
                    ),
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

class _ArrivalPainter extends CustomPainter {
  _ArrivalPainter({
    required this.time,
    required this.total,
    required this.from,
    required this.greeting,
    required this.name,
    required this.nameKey,
    required this.surface,
    required this.nameColor,
    required this.dark,
    required this.direction,
    required this.homeFont,
  }) : super(repaint: time);

  final Animation<double> time;
  final double total;
  final FlightSnapshot from;
  final String? greeting;
  final String name;
  final GlobalKey nameKey;
  final Color surface;
  final Color nameColor;
  final bool dark;
  final TextDirection direction;

  /// Size of the name on the home screen.
  final double homeFont;

  static final Color _ink = QdColors.light.navy;

  TextPainter _text(InlineSpan span, [TextAlign align = TextAlign.center]) =>
      TextPainter(text: span, textDirection: direction, textAlign: align)
        ..layout();

  TextStyle _style(double size, Color color) =>
      QdText.screenTitle.copyWith(fontSize: size, height: 1.2, color: color);

  static double _pull(double w) {
    final x = clamp01((w - 1.35) / 0.95);
    return x < 0.5 ? 4 * x * x * x : 1 - 4 * math.pow(1 - x, 3).toDouble();
  }

  /// The home screen's name line, once it is laid out.
  Rect? _home() {
    final box = nameKey.currentContext?.findRenderObject() as RenderBox?;
    if (box == null || !box.hasSize || !box.attached) return null;
    return box.localToGlobal(Offset.zero) & box.size;
  }

  @override
  void paint(Canvas canvas, Size size) {
    final w = time.value * total;
    final cam = from.cam;
    final at = cam.center;
    final disc = kDisc * cam.scale;
    final far = size.longestSide * 1.25;
    final open = smooth((w - _ArrivalPageState._openAt) / 0.65);
    final radius = mix(disc, far, open * open);
    final page = Color.lerp(Colors.white, surface, open)!;
    final clear = 1 - smooth((w - 1.65) / 0.35);

    if (clear > 0) {
      if (open < 1) {
        canvas.drawRect(
            Offset.zero & size, Paint()..color = QdColors.dark.surface);
        paintLine(
            canvas, cam, LoopLine.upTo(LoopLine.closed), QdColors.dark.sun);
      }
      canvas.drawCircle(
          at, radius, Paint()..color = page.withValues(alpha: clear));
    }

    final hello = greeting;
    if (hello == null) {
      final gone = 1 - smooth((w - 1) / 0.25);
      if (gone > 0) _old(canvas, at, disc, gone);
      _bird(canvas, _leaving(w), at, radius, w);
      return;
    }

    final swap = smooth(w / 0.18);
    if (swap < 1) _old(canvas, at, disc, 1 - swap);

    // The sentence, sized to the circle; the name is a piece of it.
    var font = from.titleSize;
    var line = _text(TextSpan(text: hello, style: _style(font, _ink)));
    if (line.width > disc * 1.7) {
      font *= disc * 1.7 / line.width;
      line = _text(TextSpan(text: hello, style: _style(font, _ink)));
    }
    final origin = at - Offset(line.width / 2, line.height / 2);
    final i = hello.indexOf(name);
    final boxes = i < 0
        ? const <TextBox>[]
        : line.getBoxesForSelection(
            TextSelection(baseOffset: i, extentOffset: i + name.length));
    final start = boxes.isEmpty
        ? Rect.fromCenter(center: at, width: 1, height: line.height)
        : boxes
            .map((b) => b.toRect())
            .reduce((a, b) => a.expandToInclude(b))
            .shift(origin);

    final shown = smooth((w - 0.12) / 0.18);
    final pop = 0.7 + 0.3 * overshoot((w - 0.12) / 0.4);
    final rest = 1 - smooth((w - 1.1) / 0.25);
    if (shown > 0 && rest > 0 && i >= 0) {
      Color ink(double a) => _ink.withValues(alpha: a);
      _scaled(canvas, at, pop, () {
        _text(TextSpan(style: _style(font, ink(shown * rest)), children: [
          TextSpan(text: hello.substring(0, i)),
          TextSpan(text: name, style: TextStyle(color: ink(0))),
          TextSpan(text: hello.substring(i + name.length)),
        ])).paint(canvas, origin);
      });
    }

    final home = _home();
    final e = _pull(w);
    final target = home ??
        // No name line on this home screen: the name leaves with the pigeon.
        Rect.fromCenter(
            center: Offset(size.width + 120, at.dy - 160),
            width: start.width,
            height: start.height);
    final middle = Offset.lerp(start.center, target.center, e)! -
        Offset(0, 28 * math.sin(math.pi * e));
    final nameFont = home == null ? font : mix(font, homeFont, e);
    final color =
        Color.lerp(_ink, nameColor, home == null && !dark ? 0 : open)!;
    final word = _text(TextSpan(
        text: name, style: _style(nameFont, color.withValues(alpha: shown))));
    void drawName() =>
        word.paint(canvas, middle - Offset(word.width / 2, word.height / 2));
    if (w < 2.3) e > 0 ? drawName() : _scaled(canvas, at, pop, drawName);

    // The pigeon: up from the button, takes the name, pulls it, flies off.
    BirdPose fly(double w) {
      final e = _pull(w);
      final m = Offset.lerp(start.center, target.center, e)! -
          Offset(0, 28 * math.sin(math.pi * e));
      final hold = Offset(mix(start.width / 2, word.width / 2, e) + 18, -34);
      if (w < 1.35) {
        final u = smooth((w - 0.2) / 1.12), v = 1 - u;
        final a = from.bird.at, b = start.center + hold;
        final p = a * (v * v * v) +
            Offset(math.min(a.dx - 95, 20), mix(a.dy, b.dy, 0.45)) *
                (3 * v * v * u) +
            Offset(at.dx - disc * 1.7, b.dy - 90) * (3 * v * u * u) +
            b * (u * u * u);
        return BirdPose(p, 0, mix(from.bird.size, 50, smooth((w - 0.3) / 0.6)));
      }
      final go = clamp01((w - 1.95) / 0.6);
      return BirdPose(m + hold + Offset(150 * go * go, -80 * go * go), 0, 50);
    }

    final now = fly(w), next = fly(w + 0.03), last = fly(w - 0.03);
    final v = next.at - last.at;
    final k = smooth((v.distance - 0.3) / 3);
    final heading = math.atan2(v.dy, v.dx) * 180 / math.pi - 90;
    final tow = smooth((w - 1.25) / 0.12) * (1 - smooth((w - 2) / 0.12));
    if (tow > 0) {
      final knot = middle + Offset(word.width / 2 - 4, -word.height * 0.3);
      final mid = Offset.lerp(knot, now.at, 0.5)! - const Offset(6, 8);
      canvas.drawPath(
          Path()
            ..moveTo(knot.dx, knot.dy)
            ..quadraticBezierTo(mid.dx, mid.dy, now.at.dx, now.at.dy),
          Paint()
            ..style = PaintingStyle.stroke
            ..strokeWidth = 2.5
            ..strokeCap = StrokeCap.round
            ..color = QdColors.light.sun.withValues(alpha: tow));
    }
    _bird(canvas, BirdPose(now.at, turn(kRestAngle, heading, k), now.size), at,
        radius, w * k);
  }

  /// The app opened signed in: the pigeon dives on and out.
  BirdPose _leaving(double w) {
    final u = clamp01((w - 1) / 0.7);
    return BirdPose(from.bird.at + LoopLine.dive * (520 * u * u),
        turn(from.bird.angle, kRestAngle, smooth(u * 3)), from.bird.size);
  }

  /// White on the Ink page, Ink on the white one.
  void _bird(Canvas canvas, BirdPose pose, Offset at, double radius, double w) {
    final flap = 1 - 0.17 * (1 - math.cos(w * 30));
    paintPigeon(canvas, pose, flap: flap, edge: false);
    if (dark && radius > kDisc * from.cam.scale * 2) return;
    canvas
      ..save()
      ..clipPath(Path()..addOval(Rect.fromCircle(center: at, radius: radius)));
    paintPigeon(canvas, pose, flap: flap, onDark: false);
    canvas.restore();
  }

  void _old(Canvas canvas, Offset at, double disc, double alpha) {
    var size = from.titleSize;
    TextPainter lay() => TextPainter(
          text: TextSpan(
              text: from.title,
              style: _style(size, _ink.withValues(alpha: alpha))),
          textDirection: direction,
          textAlign: TextAlign.center,
        )..layout(maxWidth: math.max(disc * 1.62, size * 6));
    var t = lay();
    final fit = disc * 1.62 / math.max(t.width, t.height);
    if (fit < 1) {
      size *= fit;
      t = lay();
    }
    t.paint(canvas, at - Offset(t.width / 2, t.height / 2));
  }

  void _scaled(Canvas canvas, Offset at, double s, VoidCallback draw) {
    canvas
      ..save()
      ..translate(at.dx, at.dy)
      ..scale(s)
      ..translate(-at.dx, -at.dy);
    draw();
    canvas.restore();
  }

  @override
  bool shouldRepaint(_ArrivalPainter old) => true;
}
