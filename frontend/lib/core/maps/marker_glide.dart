import 'package:flutter/widgets.dart';
import 'package:latlong2/latlong.dart' as ll;

import '../../ui/motion.dart';
import 'app_map_types.dart';

/// Slides one map marker from its last position to each new one
/// (MOTION-1). The courier's phone reports a point every 10 m or more, so
/// without this the marker jumps. A move longer than [maxGlideMeters] (the
/// socket was away for a while) jumps, since a slide would draw a trip that
/// was not driven. With motion off every move jumps.
class MarkerGlide extends StatefulWidget {
  const MarkerGlide({
    super.key,
    required this.id,
    required this.target,
    required this.builder,
    this.duration = const Duration(milliseconds: 1000),
  });

  /// Whose marker this is; another one starts at its own place.
  final String? id;

  /// The latest known position; null when there is none.
  final AppLatLng? target;
  final Widget Function(BuildContext context, AppLatLng? shown) builder;
  final Duration duration;

  static const double maxGlideMeters = 400;

  /// The native map gets a new marker position at most this often.
  static const Duration minStep = Duration(milliseconds: 50);

  @override
  State<MarkerGlide> createState() => _MarkerGlideState();
}

class _MarkerGlideState extends State<MarkerGlide>
    with SingleTickerProviderStateMixin {
  late final AnimationController _c;
  late AppLatLng? _shown = widget.target;
  AppLatLng? _from;
  Duration _lastStep = Duration.zero;

  @override
  void initState() {
    super.initState();
    _c = AnimationController(vsync: this, duration: widget.duration)
      ..addListener(_tick);
  }

  @override
  void didUpdateWidget(MarkerGlide old) {
    super.didUpdateWidget(old);
    final target = widget.target;
    if (target == old.target && widget.id == old.id) return;
    final from = _shown;
    if (widget.id != old.id ||
        from == null ||
        target == null ||
        QdMotion.off(context) ||
        _far(from, target)) {
      _c.stop();
      _shown = target;
      return;
    }
    _from = from;
    _lastStep = Duration.zero;
    _c.forward(from: 0);
  }

  bool _far(AppLatLng a, AppLatLng b) =>
      const ll.Distance().as(
          ll.LengthUnit.Meter,
          ll.LatLng(a.latitude, a.longitude),
          ll.LatLng(b.latitude, b.longitude)) >
      MarkerGlide.maxGlideMeters;

  void _tick() {
    final from = _from;
    final to = widget.target;
    if (from == null || to == null) return;
    final now = _c.lastElapsedDuration ?? Duration.zero;
    if (_c.value < 1 && now - _lastStep < MarkerGlide.minStep) return;
    _lastStep = now;
    final t = _c.value;
    setState(() => _shown = t >= 1
        ? to
        : AppLatLng(from.latitude + (to.latitude - from.latitude) * t,
            from.longitude + (to.longitude - from.longitude) * t));
  }

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => widget.builder(context, _shown);
}
