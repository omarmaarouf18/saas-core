import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/core/maps/app_map.dart';
import 'package:frontend/core/maps/trial_js_map.dart';
import 'package:frontend/ui/qd_ui.dart';

void main() {
  testWidgets('draws, moves and reports like the native map', (tester) async {
    final messenger = tester.binding.defaultBinaryMessenger;
    final sent = <Map<String, dynamic>>[];
    String? loadedUrl;
    late String channelName;

    messenger.setMockMethodCallHandler(SystemChannels.platform_views,
        (call) async {
      if (call.method != 'create') return null;
      channelName = 'waddify/trial_map_${(call.arguments as Map)['id']}';
      messenger.setMockMethodCallHandler(MethodChannel(channelName),
          (call) async {
        if (call.method == 'load') loadedUrl = call.arguments as String;
        if (call.method == 'send') {
          sent.add(
              jsonDecode(call.arguments as String) as Map<String, dynamic>);
        }
        return null;
      });
      return 1;
    });
    addTearDown(() => messenger.setMockMethodCallHandler(
        SystemChannels.platform_views, null));

    Future<void> event(Map<String, Object?> e) async {
      await messenger.handlePlatformMessage(
        channelName,
        const StandardMethodCodec()
            .encodeMethodCall(MethodCall('event', jsonEncode(e))),
        (_) {},
      );
      await tester.pump();
    }

    final map = AppMapController();
    final idles = <AppLatLng>[];
    var ready = 0, taps = 0;
    await tester.pumpWidget(MaterialApp(
      theme: qdLightTheme,
      home: Center(
        child: SizedBox(
          width: 300,
          height: 200,
          child: TrialJsMapHost(
            url: 'http://laptop.test/map',
            controller: map,
            config: AppMapConfig(
              initialCenter: const AppLatLng(31.04, 31.37),
              initialZoom: 15,
              initialBounds: null,
              initialBoundsPadding: EdgeInsets.zero,
              markers: [
                AppMapMarker(
                  id: 'dropoff',
                  position: const AppLatLng(31.05, 31.39),
                  icon: const AppMarkerIcon.dropoffSquare(),
                  onTap: () => taps++,
                ),
              ],
              polylines: const [
                AppMapPolyline(
                  id: 'route',
                  points: [AppLatLng(31.04, 31.37), AppLatLng(31.05, 31.39)],
                  color: Color(0xFF0E7C7B),
                ),
              ],
              interactive: true,
              rotateEnabled: false,
              padding: const EdgeInsets.only(bottom: 24),
              mapStyle: null,
              semanticLabel: null,
              onMapReady: () => ready++,
              onCameraMoveStarted: null,
              onCameraMove: null,
              onCameraIdle: idles.add,
              onTap: null,
            ),
          ),
        ),
      ),
    ));
    await tester.pumpAndSettle();
    expect(loadedUrl, 'http://laptop.test/map');
    expect(map.isReady, isFalse);

    await event({'type': 'loaded'});
    // Rasterizing the marker needs real async work.
    await tester.runAsync(
        () => Future<void>.delayed(const Duration(milliseconds: 200)));
    await tester.pump();

    expect(ready, 1);
    expect(map.isReady, isTrue);
    expect(sent.first, containsPair('type', 'move'));
    final state = sent.lastWhere((m) => m['type'] == 'state');
    expect(state['inset'], [0, 0, 24, 0]);
    expect((state['lines'] as List).single['color'], '#0e7c7b');
    expect((state['lines'] as List).single['points'], hasLength(2));
    expect((state['markers'] as List).single['icon'],
        startsWith('data:image/png;base64,'));

    await event({'type': 'idle', 'lat': 31.1, 'lng': 31.2, 'zoom': 13.5});
    expect(idles, [const AppLatLng(31.1, 31.2)]);
    expect(map.center, const AppLatLng(31.1, 31.2));
    expect(map.zoom, 13.5);

    await event({'type': 'marker', 'id': 'dropoff'});
    expect(taps, 1);

    sent.clear();
    map.fitBounds(const [AppLatLng(31.04, 31.39), AppLatLng(31.06, 31.37)]);
    await tester.pump();
    expect(sent.single, containsPair('north', 31.06));
    expect(sent.single, containsPair('west', 31.37));
  });
}
