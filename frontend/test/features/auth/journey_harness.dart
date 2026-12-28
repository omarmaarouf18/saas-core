import 'package:flutter/widgets.dart';
import 'package:frontend/features/auth/auth_nav.dart';
import 'package:frontend/features/customer/customer_location.dart';
import 'package:frontend/features/customer/customer_nav.dart';
import 'package:frontend/core/maps/app_map.dart';
import 'package:frontend/providers/chat_provider.dart';
import 'package:frontend/providers/map_tracking_provider.dart';
import 'package:frontend/providers/marketplace_provider.dart';
import 'package:frontend/providers/notifications_provider.dart';
import 'package:provider/provider.dart';

import '../customer/customer_harness.dart' show CustomerTestDeps;
import 'auth_harness.dart';

/// The sign-in pages with the real navigation into the customer app
/// (AUTH-FLIGHT).
class JourneyDeps {
  JourneyDeps({FakeAuthFlow? auth}) : auth = AuthTestDeps(auth: auth) {
    this.auth.extra.addAll([
      ChangeNotifierProvider<MarketplaceProvider>.value(
          value: customer.marketplace),
      ChangeNotifierProvider<NotificationsProvider>.value(
          value: customer.notifications),
      ChangeNotifierProvider<ChatProvider>.value(value: customer.chat),
      ChangeNotifierProvider<MapTrackingProvider>.value(value: customer.map),
    ]);
  }

  final AuthTestDeps auth;
  final CustomerTestDeps customer = CustomerTestDeps();

  Widget app(Widget home, {Locale locale = ar}) => AppMapScope(
        hasApiKey: false,
        child: CustomerLocatorScope(
          locator: customer.locator,
          child: CustomerNavScope(
            nav: customer.nav,
            child: authApp(auth, home, locale: locale, nav: const AuthNav()),
          ),
        ),
      );
}
