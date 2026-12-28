import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';

import '../../../l10n/l10n.dart';
import '../../../ui/qd_ui.dart';
import 'flight_paint.dart';

/// The circle of one signed-out screen: where it is on a 390 dp wide phone,
/// its scale, the size of its text, and where the form starts below it.
@immutable
class AuthDisc {
  const AuthDisc(this.x, this.y, this.scale, this.font, this.form);

  /// Sign in: the circle sits to the right and the pigeon rests on the line
  /// that leaves it, as the launch intro ends.
  static const login = AuthDisc(0.6615, 162, 0.96, 29, 318);
  static const signup = AuthDisc(0.5, 98, 0.7, 23, 204);
  static const code = AuthDisc(0.5, 206, 1.15, 31, 392);
  static const email = AuthDisc(0.5, 200, 1.05, 26, 348);
  static const password = AuthDisc(0.5, 150, 0.88, 25, 282);

  final double x;
  final double y;
  final double scale;
  final double font;
  final double form;
}

/// A place the pigeon can stand on: above the box with [box]'s key, or above
/// part [slot] of [slots] of it (a code digit).
@immutable
class AuthPerch {
  const AuthPerch(this.box,
      {required this.done,
      this.focused = false,
      this.error = false,
      this.slot = 0,
      this.slots = 1});

  final GlobalKey box;
  final bool done;
  final bool focused;

  /// Its text was refused: the pigeon goes here first.
  final bool error;
  final int slot;
  final int slots;
}

/// Page frame of the sign-in journey (AUTH-FLIGHT, picked by the owner):
/// Ink page in both themes, the title in a white circle, and the pigeon as
/// the progress mark. It stands on the field to fill, flies to the next one,
/// and ends on the button, while the ring around the circle fills up.
///
/// Opened through [authRoute] it goes on from the page before: the circle
/// and the pigeon travel to their new places and the form comes out of the
/// circle. With motion off everything is at its place at once.
class AuthStage extends StatefulWidget {
  const AuthStage({
    super.key,
    required this.disc,
    required this.title,
    required this.children,
    this.step = 0,
    this.steps = 1,
    this.perches = const [],
    this.button,
    this.failed = false,
    this.onBack,
    this.actions = const [],
    this.footer,
  });

  final AuthDisc disc;
  final String title;
  final List<Widget> children;

  /// Which part of [steps] this content is; a new step enters like a page.
  final int step;
  final int steps;

  final List<AuthPerch> perches;

  /// The submit button: the last place the pigeon goes.
  final GlobalKey? button;

  /// An [AuthError] is showing. The ring turns red and the circle shakes,
  /// as it also does when a perch has an error.
  final bool failed;

  final VoidCallback? onBack;
  final List<Widget> actions;
  final Widget? footer;

  /// The stage around [context], for a part that brings its own perches.
  static AuthStageState? maybeOf(BuildContext context) =>
      context.findAncestorStateOfType<AuthStageState>();

  static final Expando<AuthStageState> _byRoute = Expando();

  /// Where the circle and the pigeon are now on the page of [context].
  static FlightSnapshot? snapshotOf(BuildContext context) {
    final route = ModalRoute.of(context);
    final stage = route == null ? null : _byRoute[route];
    return stage != null && stage.mounted ? stage._snapshot() : null;
  }

  @override
  State<AuthStage> createState() => AuthStageState();
}

class AuthStageState extends State<AuthStage> with TickerProviderStateMixin {
  static const _enterTime = Duration(milliseconds: 1200);
  static const _flyTime = Duration(milliseconds: 650);
  static const _shakeTime = Duration(milliseconds: 450);

  late final AnimationController _enter =
      AnimationController(vsync: this, duration: _enterTime, value: 1);
  late final AnimationController _fly =
      AnimationController(vsync: this, duration: _flyTime, value: 1);
  late final AnimationController _shake =
      AnimationController(vsync: this, duration: _shakeTime, value: 1);
  bool _bad = false;

  final GlobalKey _canvas = GlobalKey();
  FlightSnapshot? _from;
  bool _started = false;

  // Flight of the pigeon between two places, and of the ring's progress.
  BirdPose? _a;
  BirdPose? _b;
  double _p0 = 0;
  double _p1 = 0;

  // Set by a part of the page (the code form).
  List<AuthPerch>? _partPerches;
  GlobalKey? _partButton;
  bool _partFailed = false;

  /// Replaces the page's perches (the code form's digits).
  void setPerches(List<AuthPerch> perches, GlobalKey button,
      {bool failed = false}) {
    _partFailed = failed;
    _partPerches = perches;
    _partButton = button;
    _place();
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final route = ModalRoute.of(context);
    if (route != null) AuthStage._byRoute[route] = this;
    if (_started) return;
    _started = true;
    _from = FlightFrom.of(context);
    if (_from != null && !QdMotion.off(context)) _enter.forward(from: 0);
  }

  @override
  void didUpdateWidget(AuthStage oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.step == widget.step) return;
    _partPerches = null;
    _partButton = null;
    _partFailed = false;
    _from = FlightSnapshot(
      cam: _camOf(oldWidget.disc, _enter.value),
      bird: _birdNow() ?? LoopLine.resting(_camOf(oldWidget.disc, 1)),
      title: oldWidget.title,
      titleSize: _k * oldWidget.disc.font,
    );
    _b = null;
    if (!QdMotion.off(context)) _enter.forward(from: 0);
  }

  @override
  void dispose() {
    _enter.dispose();
    _fly.dispose();
    _shake.dispose();
    super.dispose();
  }

  // --- Geometry ---------------------------------------------------------

  /// The circle is never smaller than this across; a page that needs more
  /// room than that scrolls.
  static const double _smallest = 96;

  final GlobalKey _column = GlobalKey();

  /// Height of the page's own content, without the drawing above it.
  double? _content;
  AuthDisc? _contentOf;
  double _width = 390;
  double _k = 1;
  double _top = 0;

  void _measure(MediaQueryData media, double width) {
    _width = width;
    // The drawings leave 28 dp for the status bar.
    _top = math.max(0, media.viewPadding.top - 28);
    // As large as the width allows, in the height that the form leaves.
    final wide = (width / 390).clamp(0.82, 1.15);
    final disc = widget.disc;
    final content = identical(_contentOf, disc) ? _content : null;
    if (content == null) {
      _k = wide * (media.size.height / 760).clamp(0.78, 1.0);
      return;
    }
    final left = media.size.height -
        _top -
        media.viewPadding.bottom -
        QdSpace.x5 -
        content;
    final least = math.min(wide, _smallest / (2 * kDisc * disc.scale));
    _k = (left / disc.form).clamp(least, wide);
  }

  /// Measures the content. True when it changed: the page builds again.
  /// Not while something is wrong: a message must not resize the drawing.
  bool _fit() {
    if (_wrong && identical(_contentOf, widget.disc)) return false;
    final column = _column.currentContext?.findRenderObject() as RenderBox?;
    if (column == null || !column.hasSize) return false;
    final content = column.getMinIntrinsicHeight(column.size.width);
    if (identical(_contentOf, widget.disc) &&
        (content - _content!).abs() < 0.5) {
      return false;
    }
    setState(() {
      _content = content;
      _contentOf = widget.disc;
    });
    return true;
  }

  StageCam _own(AuthDisc d) =>
      StageCam(Offset(_width * d.x, _top + d.y * _k), d.scale * _k);

  StageCam _camOf(AuthDisc disc, double enter) {
    final from = _from;
    if (from == null || enter >= 1) return _own(disc);
    return StageCam.lerp(from.cam, _own(disc), smooth(enter / 0.55));
  }

  StageCam get _cam => _camOf(widget.disc, _enter.value);

  List<AuthPerch> get _perches => _partPerches ?? widget.perches;

  double get _progress {
    final all = _perches;
    final own =
        all.isEmpty ? 0.0 : all.where((p) => p.done).length / all.length;
    return (widget.step + own) / widget.steps;
  }

  double get _shownProgress => mix(_p0, _p1, _flyT);
  double get _flyT => Curves.easeInOutQuad.transform(_fly.value);

  /// The place of the pigeon now that the page is laid out; null before.
  BirdPose? _target() {
    final canvas = _canvas.currentContext?.findRenderObject() as RenderBox?;
    if (canvas == null || !canvas.hasSize) return null;
    final all = _perches;
    if (all.isEmpty) return LoopLine.resting(_own(widget.disc));
    final allDone = all.every((p) => p.done);
    if (identical(widget.disc, AuthDisc.login) &&
        !all.any((p) => p.done || p.focused || p.error)) {
      return LoopLine.resting(_own(widget.disc));
    }
    AuthPerch? perch = all.where((p) => p.error).firstOrNull;
    if (perch == null && !allDone) {
      perch = all.where((p) => p.focused).firstOrNull ??
          all.firstWhere((p) => !p.done);
    }
    final key = perch?.box ?? _partButton ?? widget.button;
    final box = key?.currentContext?.findRenderObject() as RenderBox?;
    if (box == null || !box.hasSize || !box.attached) return _b;
    final at = box.localToGlobal(Offset.zero, ancestor: canvas);
    final double x;
    if (perch != null && perch.slots > 1) {
      // Digits run left to right in both languages.
      x = at.dx + box.size.width * (perch.slot + 0.5) / perch.slots;
    } else {
      // The label starts on the reading side; the pigeon takes the other.
      x = Directionality.of(context) == TextDirection.rtl
          ? at.dx + 26
          : at.dx + box.size.width - 26;
    }
    return BirdPose(Offset(x, at.dy - 18), kRestAngle, kPerchedBird);
  }

  /// Sends the pigeon to its place after this frame.
  void _place() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || _fit()) return;
      _react();
      final to = _target();
      if (to == null) return;
      final first = _b == null;
      final moved = first ||
          (to.at - _b!.at).distance > 1 ||
          (to.size - _b!.size).abs() > 1;
      final progress = _progress;
      if (!moved && progress == _p1) return;
      final now = _birdNow();
      setState(() {
        _p0 = first && widget.step == 0 ? progress : _shownProgress;
        _p1 = progress;
        _a = first ? to : now;
        _b = to;
      });
      if (first || _enter.value < 1 || QdMotion.off(context)) {
        _fly.value = 1;
        if (_enter.value < 1) setState(() {});
      } else {
        _fly.forward(from: 0);
      }
    });
  }

  bool get _wrong =>
      widget.failed || _partFailed || _perches.any((p) => p.error);

  /// The circle says no when something new is wrong.
  void _react() {
    final bad = _wrong;
    if (bad == _bad) return;
    setState(() => _bad = bad);
    if (bad && !QdMotion.off(context)) _shake.forward(from: 0);
  }

  BirdPose? _birdNow() {
    final to = _b;
    final e = _enter.value;
    final from = _from;
    if (from != null && e < 1) {
      if (to == null) return from.bird;
      return _curve(from.bird, to, Curves.easeInOutCubic.transform(e));
    }
    final a = _a;
    if (to == null || a == null || _fly.value >= 1) return to;
    return _curve(a, to, _flyT);
  }

  /// The pigeon between two places: a bow to the open side, turning with it.
  BirdPose _curve(BirdPose a, BirdPose b, double t) {
    if (t <= 0) return a;
    if (t >= 1) return b;
    final d = (b.at - a.at).distance;
    if (d < 1) return BirdPose.lerp(a, b, t);
    final Offset c1, c2;
    if (d < 90) {
      c1 = a.at + const Offset(4, -30);
      c2 = b.at + const Offset(14, -34);
    } else {
      final side = (a.at.dx + b.at.dx) / 2 < _width / 2 ? 1.0 : -1.0;
      c1 = a.at + Offset(110 * side, -26);
      c2 = b.at + Offset(130 * side, -84);
    }
    Offset at(double t) {
      final u = 1 - t;
      return a.at * (u * u * u) +
          c1 * (3 * u * u * t) +
          c2 * (3 * u * t * t) +
          b.at * (t * t * t);
    }

    final v = at(math.min(1, t + 0.01)) - at(math.max(0, t - 0.01));
    final heading = math.atan2(v.dy, v.dx) * 180 / math.pi - 90;
    return BirdPose(
      at(t),
      turn(mix(a.angle, b.angle, t), heading,
          math.min(1, math.sin(math.pi * t) * 2.2)),
      mix(a.size, b.size, t),
    );
  }

  FlightSnapshot _snapshot() {
    final canvas = _canvas.currentContext?.findRenderObject() as RenderBox?;
    // Where the page is scrolled to.
    final shift = canvas != null && canvas.hasSize
        ? canvas.localToGlobal(Offset.zero)
        : Offset.zero;
    final cam = _cam;
    final bird = _birdNow() ?? LoopLine.resting(cam);
    return FlightSnapshot(
      cam: StageCam(cam.center + shift, cam.scale),
      bird: BirdPose(bird.at + shift, bird.angle, bird.size),
      title: widget.title,
      titleSize: widget.disc.font * _k,
    );
  }

  // --- Widgets ----------------------------------------------------------

  @override
  Widget build(BuildContext context) => AnnotatedRegion<SystemUiOverlayStyle>(
        value: SystemUiOverlayStyle.light,
        child: Theme(
          data: qdDarkTheme,
          child: Builder(builder: _page),
        ),
      );

  Widget _page(BuildContext context) {
    final c = QdColors.of(context);
    // From above the Scaffold: inside it the bottom bar's height goes away
    // while the keyboard is open, and the drawing would grow.
    final media = MediaQuery.of(context);
    return Scaffold(
      backgroundColor: c.surface,
      body: LayoutBuilder(builder: (context, box) {
        final width = math.min(box.maxWidth, 488.0);
        _measure(media, width);
        _place();
        final bottom = MediaQuery.paddingOf(context).bottom;
        return SingleChildScrollView(
          child: Center(
            child: ConstrainedBox(
              constraints: BoxConstraints(
                  minWidth: width, maxWidth: width, minHeight: box.maxHeight),
              child: Stack(
                key: _canvas,
                clipBehavior: Clip.none,
                children: [
                  _form(bottom, box.maxHeight),
                  Positioned.fill(
                    child: IgnorePointer(
                      child: RepaintBoundary(
                        child: AnimatedBuilder(
                          animation: Listenable.merge([_enter, _fly, _shake]),
                          builder: (context, _) => Transform.translate(
                            offset: Offset(
                                9 *
                                    math.sin(_shake.value * math.pi * 6) *
                                    (1 - _shake.value),
                                0),
                            child: _disc(),
                          ),
                        ),
                      ),
                    ),
                  ),
                  PositionedDirectional(
                    top: _top + 28,
                    start: QdSpace.x3,
                    end: QdSpace.x6,
                    child: _header(c),
                  ),
                ],
              ),
            ),
          ),
        );
      }),
    );
  }

  Widget _header(QdColors c) => Row(
        // The line comes in from the right: the actions stay on the left.
        textDirection: widget.onBack == null ? TextDirection.rtl : null,
        children: [
          if (widget.onBack != null)
            IconButton(
              key: const Key('auth_back'),
              onPressed: widget.onBack,
              tooltip: context.l10n.authBack,
              icon: Icon(Icons.arrow_back, color: c.textPrimary),
            ),
          const Spacer(),
          ...widget.actions,
        ],
      );

  Widget _form(double bottom, double minHeight) => ConstrainedBox(
        constraints: BoxConstraints(minHeight: minHeight),
        child: IntrinsicHeight(
          child: Padding(
            padding: EdgeInsetsDirectional.fromSTEB(QdSpace.x6,
                _top + widget.disc.form * _k, QdSpace.x6, bottom + QdSpace.x5),
            child: Column(
              key: _column,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                for (final (i, child) in widget.children.indexed)
                  _emerge(i, child),
                if (widget.footer != null) ...[
                  const Spacer(),
                  const SizedBox(height: QdSpace.x4),
                  _emerge(widget.children.length, widget.footer!),
                ],
              ],
            ),
          ),
        ),
      );

  Widget _emerge(int i, Widget child) => _OutOfDisc(
        // By key only: a banner that comes in must not rebuild the fields.
        key: child.key == null ? null : ValueKey((widget.step, child.key)),
        animation: _enter,
        start: math.min(0.45, 0.2 + i * 0.022),
        canvas: _canvas,
        center: () => _cam.center,
        child: child,
      );

  Widget _disc() {
    final cam = _cam;
    final e = _enter.value;
    final from = _from;
    final entering = from != null && e < 1;
    final radius = kDisc * cam.scale;
    final bird = _birdNow();
    final login = identical(widget.disc, AuthDisc.login);
    final ring = login
        ? LoopLine.length - kBird * 0.4
        : mix(LoopLine.entry, LoopLine.closed, _shownProgress);
    final trail = <Offset>[];
    if (_fly.isAnimating && _a != null && _b != null) {
      for (var i = 1; i < 9; i++) {
        trail.add(_curve(_a!, _b!, math.max(0, _flyT - i * 0.018)).at);
      }
    }
    return Stack(
      clipBehavior: Clip.none,
      children: [
        Positioned.fill(
          child: CustomPaint(
            painter: _StagePainter(
              cam: cam,
              line: ring,
              track: login ? 0 : LoopLine.closed,
              color: _bad ? QdColors.dark.danger : QdColors.dark.sun,
            ),
          ),
        ),
        if (entering)
          _title(from.title, from.titleSize, cam.center, radius,
              1 - smooth(e / 0.18), 1,
              header: false),
        _title(
          widget.title,
          widget.disc.font * _k,
          cam.center,
          radius,
          entering ? smooth((e - 0.18) / 0.18) : 1,
          entering ? 0.7 + 0.3 * overshoot((e - 0.18) / 0.3) : 1,
          header: true,
        ),
        if (bird != null)
          Positioned.fill(
            child: CustomPaint(
              painter: _BirdPainter(
                pose: bird,
                trail: trail,
                trailAlpha: _fly.isAnimating ? 1 - _fly.value : 0,
                flap: entering || _fly.isAnimating
                    ? 1 - 0.17 * (1 - math.cos((e + _fly.value) * 24))
                    : 1,
              ),
            ),
          ),
      ],
    );
  }

  Widget _title(String text, double size, Offset center, double radius,
      double opacity, double scale,
      {required bool header}) {
    final side = radius * 1.62;
    return Positioned(
      left: center.dx - side / 2,
      top: center.dy - side / 2,
      width: side,
      height: side,
      child: Opacity(
        opacity: opacity,
        alwaysIncludeSemantics: header,
        child: Transform.scale(
          scale: scale,
          child: ExcludeSemantics(
            excluding: !header,
            child: DiscTitle(text: text, size: size, side: side),
          ),
        ),
      ),
    );
  }
}

/// Text inside the white circle, made smaller when it does not fit.
class DiscTitle extends StatelessWidget {
  const DiscTitle(
      {super.key, required this.text, required this.size, required this.side});

  final String text;
  final double size;
  final double side;

  @override
  Widget build(BuildContext context) => Center(
        child: FittedBox(
          fit: BoxFit.scaleDown,
          child: ConstrainedBox(
            constraints: BoxConstraints(
                maxWidth: math.max(
                    side, MediaQuery.textScalerOf(context).scale(size) * 6)),
            child: Semantics(
              header: true,
              child: Text(
                text,
                textAlign: TextAlign.center,
                style: QdText.screenTitle.copyWith(
                    fontSize: size, height: 1.2, color: QdColors.light.navy),
              ),
            ),
          ),
        ),
      );
}

class _StagePainter extends CustomPainter {
  const _StagePainter(
      {required this.cam,
      required this.line,
      required this.track,
      required this.color});

  final StageCam cam;
  final double line;
  final double track;
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    canvas.drawCircle(
        cam.center, kDisc * cam.scale, Paint()..color = Colors.white);
    if (track > 0) {
      paintLine(canvas, cam, LoopLine.upTo(track), QdColors.dark.borderInput);
    }
    paintLine(canvas, cam, LoopLine.upTo(line), color);
  }

  @override
  bool shouldRepaint(_StagePainter old) =>
      old.cam.center != cam.center ||
      old.cam.scale != cam.scale ||
      old.line != line ||
      old.track != track ||
      old.color != color;
}

class _BirdPainter extends CustomPainter {
  const _BirdPainter(
      {required this.pose,
      required this.trail,
      required this.trailAlpha,
      required this.flap});

  final BirdPose pose;
  final List<Offset> trail;
  final double trailAlpha;
  final double flap;

  @override
  void paint(Canvas canvas, Size size) {
    for (final (i, p) in trail.indexed) {
      canvas.drawCircle(
          p + const Offset(10, -7),
          3.1 - i * 0.32,
          Paint()
            ..color = QdColors.dark.sun
                .withValues(alpha: clamp01(trailAlpha * (1 - i / 8))));
    }
    paintPigeon(canvas, pose, flap: flap);
  }

  @override
  bool shouldRepaint(_BirdPainter old) => true;
}

/// Scales its child out of the circle's centre while [animation] runs from
/// [start]. Only paints: the child has its place, size and semantics from
/// the start.
class _OutOfDisc extends SingleChildRenderObjectWidget {
  const _OutOfDisc({
    super.key,
    required this.animation,
    required this.start,
    required this.canvas,
    required this.center,
    super.child,
  });

  final Animation<double> animation;
  final double start;
  final GlobalKey canvas;
  final Offset Function() center;

  @override
  _RenderOutOfDisc createRenderObject(BuildContext context) =>
      _RenderOutOfDisc(animation, start, canvas, center);

  @override
  void updateRenderObject(BuildContext context, _RenderOutOfDisc object) =>
      object
        ..start = start
        ..center = center;
}

class _RenderOutOfDisc extends RenderProxyBox {
  _RenderOutOfDisc(this.animation, this.start, this.canvas, this.center);

  final Animation<double> animation;
  double start;
  final GlobalKey canvas;
  Offset Function() center;
  bool _moving = false;

  @override
  bool get alwaysNeedsCompositing => child != null && _moving;

  @override
  void attach(PipelineOwner owner) {
    super.attach(owner);
    animation.addListener(_tick);
    _moving = animation.value < 1;
  }

  @override
  void detach() {
    animation.removeListener(_tick);
    super.detach();
  }

  void _tick() {
    final moving = animation.value < 1;
    if (moving != _moving) {
      _moving = moving;
      markNeedsCompositingBitsUpdate();
    }
    markNeedsPaint();
  }

  @override
  void paint(PaintingContext context, Offset offset) {
    final t = clamp01((animation.value - start) / 0.4);
    if (!_moving || t >= 1) return super.paint(context, offset);
    if (t <= 0) return;
    final stage = canvas.currentContext?.findRenderObject();
    if (stage is! RenderBox) return super.paint(context, offset);
    final p = center() - localToGlobal(Offset.zero, ancestor: stage);
    final s = math.max(0.05, overshoot(t));
    final m = Matrix4.translationValues(p.dx, p.dy, 0)
      ..multiply(Matrix4.diagonal3Values(s, s, 1))
      ..multiply(Matrix4.translationValues(-p.dx, -p.dy, 0));
    context.pushOpacity(
      offset,
      (smooth(t * 2.5) * 255).round(),
      (context, offset) => context.pushTransform(
          true, offset, m, (context, offset) => super.paint(context, offset)),
    );
  }
}

/// Space above a button or a code box for the pigeon to stand in.
const double kPerchGap = 36;

/// Centred line under the circle, with [emphasis] (an email) below it.
class AuthNote extends StatelessWidget {
  const AuthNote(this.text, {super.key, this.emphasis, this.small = false});

  final String text;
  final String? emphasis;
  final bool small;

  @override
  Widget build(BuildContext context) {
    final c = QdColors.of(context);
    final style = small ? QdText.caption : QdText.body;
    return Column(
      children: [
        Text(text,
            textAlign: TextAlign.center,
            style: style.copyWith(color: c.textSecondary, height: 1.6)),
        if (emphasis != null)
          Text(
            emphasis!,
            textAlign: TextAlign.center,
            textDirection: TextDirection.ltr,
            style: style.copyWith(
                color: c.textPrimary, fontWeight: FontWeight.w600, height: 1.6),
          ),
      ],
    );
  }
}

/// Opens the next signed-out page over this one: the old form fades while
/// the circle and the pigeon go on (see [AuthStage]). iOS keeps its swipe
/// back.
Route<T> authRoute<T>(BuildContext context, WidgetBuilder builder) {
  final from = AuthStage.snapshotOf(context);
  return _AuthRoute<T>(
      builder: (context) =>
          FlightFrom(snapshot: from, child: Builder(builder: builder)));
}

class _AuthRoute<T> extends MaterialPageRoute<T> {
  _AuthRoute({required super.builder});

  @override
  Duration get transitionDuration => QdMotion.short;

  @override
  bool canTransitionFrom(TransitionRoute<dynamic> previousRoute) => false;

  @override
  Widget buildTransitions(BuildContext context, Animation<double> animation,
      Animation<double> secondaryAnimation, Widget child) {
    final ios = Theme.of(context).platform == TargetPlatform.iOS;
    if (ios && animation.status != AnimationStatus.forward) {
      return super
          .buildTransitions(context, animation, secondaryAnimation, child);
    }
    // Done early, before the new circle has moved off the old one.
    return FadeTransition(
        opacity: animation.drive(CurveTween(curve: const Interval(0, 0.5))),
        child: child);
  }
}
