import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/api_client.dart';
import 'package:frontend/core/app_version.dart';

/// FE-CLEANUP item 5: the version the app reports (ADR-0018 gate) follows
/// pubspec.yaml, and the release workflow builds what the docs promise.
void main() {
  String pubspecSemver() {
    final line = File('pubspec.yaml')
        .readAsLinesSync()
        .firstWhere((l) => l.startsWith('version:'));
    return line.split(':').last.trim().split('+').first;
  }

  test('default X-App-Version is the pubspec semver, 3.0.0', () {
    expect(pubspecSemver(), '3.0.0');
    expect(kAppVersion, pubspecSemver());
    expect(ApiClient(appVersion: kAppVersion).appVersion, '3.0.0');
  });

  test('build-apk.yml: three apps, pinned Flutter, per-ABI + universal', () {
    final wf = File('.github/workflows/build-apk.yml').readAsStringSync();
    expect(wf, contains("FLUTTER_VERSION: '3.44.9'"));
    expect(wf, contains(r'flutter-version: ${{ env.FLUTTER_VERSION }}'));
    expect(wf, contains('--split-per-abi'));
    // Run number x 10: the store channel uses the numbers between
    // (SHOREBIRD-1), so the two channels never make the same version.
    expect(wf, contains(r'BUILD_NUMBER=$(( GITHUB_RUN_NUMBER * 10 ))'));
    expect(
        wf, contains(r'--build-number=${{ steps.vars.outputs.build_number }}'));
    expect(wf, contains('--dart-define=APP_VERSION='));
    // SPLIT-APPS (ADR-0030): one build per flavor, each with its APP_CLIENT.
    expect(wf, contains('for CLIENT in customer console employees'));
    expect(wf, contains(r'--flavor "$CLIENT"'));
    expect(wf, contains(r'--dart-define=APP_CLIENT="$CLIENT"'));
    expect(wf, contains(r'app-$CLIENT-release.apk'));
    expect(wf, contains(r'app-$ABI-$CLIENT-release.apk'));
    for (final abi in ['armeabi-v7a', 'arm64-v8a']) {
      expect(wf, contains('"$abi":'), reason: 'apk_urls.$abi');
      for (final name in ['waddify', 'waddify-console', 'waddify-employees']) {
        expect(wf, contains('$name-$abi.apk'), reason: '$name $abi');
      }
    }
    // Phones only (APK-SIZE): x86_64 was a third of the universal APK.
    expect(wf, contains('PLATFORMS=android-arm,android-arm64'));
    expect('--target-platform "\$PLATFORMS"'.allMatches(wf), hasLength(3));
    expect(wf, isNot(contains('x86_64"')));
    // apk_url (the website's default download) is the universal
    // app-release.apk (a plain, non-split build), the same file the
    // api-gateway update gate links: split APKs have higher version codes,
    // so a phone with a split could not install the gate's update.
    expect(wf, contains(r'apk_url=${BASE}/app-release.apk'));
    expect(wf, isNot(contains(r'apk_url=${BASE}/app-arm64-v8a-release.apk')));
    expect(wf, contains(r'flutter build apk --release --target-platform'));
    // app-release.apk stays the legacy channel: a copy of the customer app.
    expect(wf, contains('cp dist/waddify.apk dist/app-release.apk'));
    expect(wf, contains('"universal":'));
    expect(wf,
        isNot(contains('app-arm64-v8a-release.apk" "\$OUT/app-release.apk"')));
    expect(wf, contains('"full_version":'));
    expect(wf, contains('repositories: logiclink'));
    expect(wf, contains('omarmaarouf18/logiclink.git'));
  });
}
