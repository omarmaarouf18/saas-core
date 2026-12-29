import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../l10n/l10n.dart';
import '../../ui/qd_ui.dart';
import 'flight/auth_stage.dart';
import 'flight/flight_paint.dart';

/// The first frames, while AuthProvider reads the stored session (UX-17: no
/// flash of the sign-in page). The plain Ink of the native launch screen, so
/// nothing seems to load; a spinner only when it takes long.
class LaunchWait extends StatefulWidget {
  const LaunchWait({super.key});

  @override
  State<LaunchWait> createState() => _LaunchWaitState();
}

class _LaunchWaitState extends State<LaunchWait> {
  bool _slow = false;
  late final Timer _timer;

  @override
  void initState() {
    super.initState();
    _timer = Timer(
        const Duration(milliseconds: 1200), () => setState(() => _slow = true));
  }

  @override
  void dispose() {
    _timer.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AnnotatedRegion<SystemUiOverlayStyle>(
        value: SystemUiOverlayStyle.light,
        child: Scaffold(
          key: const Key('auth_launch_wait'),
          backgroundColor: QdColors.dark.surface,
          body: Center(
            child: _slow
                ? CircularProgressIndicator(
                    strokeWidth: 2.5, color: QdColors.dark.sun)
                : null,
          ),
        ),
      );
}

/// Launch intro (AUTH-FLIGHT, "fast" picked by the owner).
///
/// The pigeon flies one loop and cuts a white circle out of the Ink page;
/// the name shows in it. [onDone] then opens the sign-in page, which goes on
/// from the same circle. For a signed-in user the circle says [greeting]
/// instead, and the home screen opens out of it ([ArrivalPage]). A tap skips
/// it. With motion off it is the still end picture.
class LaunchSplash extends StatefulWidget {
  const LaunchSplash({super.key, this.greeting, this.onDone});

  /// Shown in the circle in place of the app's name.
  final String? greeting;

  /// Called once, with the place of the circle and the pigeon.
  final ValueChanged<FlightSnapshot>? onDone;

  @override
  State<LaunchSplash> createState() => _LaunchSplashState();
}

class _LaunchSplashState extends State<LaunchSplash>
    with SingleTickerProviderStateMixin {
  /// The loop, then a moment to read the name.
  static const double _loop = 1.3;
  static const double _total = 1.6;
  static final double _cutAt = LoopLine.closesAt * _loop;

  late final AnimationController _time = AnimationController(
      vsync: this, duration: Duration(milliseconds: (_total * 1000).round()))
    ..addListener(_check)
    ..addStatusListener((_) => _check());
  bool _started = false;
  bool _done = false;
  bool _skipped = false;

  double get _t => _time.value * _total;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (_started) return;
    _started = true;
    QdMotion.off(context) ? _time.value = 1 : _time.forward();
  }

  @override
  void dispose() {
    _time.dispose();
    super.dispose();
  }

  void _check() {
    if (!mounted || _done || !(_time.isCompleted || _skipped)) return;
    _done = true;
    _time.stop();
    // Never from inside a build.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) widget.onDone?.call(_snapshot());
    });
    WidgetsBinding.instance.scheduleFrame();
  }

  FlightSnapshot _snapshot() => FlightSnapshot(
        cam: _cam(MediaQuery.sizeOf(context)),
        bird: _bird(_cam(MediaQuery.sizeOf(context))),
        title: widget.greeting ?? context.l10n.otpFooterBrand,
        titleSize: _font(MediaQuery.sizeOf(context)),
      );

  static double _k(Size s) => math.min(s.width / 390, s.height / 760);
  static StageCam _cam(Size s) => StageCam(
      Offset(s.width / 2, s.height * 0.474), 1.35 * _k(s).clamp(0.6, 1.4));
  static double _font(Size s) => 26 * _cam(s).scale;

  BirdPose _bird(StageCam cam) {
    final f = clamp01(_t / _loop);
    final near = 1 - smooth(f / 0.4);
    final pose =
        LoopLine.at(LoopLine.flown(f), size: kBird * (1 + 0.55 * near));
    // Lands with a small bounce along its dive.
    final z = _t - _loop;
    final bounce = z > 0 ? math.exp(-z * 6) * math.sin(z * 22) * 4 : 0.0;
    return BirdPose(cam.place(pose.at + LoopLine.dive * bounce),
        f < 1 ? pose.angle : kRestAngle, pose.size * cam.scale);
  }

  @override
  Widget build(BuildContext context) {
    final brand = context.l10n.otpFooterBrand;
    final greeting = widget.greeting;
    return AnnotatedRegion<SystemUiOverlayStyle>(
      value: SystemUiOverlayStyle.light,
      child: Scaffold(
        key: const Key('auth_splash_screen'),
        backgroundColor: QdColors.dark.surface,
        body: GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTap: () {
            _skipped = true;
            _check();
          },
          child: AnimatedBuilder(
            animation: _time,
            builder: (context, _) {
              final size = MediaQuery.sizeOf(context);
              final cam = _cam(size);
              final cut = _t - _cutAt;
              final side = kDisc * cam.scale * 1.62;
              return Stack(
                children: [
                  Positioned.fill(
                    child: CustomPaint(
                      painter: _IntroPainter(
                          cam: cam, bird: _bird(cam), time: _t, cut: cut),
                    ),
                  ),
                  Positioned(
                    left: cam.center.dx - side / 2,
                    top: cam.center.dy - side / 2,
                    width: side,
                    height: side,
                    child: Opacity(
                      opacity: smooth((cut - 0.12) / 0.12),
                      alwaysIncludeSemantics: true,
                      child: Transform.scale(
                        scale: math.max(0.05, overshoot((cut - 0.12) / 0.35)),
                        child: greeting == null
                            ? DiscTitle(
                                text: brand, size: _font(size), side: side)
                            // One line, laid out as [ArrivalPage] draws it.
                            : OverflowBox(
                                maxWidth: kDisc * cam.scale * 1.7,
                                child: FittedBox(
                                  fit: BoxFit.scaleDown,
                                  child: Text(
                                    greeting,
                                    maxLines: 1,
                                    textScaler: TextScaler.noScaling,
                                    style: QdText.screenTitle.copyWith(
                                        fontSize: _font(size),
                                        height: 1.2,
                                        color: QdColors.light.navy),
                                  ),
                                ),
                              ),
                      ),
                    ),
                  ),
                ],
              );
            },
          ),
        ),
      ),
    );
  }
}

class _IntroPainter extends CustomPainter {
  const _IntroPainter(
      {required this.cam,
      required this.bird,
      required this.time,
      required this.cut});

  final StageCam cam;
  final BirdPose bird;
  final double time;

  /// Seconds since the ring closed.
  final double cut;

  @override
  void paint(Canvas canvas, Size size) {
    final r = kDisc * cam.scale;
    if (cut > 0) {
      final pop = 1 + 0.09 * math.exp(-cut * 8) * math.sin(cut * 20);
      canvas.drawCircle(cam.center, r * pop, Paint()..color = Colors.white);
      // The piece that was cut out falls away.
      final d = cut / 0.6;
      if (d < 1) {
        canvas
          ..save()
          ..translate(cam.center.dx - 250 * cam.scale * d * (0.5 + 0.5 * d),
              cam.center.dy + (-70 * d + 440 * d * d) * cam.scale)
          ..scale(1 - 0.4 * d, (1 - 0.4 * d) * math.cos(d * 4).abs() + 0.02)
          ..drawCircle(Offset.zero, r, Paint()..color = const Color(0xFF24426E))
          ..restore();
      }
    }
    final f = clamp01(time / _LaunchSplashState._loop);
    paintLine(
        canvas,
        cam,
        LoopLine.upTo(LoopLine.flown(f) - bird.size / cam.scale * 0.4),
        QdColors.dark.sun);
    paintPigeon(canvas, bird,
        flap:
            mix(0.8 + 0.2 * math.cos(time * 26), 1, smooth((f - 0.85) / 0.15)));
  }

  @override
  bool shouldRepaint(_IntroPainter old) =>
      old.time != time || old.cam.scale != cam.scale;
}
