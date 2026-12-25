import 'dart:convert';
import 'dart:math' as math;

import 'package:flutter/foundation.dart';
import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../ui/qd_ui.dart';
import 'app_map_types.dart';
import 'map_marker_renderer.dart';
import 'waddify_map_style.dart';

/// TRIAL BUILDS ONLY. Address of the trial server's map page
/// (`frontend/trial/trial_map.html`), which draws Google's map with the Maps
/// JavaScript API. The key stays on that server: neither the app nor its build
/// ever holds it. Empty in every other build.
const String kTrialMapUrl = String.fromEnvironment('TRIAL_MAP_URL');

/// The page's message for the whole map: what to draw and how it behaves.
@visibleForTesting
Map<String, Object?> trialMapState(
  AppMapConfig config, {
  required String style,
  required String? Function(AppMarkerIcon icon) iconFor,
}) {
  return {
    'type': 'state',
    'interactive': config.interactive,
    'style': style,
    'inset': [
      config.padding.top,
      config.padding.right,
      config.padding.bottom,
      config.padding.left,
    ],
    'markers': [
      for (final m in config.markers)
        if (iconFor(m.icon) case final icon?)
          {
            'id': m.id,
            'lat': m.position.latitude,
            'lng': m.position.longitude,
            'icon': icon,
            'w': m.icon.size.width,
            'h': m.icon.size.height,
            'ax': m.anchor.dx,
            'ay': m.anchor.dy,
            'title': m.semanticLabel?.trim() ?? '',
            'tap': m.onTap != null,
          },
    ],
    'lines': [
      for (final p in config.polylines)
        {
          'id': p.id,
          'points': [
            for (final pt in p.points) [pt.latitude, pt.longitude],
          ],
          'color':
              '#${(p.color.toARGB32() & 0xFFFFFF).toRadixString(16).padLeft(6, '0')}',
          'width': p.width,
        },
    ],
  };
}

/// Google's map in an Android WebView, with the same behaviour as the native
/// map in `AppMap`.
class TrialJsMapHost extends StatefulWidget {
  const TrialJsMapHost({
    super.key,
    required this.config,
    required this.controller,
    this.url = kTrialMapUrl,
  });

  final AppMapConfig config;
  final AppMapController controller;
  final String url;

  @override
  State<TrialJsMapHost> createState() => _TrialJsMapHostState();
}

class _TrialJsMapHostState extends State<TrialJsMapHost>
    implements AppMapHandle {
  final Map<Object, String> _icons = {};
  final Set<Object> _drawing = {};
  MethodChannel? _channel;
  bool _ready = false;
  String? _lastState;
  late AppLatLng _center = widget.config.initialCenter;
  late double _zoom = widget.config.initialZoom;

  @override
  AppLatLng get center => _center;

  @override
  double get zoom => _zoom;

  @override
  void didUpdateWidget(TrialJsMapHost oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (_ready && oldWidget.controller != widget.controller) {
      oldWidget.controller.detach(this);
      widget.controller.attach(this);
    }
  }

  @override
  void dispose() {
    widget.controller.detach(this);
    _channel?.setMethodCallHandler(null);
    super.dispose();
  }

  Future<void> _send(Map<String, Object?> message) async {
    try {
      await _channel?.invokeMethod<void>('send', jsonEncode(message));
    } on PlatformException catch (e) {
      debugPrint('Trial map: ${e.code}');
    }
  }

  @override
  void move(AppLatLng target, {double? zoom}) {
    _center = target;
    _zoom = zoom ?? _zoom;
    _send({
      'type': 'move',
      'lat': target.latitude,
      'lng': target.longitude,
      'zoom': _zoom,
    });
  }

  @override
  void fitBounds(List<AppLatLng> points, {required EdgeInsets padding}) {
    if (points.isEmpty) return;
    final lats = points.map((p) => p.latitude);
    final lngs = points.map((p) => p.longitude);
    final south = lats.reduce(math.min), north = lats.reduce(math.max);
    final west = lngs.reduce(math.min), east = lngs.reduce(math.max);
    if (north - south < 1e-6 && east - west < 1e-6) {
      move(points.first, zoom: 15);
      return;
    }
    _send({
      'type': 'fit',
      'south': south,
      'west': west,
      'north': north,
      'east': east,
      'padding': [padding.top, padding.right, padding.bottom, padding.left],
    });
  }

  @override
  void zoomBy(double delta) {
    _zoom = (_zoom + delta).clamp(2.0, 21.0);
    _send({'type': 'zoom', 'zoom': _zoom});
  }

  void _onCreated(int id) {
    _channel = MethodChannel('waddify/trial_map_$id')
      ..setMethodCallHandler((call) async {
        if (!mounted || call.method != 'event') return;
        final event = jsonDecode(call.arguments as String);
        if (event is Map<String, dynamic>) _onEvent(event);
      });
    _channel!.invokeMethod<void>('load', widget.url);
  }

  void _onEvent(Map<String, dynamic> event) {
    if (event case {'lat': final num lat, 'lng': final num lng}) {
      _center = AppLatLng(lat.toDouble(), lng.toDouble());
    }
    if (event case {'zoom': final num zoom}) _zoom = zoom.toDouble();
    final config = widget.config;
    switch (event['type']) {
      case 'loaded':
        _ready = true;
        _lastState = null;
        _center = config.initialCenter;
        _zoom = config.initialZoom;
        widget.controller.attach(this);
        move(_center, zoom: _zoom);
        setState(() {});
        if (config.initialBounds case final bounds? when bounds.length >= 2) {
          fitBounds(bounds, padding: config.initialBoundsPadding);
        }
        config.onMapReady?.call();
      case 'moveStart':
        config.onCameraMoveStarted?.call();
      case 'move':
        config.onCameraMove?.call(_center);
      case 'idle':
        config.onCameraIdle?.call(_center);
      case 'tap':
        config.onTap?.call(_tapped(event));
      case 'marker':
        for (final m in config.markers) {
          if (m.id == event['id']) m.onTap?.call();
        }
      case 'error':
        debugPrint('Trial map: ${event['message']}');
    }
  }

  AppLatLng _tapped(Map<String, dynamic> event) => AppLatLng(
        (event['tapLat'] as num).toDouble(),
        (event['tapLng'] as num).toDouble(),
      );

  String? _iconFor(AppMarkerIcon icon, QdColors c) {
    final key = Object.hash(icon, c.surface.toARGB32(), c.gold.toARGB32(),
        c.navy.toARGB32(), c.onNavy.toARGB32());
    final known = _icons[key];
    if (known == null && _drawing.add(key)) _draw(key, icon, c);
    return known;
  }

  Future<void> _draw(Object key, AppMarkerIcon icon, QdColors c) async {
    try {
      final Uint8List png = await renderAppMarkerPng(icon, c);
      if (!mounted) return;
      setState(
          () => _icons[key] = 'data:image/png;base64,${base64Encode(png)}');
    } on Exception catch (e) {
      debugPrint('Trial map: marker ${icon.kind.name} failed: $e');
    }
  }

  @override
  Widget build(BuildContext context) {
    final c = QdColors.of(context);
    final dark = Theme.of(context).brightness == Brightness.dark;
    final state = trialMapState(
      widget.config,
      style: widget.config.mapStyle ??
          (dark ? waddifyDarkMapStyle : waddifyLightMapStyle),
      iconFor: (icon) => _iconFor(icon, c),
    );
    if (_ready) {
      final encoded = jsonEncode(state);
      if (encoded != _lastState) {
        _lastState = encoded;
        _send(state);
      }
    }
    return AndroidView(
      viewType: 'waddify/trial_map',
      onPlatformViewCreated: _onCreated,
      gestureRecognizers: {
        if (widget.config.interactive)
          const Factory<OneSequenceGestureRecognizer>(
              EagerGestureRecognizer.new),
      },
    );
  }
}
