import 'package:flutter_test/flutter_test.dart';

/// Runs the tests of this file as on a phone with animations removed
/// (MOTION-1). For goldens: a picture is taken of the resting look, not of
/// a moment inside a pulse.
void useStillMotion() {
  final binding = TestWidgetsFlutterBinding.ensureInitialized();
  setUp(() => binding.platformDispatcher.accessibilityFeaturesTestValue =
      const FakeAccessibilityFeatures(disableAnimations: true));
  tearDown(binding.platformDispatcher.clearAccessibilityFeaturesTestValue);
}
