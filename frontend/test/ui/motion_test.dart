import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/ui/qd_ui.dart';

import 'qd_harness.dart';

/// MOTION-1: what moves, that it ends where it should, and that it is off
/// when the phone asks for less motion.
void main() {
  Widget still(Widget child) => Builder(
      builder: (context) => MediaQuery(
          data: MediaQuery.of(context).copyWith(disableAnimations: true),
          child: child));

  group('QdBeat', () {
    late List<double> seen;
    Widget beat() => QdBeat(
          beat: const Duration(milliseconds: 400),
          rest: const Duration(milliseconds: 200),
          builder: (_, t, __) {
            seen.add(t);
            return const SizedBox();
          },
        );
    setUp(() => seen = []);

    testWidgets('beats, rests without frames, beats again', (tester) async {
      await tester.pumpWidget(qdApp(beat()));
      await tester.pump(const Duration(milliseconds: 200));
      expect(seen.last, closeTo(0.5, 0.05));
      await tester.pump(const Duration(milliseconds: 210));
      await tester.pump();
      expect(seen.last, 1);
      expect(tester.binding.transientCallbackCount, 0);
      await tester.pump(const Duration(milliseconds: 200));
      await tester.pump(const Duration(milliseconds: 100));
      expect(seen.last, inExclusiveRange(0, 1));
    });

    testWidgets('never starts with motion off', (tester) async {
      await tester.pumpWidget(qdApp(still(beat())));
      await tester.pump(const Duration(seconds: 2));
      expect(seen.toSet(), {0.0});
    });
  });

  testWidgets('a held button shrinks and comes back', (tester) async {
    await tester.pumpWidget(qdApp(QdButton(label: 'Go', onPressed: () {})));
    double scale() =>
        tester.widget<AnimatedScale>(find.byType(AnimatedScale)).scale;
    final hold = await tester.startGesture(tester.getCenter(find.text('Go')));
    await tester.pump(const Duration(milliseconds: 200));
    expect(scale(), 0.97);
    await hold.up();
    await tester.pumpAndSettle();
    expect(scale(), 1);
  });

  testWidgets('a disabled button does not', (tester) async {
    await tester
        .pumpWidget(qdApp(const QdButton(label: 'Go', onPressed: null)));
    final hold = await tester.startGesture(tester.getCenter(find.text('Go')));
    await tester.pump(const Duration(milliseconds: 200));
    expect(tester.widget<AnimatedScale>(find.byType(AnimatedScale)).scale, 1);
    await hold.up();
  });

  group('QdExpandRoute', () {
    Future<void> open(WidgetTester tester, {bool off = false}) async {
      await tester.pumpWidget(MaterialApp(
        theme: qdLightTheme,
        builder: (_, child) => off ? still(child!) : child!,
        home: Scaffold(
          body: Align(
            alignment: Alignment.center,
            child: Builder(
              builder: (context) => SizedBox(
                width: 200,
                height: 80,
                child: TextButton(
                  onPressed: () =>
                      Navigator.of(context).push(QdExpandRoute<void>(
                    from: QdExpandRoute.rectOf(context),
                    builder: (_) =>
                        Scaffold(key: const Key('page'), appBar: AppBar()),
                  )),
                  child: const Text('card'),
                ),
              ),
            ),
          ),
        ),
      ));
      await tester.tap(find.text('card'));
      await tester.pump();
      // The navigator lays a new page out unseen for one frame.
      await tester.pump();
    }

    Rect grown(WidgetTester tester) => tester.getRect(find
        .ancestor(
            of: find.byKey(const Key('page')), matching: find.byType(ClipRRect))
        .first);

    testWidgets('grows from the card to the full page and back',
        (tester) async {
      await open(tester);
      expect(grown(tester).size, const Size(200, 80));
      await tester.pump(const Duration(milliseconds: 210));
      final mid = grown(tester);
      expect(mid.width, inExclusiveRange(200, 800));
      await tester.pumpAndSettle();
      expect(tester.getRect(find.byKey(const Key('page'))),
          const Rect.fromLTWH(0, 0, 800, 600));
      await tester.tap(find.byType(BackButton));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('page')), findsNothing);
      expect(find.text('card'), findsOneWidget);
    });

    testWidgets('is the plain page change with motion off', (tester) async {
      await open(tester, off: true);
      await tester.pump(const Duration(milliseconds: 50));
      expect(
          find.ancestor(
              of: find.byKey(const Key('page')),
              matching: find.byType(OverflowBox)),
          findsNothing);
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('page')), findsOneWidget);
    });
  });
}
