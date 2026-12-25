import 'package:flutter/services.dart';

/// The app's two vibrations. Both follow the phone's own vibration setting.
abstract final class Haptics {
  /// An action went through (order booked, order picked up, delivered).
  static void done() => HapticFeedback.mediumImpact();

  /// Something needs an answer now (a new job offer).
  static void attention() => HapticFeedback.vibrate();
}
