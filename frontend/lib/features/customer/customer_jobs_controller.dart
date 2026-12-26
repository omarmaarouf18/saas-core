import 'package:flutter/foundation.dart';

import '../../models/job.dart';
import '../../providers/marketplace_provider.dart';
import 'customer_location.dart';

/// Where the newest of [jobs] was picked up, with its address; null without
/// orders. Used when the device location is unknown.
PickedPlace? newestPickupOf(Iterable<Job> jobs) {
  Job? newest;
  for (final j in jobs) {
    if (j.location.address == null || j.createdAt == null) continue;
    if (newest == null || j.createdAt!.isAfter(newest.createdAt!)) newest = j;
  }
  final at = newest?.location;
  if (at == null) return null;
  return PickedPlace(
    latitude: at.latitude,
    longitude: at.longitude,
    note: at.addressNote,
    address: at.address,
    building: at.building,
    floor: at.floor,
    apartment: at.apartment,
  );
}

/// Load state of the customer's orders for the redesigned shell. The list
/// itself stays in [MarketplaceProvider.customerJobs]; this only tracks
/// loading / error for Home and My Orders, because the provider shares one
/// `isLoading` / `error` between services, booking and jobs.
class CustomerJobsController extends ChangeNotifier {
  CustomerJobsController(this._marketplace, this._token);

  final MarketplaceProvider _marketplace;
  final String? Function() _token;

  bool _loading = false;
  bool _loaded = false;
  String? _error;
  int _generation = 0;
  bool _disposed = false;

  bool get loading => _loading;

  /// Nothing worth showing yet: before the first answer, or while retrying
  /// after a failure. A refresh of a list that loaded fine is quiet.
  bool get waiting => !_loaded || (_loading && _error != null);

  /// True once a fetch has finished (successfully or not).
  bool get loaded => _loaded;
  String? get error => _error;
  List<Job> get jobs => _marketplace.customerJobs;

  Future<void> refresh() async {
    final token = _token();
    final gen = ++_generation;
    // [error] stays until the answer: a retry must not blink "no orders"
    // between two failures.
    _loading = true;
    notifyListeners();
    await _marketplace.fetchCustomerJobs(token);
    // A newer refresh owns the state.
    if (_disposed || gen != _generation) return;
    _error = _marketplace.error;
    _loading = false;
    _loaded = true;
    notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    super.dispose();
  }
}
