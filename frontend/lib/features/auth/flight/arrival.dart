import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:provider/provider.dart';

import '../../../l10n/l10n.dart';
import '../../../providers/auth_provider.dart';
import '../../../ui/qd_ui.dart';
import '../launch_splash.dart';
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

/// The user's name above the title of a home screen. After a sign-in the
/// pigeon brings the first name here ([ArrivalPage]); the line keeps its place
/// until then. Every home screen has one: without it the name has nowhere to
/// land and leaves with the pigeon.
class ArrivalName extends StatelessWidget {
  const ArrivalName({super.key, this.full = false});

  /// The whole name, as for a business, not only the first word.
  final bool full;

  @override
  Widget build(BuildContext context) {
    final name =
        (context.select((AuthProvider? a) => a?.user?.username) ?? '').trim();
    if (name.isEmpty) return const SizedBox.shrink();
    final arrival = ArrivalScope.of(context);
    return Align(
      alignment: AlignmentDirectional.centerStart,
      heightFactor: 1,
      child: Opacity(
        opacity: arrival?.landed ?? true ? 1 : 0,
        alwaysIncludeSemantics: true,
        child: Text(
          full ? name : firstName(name),
          key: arrival?.nameKey,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: QdText.sheetTitle.copyWith(color: QdColors.of(context).gold),
        ),
      ),
    );
  }
}

/// From the last signed-out screen into the home screen [child]: the circle
/// says hello, grows into the page, and the pigeon pulls the name to its
/// place at the top of the home screen ([ArrivalName]), then flies off. With
/// motion off [child] shows at once. A tap skips it.
///
/// [ArrivalPage.launch] is the same for a signed-in user who opens the app:
/// the launch intro comes first ([LaunchSplash]) and the rest is faster.
/// [child] is built from the first frame, so it loads behind the animation.
class ArrivalPage extends StatefulWidget {
  const ArrivalPage(
      {super.key,
      required this.child,
      required FlightSnapshot this.from,
      required this.name});

  const ArrivalPage.launch({super.key, required this.child, required this.name})
      : from = null;

  final Widget child;

  /// Where the circle and the pigeon are; null plays the intro first.
  final FlightSnapshot? from;
  final String name;

  @override
  State<ArrivalPage> createState() => _ArrivalPageState();
}

class _ArrivalPageState extends State<ArrivalPage>
    with SingleTickerProviderStateMixin {
  static const double _total = 2.6;
  static const double _openAt = 1.05;

  /// After the intro: from when the pigeon leaves its place, and this much
  /// faster. The greeting is already in the circle.
  static const double _launchFrom = 0.2;
  static const double _launchPace = 1.25;

  late final bool _launch = widget.from == null;
  late FlightSnapshot? _from = widget.from;
  late final AnimationController _time = AnimationController(
      vsync: this,
      duration: Duration(
          milliseconds: (_total * 1000 / (_launch ? _launchPace : 1)).round()))
    ..addListener(_tick);
  final ValueNotifier<bool> _landed = ValueNotifier(false);
  final Completer<void> _settled = Completer();
  final GlobalKey _name = GlobalKey();
  bool _started = false;
  bool _over = false;
  late bool _build = _launch;
  bool _shown = false;

  /// Where the name goes, fixed when the pull starts: the home screen may
  /// still change under it when its data arrives.
  Rect? _target;
  bool _pulling = false;

  double get _t => _time.value * _total;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (_started) return;
    _started = true;
    if (QdMotion.off(context)) {
      _finish();
    } else if (!_launch) {
      _time.forward();
    }
  }

  @override
  void dispose() {
    if (!_settled.isCompleted) _settled.complete();
    _time.dispose();
    _landed.dispose();
    super.dispose();
  }

  void _introDone(FlightSnapshot from) {
    if (_over) return;
    setState(() => _from = from);
    _time.forward(from: _launchFrom / _total);
  }

  void _tick() {
    if (_over) return;
    // Built (or painted) behind the circle, just before it opens.
    if (!_shown && _t >= 0.85) setState(() => _build = _shown = true);
    if (_t >= 2.3) _landed.value = true;
    if (_time.isCompleted) setState(_finish);
  }

  /// The first name inside the home screen's name line, once it is laid out.
  Rect? _slot() {
    final box = _name.currentContext?.findRenderObject();
    if (box is! RenderParagraph || !box.attached || !box.hasSize) return null;
    final boxes = box.getBoxesForSelection(TextSelection(
        baseOffset: 0, extentOffset: firstName(widget.name).length));
    if (boxes.isEmpty) return null;
    return boxes
        .map((b) => b.toRect())
        .reduce((a, b) => a.expandToInclude(b))
        .shift(box.localToGlobal(Offset.zero));
  }

  (Rect?, bool) _home() {
    final slot = _slot();
    if (!_pulling) {
      _target = slot;
      _pulling = _t >= _ArrivalPainter.pullAt;
    }
    return (_target, slot != null);
  }

  void _finish() {
    _over = true;
    _build = _shown = true;
    _time.stop();
    _landed.value = true;
    if (!_settled.isCompleted) _settled.complete();
  }

  @override
  Widget build(BuildContext context) {
    final c = QdColors.of(context);
    final name = firstName(widget.name);
    final greeting = context.l10n.authWelcomeName(name);
    final from = _from;
    return ArrivalScope._(
      nameKey: _name,
      landed: _landed,
      settled: _settled.future,
      child: Stack(
        children: [
          Positioned.fill(
            // Behind the intro it loads and is laid out, but not painted.
            child: Offstage(
              offstage: !_shown,
              child: _build ? widget.child : const SizedBox.shrink(),
            ),
          ),
          if (!_over && from == null)
            Positioned.fill(
              child: Listener(
                behavior: HitTestBehavior.opaque,
                onPointerUp: (_) => setState(_finish),
                child: LaunchSplash(greeting: greeting, onDone: _introDone),
              ),
            )
          else if (!_over)
            Positioned.fill(
              child: GestureDetector(
                behavior: HitTestBehavior.opaque,
                onTap: () => setState(_finish),
                child: Semantics(
                  liveRegion: true,
                  label: greeting,
                  child: CustomPaint(
                    painter: _ArrivalPainter(
                      time: _time,
                      total: _total,
                      from: from!,
                      greeted: _launch,
                      greeting: greeting,
                      name: name,
                      home: _home,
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
    required this.greeted,
    required this.greeting,
    required this.name,
    required this.home,
    required this.surface,
    required this.nameColor,
    required this.dark,
    required this.direction,
    required this.homeFont,
  }) : super(repaint: time);

  final Animation<double> time;
  final double total;
  final FlightSnapshot from;

  /// The circle already says [greeting].
  final bool greeted;
  final String greeting;
  final String name;

  /// Where the name goes on the home screen, and if its line is there now.
  final (Rect?, bool) Function() home;
  final Color surface;
  final Color nameColor;
  final bool dark;
  final TextDirection direction;

  /// Size of the name on the home screen.
  final double homeFont;

  /// When the pigeon starts to pull the name.
  static const double pullAt = 1.35;

  static final Color _ink = QdColors.light.navy;

  TextPainter _text(InlineSpan span, [TextAlign align = TextAlign.center]) =>
      TextPainter(text: span, textDirection: direction, textAlign: align)
        ..layout();

  TextStyle _style(double size, Color color) =>
      QdText.screenTitle.copyWith(fontSize: size, height: 1.2, color: color);

  static double _pull(double w) {
    final x = clamp01((w - pullAt) / 0.95);
    return x < 0.5 ? 4 * x * x * x : 1 - 4 * math.pow(1 - x, 3).toDouble();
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
    final swap = smooth(w / 0.18);
    if (swap < 1 && !greeted) _old(canvas, at, disc, 1 - swap);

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

    final shown = greeted ? 1.0 : smooth((w - 0.12) / 0.18);
    final pop = greeted ? 1.0 : 0.7 + 0.3 * overshoot((w - 0.12) / 0.4);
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

    final (home, there) = this.home();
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
    // Its line went away (the courier's first job arrived): it fades there.
    final stays = home == null || there ? 1.0 : 1 - smooth((w - 2) / 0.3);
    final color =
        Color.lerp(_ink, nameColor, home == null && !dark ? 0 : open)!;
    final word = _text(TextSpan(
        text: name,
        style: _style(nameFont, color.withValues(alpha: shown * stays))));
    void drawName() =>
        word.paint(canvas, middle - Offset(word.width / 2, word.height / 2));
    if (w < 2.3) e > 0 ? drawName() : _scaled(canvas, at, pop, drawName);

    // The pigeon: up from the button, takes the name, pulls it, flies off.
    BirdPose fly(double w) {
      final e = _pull(w);
      final m = Offset.lerp(start.center, target.center, e)! -
          Offset(0, 28 * math.sin(math.pi * e));
      final hold = Offset(mix(start.width / 2, word.width / 2, e) + 18, -34);
      if (w < pullAt) {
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
