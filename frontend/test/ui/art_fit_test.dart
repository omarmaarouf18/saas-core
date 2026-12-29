import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/ui/qd_ui.dart';

void main() {
  double scale(Size size, {double content = 400, double bar = 48}) =>
      qdArtScale(
        screen: MediaQueryData(
            size: size, viewPadding: EdgeInsets.only(bottom: bar)),
        width: size.width,
        height: 300,
        content: content,
        gaps: 20,
        least: 0.5,
      );

  test('as large as the width allows when there is room', () {
    expect(scale(const Size(390, 900)), 1);
    expect(scale(const Size(360, 900)), 360 / 390);
    expect(scale(const Size(800, 1280)), 1.15);
  });

  test('takes exactly the height that the content leaves', () {
    // 700 - 48 - 20 - 400 = 232.
    expect(scale(const Size(390, 700)), 232 / 300);
    expect(scale(const Size(390, 700), bar: 0), 280 / 300);
  });

  test('stops at the smallest size', () {
    expect(scale(const Size(390, 500)), 0.5);
    expect(scale(const Size(390, 700), content: 2000), 0.5);
  });
}
