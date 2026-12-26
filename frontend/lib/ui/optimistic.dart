import 'package:flutter/material.dart';

/// Shows an action at once, confirms it with the server behind the scenes,
/// and takes it back with a short line and a retry when the server refuses.
///
/// One pattern for the three apps. Use it only for actions that are easy to
/// take back (rating, reading or removing notifications). Booking, accepting
/// an order, delivery and anything with cash wait for the server instead.
///
/// - [apply] shows the action, [undo] takes it back. Both are optional: a
///   provider that updates its own list and rolls it back does that itself.
/// - [send] throws when the action did not go through.
/// - [alreadyDone] turns an error into success ("already rated").
/// - [failed] is the line shown after [undo].
///
/// [messenger] is taken before anything closes, so the line still shows when
/// the page that started the action is gone. Returns whether it went through.
Future<bool> runOptimistic({
  required ScaffoldMessengerState? messenger,
  required String retryLabel,
  required Future<void> Function() send,
  required String Function(Object error) failed,
  VoidCallback? apply,
  VoidCallback? undo,
  bool Function(Object error)? alreadyDone,
}) async {
  apply?.call();
  try {
    await send();
    return true;
  } catch (e) {
    if (alreadyDone?.call(e) ?? false) return true;
    undo?.call();
    if (messenger != null && messenger.mounted) {
      messenger
        ..hideCurrentSnackBar()
        ..showSnackBar(SnackBar(
          key: const Key('optimistic_failed'),
          persist: false,
          duration: const Duration(seconds: 6),
          content: Text(failed(e)),
          action: SnackBarAction(
            label: retryLabel,
            onPressed: () => runOptimistic(
              messenger: messenger,
              retryLabel: retryLabel,
              send: send,
              failed: failed,
              apply: apply,
              undo: undo,
              alreadyDone: alreadyDone,
            ),
          ),
        ));
    }
    return false;
  }
}
