import 'package:flutter/foundation.dart';
import 'package:google_sign_in/google_sign_in.dart';
import 'package:sign_in_with_apple/sign_in_with_apple.dart';

import '../core/app_client.dart';

/// Who vouches for the user. [name] is the server's `provider` value.
enum SocialProvider {
  google('Google'),
  apple('Apple');

  const SocialProvider(this.displayName);

  /// Brand name, never translated.
  final String displayName;
}

/// What a provider handed over; the server checks it. Works once and for a
/// few minutes only, so ask for a new one instead of keeping it.
class SocialCredential {
  const SocialCredential({
    required this.provider,
    required this.idToken,
    this.authorizationCode,
    this.name,
  });

  final SocialProvider provider;
  final String idToken;

  /// Apple only.
  final String? authorizationCode;

  /// Apple only, and only the first time; Google puts the name in the token.
  final String? name;

  /// The body part that replaces the password (`social`).
  Map<String, dynamic> toProof() =>
      {'provider': provider.name, 'id_token': idToken};

  /// Body of `POST /auth/social/login`.
  Map<String, dynamic> toLogin() => {
        ...toProof(),
        if (authorizationCode != null) 'authorization_code': authorizationCode,
        if (name != null) 'name': name,
      };
}

/// The provider's own sign-in sheet failed (not: the user closed it).
class SocialSignInFailed implements Exception {
  const SocialSignInFailed(this.provider);

  final SocialProvider provider;

  @override
  String toString() => 'SocialSignInFailed(${provider.name})';
}

/// Sign in with Google and Apple on the phone (issue #12): on Android in the
/// customer app and the Console, on iPhone in the customer app. The server gives
/// a new account the role of the app (`X-App-Client`, ADR-0030). The staff app
/// has no button: owners add their staff, who sign in with a password.
///
/// Off until the build passes the IDs (frontend/docs/SOCIAL_SIGN_IN.md):
/// `GOOGLE_SERVER_CLIENT_ID`, and on iOS `GOOGLE_IOS_CLIENT_ID` and
/// `APPLE_SIGN_IN=true`.
class SocialSignIn {
  static SocialSignIn _instance = SocialSignIn();
  static SocialSignIn get instance => _instance;

  /// Tests replace the phone's sign-in sheets.
  @visibleForTesting
  static set debugInstance(SocialSignIn? value) =>
      _instance = value ?? SocialSignIn();

  static const _googleServerId =
      String.fromEnvironment('GOOGLE_SERVER_CLIENT_ID');
  static const _googleIosId = String.fromEnvironment('GOOGLE_IOS_CLIENT_ID');
  static const _apple = bool.fromEnvironment('APPLE_SIGN_IN');

  Future<void>? _googleReady;

  /// The providers this build offers on this phone, in display order.
  List<SocialProvider> get available => offered(
        client: AppClient.current,
        platform: defaultTargetPlatform,
        isWeb: kIsWeb,
        googleServerId: _googleServerId,
        googleIosId: _googleIosId,
        apple: _apple,
      );

  @visibleForTesting
  static List<SocialProvider> offered({
    required AppClient client,
    required TargetPlatform platform,
    bool isWeb = false,
    String googleServerId = '',
    String googleIosId = '',
    bool apple = false,
  }) {
    if (isWeb || client == AppClient.employees) return const [];
    return switch (platform) {
      TargetPlatform.android => [
          if (googleServerId.isNotEmpty) SocialProvider.google,
        ],
      // App Review 4.8: Google may only stand next to Apple's own sign-in.
      TargetPlatform.iOS when apple && client == AppClient.customer => [
          SocialProvider.apple,
          if (googleServerId.isNotEmpty && googleIosId.isNotEmpty)
            SocialProvider.google,
        ],
      _ => const [],
    };
  }

  /// Opens the provider's sheet. Null when the user closed it; throws
  /// [SocialSignInFailed] when it did not work.
  Future<SocialCredential?> signIn(SocialProvider provider) async {
    try {
      return switch (provider) {
        SocialProvider.google => await _google(),
        SocialProvider.apple => await _appleId(),
      };
    } on SocialSignInFailed {
      rethrow;
    } catch (e) {
      debugPrint('Social sign-in error (${provider.name}): $e');
      throw SocialSignInFailed(provider);
    }
  }

  Future<SocialCredential?> _google() async {
    try {
      // The plugin wants exactly one initialize; a failed one may be repeated.
      await (_googleReady ??= GoogleSignIn.instance.initialize(
        clientId:
            defaultTargetPlatform == TargetPlatform.iOS ? _googleIosId : null,
        serverClientId: _googleServerId,
      ));
    } catch (_) {
      _googleReady = null;
      rethrow;
    }
    try {
      final account = await GoogleSignIn.instance.authenticate();
      final idToken = account.authentication.idToken;
      if (idToken == null) {
        throw const SocialSignInFailed(SocialProvider.google);
      }
      return SocialCredential(
          provider: SocialProvider.google, idToken: idToken);
    } on GoogleSignInException catch (e) {
      if (e.code == GoogleSignInExceptionCode.canceled ||
          e.code == GoogleSignInExceptionCode.interrupted) {
        // Android also reports a wrong client ID or signing key this way.
        debugPrint('Google sign-in closed: ${e.description}');
        return null;
      }
      rethrow;
    }
  }

  Future<SocialCredential?> _appleId() async {
    try {
      final id = await SignInWithApple.getAppleIDCredential(scopes: const [
        AppleIDAuthorizationScopes.email,
        AppleIDAuthorizationScopes.fullName,
      ]);
      final idToken = id.identityToken;
      if (idToken == null) {
        throw const SocialSignInFailed(SocialProvider.apple);
      }
      final name = [id.givenName, id.familyName]
          .whereType<String>()
          .map((s) => s.trim())
          .where((s) => s.isNotEmpty)
          .join(' ');
      return SocialCredential(
        provider: SocialProvider.apple,
        idToken: idToken,
        authorizationCode: id.authorizationCode,
        name: name.isEmpty ? null : name,
      );
    } on SignInWithAppleAuthorizationException catch (e) {
      if (e.code == AuthorizationErrorCode.canceled) return null;
      rethrow;
    }
  }
}
