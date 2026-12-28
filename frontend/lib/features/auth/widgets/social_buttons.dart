import 'package:flutter/material.dart';
import 'package:provider/provider.dart';
import 'package:sign_in_with_apple/sign_in_with_apple.dart'
    show AppleLogoPainter;

import '../../../core/error_messages.dart';
import '../../../l10n/l10n.dart';
import '../../../providers/auth_provider.dart';
import '../../../services/social_sign_in.dart';
import '../../../ui/qd_ui.dart';
import '../auth_forms.dart';
import '../auth_nav.dart';
import '../flight/auth_stage.dart';
import '../social_code_page.dart';
import '../social_signup_page.dart';
import 'google_logo_painter.dart';

/// "or" and the Google / Apple buttons under a sign-in or sign-up form
/// (issue #12). Takes no room when the build or the phone offers neither.
///
/// It shows its own failures, because their retry opens the provider again
/// and does not submit the form above.
class SocialButtons extends StatefulWidget {
  const SocialButtons({super.key, this.enabled = true});

  /// False while the page's own request runs.
  final bool enabled;

  @override
  State<SocialButtons> createState() => _SocialButtonsState();
}

class _SocialButtonsState extends State<SocialButtons> {
  SocialProvider? _busy;
  SocialProvider? _failed;
  String? _error;

  @override
  void didUpdateWidget(SocialButtons old) {
    super.didUpdateWidget(old);
    // The form above was submitted: the failure here is history.
    if (old.enabled && !widget.enabled) _error = null;
  }

  Future<void> _start(SocialProvider provider) async {
    if (_busy != null || !widget.enabled) return;
    final auth = context.read<AuthProvider>();
    auth.clearError();
    setState(() {
      _busy = provider;
      _error = null;
    });
    String? error;
    SocialLoginResult? result;
    try {
      final credential = await SocialSignIn.instance.signIn(provider);
      if (credential != null) {
        result = await auth.socialLogin(credential);
        if (result == null && mounted) {
          error = authErrorText(context.l10n, auth) ??
              ErrorMessages.genericFallback;
        }
      }
    } on SocialSignInFailed {
      if (mounted) error = context.l10n.socialFailed(provider.displayName);
    }
    if (!mounted) return;
    setState(() {
      _busy = null;
      _failed = provider;
      _error = error;
    });
    // Shown here; the page shows whatever the provider still holds.
    if (error != null) auth.clearError();
    switch (result) {
      case null:
        return;
      case SocialSignedIn():
        showAccountRestoredNotice(context, auth);
        await AuthNavScope.of(context).goHome(context);
      case SocialSignupNeeded():
        await Navigator.of(context).push<void>(authRoute(context,
            (_) => SocialSignupPage(signup: result as SocialSignupNeeded)));
      case SocialCodeNeeded():
        await Navigator.of(context).push<void>(authRoute(
            context,
            (_) => SocialCodePage(
                provider: provider, first: result as SocialCodeNeeded)));
    }
  }

  @override
  Widget build(BuildContext context) {
    final providers = SocialSignIn.instance.available;
    if (providers.isEmpty) return const SizedBox.shrink();
    final l10n = context.l10n;
    final c = QdColors.of(context);
    // One banner at a time: the page's own failure is the newer one.
    final formFailed = context.select((AuthProvider a) => a.error != null);
    final error = formFailed ? null : _error;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const SizedBox(height: QdSpace.x5),
        Row(children: [
          Expanded(child: Divider(color: c.border, height: 1)),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: QdSpace.x3),
            child: Text(l10n.authOr,
                style: QdText.caption.copyWith(color: c.textSecondary)),
          ),
          Expanded(child: Divider(color: c.border, height: 1)),
        ]),
        const SizedBox(height: QdSpace.x5),
        if (error != null) ...[
          QdBanner(
            key: const Key('social_error'),
            tone: QdBannerTone.danger,
            icon: Icons.error_outline,
            message: error,
            actionLabel: l10n.retry,
            onAction: () => _start(_failed!),
          ),
          const SizedBox(height: QdSpace.x4),
        ],
        for (final (i, p) in providers.indexed) ...[
          if (i > 0) const SizedBox(height: QdSpace.x3),
          SocialButton(
            key: Key('social_${p.name}'),
            provider: p,
            loading: _busy == p,
            onPressed: _busy == null && widget.enabled ? () => _start(p) : null,
          ),
        ],
      ],
    );
  }
}

/// "Continue with …" in the colors the provider asks for: the four-color G on
/// white, the Apple mark on black (white on a dark page).
class SocialButton extends StatelessWidget {
  const SocialButton({
    super.key,
    required this.provider,
    required this.onPressed,
    this.loading = false,
  });

  final SocialProvider provider;
  final VoidCallback? onPressed;
  final bool loading;

  @override
  Widget build(BuildContext context) {
    final dark = Theme.of(context).brightness == Brightness.dark;
    final label = context.l10n.socialContinueWith(provider.displayName);
    final apple = provider == SocialProvider.apple;
    // Brand colors, not theme colors (Google and Apple button guidelines).
    final fill = apple && !dark ? Colors.black : Colors.white;
    final ink =
        apple ? (dark ? Colors.black : Colors.white) : const Color(0xFF1F1F1F);
    final tap = loading ? null : onPressed;
    final shape = RoundedRectangleBorder(
      borderRadius: BorderRadius.circular(QdRadius.button),
      side:
          apple ? BorderSide.none : const BorderSide(color: Color(0xFF747775)),
    );
    return Semantics(
      button: true,
      enabled: tap != null,
      label: loading ? '$label, ${context.l10n.qdLoading}' : label,
      excludeSemantics: true,
      onTap: tap,
      child: Material(
        color: fill,
        shape: shape,
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: tap,
          child: ConstrainedBox(
            constraints: const BoxConstraints(
                minHeight: QdSize.buttonHeight, minWidth: double.infinity),
            child: Padding(
              padding: const EdgeInsets.symmetric(
                  horizontal: QdSpace.x4, vertical: QdSpace.x2),
              child: Center(
                heightFactor: 1,
                child: loading
                    ? SizedBox.square(
                        dimension: QdSize.icon,
                        child: CircularProgressIndicator(
                            strokeWidth: 2.5, color: ink),
                      )
                    : Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          CustomPaint(
                            size: apple
                                ? const Size(18, 22)
                                : const Size.square(20),
                            painter: apple
                                ? AppleLogoPainter(color: ink)
                                : const GoogleLogoPainter(),
                          ),
                          const SizedBox(width: QdSpace.x3),
                          Flexible(
                            child: Text(label,
                                textAlign: TextAlign.center,
                                style: QdText.rowTitleSm.copyWith(color: ink)),
                          ),
                        ],
                      ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
