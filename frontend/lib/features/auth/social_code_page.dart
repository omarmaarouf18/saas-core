import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../../core/error_messages.dart';
import '../../l10n/l10n.dart';
import '../../providers/auth_provider.dart';
import '../../services/social_sign_in.dart';
import '../../ui/qd_ui.dart';
import 'auth_forms.dart';
import 'auth_nav.dart';
import 'widgets/auth_scaffold.dart';
import 'widgets/otp_code_form.dart';

/// The one code that connects an existing account to Google or Apple.
///
/// Only when the provider does not run the address itself (it checked it once,
/// long ago). "Send it again" signs in with the provider again, which is what
/// makes the server send a new code.
class SocialCodePage extends StatefulWidget {
  const SocialCodePage(
      {super.key, required this.provider, required this.first});

  final SocialProvider provider;
  final SocialCodeNeeded first;

  @override
  State<SocialCodePage> createState() => _SocialCodePageState();
}

class _SocialCodePageState extends State<SocialCodePage> {
  late SocialCodeNeeded _current = widget.first;

  Future<void> _done(AuthProvider auth) async {
    showAccountRestoredNotice(context, auth);
    await AuthNavScope.of(context).goHome(context);
  }

  OtpOutcome _failure(AuthProvider auth) => OtpOutcome.failure(
        (mounted ? authErrorText(context.l10n, auth) : null) ??
            ErrorMessages.genericFallback,
        retryable: auth.lastErrorStatusCode != 429,
      );

  Future<OtpOutcome> _verify(String code) async {
    final auth = context.read<AuthProvider>();
    if (!await auth.completeSocialLink(_current.ticket, code)) {
      return _failure(auth);
    }
    if (mounted) await _done(auth);
    return const OtpOutcome.success();
  }

  Future<OtpOutcome> _resend() async {
    final auth = context.read<AuthProvider>();
    final l10n = context.l10n;
    final failed =
        OtpOutcome.failure(l10n.socialFailed(widget.provider.displayName));
    final SocialCredential? credential;
    try {
      credential = await SocialSignIn.instance.signIn(widget.provider);
    } on SocialSignInFailed {
      return failed;
    }
    if (credential == null) return failed; // closed: no code was sent
    final result = await auth.socialLogin(credential);
    if (!mounted) return const OtpOutcome.success();
    switch (result) {
      case null:
        return _failure(auth);
      case SocialCodeNeeded():
        setState(() => _current = result);
        return OtpOutcome.success(devOtp: result.devOtp);
      case SocialSignedIn():
        await _done(auth);
        return const OtpOutcome.success();
      case SocialSignupNeeded():
        // Another Google or Apple account was picked: start again.
        return OtpOutcome.failure(l10n.socialNotLinked);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    return AuthScaffold(
      onBack: () {
        context.read<AuthProvider>().clearError();
        Navigator.of(context).maybePop();
      },
      children: [
        const SizedBox(height: QdSpace.x6),
        AuthHeading(
          title: l10n.socialCodeTitle,
          subtitle: l10n.socialCodeBody(widget.provider.displayName),
          emphasis: _current.email,
        ),
        const SizedBox(height: QdSpace.x6),
        OtpCodeForm(
          key: const Key('social_code_form'),
          devOtp: widget.first.devOtp,
          onVerify: _verify,
          onResend: _resend,
        ),
      ],
    );
  }
}
