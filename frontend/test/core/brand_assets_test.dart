import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/ui/tokens.dart';

/// Native brand assets that no Dart code reads, so nothing else notices when
/// they drift from the palette or an icon file goes missing.
void main() {
  String hex(int argb) =>
      '#${(argb & 0xFFFFFF).toRadixString(16).padLeft(6, '0').toUpperCase()}';

  test('Android notification accent and splash use the app palette', () {
    final colors =
        File('android/app/src/main/res/values/colors.xml').readAsStringSync();
    expect(
        colors,
        contains('name="notification_accent">'
            '${hex(QdColors.light.gold.toARGB32())}<'));
    expect(
        colors,
        contains('name="splash_background">'
            '${hex(QdColors.light.navy.toARGB32())}<'));
  });

  test('the native launch screens are plain, without an icon', () {
    const res = 'android/app/src/main/res';
    for (final dir in ['drawable', 'drawable-v21']) {
      final xml = File('$res/$dir/launch_background.xml').readAsStringSync();
      expect(xml, contains('@color/splash_background'));
      expect(xml, isNot(contains('<bitmap')));
    }
    // Android 12+ would show the launcher icon without one of its own.
    for (final dir in ['values-v31', 'values-night-v31']) {
      expect(
          File('$res/$dir/styles.xml').readAsStringSync(),
          contains('name="android:windowSplashScreenAnimatedIcon">'
              '@android:color/transparent<'));
    }
    expect(
        File('ios/Runner/Base.lproj/LaunchScreen.storyboard')
            .readAsStringSync(),
        isNot(contains('<imageView')));
  });

  test('each iOS app has its own complete icon set', () {
    final project =
        File('ios/Runner.xcodeproj/project.pbxproj').readAsStringSync();
    for (final set in ['AppIcon', 'AppIcon-console', 'AppIcon-employees']) {
      final dir = 'ios/Runner/Assets.xcassets/$set.appiconset';
      final contents = jsonDecode(File('$dir/Contents.json').readAsStringSync())
          as Map<String, dynamic>;
      for (final image in contents['images'] as List<dynamic>) {
        final name = (image as Map<String, dynamic>)['filename'] as String;
        expect(File('$dir/$name').existsSync(), isTrue, reason: '$dir/$name');
      }
      if (set != 'AppIcon') {
        expect('APPICON_NAME = "$set";'.allMatches(project).length, 3);
      }
    }
  });
}
