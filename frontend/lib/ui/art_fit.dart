import 'dart:math' as math;

import 'package:flutter/widgets.dart';

/// Scale of a drawing that sits above [content] on a full page, for a drawing
/// made for a phone 390 dp wide.
///
/// As large as the [width] allows, less when the content needs the height,
/// and never under [least]; only then does the page scroll.
///
/// - [height]: height of the drawing at scale 1.
/// - [gaps]: other fixed space on the page, above and below.
///
/// Take [screen] from above the page's Scaffold: inside it the height of the
/// bottom bar goes away while the keyboard is open, and the drawing would
/// grow.
double qdArtScale({
  required MediaQueryData screen,
  required double width,
  required double height,
  required double content,
  required double least,
  double gaps = 0,
}) {
  final wide = qdArtWidthScale(width);
  final left = screen.size.height - screen.viewPadding.bottom - gaps - content;
  return (left / height).clamp(math.min(wide, least), wide);
}

/// The largest scale of a drawing on a page [width] wide.
double qdArtWidthScale(double width) => (width / 390).clamp(0.82, 1.15);
