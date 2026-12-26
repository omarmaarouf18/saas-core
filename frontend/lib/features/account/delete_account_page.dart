import 'package:flutter/material.dart';
import 'package:intl/intl.dart' show DateFormat;
import 'package:provider/provider.dart';

import '../../l10n/l10n.dart';
import '../../providers/auth_provider.dart';
import '../../ui/qd_ui.dart';
import '../../services/social_sign_in.dart';
import '../auth/auth_forms.dart';
import 'account_nav.dart';
import 'social_confirm.dart';

/// Account deletion (ACCOUNT-DELETE, issue #61): what happens, then the
/// password as the confirmation, or a new Google / Apple sign-in for an
/// account without one.
///
/// The server closes the account at once and erases it after 30 days;
/// signing in before that brings it back. It refuses while something is
/// still open (orders, wallet money, a withdrawal), and those reasons are
/// listed here with what to do about each.
class DeleteAccountPage extends StatefulWidget {
  const DeleteAccountPage({super.key});

  @override
  State<DeleteAccountPage> createState() => _DeleteAccountPageState();
}

class _DeleteAccountPageState extends State<DeleteAccountPage> {
  final _password = TextEditingController();

  /// Read once: the profile is gone as soon as the account closes.
  late final bool _isOwner = context.read<AuthProvider>().user?.role == 'owner';

  /// Null: this account confirms with its password.
  late final _social = SocialConfirm.forUser(context.read<AuthProvider>().user);
  bool _busy = false;
  String? _fieldError;
  String? _error;
  Map<String, int> _blockers = const {};

  @override
  void dispose() {
    _password.clear();
    _password.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (_busy) return;
    final l10n = context.l10n;
    final auth = context.read<AuthProvider>();
    final social = _social;
    if (social == null && _password.text.trim().isEmpty) {
      setState(() => _fieldError = l10n.authPasswordRequired);
      return;
    }
    setState(() {
      _busy = true;
      _fieldError = null;
      _error = null;
      _blockers = const {};
    });
    SocialCredential? credential;
    if (social != null) {
      String? failed;
      try {
        credential = await social.ask();
      } on SocialSignInFailed {
        failed = l10n.socialFailed(social.provider.displayName);
      }
      if (!mounted) return;
      if (credential == null) {
        setState(() {
          _busy = false;
          _error = failed;
        });
        return;
      }
    }
    final result = await auth.deleteAccount(
        password: social == null ? _password.text : null, social: credential);
    if (!mounted) return;

    if (result.outcome == AccountDeletionOutcome.scheduled) {
      _password.clear();
      final after = result.deleteAfter;
      showAccountNotice(
        context,
        after == null
            ? l10n.acctDeleteDone
            : l10n.acctDeleteDoneDate(
                DateFormat.yMMMd(Localizations.localeOf(context).languageCode)
                    .format(after.toLocal())),
        duration: const Duration(seconds: 10),
      );
      await AccountNavScope.of(context).leaveSignedOut(context);
      return;
    }
    if (!auth.isAuthenticated) {
      // The session ended (e.g. the account closed on an earlier try whose
      // answer never arrived): nothing here can work any more.
      await AccountNavScope.of(context).leaveSignedOut(context);
      return;
    }
    final status = auth.lastErrorStatusCode;
    setState(() {
      _busy = false;
      if (result.outcome == AccountDeletionOutcome.blocked) {
        _blockers = result.blockers;
        if (_blockers.isEmpty) _error = l10n.acctDeleteBlockedOther;
      } else if (status == 401 && social == null) {
        _fieldError = l10n.acctWrongPassword;
      } else if (status == 503) {
        _error = l10n.acctDeleteFailed;
      } else {
        _error = authErrorText(l10n, auth) ?? l10n.acctDeleteFailed;
      }
    });
  }

  String _blockerText(AppLocalizations l10n, String code, int count) =>
      switch (code) {
        'open_jobs' => l10n.acctDeleteBlockedJobs(count),
        'wallet_balance' => l10n.acctDeleteBlockedWallet,
        'pending_payout' => l10n.acctDeleteBlockedPayout,
        _ => l10n.acctDeleteBlockedOther,
      };

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final c = QdColors.of(context);
    return PopScope(
      // The answer decides where to go next.
      canPop: !_busy,
      child: Scaffold(
        backgroundColor: c.surface,
        appBar: accountAppBar(context, l10n.acctDelete),
        body: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(
              QdSpace.gutter, QdSpace.x2, QdSpace.gutter, QdSpace.x6),
          child:
              Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            QdBanner(
              tone: QdBannerTone.danger,
              icon: Icons.warning_amber_rounded,
              title: l10n.acctDeleteWarnTitle,
              message: l10n.acctDeleteWarnBody,
            ),
            const SizedBox(height: QdSpace.x4),
            _Point(Icons.restore, l10n.acctDeleteUndo),
            _Point(Icons.delete_outline, l10n.acctDeleteErased),
            _Point(Icons.receipt_long_outlined, l10n.acctDeleteKept),
            if (_isOwner)
              _Point(Icons.storefront_outlined, l10n.acctDeleteOwner,
                  key: const Key('delete_account_owner_note')),
            const SizedBox(height: QdSpace.x2),
            Text(_social?.body(l10n) ?? l10n.acctDeletePassword,
                key: const Key('delete_account_confirm_how'),
                style: QdText.bodyStrong.copyWith(color: c.textPrimary)),
            if (_social == null) ...[
              const SizedBox(height: QdSpace.x3),
              QdTextField(
                key: const Key('delete_account_password'),
                label: l10n.authPasswordLabel,
                controller: _password,
                obscure: true,
                enabled: !_busy,
                errorText: _fieldError,
                autofillHints: const [AutofillHints.password],
                textInputAction: TextInputAction.done,
                onChanged: (_) {
                  if (_fieldError != null) setState(() => _fieldError = null);
                },
              ),
            ],
            if (_blockers.isNotEmpty) ...[
              const SizedBox(height: QdSpace.x4),
              QdBanner(
                key: const Key('delete_account_blocked'),
                tone: QdBannerTone.warning,
                title: l10n.acctDeleteBlockedTitle,
                message: {
                  for (final b in _blockers.entries)
                    _blockerText(l10n, b.key, b.value),
                }.join('\n'),
              ),
            ],
            if (_error != null) ...[
              const SizedBox(height: QdSpace.x4),
              QdBanner(
                key: const Key('delete_account_error'),
                tone: QdBannerTone.danger,
                icon: Icons.error_outline,
                message: _error!,
              ),
            ],
            const SizedBox(height: QdSpace.x5),
            QdButton.destructive(
              key: const Key('delete_account_confirm'),
              label: l10n.acctDeleteConfirm,
              loading: _busy,
              fullWidth: true,
              onPressed: _social?.available == false ? null : _submit,
            ),
          ]),
        ),
      ),
    );
  }
}

class _Point extends StatelessWidget {
  const _Point(this.icon, this.text, {super.key});

  final IconData icon;
  final String text;

  @override
  Widget build(BuildContext context) {
    final c = QdColors.of(context);
    return Padding(
      padding: const EdgeInsets.only(bottom: QdSpace.x4),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          ExcludeSemantics(
              child: Icon(icon, size: QdSize.icon, color: c.textSecondary)),
          const SizedBox(width: QdSpace.x3),
          Expanded(
            child:
                Text(text, style: QdText.body.copyWith(color: c.textPrimary)),
          ),
        ],
      ),
    );
  }
}
