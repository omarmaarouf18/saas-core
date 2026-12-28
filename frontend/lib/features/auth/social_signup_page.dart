import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../../core/app_client.dart';
import '../../l10n/l10n.dart';
import '../../providers/auth_provider.dart';
import '../../ui/qd_ui.dart';
import 'auth_forms.dart';
import 'auth_nav.dart';
import 'flight/auth_error.dart';
import 'flight/auth_stage.dart';

/// What Google and Apple do not tell about a new user: a name (theirs is
/// filled in when it is free) and a phone number. Creates the account.
class SocialSignupPage extends StatefulWidget {
  const SocialSignupPage({super.key, required this.signup});

  final SocialSignupNeeded signup;

  @override
  State<SocialSignupPage> createState() => _SocialSignupPageState();
}

class _SocialSignupPageState extends State<SocialSignupPage> {
  late final _name = TextEditingController(text: widget.signup.suggestedName);
  final _phone = TextEditingController();
  String? _nameError;
  String? _phoneError;
  String? _error;
  bool _submitting = false;

  final _nameFocus = FocusNode();
  final _phoneFocus = FocusNode();
  final _nameBox = GlobalKey();
  final _phoneBox = GlobalKey();
  final _submitBox = GlobalKey();
  late final Listenable _form =
      Listenable.merge([_name, _phone, _nameFocus, _phoneFocus]);

  @override
  void initState() {
    super.initState();
    _form.addListener(_moved);
  }

  /// The pigeon follows what is filled in and focused.
  void _moved() => setState(() {});

  /// The server forgot the sign-in: only starting again helps.
  bool _expired = false;

  @override
  void dispose() {
    _form.removeListener(_moved);
    _nameFocus.dispose();
    _phoneFocus.dispose();
    _name.dispose();
    _phone.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (_submitting) return;
    final l10n = context.l10n;
    setState(() {
      _nameError = validateName(l10n, _name.text);
      _phoneError = validatePhone(l10n, _phone.text);
      _error = null;
    });
    if (_nameError != null || _phoneError != null) return;
    final auth = context.read<AuthProvider>();
    setState(() => _submitting = true);
    final ok = await auth.completeSocialSignup(
      widget.signup.ticket,
      username: _name.text.trim(),
      phone: normalizePhone(_phone.text),
    );
    if (!mounted) return;
    setState(() {
      _submitting = false;
      if (ok) return;
      switch (auth.lastErrorCode) {
        case 'username_taken':
          _nameError = l10n.socialNameTaken;
        case 'username_invalid':
          _nameError = l10n.authNameInvalid;
        case 'phone_taken':
          _phoneError = l10n.socialPhoneTaken;
        case 'phone_invalid':
          _phoneError = l10n.authPhoneInvalid;
        default:
          _expired = auth.lastErrorCode == 'social_ticket_invalid';
          _error = authErrorText(l10n, auth);
      }
    });
    if (ok) await AuthNavScope.of(context).goHome(context);
  }

  void _back() {
    context.read<AuthProvider>().clearError();
    Navigator.of(context).maybePop();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final signup = widget.signup;
    final error = _error;
    final nameDone = validateName(l10n, _name.text) == null;
    final phoneDone = validatePhone(l10n, _phone.text) == null;
    final body = AppClient.current == AppClient.console
        ? l10n.socialSignupBodyConsole
        : l10n.socialSignupBody;
    return PopScope(
      onPopInvokedWithResult: (didPop, _) {
        if (didPop) context.read<AuthProvider>().clearError();
      },
      child: AuthStage(
        disc: AuthDisc.password,
        title: l10n.socialSignupTitle,
        perches: [
          AuthPerch(_nameBox,
              done: nameDone,
              focused: _nameFocus.hasFocus,
              error: _nameError != null),
          AuthPerch(_phoneBox,
              done: phoneDone,
              focused: _phoneFocus.hasFocus,
              error: _phoneError != null),
        ],
        failed: error != null,
        button: _submitBox,
        onBack: _back,
        children: [
          AuthNote(
            signup.privateEmail
                ? '$body\n${l10n.socialSignupPrivateEmail}'
                : body,
            emphasis: signup.privateEmail ? null : signup.email,
          ),
          const SizedBox(height: QdSpace.x5),
          if (error != null) ...[
            AuthError(
              key: const Key('social_signup_error'),
              message: error,
              actionLabel: _expired ? l10n.resetStartAgain : l10n.retry,
              onAction: _expired ? _back : _submit,
            ),
            const SizedBox(height: QdSpace.x4),
          ],
          QdTextField(
            key: const Key('social_signup_name'),
            label: l10n.authNameLabel,
            controller: _name,
            focusNode: _nameFocus,
            boxKey: _nameBox,
            onInk: true,
            done: nameDone,
            errorText: _nameError,
            textInputAction: TextInputAction.next,
            autofillHints: const [AutofillHints.name],
            ltr: startsRtl(_name.text) == false,
            onChanged: (_) => setState(() => _nameError = null),
          ),
          const SizedBox(height: QdSpace.x4),
          QdTextField(
            key: const Key('social_signup_phone'),
            label: l10n.acctPhoneLabel,
            hint: l10n.acctPhoneHint,
            controller: _phone,
            focusNode: _phoneFocus,
            boxKey: _phoneBox,
            onInk: true,
            done: phoneDone,
            ltr: true,
            errorText: _phoneError,
            keyboardType: TextInputType.phone,
            textInputAction: TextInputAction.done,
            autofillHints: const [AutofillHints.telephoneNumber],
            onSubmitted: (_) => _submit(),
            onChanged: (_) {
              if (_phoneError != null) setState(() => _phoneError = null);
            },
          ),
          const SizedBox(height: kPerchGap),
          KeyedSubtree(
            key: _submitBox,
            child: QdButton(
              key: const Key('social_signup_submit'),
              label: l10n.authCreateAccount,
              loading: _submitting,
              fullWidth: true,
              onPressed: _submit,
            ),
          ),
        ],
      ),
    );
  }
}
