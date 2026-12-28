import 'package:flutter/material.dart';

import '../../../ui/qd_ui.dart';
import 'auth_stage.dart';

/// What went wrong, said by the circle: a white bubble that drops out of it,
/// with its tail up, and one action. [AuthStage] shakes its circle and turns
/// the ring red at the same time.
class AuthError extends StatelessWidget {
  const AuthError(
      {super.key, required this.message, this.actionLabel, this.onAction});

  final String message;
  final String? actionLabel;
  final VoidCallback? onAction;

  static const double _tail = 9;

  @override
  Widget build(BuildContext context) {
    // White in both themes, like the circle and the fields.
    const c = QdColors.light;
    final action = actionLabel;
    final bubble = Semantics(
      container: true,
      liveRegion: true,
      child: CustomPaint(
        painter: _BubblePainter(
            c.surface, AuthStage.maybeOf(context)?.widget.disc.x ?? 0.5),
        child: Padding(
          padding: const EdgeInsetsDirectional.fromSTEB(14, 12 + _tail, 14, 12),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(Icons.error_outline, size: QdSize.icon, color: c.danger),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(message,
                        style: QdText.secondary
                            .copyWith(color: c.textPrimary, height: 1.6)),
                    if (action != null)
                      Semantics(
                        button: true,
                        label: action,
                        excludeSemantics: true,
                        onTap: onAction,
                        child: GestureDetector(
                          behavior: HitTestBehavior.opaque,
                          onTap: onAction,
                          child: ConstrainedBox(
                            constraints: const BoxConstraints(
                                minHeight: QdSize.minTouch),
                            child: Align(
                              alignment: AlignmentDirectional.centerStart,
                              widthFactor: 1,
                              child: Text(action,
                                  style: QdText.secondary.copyWith(
                                    color: c.gold,
                                    fontWeight: FontWeight.w600,
                                    decoration: TextDecoration.underline,
                                    decorationColor: c.gold,
                                  )),
                            ),
                          ),
                        ),
                      ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
    if (QdMotion.off(context)) return bubble;
    return TweenAnimationBuilder<double>(
      tween: Tween(begin: 0, end: 1),
      duration: QdMotion.medium,
      curve: Curves.easeOutBack,
      builder: (context, t, child) => Opacity(
        opacity: (t * 2).clamp(0, 1),
        alwaysIncludeSemantics: true,
        // Nearly full size from the start: a tap works at once.
        child: Transform.scale(
            scale: 0.9 + 0.1 * t, alignment: Alignment.topCenter, child: child),
      ),
      child: bubble,
    );
  }
}

class _BubblePainter extends CustomPainter {
  const _BubblePainter(this.color, this.disc);

  final Color color;

  /// Where the circle is, as a part of the page's width.
  final double disc;

  @override
  void paint(Canvas canvas, Size size) {
    final x = disc * (size.width + 2 * QdSpace.x6) - QdSpace.x6;
    canvas.drawPath(
      Path()
        ..addRRect(RRect.fromLTRBR(0, AuthError._tail, size.width, size.height,
            const Radius.circular(QdRadius.button)))
        ..moveTo(x - 10, AuthError._tail + 1)
        ..lineTo(x, 0)
        ..lineTo(x + 10, AuthError._tail + 1)
        ..close(),
      Paint()..color = color,
    );
  }

  @override
  bool shouldRepaint(_BubblePainter old) =>
      old.color != color || old.disc != disc;
}
