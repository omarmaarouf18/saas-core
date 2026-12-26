import '../../l10n/app_localizations.dart';
import '../../models/user_profile.dart';
import '../../services/social_sign_in.dart';

/// Confirming a sensitive change on an account without a password: signing in
/// with Google or Apple again (issue #12).
class SocialConfirm {
  const SocialConfirm._(this.provider, this.available);

  /// Null when [user] confirms with a password.
  static SocialConfirm? forUser(UserProfile? user) {
    if (user == null || !user.isPasswordless) return null;
    final linked = [
      for (final p in SocialProvider.values)
        if (user.signInMethods.contains(p.name)) p,
    ];
    if (linked.isEmpty) return null;
    for (final p in SocialSignIn.instance.available) {
      if (linked.contains(p)) return SocialConfirm._(p, true);
    }
    return SocialConfirm._(linked.first, false);
  }

  final SocialProvider provider;

  /// False when this phone cannot open [provider] (Apple on Android): the way
  /// out is setting a password.
  final bool available;

  String body(AppLocalizations l10n) => available
      ? l10n.socialConfirmBody(provider.displayName)
      : l10n.socialConfirmUnavailable(provider.displayName);

  /// Null when the user closed the sheet; throws [SocialSignInFailed].
  Future<SocialCredential?> ask() => SocialSignIn.instance.signIn(provider);
}
