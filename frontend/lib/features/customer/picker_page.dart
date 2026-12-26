import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../../core/geo/address_search_field.dart';
import '../../core/geo/geo_models.dart';
import '../../core/geo/geo_service.dart';
import '../../core/maps/app_map.dart';
import '../../core/text_limits.dart';
import '../../l10n/l10n.dart';
import '../../models/saved_address.dart';
import '../../providers/auth_provider.dart';
import '../../ui/qd_ui.dart';
import '../account/saved_address_rules.dart';
import 'customer_location.dart';
import 'price_estimate.dart';

/// Max landmark note length, as the old picker dialog and the backend.
const int kAddressNoteMaxLength = kAddressNoteMaxRunes;

/// Full-screen location picker (A-Picker): the map moves under a fixed
/// centre pin, "my location" recentres it, optional address text (job
/// model v2, ≤ 250) and landmark note, and one confirm button that returns
/// a [PickedPlace].
///
/// Without an [initial] place it tries the device location first; when
/// location is denied or off it says so and the customer picks by hand.
///
/// With the address and note fields shown (booking stops), the customer's
/// saved places come first (FE-BE-GAPS, ADR-0028 §2.8): one tap moves the
/// pin there and fills the address text and the note. Old string-only
/// addresses (`frequent_addresses`) fill the text only; the customer still
/// has to move the pin.
///
/// The address and the pin are one thing (ADDR-PIN-LINK): choosing an address
/// moves the pin, moving the pin writes its address, and typed text that is
/// neither cannot be confirmed. Only when the address of the pin cannot be
/// looked up does the typed text stand on its own.
class CustomerPickerPage extends StatefulWidget {
  const CustomerPickerPage({
    super.key,
    required this.title,
    this.initial,
    this.showNote = true,
    this.reverseAddress = false,
    this.lookUpInitial = false,
  });

  final String title;
  final PickedPlace? initial;

  /// The marketplace search-area picker needs no address or landmark note.
  final bool showNote;

  /// Whether moving the pin reverse-geocodes into [PickedPlace.address] even
  /// when [showNote] is false (used by the saved-address pin picker).
  final bool reverseAddress;

  /// Whether an [initial] place without an address gets the address of its
  /// pin on opening. Off for a drop-off, which only starts on the pickup.
  final bool lookUpInitial;

  /// Pushes the picker and returns the confirmed place, or null when the
  /// customer backs out.
  static Future<PickedPlace?> open(
    BuildContext context, {
    required String title,
    PickedPlace? initial,
    bool showNote = true,
    bool reverseAddress = false,
    bool lookUpInitial = false,
  }) =>
      Navigator.of(context).push<PickedPlace>(MaterialPageRoute(
        builder: (_) => CustomerPickerPage(
          title: title,
          initial: initial,
          showNote: showNote,
          reverseAddress: reverseAddress,
          lookUpInitial: lookUpInitial,
        ),
      ));

  @override
  State<CustomerPickerPage> createState() => _CustomerPickerPageState();
}

class _CustomerPickerPageState extends State<CustomerPickerPage> {
  final AppMapController _map = AppMapController();
  late final TextEditingController _note;
  late final TextEditingController _address;
  late final TextEditingController _building;
  late final TextEditingController _floor;
  late final TextEditingController _apartment;
  late AppLatLng _center;
  AppLatLng? _programmaticTarget;
  bool _fromDevice = false;
  bool _locating = false;
  bool _denied = false;

  /// An old string-only address was chosen: it has no pin yet.
  bool _needsPin = false;

  static const double _reverseSkipMeters = 15.0;

  int _pinMoveSeq = 0;
  bool _userTypedSincePin = false;
  bool _reversing = false;
  AppLatLng? _lastReversedPos;
  String? _lastReversedAddress;

  /// The address that belongs to the pin, null when none is known.
  String? _pinAddress;

  /// The pin's address could not be looked up: the customer types it.
  bool _manual = false;

  /// The map is moving under the pin.
  bool _moving = false;

  bool get _wantsAddress => widget.showNote || widget.reverseAddress;

  /// Whether the address text is the pin's (or the lookup is not available).
  bool get _addressMatches =>
      _manual ||
      GeoScope.maybeOf(context) == null ||
      (_pinAddress != null && _address.text.trim() == _pinAddress);

  bool get _canConfirm =>
      !_wantsAddress || (!_moving && !_reversing && _addressMatches);

  @override
  void initState() {
    super.initState();
    final initial = widget.initial;
    _center = initial == null
        ? const AppLatLng(kDefaultLatitude, kDefaultLongitude)
        : AppLatLng(initial.latitude, initial.longitude);
    _fromDevice = initial?.isDeviceLocation ?? false;
    _note = TextEditingController(text: initial?.trimmedNote ?? '');
    _address = TextEditingController(text: initial?.trimmedAddress ?? '');
    _pinAddress = initial?.trimmedAddress;
    _building = TextEditingController(text: initial?.trimmedBuilding ?? '');
    _floor = TextEditingController(text: initial?.trimmedFloor ?? '');
    _apartment = TextEditingController(text: initial?.trimmedApartment ?? '');
    if (initial == null) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _locate());
    } else if (_pinAddress == null) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        // Without a map the pin cannot be moved, so it counts as placed.
        final hasMap =
            AppMapScope.maybeOf(context)?.hasApiKey ?? defaultHasMapsApiKey;
        if (widget.lookUpInitial || !hasMap) _lookUpAddress(_center);
      });
    }
  }

  @override
  void dispose() {
    _note.dispose();
    _address.dispose();
    _building.dispose();
    _floor.dispose();
    _apartment.dispose();
    _map.dispose();
    super.dispose();
  }

  void _moveProgrammatically(AppLatLng target) {
    _programmaticTarget = target;
    _map.move(target);
  }

  void _handleCameraPosition(AppLatLng pos, {required bool isIdle}) {
    final target = _programmaticTarget;
    if (target != null &&
        (pos.latitude - target.latitude).abs() < 1e-5 &&
        (pos.longitude - target.longitude).abs() < 1e-5) {
      if (isIdle) _programmaticTarget = null;
      return;
    }
    if (isIdle) _programmaticTarget = null;
    // The map settling where it already is (on opening, or after a tap) is
    // not a move.
    if (!_moving && _samePoint(pos, _center)) return;
    _center = pos;
    _fromDevice = false;
    // The customer moved the pin: it is placed now.
    if (_needsPin || _moving == isIdle) {
      setState(() {
        _needsPin = false;
        _moving = !isIdle;
      });
    }

    if (isIdle) {
      _userTypedSincePin = false;
      _lookUpAddress(pos);
    }
  }

  static bool _samePoint(AppLatLng a, AppLatLng b) =>
      (a.latitude - b.latitude).abs() < 1e-5 &&
      (a.longitude - b.longitude).abs() < 1e-5;

  /// Writes the address of [pos], asking the server unless the pin is within
  /// [_reverseSkipMeters] of the last point it asked about.
  Future<void> _lookUpAddress(AppLatLng pos) async {
    final seq = ++_pinMoveSeq;
    final last = _lastReversedPos;
    if (last != null &&
        haversineKm(last.latitude, last.longitude, pos.latitude,
                    pos.longitude) *
                1000.0 <=
            _reverseSkipMeters) {
      setState(() {
        _reversing = false;
        _setPinAddress(_lastReversedAddress ?? '');
      });
      return;
    }
    await _reverseAt(pos, seq: seq);
  }

  /// Ties the address text to the pin. An empty [address] means there is none
  /// to be had: what the customer typed stays, the old pin's address goes.
  void _setPinAddress(String address) {
    final old = _pinAddress;
    _manual = address.isEmpty;
    _pinAddress = address.isEmpty ? null : address;
    if (_manual) {
      if (_address.text.trim() == old) _address.clear();
    } else if (!_userTypedSincePin) {
      _address.value = TextEditingValue(
        text: address,
        selection: TextSelection.collapsed(offset: address.length),
      );
    }
  }

  Future<void> _reverseAt(AppLatLng pos, {required int seq}) async {
    if (!_wantsAddress) return;
    final geo = GeoScope.maybeOf(context);
    if (geo == null) return;

    final lang = Localizations.maybeLocaleOf(context)?.languageCode ?? 'en';
    if (mounted) {
      setState(() => _reversing = true);
    }

    try {
      final result = await geo.reverseGeocode(
        latitude: pos.latitude,
        longitude: pos.longitude,
        languageCode: lang,
      );
      if (!mounted) return;
      if (seq != _pinMoveSeq) return;
      final addr = result.address.trim();
      final capped = addr.isEmpty
          ? ''
          : (runeLength(addr) > kAddressTextMaxRunes
              ? String.fromCharCodes(addr.runes.take(kAddressTextMaxRunes))
              : addr);
      _lastReversedPos = pos;
      _lastReversedAddress = capped;
      setState(() {
        _reversing = false;
        _setPinAddress(capped);
      });
    } catch (_) {
      if (!mounted || seq != _pinMoveSeq) return;
      setState(() {
        _reversing = false;
        _setPinAddress('');
      });
    }
  }

  /// Moves the pin to the device. [byTap]: the customer asked for it, so it
  /// replaces an address typed before.
  Future<void> _locate({bool byTap = false}) async {
    if (_locating) return;
    if (byTap) _userTypedSincePin = false;
    setState(() => _locating = true);
    final result = await CustomerLocatorScope.of(context).locate();
    if (!mounted) return;
    setState(() {
      _locating = false;
      final place = result.place;
      if (place == null) {
        _denied = true;
        return;
      }
      _denied = false;
      _fromDevice = true;
      _needsPin = false;
      _moving = false;
      _center = AppLatLng(place.latitude, place.longitude);
    });
    if (result.place != null) {
      if (_map.isReady) {
        _moveProgrammatically(_center);
      }
      if (_wantsAddress) await _lookUpAddress(_center);
    }
  }

  /// The pin and its address were chosen together: a lookup still on its way
  /// no longer counts.
  void _pinWithAddress(AppLatLng at, String address) {
    _pinMoveSeq++;
    _userTypedSincePin = false;
    _center = at;
    _pinAddress = address;
    _manual = false;
    _moving = false;
    _reversing = false;
    _fromDevice = false;
    _needsPin = false;
  }

  void _useSaved(SavedAddress a) {
    setState(() {
      _pinWithAddress(AppLatLng(a.latitude, a.longitude), a.address.trim());
      _address.text = a.address;
      _building.text = a.building ?? '';
      _floor.text = a.floor ?? '';
      _apartment.text = a.apartment ?? '';
      _note.text = a.addressNote;
    });
    if (_map.isReady) _moveProgrammatically(_center);
  }

  void _useLegacy(String text) {
    _pinMoveSeq++;
    setState(() {
      _address.text = text;
      _pinAddress = null;
      _manual = false;
      _reversing = false;
      _needsPin = true;
    });
  }

  void _applySelectedPlace(GeoPlace place) {
    final target = AppLatLng(place.lat, place.lng);
    // The field has already written the chosen address.
    setState(() => _pinWithAddress(target, _address.text.trim()));
    if (_map.isReady) {
      _moveProgrammatically(target);
    }
  }

  void _confirm() {
    Navigator.of(context).pop(PickedPlace(
      latitude: _center.latitude,
      longitude: _center.longitude,
      note: widget.showNote ? _note.text.trim() : null,
      address: _wantsAddress ? _address.text.trim() : null,
      building: widget.showNote ? _building.text.trim() : null,
      floor: widget.showNote ? _floor.text.trim() : null,
      apartment: widget.showNote ? _apartment.text.trim() : null,
      isDeviceLocation: _fromDevice,
    ));
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final c = QdColors.of(context);
    return Scaffold(
      backgroundColor: c.fillMuted,
      body: LayoutBuilder(
        builder: (context, constraints) => Column(
          children: [
            Expanded(
              child: Stack(
                children: [
                  Positioned.fill(
                    child: Listener(
                      onPointerDown: (_) => _programmaticTarget = null,
                      child: AppMap(
                        controller: _map,
                        semanticLabel: widget.title,
                        initialCenter: _center,
                        initialZoom: 15,
                        onMapReady: () {
                          if (_map.center != _center) {
                            _moveProgrammatically(_center);
                          }
                        },
                        onCameraMove: (pos) =>
                            _handleCameraPosition(pos, isIdle: false),
                        onCameraIdle: (pos) =>
                            _handleCameraPosition(pos, isIdle: true),
                      ),
                    ),
                  ),
                  // The pin's tip sits on the map centre.
                  const Positioned.fill(
                    child: IgnorePointer(
                      child: Center(
                        child: Padding(
                          padding: EdgeInsets.only(bottom: QdMapPin.height),
                          child: QdMapPin(key: Key('cust_picker_pin')),
                        ),
                      ),
                    ),
                  ),
                  PositionedDirectional(
                    top: 0,
                    start: 0,
                    end: 0,
                    child: SafeArea(
                      bottom: false,
                      child: Padding(
                        padding: const EdgeInsetsDirectional.fromSTEB(
                            QdSpace.x3, QdSpace.x3, QdSpace.x3, 0),
                        child: Row(
                          children: [
                            QdIconButton(
                              key: const Key('cust_picker_back'),
                              icon: Icons.arrow_back,
                              label: MaterialLocalizations.of(context)
                                  .backButtonTooltip,
                              round: true,
                              onPressed: () => Navigator.of(context).maybePop(),
                            ),
                            const SizedBox(width: QdSpace.x2),
                            Flexible(child: QdMapLabel(label: widget.title)),
                          ],
                        ),
                      ),
                    ),
                  ),
                  PositionedDirectional(
                    end: QdSpace.x3,
                    bottom: QdSpace.x4,
                    child: QdIconButton(
                      key: const Key('cust_picker_my_location'),
                      icon: Icons.my_location,
                      label: l10n.custMyLocation,
                      round: true,
                      loading: _locating,
                      onPressed: () => _locate(byTap: true),
                    ),
                  ),
                ],
              ),
            ),
            ConstrainedBox(
              constraints: BoxConstraints(
                maxHeight: (constraints.maxHeight - 150)
                    .clamp(0.0, constraints.maxHeight),
              ),
              child: QdDockedPanel(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Flexible(
                      child: SingleChildScrollView(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            if (_denied) ...[
                              QdBanner(
                                key: const Key('cust_picker_denied'),
                                tone: QdBannerTone.warning,
                                icon: Icons.location_off_outlined,
                                message: l10n.custLocationDenied,
                                actionLabel: l10n.retry,
                                onAction: () => _locate(byTap: true),
                              ),
                              const SizedBox(height: QdSpace.x3),
                            ],
                            if (widget.showNote) ..._savedPlaces(context),
                            Text(
                              l10n.custPickerHint,
                              style:
                                  QdText.body.copyWith(color: c.textSecondary),
                            ),
                            if (widget.showNote) ...[
                              const SizedBox(height: 14),
                              AddressSearchField(
                                fieldKey: const Key('cust_picker_address'),
                                label: l10n.bookAddressLabel,
                                hint: l10n.bookAddressHint,
                                controller: _address,
                                textInputAction: TextInputAction.next,
                                maxRunes: kAddressTextMaxRunes,
                                onChanged: (_) => _userTypedSincePin = true,
                                onPlaceSelected: _applySelectedPlace,
                                statusHint: _reversing
                                    ? _PinReversingHint(
                                        label: l10n.geoFindingAddress)
                                    : null,
                              ),
                              ListenableBuilder(
                                listenable: _address,
                                builder: (context, _) => _canConfirm ||
                                        _moving ||
                                        _reversing
                                    ? const SizedBox.shrink()
                                    : Padding(
                                        padding:
                                            const EdgeInsetsDirectional.only(
                                                top: QdSpace.x1),
                                        child: Text(
                                          l10n.geoPickOrMove,
                                          key:
                                              const Key('cust_picker_unlinked'),
                                          style: QdText.caption
                                              .copyWith(color: c.warning),
                                        ),
                                      ),
                              ),
                              const SizedBox(height: QdSpace.x3),
                              Row(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Expanded(
                                    child: QdTextField(
                                      key: const Key('cust_picker_building'),
                                      label: l10n.addrBuildingLabel,
                                      hint: l10n.addrBuildingHint,
                                      controller: _building,
                                      textInputAction: TextInputAction.next,
                                      maxRunes: 50,
                                    ),
                                  ),
                                  const SizedBox(width: QdSpace.x2),
                                  Expanded(
                                    child: QdTextField(
                                      key: const Key('cust_picker_floor'),
                                      label: l10n.addrFloorLabel,
                                      hint: l10n.addrFloorHint,
                                      controller: _floor,
                                      textInputAction: TextInputAction.next,
                                      maxRunes: 20,
                                    ),
                                  ),
                                  const SizedBox(width: QdSpace.x2),
                                  Expanded(
                                    child: QdTextField(
                                      key: const Key('cust_picker_apartment'),
                                      label: l10n.addrApartmentLabel,
                                      hint: l10n.addrApartmentHint,
                                      controller: _apartment,
                                      textInputAction: TextInputAction.next,
                                      maxRunes: 20,
                                    ),
                                  ),
                                ],
                              ),
                              const SizedBox(height: QdSpace.x3),
                              QdTextField(
                                key: const Key('cust_picker_note'),
                                label: l10n.custNoteLabel,
                                hint: l10n.custNoteHint,
                                controller: _note,
                                textInputAction: TextInputAction.done,
                                maxRunes: kAddressNoteMaxRunes,
                              ),
                            ] else if (widget.reverseAddress && _reversing) ...[
                              const SizedBox(height: QdSpace.x2),
                              _PinReversingHint(label: l10n.geoFindingAddress),
                            ],
                          ],
                        ),
                      ),
                    ),
                    const SizedBox(height: 14),
                    ListenableBuilder(
                      listenable: _address,
                      builder: (context, _) => QdButton(
                        key: const Key('cust_picker_confirm'),
                        label: l10n.custConfirmPlace,
                        fullWidth: true,
                        onPressed: _canConfirm ? _confirm : null,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  /// "Saved places": the customer's saved addresses, then old
  /// string-only ones. Empty when there are none.
  List<Widget> _savedPlaces(BuildContext context) {
    final l10n = context.l10n;
    final c = QdColors.of(context);
    final user = Provider.of<AuthProvider?>(context)?.user;
    final saved = user?.savedAddresses ?? const <SavedAddress>[];
    final legacy = legacyAddressesOf(user);
    if (saved.isEmpty && legacy.isEmpty) return const [];
    Widget chip(Key key, IconData icon, String label, String semantic,
            VoidCallback onTap) =>
        Padding(
          padding: const EdgeInsetsDirectional.only(end: QdSpace.x2),
          child: Semantics(
            button: true,
            label: semantic,
            excludeSemantics: true,
            child: ActionChip(
              key: key,
              avatar: Icon(icon, size: 18, color: c.textPrimary),
              label: ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 160),
                child: Text(label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: QdText.secondary.copyWith(color: c.textPrimary)),
              ),
              backgroundColor: c.surface,
              side: BorderSide(color: c.borderInput),
              shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(QdRadius.pill)),
              onPressed: onTap,
            ),
          ),
        );
    return [
      Text(l10n.custSavedPlaces,
          style: QdText.secondary
              .copyWith(color: c.textSecondary, fontWeight: FontWeight.w600)),
      const SizedBox(height: QdSpace.x2),
      SingleChildScrollView(
        key: const Key('cust_picker_saved'),
        scrollDirection: Axis.horizontal,
        child: Row(children: [
          for (var i = 0; i < saved.length; i++)
            chip(
              Key('cust_picker_saved_$i'),
              savedLabelKindOf(saved[i].label) == SavedLabelKind.work
                  ? Icons.work_outline
                  : savedLabelKindOf(saved[i].label) == SavedLabelKind.home
                      ? Icons.home_outlined
                      : Icons.location_on_outlined,
              savedLabelText(l10n, saved[i].label),
              l10n.custSavedUse(
                  savedLabelText(l10n, saved[i].label), saved[i].address),
              () => _useSaved(saved[i]),
            ),
          for (var i = 0; i < legacy.length; i++)
            chip(
              Key('cust_picker_legacy_$i'),
              Icons.location_off_outlined,
              legacy[i],
              l10n.custSavedUse(legacy[i], l10n.custSavedNeedsPin),
              () => _useLegacy(legacy[i]),
            ),
        ]),
      ),
      if (_needsPin) ...[
        const SizedBox(height: QdSpace.x2),
        QdBanner(
          key: const Key('cust_picker_needs_pin'),
          tone: QdBannerTone.warning,
          icon: Icons.push_pin_outlined,
          message: l10n.custSavedNeedsPin,
        ),
      ],
      const SizedBox(height: 14),
    ];
  }
}

class _PinReversingHint extends StatelessWidget {
  const _PinReversingHint({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    final c = QdColors.of(context);
    return Row(
      key: const Key('cust_picker_reversing'),
      children: [
        SizedBox(
          width: 12,
          height: 12,
          child: CircularProgressIndicator(
            strokeWidth: 2,
            color: c.gold,
          ),
        ),
        const SizedBox(width: QdSpace.x2),
        Flexible(
          child: Text(
            label,
            style: QdText.caption.copyWith(color: c.textSecondary),
          ),
        ),
      ],
    );
  }
}
