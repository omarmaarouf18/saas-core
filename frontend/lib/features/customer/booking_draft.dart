import 'package:flutter/widgets.dart';

import 'customer_location.dart';

/// What the customer filled in on the booking page. The marketplace keeps
/// one, so going back to choose another company does not lose the drop-off,
/// the recipient or the package. Whoever creates it disposes it.
class BookingDraft {
  /// The pickup the draft started from; a different one (the customer moved
  /// the search area) replaces [pickup].
  PickedPlace? startedFrom;
  PickedPlace? pickup;
  PickedPlace? dropoff;

  /// "Someone else" receives it; false = "I am the recipient" (default).
  bool someoneElse = false;
  final recipientName = TextEditingController();
  final recipientPhone = TextEditingController();
  final recipientNotes = TextEditingController();
  String? packageSize;
  final packageNotes = TextEditingController();

  void dispose() {
    recipientName.dispose();
    recipientPhone.dispose();
    recipientNotes.dispose();
    packageNotes.dispose();
  }
}
