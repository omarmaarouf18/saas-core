import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../../core/error_messages.dart';
import '../../l10n/l10n.dart';
import '../../providers/auth_provider.dart';
import '../../ui/qd_ui.dart';
import 'auth_forms.dart';
import 'flight/auth_error.dart';
import 'flight/auth_stage.dart';
import 'widgets/auth_scaffold.dart';
import 'widgets/otp_code_form.dart';

/// Password reset (ADR-0026, two-phase), one page in three steps on the
/// sign-in components: email → code → new password.
///
/// Behaviour kept from ForgotPassword / ResetPasswordOtp / ResetPasswordNew:
/// the code request (forgotPassword) with the development code filled in,
/// code verification (verifyResetCode) that arms the single-use reset
/// token, resend through the same request, a 429 lockout shown without
/// retry, the new password checked locally (SEC-03 length, both fields
/// equal), a missing or expired token (401) explained with a way back to
/// step 1, the server's `weak_password` reason localized, and on success a
/// notice and back to sign in. The page completes with the email so sign
/// in can prefill it.
class ResetPasswordPage extends StatefulWidget {
  const ResetPasswordPage({super.key, this.initialEmail});

  final String? initialEmail;

  @override
  State<ResetPasswordPage> createState() => _ResetPasswordPageState();
}

class _ResetPasswordPageState extends State<ResetPasswordPage> {
  late final _email = TextEditingController(text: widget.initialEmail);
  final _password = TextEditingController();
  final _confirm = TextEditingController();

  int _step = 0;
  String? _devOtp;

  /// New code form per code request, so a restart starts clean.
  int _codeRound = 0;
  bool _busy = false;
  bool _missingToken = false;
  String? _emailError;
  String? _passwordError;
  String? _confirmError;

  final _emailFocus = FocusNode();
  final _passwordFocus = FocusNode();
  final _confirmFocus = FocusNode();
  final _emailBox = GlobalKey();
  final _passwordBox = GlobalKey();
  final _confirmBox = GlobalKey();
  final _submitBox = GlobalKey();
  late final Listenable _form = Listenable.merge([
    _email,
    _password,
    _confirm,
    _emailFocus,
    _passwordFocus,
    _confirmFocus
  ]);

  @override
  void initState() {
    super.initState();
    _form.addListener(_moved);
  }

  /// The pigeon follows what is filled in and focused.
  void _moved() => setState(() {});

  @override
  void dispose() {
    _form.removeListener(_moved);
    _emailFocus.dispose();
    _passwordFocus.dispose();
    _confirmFocus.dispose();
    _email.dispose();
    _password.dispose();
    _confirm.dispose();
    super.dispose();
  }

  /// The message of this step is showing (the code step brings its own).
  bool _failed(BuildContext context) =>
      _step != 1 &&
      (context.watch<AuthProvider>().error != null ||
          (_step == 2 && _missingToken));

  String get _emailValue => _email.text.trim();

  bool get _emailDone => validateEmail(context.l10n, _email.text) == null;
  bool get _passwordDone =>
      validateNewPassword(context.l10n, _password.text) == null;
  bool get _confirmDone =>
      _confirm.text.isNotEmpty && _confirm.text == _password.text;

  void _goTo(int step) {
    context.read<AuthProvider>().clearError();
    setState(() {
      _step = step;
      _missingToken = false;
      _passwordError = null;
      _confirmError = null;
    });
  }

  void _back() {
    if (_step == 0) {
      context.read<AuthProvider>().clearError();
      Navigator.of(context).maybePop();
    } else {
      // Step 3 goes back to the code like the old screens did.
      _goTo(_step - 1);
    }
  }

  Future<void> _requestCode() async {
    if (_busy) return;
    final error = validateEmail(context.l10n, _email.text);
    setState(() => _emailError = error);
    if (error != null) return;
    final auth = context.read<AuthProvider>();
    setState(() => _busy = true);
    final dev = await auth.forgotPassword(_emailValue);
    if (!mounted) return;
    setState(() => _busy = false);
    if (auth.error != null) return; // banner
    showAuthNotice(context, context.l10n.resetCodeSent);
    setState(() {
      _devOtp = dev;
      _codeRound++;
      _step = 1;
    });
  }

  Future<OtpOutcome> _verify(String code) async {
    final auth = context.read<AuthProvider>();
    final token = await auth.verifyResetCode(_emailValue, code);
    if (!mounted) return const OtpOutcome.success();
    if (token == null || token.isEmpty || auth.error != null) {
      return OtpOutcome.failure(
        authErrorText(context.l10n, auth) ?? ErrorMessages.genericFallback,
        // A lockout's text carries the wait; retrying extends it.
        retryable: auth.lastErrorStatusCode != 429,
      );
    }
    _goTo(2);
    return const OtpOutcome.success();
  }

  Future<OtpOutcome> _resend() async {
    final auth = context.read<AuthProvider>();
    final dev = await auth.forgotPassword(_emailValue);
    if (auth.error != null) {
      return OtpOutcome.failure(
          (mounted ? authErrorText(context.l10n, auth) : null) ?? auth.error!);
    }
    return OtpOutcome.success(devOtp: dev);
  }

  Future<void> _save() async {
    if (_busy) return;
    final l10n = context.l10n;
    final auth = context.read<AuthProvider>();
    setState(() {
      _passwordError = validateNewPassword(l10n, _password.text);
      _confirmError = _confirm.text.isEmpty
          ? l10n.authPasswordRequired
          : (_confirm.text != _password.text ? l10n.resetMismatch : null);
    });
    if (_passwordError != null || _confirmError != null) return;
    auth.clearError();
    final token = auth.resetToken;
    if (token == null || token.isEmpty) {
      setState(() => _missingToken = true);
      return;
    }
    setState(() {
      _missingToken = false;
      _busy = true;
    });
    final ok = await auth.resetPassword(_emailValue, token, _password.text);
    if (!mounted) return;
    setState(() => _busy = false);
    if (!ok || auth.error != null) return; // banner
    showAuthNotice(context, l10n.resetDone);
    Navigator.of(context).pop(_emailValue);
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    return PopScope(
      canPop: _step == 0,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) _back();
      },
      child: AuthStage(
        disc: switch (_step) {
          0 => AuthDisc.email,
          1 => AuthDisc.code,
          _ => AuthDisc.password,
        },
        title: switch (_step) {
          0 => l10n.resetTitle,
          1 => l10n.authOtpTitle,
          _ => l10n.resetNewTitle,
        },
        step: _step,
        steps: 3,
        perches: switch (_step) {
          0 => [
              AuthPerch(_emailBox,
                  done: _emailDone,
                  focused: _emailFocus.hasFocus,
                  error: _emailError != null),
            ],
          2 => [
              AuthPerch(_passwordBox,
                  done: _passwordDone,
                  focused: _passwordFocus.hasFocus,
                  error: _passwordError != null),
              AuthPerch(_confirmBox,
                  done: _confirmDone,
                  focused: _confirmFocus.hasFocus,
                  error: _confirmError != null),
            ],
          _ => const [],
        },
        failed: _failed(context),
        button: _submitBox,
        onBack: _back,
        children: [
          _StepLabel(step: _step),
          const SizedBox(height: QdSpace.x2),
          ...switch (_step) {
            0 => _emailStep(context),
            1 => _codeStep(context),
            _ => _passwordStep(context),
          },
        ],
      ),
    );
  }

  List<Widget> _emailStep(BuildContext context) {
    final l10n = context.l10n;
    final error = authErrorText(l10n, context.watch<AuthProvider>());
    return [
      AuthNote(l10n.resetEmailBody),
      const SizedBox(height: QdSpace.x5),
      if (error != null) ...[
        AuthError(
          key: const Key('reset_email_error'),
          message: error,
          actionLabel: l10n.retry,
          onAction: _requestCode,
        ),
        const SizedBox(height: QdSpace.x4),
      ],
      QdTextField(
        key: const Key('reset_email'),
        label: l10n.authEmailLabel,
        hint: l10n.authEmailHint,
        controller: _email,
        focusNode: _emailFocus,
        boxKey: _emailBox,
        onInk: true,
        done: _emailDone,
        ltr: true,
        errorText: _emailError,
        keyboardType: TextInputType.emailAddress,
        textInputAction: TextInputAction.done,
        autofillHints: const [AutofillHints.email],
        onSubmitted: (_) => _requestCode(),
        onChanged: (_) {
          if (_emailError != null) setState(() => _emailError = null);
        },
      ),
      const SizedBox(height: kPerchGap),
      KeyedSubtree(
        key: _submitBox,
        child: QdButton(
          key: const Key('reset_send_code'),
          label: l10n.resetSendCode,
          loading: _busy,
          fullWidth: true,
          onPressed: _requestCode,
        ),
      ),
    ];
  }

  List<Widget> _codeStep(BuildContext context) {
    final l10n = context.l10n;
    return [
      AuthNote(l10n.authOtpSentTo, emphasis: _emailValue),
      const SizedBox(height: kPerchGap),
      OtpCodeForm(
        key: ValueKey('reset_code_$_codeRound'),
        devOtp: _devOtp,
        onVerify: _verify,
        onResend: _resend,
      ),
    ];
  }

  List<Widget> _passwordStep(BuildContext context) {
    final l10n = context.l10n;
    final auth = context.watch<AuthProvider>();
    // A 401 means the held token is dead (or was never armed): explain
    // the restart instead of retrying.
    final expired = _missingToken || auth.lastErrorStatusCode == 401;
    final error = expired ? l10n.resetExpired : authErrorText(l10n, auth);
    return [
      AuthNote(l10n.resetNewBody),
      const SizedBox(height: QdSpace.x5),
      if (error != null) ...[
        AuthError(
          key: Key(expired ? 'reset_expired' : 'reset_save_error'),
          message: error,
          actionLabel: expired ? l10n.resetStartAgain : l10n.retry,
          onAction: expired ? () => _goTo(0) : _save,
        ),
        const SizedBox(height: QdSpace.x4),
      ],
      QdTextField(
        key: const Key('reset_new_password'),
        label: l10n.resetNewLabel,
        controller: _password,
        focusNode: _passwordFocus,
        boxKey: _passwordBox,
        onInk: true,
        done: _passwordDone,
        obscure: true,
        errorText: _passwordError,
        helperText: l10n.authPasswordHelp,
        textInputAction: TextInputAction.next,
        autofillHints: const [AutofillHints.newPassword],
        onChanged: (_) {
          if (_passwordError != null) setState(() => _passwordError = null);
        },
      ),
      const SizedBox(height: QdSpace.x4),
      QdTextField(
        key: const Key('reset_confirm_password'),
        label: l10n.resetConfirmLabel,
        controller: _confirm,
        focusNode: _confirmFocus,
        boxKey: _confirmBox,
        onInk: true,
        done: _confirmDone,
        obscure: true,
        errorText: _confirmError,
        textInputAction: TextInputAction.done,
        onSubmitted: (_) => _save(),
        onChanged: (_) {
          if (_confirmError != null) setState(() => _confirmError = null);
        },
      ),
      const SizedBox(height: kPerchGap),
      KeyedSubtree(
        key: _submitBox,
        child: QdButton(
          key: const Key('reset_save'),
          label: l10n.resetSave,
          loading: _busy,
          fullWidth: true,
          onPressed: _save,
        ),
      ),
    ];
  }
}

class _StepLabel extends StatelessWidget {
  const _StepLabel({required this.step});

  final int step;

  @override
  Widget build(BuildContext context) {
    final c = QdColors.of(context);
    // The ring around the circle draws the same progress.
    return Text(
      context.l10n.resetStep(step + 1, 3),
      key: const Key('reset_step'),
      textAlign: TextAlign.center,
      style: QdText.caption.copyWith(color: c.textSecondary),
    );
  }
}
