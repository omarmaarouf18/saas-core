import 'package:flutter/material.dart';

import '../../l10n/l10n.dart';
import '../../ui/components/qd_brand_mark.dart';
import '../../ui/qd_ui.dart';

/// UX-17 launch splash in the redesign: shown while AuthProvider restores
/// the stored session, so the sign-in page never flashes before the
/// session verdict exists. The A-Login brand tile (navy, gold box mark),
/// the wordmark and a spinner, centred on the page colour; no other text.
///
/// The pigeon lands in the tile along its own 55° dive line and the wordmark
/// follows. It runs while the session is restored and never holds the app
/// back. The mark only moves, it is never turned (WADDIFY_BRAND.md).
class LaunchSplash extends StatefulWidget {
  const LaunchSplash({super.key});

  @override
  State<LaunchSplash> createState() => _LaunchSplashState();
}

class _LaunchSplashState extends State<LaunchSplash>
    with SingleTickerProviderStateMixin, QdEntrance {
  @override
  Widget build(BuildContext context) {
    final c = QdColors.of(context);
    final dark = Theme.of(context).brightness == Brightness.dark;
    return Scaffold(
      key: const Key('auth_splash_screen'),
      backgroundColor: c.surface,
      body: Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ExcludeSemantics(
              child: Container(
                width: 72,
                height: 72,
                decoration: BoxDecoration(
                  color: QdColors.light.navy,
                  borderRadius: BorderRadius.circular(QdRadius.card),
                  border: dark ? Border.all(color: c.border) : null,
                ),
                clipBehavior: Clip.antiAlias,
                child: AnimatedBuilder(
                  animation: entrance,
                  builder: (_, mark) {
                    final t = const Interval(0, 0.6, curve: Curves.easeOutBack)
                        .transform(entrance.value);
                    // Up and to the right, against the dive.
                    return Transform.translate(
                      offset: const Offset(0.819, -0.574) * (64 * (1 - t)),
                      child: mark,
                    );
                  },
                  child: const Center(
                    child: QdBrandMark(
                      size: 48,
                      variant: QdBrandMarkVariant.onDark,
                    ),
                  ),
                ),
              ),
            ),
            const SizedBox(height: QdSpace.x4),
            QdAppear(
              animation: entrance,
              order: 4,
              child: Text(
                context.l10n.otpFooterBrand,
                style: QdText.header.copyWith(color: c.textPrimary),
              ),
            ),
            const SizedBox(height: QdSpace.x6),
            SizedBox(
              width: 24,
              height: 24,
              child: CircularProgressIndicator(
                strokeWidth: 2.5,
                color: c.textPrimary,
              ),
            ),
          ],
        ),
      ),
    );
  }
}
