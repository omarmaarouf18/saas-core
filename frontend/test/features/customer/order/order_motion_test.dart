import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/maps/app_map_types.dart';
import 'package:frontend/core/maps/marker_glide.dart';
import 'package:frontend/features/customer/order/delivered_moment.dart';
import 'package:frontend/models/job.dart';

import '../../../ui/qd_harness.dart';

/// MOTION-1: the courier's marker and the delivered moment.
void main() {
  Widget still(Widget child) => Builder(
      builder: (context) => MediaQuery(
          data: MediaQuery.of(context).copyWith(disableAnimations: true),
          child: child));

  group('MarkerGlide', () {
    const a = AppLatLng(30, 31);
    const near = AppLatLng(30.001, 31);
    const far = AppLatLng(30.1, 31);
    AppLatLng? shown;

    Future<void> show(WidgetTester tester, AppLatLng? target,
        {String id = 'c1', bool off = false}) {
      final glide = MarkerGlide(
        id: id,
        target: target,
        builder: (_, at) {
          shown = at;
          return const SizedBox();
        },
      );
      return tester.pumpWidget(qdApp(off ? still(glide) : glide));
    }

    testWidgets('slides to the next point and ends on it', (tester) async {
      await show(tester, a);
      expect(shown, a);
      await show(tester, near);
      await tester.pump(const Duration(milliseconds: 500));
      expect(shown!.latitude, closeTo(30.0005, 0.0001));
      await tester.pumpAndSettle();
      expect(shown, near);
    });

    testWidgets('a new point mid-slide goes on from there', (tester) async {
      await show(tester, a);
      await show(tester, near);
      await tester.pump(const Duration(milliseconds: 500));
      final mid = shown!.latitude;
      await show(tester, const AppLatLng(30.002, 31));
      expect(shown!.latitude, mid);
      await tester.pumpAndSettle();
      expect(shown, const AppLatLng(30.002, 31));
    });

    testWidgets('jumps when far, for another courier, or with motion off',
        (tester) async {
      await show(tester, a);
      await show(tester, far);
      expect(shown, far);
      await show(tester, a);
      await show(tester, near, id: 'c2');
      expect(shown, near);
      await tester.pumpWidget(const SizedBox());
      await show(tester, a, off: true);
      await show(tester, near, off: true);
      expect(shown, near);
    });
  });

  group('delivered moment', () {
    final now = DateTime(2026, 12, 28, 15);
    Job delivered(String id, DateTime at) => Job(
          id: id,
          ownerId: 'o',
          userId: 'u',
          serviceId: 's',
          status: 'completed',
          location: JobLocation(latitude: 30, longitude: 31),
          paymentMethod: 'cod',
          statusHistory: [
            JobStatusHistoryEntry(status: 'completed', at: at),
          ],
        );
    setUp(resetDeliveredMoments);

    test('once per order, only when it was just delivered', () {
      final fresh = delivered('a', now.subtract(const Duration(minutes: 5)));
      expect(takeDeliveredMoment(fresh, now), isTrue);
      expect(takeDeliveredMoment(fresh, now), isFalse);
      final old = delivered('b', now.subtract(const Duration(days: 2)));
      expect(takeDeliveredMoment(old, now), isFalse);
    });

    testWidgets('plays, then rests; nothing moves for an old order',
        (tester) async {
      await tester.pumpWidget(
          qdApp(DeliveredMoment(job: delivered('a', now), now: now)));
      expect(tester.binding.transientCallbackCount, greaterThan(0));
      await tester.pumpAndSettle();
      expect(find.byIcon(Icons.check), findsOneWidget);

      await tester.pumpWidget(const SizedBox());
      await tester.pumpWidget(
          qdApp(DeliveredMoment(job: delivered('a', now), now: now)));
      expect(tester.binding.transientCallbackCount, 0);
    });
  });
}
