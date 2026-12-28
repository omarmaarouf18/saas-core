import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';

import 'tokens.dart';

/// Motion tokens and primitives (MOTION-1). Every animation in the app
/// takes its duration from here and is off when the phone asks for less
/// motion: the end state is always what the screen shows without it.
abstract final class QdMotion {
  /// Press feedback, icon bumps.
  static const Duration fast = Duration(milliseconds: 120);

  /// State changes in place (tab indicator, timeline dots, fades).
  static const Duration short = Duration(milliseconds: 220);

  /// Entrances and page changes.
  static const Duration medium = Duration(milliseconds: 420);

  /// One-off moments (delivered) and one beat of a waiting pulse.
  static const Duration long = Duration(milliseconds: 950);

  /// Delay between items that enter one after the other.
  static const Duration stagger = Duration(milliseconds: 70);

  static const Curve enter = Curves.easeOutCubic;
  static const Curve pop = Curves.easeOutBack;

  /// Whether the user asked for less motion: Android "remove animations"
  /// ([MediaQueryData.disableAnimations]) or iOS "Reduce Motion".
  static bool off(BuildContext context) =>
      MediaQuery.disableAnimationsOf(context) ||
      View.of(context).platformDispatcher.accessibilityFeatures.reduceMotion;

  /// [d], or zero when motion is [off].
  static Duration of(BuildContext context, Duration d) =>
      off(context) ? Duration.zero : d;
}

/// Shrinks its child a little while it is held. The child's own ink widget
/// reports the press through the callback given to [builder], so a scroll
/// that starts on it cancels the press as usual.
class QdPressScale extends StatefulWidget {
  const QdPressScale({super.key, required this.builder});

  final Widget Function(BuildContext context, ValueChanged<bool> onPressed)
      builder;

  @override
  State<QdPressScale> createState() => _QdPressScaleState();
}

class _QdPressScaleState extends State<QdPressScale> {
  bool _down = false;

  void _set(bool down) {
    if (mounted && down != _down) setState(() => _down = down);
  }

  @override
  Widget build(BuildContext context) => AnimatedScale(
        scale: _down && !QdMotion.off(context) ? 0.97 : 1,
        duration: QdMotion.of(context, QdMotion.fast),
        curve: Curves.easeOut,
        child: widget.builder(context, _set),
      );
}

/// Runs [animation] once from the start when the page first shows; at the
/// end at once when motion is off. For [QdAppear] children.
mixin QdEntrance<T extends StatefulWidget>
    on State<T>, SingleTickerProviderStateMixin<T> {
  late final AnimationController entrance =
      AnimationController(vsync: this, duration: QdMotion.medium * 2);
  bool _entered = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (_entered) return;
    _entered = true;
    QdMotion.off(context) ? entrance.value = 1 : entrance.forward();
  }

  @override
  void dispose() {
    entrance.dispose();
    super.dispose();
  }
}

/// Fades and lifts its child in, [order] places after the first one, as
/// [animation] (a [QdEntrance]) runs. The page owns the animation, so an
/// item that scrolls away and back does not enter again.
class QdAppear extends StatelessWidget {
  const QdAppear({
    super.key,
    required this.animation,
    required this.child,
    this.order = 0,
  });

  final Animation<double> animation;
  final int order;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final total = (QdMotion.medium * 2).inMilliseconds;
    final start =
        math.min(0.5, order * QdMotion.stagger.inMilliseconds / total);
    final t = CurveTween(curve: Interval(start, start + 0.5))
        .chain(CurveTween(curve: QdMotion.enter))
        .animate(animation);
    return FadeTransition(
      opacity: t,
      alwaysIncludeSemantics: true,
      child: AnimatedBuilder(
        animation: t,
        builder: (_, child) => Transform.translate(
            offset: Offset(0, QdSpace.x6 * (1 - t.value)), child: child),
        child: child,
      ),
    );
  }
}

/// Fades its child in when it is first built (loaded content replacing its
/// skeleton).
class QdFadeIn extends StatelessWidget {
  const QdFadeIn({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) => TweenAnimationBuilder<double>(
        tween: Tween(begin: 0, end: 1),
        duration: QdMotion.of(context, QdMotion.short),
        builder: (_, v, child) =>
            Opacity(opacity: v, alwaysIncludeSemantics: true, child: child),
        child: child,
      );
}

/// Repeats one beat of [builder] (0 → 1) with a rest between beats, for as
/// long as it is on screen. The rest draws no frames, and a covered route,
/// a hidden tab or a backgrounded app stops the beats too (the ticker is
/// muted). With motion off the builder stays at 0, the resting look; at 1
/// it must look the same as at 0.
class QdBeat extends StatefulWidget {
  const QdBeat({
    super.key,
    required this.builder,
    this.child,
    this.beat = QdMotion.long,
    this.rest = const Duration(milliseconds: 250),
  });

  final ValueWidgetBuilder<double> builder;
  final Widget? child;
  final Duration beat;
  final Duration rest;

  @override
  State<QdBeat> createState() => _QdBeatState();
}

class _QdBeatState extends State<QdBeat> with SingleTickerProviderStateMixin {
  late final AnimationController _c =
      AnimationController(vsync: this, duration: widget.beat)
        ..addStatusListener(_onStatus);
  Timer? _rest;
  bool _off = true;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final off = QdMotion.off(context);
    if (off == _off) return;
    _off = off;
    _rest?.cancel();
    if (off) {
      _c
        ..stop()
        ..value = 0;
    } else {
      _c.forward(from: 0);
    }
  }

  void _onStatus(AnimationStatus s) {
    if (s != AnimationStatus.completed) return;
    _rest = Timer(widget.rest, () {
      if (mounted && !_off) _c.forward(from: 0);
    });
  }

  @override
  void dispose() {
    _rest?.cancel();
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AnimatedBuilder(
        animation: _c,
        builder: (context, child) => widget.builder(context, _c.value, child),
        child: widget.child,
      );
}

/// A page that grows out of the card that opened it. [from] is the card's
/// rectangle on the screen; without it, or with motion off, this is a plain
/// [MaterialPageRoute]. On iOS only the opening grows: closing keeps the
/// system slide, so the edge swipe back works as everywhere else.
class QdExpandRoute<T> extends MaterialPageRoute<T> {
  QdExpandRoute({required super.builder, this.from});

  final Rect? from;

  /// The rectangle of the widget of [context] on the screen.
  static Rect? rectOf(BuildContext context) {
    final box = context.findRenderObject();
    if (box is! RenderBox || !box.hasSize) return null;
    return box.localToGlobal(Offset.zero) & box.size;
  }

  @override
  Duration get transitionDuration =>
      from == null ? super.transitionDuration : QdMotion.medium;

  // The list below stays still while the card grows over it.
  @override
  bool canTransitionFrom(TransitionRoute<dynamic> previousRoute) =>
      from == null && super.canTransitionFrom(previousRoute);

  @override
  Widget buildTransitions(BuildContext context, Animation<double> animation,
      Animation<double> secondaryAnimation, Widget child) {
    final from = this.from;
    final ios = Theme.of(context).platform == TargetPlatform.iOS;
    final growing = animation.status == AnimationStatus.forward ||
        (!ios && animation.status == AnimationStatus.reverse);
    if (from == null || !growing || QdMotion.off(context)) {
      return super
          .buildTransitions(context, animation, secondaryAnimation, child);
    }
    final c = QdColors.of(context);
    return LayoutBuilder(builder: (context, box) {
      final full = Offset.zero & box.biggest;
      return AnimatedBuilder(
        animation: animation,
        child: child,
        builder: (_, child) {
          final t = Curves.easeInOutCubic.transform(animation.value);
          final radius = BorderRadius.circular(QdRadius.card * (1 - t));
          double fade(double a, double b) =>
              ((animation.value - a) / (b - a)).clamp(0.0, 1.0);
          return Stack(
            children: [
              Positioned.fromRect(
                rect: Rect.lerp(from, full, t)!,
                child: Opacity(
                  opacity: fade(0, 0.2),
                  child: DecoratedBox(
                    position: DecorationPosition.foreground,
                    decoration: BoxDecoration(
                      borderRadius: radius,
                      border:
                          Border.all(color: c.border.withValues(alpha: 1 - t)),
                    ),
                    child: ClipRRect(
                      borderRadius: radius,
                      child: ColoredBox(
                        color: c.surface,
                        child: OverflowBox(
                          alignment: Alignment.topCenter,
                          minWidth: full.width,
                          maxWidth: full.width,
                          minHeight: full.height,
                          maxHeight: full.height,
                          child: Opacity(opacity: fade(0.3, 0.8), child: child),
                        ),
                      ),
                    ),
                  ),
                ),
              ),
            ],
          );
        },
      );
    });
  }
}
