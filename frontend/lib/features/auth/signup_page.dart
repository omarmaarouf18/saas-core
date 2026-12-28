import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../../core/app_client.dart';
import '../../l10n/l10n.dart';
import '../../providers/auth_provider.dart';
import '../../ui/qd_ui.dart';
import 'auth_forms.dart';
import 'flight/auth_error.dart';
import 'flight/auth_stage.dart';
import 'otp_page.dart';
import 'widgets/auth_scaffold.dart';
import 'widgets/social_buttons.dart';

/// Sign up (A-Signup). The app decides the role (ADR-0030): the customer
/// app creates a customer (`user`), the console app a business owner. No
/// role picker. The employees app has no signup: owners add their staff
/// (ADR-0001), so its sign-in page never opens this page.
///
/// Behaviour kept from SignupScreen: name rules (3–30 letters, Latin or
/// Arabic, digits, spaces, `_`) with the field following the name's
/// direction, email check, SEC-03 password length rules, the server error
/// (localized for `weak_password`) as a banner with retry, then the code
/// screen with the development code when the server sent one.
class SignupPage extends StatefulWidget {
  const SignupPage({super.key});

  @override
  State<SignupPage> createState() => _SignupPageState();
}

class _SignupPageState extends State<SignupPage> {
  final _name = TextEditingController();
  final _email = TextEditingController();
  final _password = TextEditingController();

  String? _nameError;
  String? _emailError;
  String? _passwordError;
  bool _submitting = false;

  final _nameFocus = FocusNode();
  final _emailFocus = FocusNode();
  final _passwordFocus = FocusNode();
  final _nameBox = GlobalKey();
  final _emailBox = GlobalKey();
  final _passwordBox = GlobalKey();
  final _submitBox = GlobalKey();
  late final Listenable _form = Listenable.merge(
      [_name, _email, _password, _nameFocus, _emailFocus, _passwordFocus]);

  /// The pigeon follows what is filled in and focused.
  void _moved() => setState(() {});

  @override
  void dispose() {
    _form.removeListener(_moved);
    _nameFocus.dispose();
    _emailFocus.dispose();
    _passwordFocus.dispose();
    _name.dispose();
    _email.dispose();
    _password.dispose();
    super.dispose();
  }

  bool _validate() {
    final l10n = context.l10n;
    setState(() {
      _nameError = validateName(l10n, _name.text);
      _emailError = validateEmail(l10n, _email.text);
      _passwordError = validateNewPassword(l10n, _password.text);
    });
    return _nameError == null && _emailError == null && _passwordError == null;
  }

  @override
  void initState() {
    super.initState();
    _form.addListener(_moved);
    assert(AppClient.current.canSignUp,
        '${AppClient.current.name} has no signup (ADR-0030)');
  }

  Future<void> _submit() async {
    final role = AppClient.current.signupRole;
    final auth = context.read<AuthProvider>();
    // Loading: a Google or Apple sign-in runs.
    if (role == null || _submitting || auth.isLoading || !_validate()) return;
    final email = _email.text.trim();
    setState(() => _submitting = true);
    final devOtp =
        await auth.signup(email, _name.text.trim(), _password.text, role);
    if (!mounted) return;
    setState(() => _submitting = false);
    if (auth.error != null) return; // shown in the banner
    // On top of the form: going back from the code keeps what was typed (a
    // wrong email can be fixed and sent again).
    await Navigator.of(context).push<void>(
        authRoute(context, (_) => OtpPage(email: email, devOtp: devOtp)));
  }

  void _back() {
    context.read<AuthProvider>().clearError();
    Navigator.of(context).maybePop();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final auth = context.watch<AuthProvider>();
    final error = authErrorText(l10n, auth);
    final rtlName = startsRtl(_name.text);

    final nameDone = validateName(l10n, _name.text) == null;
    final emailDone = validateEmail(l10n, _email.text) == null;
    final passwordDone = validateNewPassword(l10n, _password.text) == null;

    return AuthStage(
      disc: AuthDisc.signup,
      title: l10n.authSignupTitle,
      perches: [
        AuthPerch(_nameBox,
            done: nameDone,
            focused: _nameFocus.hasFocus,
            error: _nameError != null),
        AuthPerch(_emailBox,
            done: emailDone,
            focused: _emailFocus.hasFocus,
            error: _emailError != null),
        AuthPerch(_passwordBox,
            done: passwordDone,
            focused: _passwordFocus.hasFocus,
            error: _passwordError != null),
      ],
      failed: error != null,
      button: _submitBox,
      onBack: _back,
      footer: AuthFooterLink(
        key: const Key('signup_to_login'),
        question: l10n.authHaveAccount,
        link: l10n.authSignInLink,
        onTap: _back,
      ),
      children: [
        if (error != null) ...[
          AuthError(
            key: const Key('signup_error'),
            message: error,
            actionLabel: l10n.retry,
            onAction: _submit,
          ),
          const SizedBox(height: QdSpace.x4),
        ],
        AuthNote(
          AppClient.current == AppClient.console
              ? l10n.authSignupHintConsole(AppClient.employees.displayName)
              : l10n.authSignupHintCustomer(AppClient.console.displayName),
          key: const Key('signup_app_hint'),
          small: true,
        ),
        const SizedBox(height: QdSpace.x4),
        QdTextField(
          key: const Key('signup_name'),
          label: l10n.authNameLabel,
          controller: _name,
          focusNode: _nameFocus,
          boxKey: _nameBox,
          onInk: true,
          done: nameDone,
          errorText: _nameError,
          textInputAction: TextInputAction.next,
          autofillHints: const [AutofillHints.name],
          // A Latin name is typed left to right even in Arabic.
          ltr: rtlName == false,
          onChanged: (_) => setState(() => _nameError = null),
        ),
        const SizedBox(height: QdSpace.x4),
        QdTextField(
          key: const Key('signup_email'),
          label: l10n.authEmailLabel,
          hint: l10n.authEmailHint,
          controller: _email,
          focusNode: _emailFocus,
          boxKey: _emailBox,
          onInk: true,
          done: emailDone,
          ltr: true,
          errorText: _emailError,
          keyboardType: TextInputType.emailAddress,
          textInputAction: TextInputAction.next,
          autofillHints: const [AutofillHints.email],
          onChanged: (_) {
            if (_emailError != null) setState(() => _emailError = null);
          },
        ),
        const SizedBox(height: QdSpace.x4),
        QdTextField(
          key: const Key('signup_password'),
          label: l10n.authPasswordLabel,
          controller: _password,
          focusNode: _passwordFocus,
          boxKey: _passwordBox,
          onInk: true,
          done: passwordDone,
          obscure: true,
          errorText: _passwordError,
          helperText: l10n.authPasswordHelp,
          textInputAction: TextInputAction.done,
          autofillHints: const [AutofillHints.newPassword],
          onSubmitted: (_) => _submit(),
          onChanged: (_) {
            if (_passwordError != null) setState(() => _passwordError = null);
          },
        ),
        const SizedBox(height: kPerchGap),
        KeyedSubtree(
          key: _submitBox,
          child: QdButton(
            key: const Key('signup_submit'),
            label: l10n.authCreateAccount,
            loading: _submitting,
            fullWidth: true,
            onPressed: _submit,
          ),
        ),
        SocialButtons(enabled: !_submitting),
      ],
    );
  }
}
