# Frontend System Architecture

How the Flutter client in `frontend/` is put together. The list of files and the state of each area are in
[STATUS.md](STATUS.md); the design system is in [docs/design/DESIGN_SYSTEM.md](../design/DESIGN_SYSTEM.md).

## One codebase, three apps

`AppClient` (`lib/core/app_client.dart`) says which app a build is, from the `APP_CLIENT` define or the build flavor
([ADR-0030](../adr/0030-three-client-apps-from-one-codebase.md)):

| App | Flavor | Role | Shell |
| :--- | :--- | :--- | :--- |
| Waddify | `customer` | customer (`user`) | `CustomerShell` |
| Waddify Console | `console` | business owner (`owner`) | `OwnerShell` |
| Waddify Employees | `employees` | courier or driver (`employee`) | `CourierShell` |

After sign-in, `RoleHome` (`lib/features/auth/role_home.dart`) opens the shell of the role. An account of another role
gets a page that names the right app. Every request sends `X-App-Client` and `X-App-Version`.

The staff console for support, managers and admins is not this app. It is the separate `kyc-reviewer-console`
repository ([ADR-0013](../adr/0013-support-agent-console-as-separate-client-application.md),
[ADR-0033](../adr/0033-console-staff-levels.md)).

## Directory layout

| Path | What it holds |
| :--- | :--- |
| `lib/main.dart` | Start-up: push, providers, theme, locale, `MaterialApp` |
| `lib/core/` | API client, error texts, app version, rules shared by features, the notification stream, `maps/`, `geo/`, `pricing/` |
| `lib/models/` | Data classes read from the API |
| `lib/providers/` | State shared by several pages |
| `lib/services/` | Push notifications, notification taps, Google and Apple sign-in |
| `lib/features/` | The pages, by area: `auth`, `customer`, `courier`, `owner`, `account`, `verification` |
| `lib/ui/` | Design system: tokens, themes, components, `optimistic.dart` |
| `lib/l10n/` | Texts in English and Egyptian Arabic (ARB files and the generated classes) |

## State

The app uses the **Provider** package. `main.dart` creates these for the whole app:

| Provider | Holds |
| :--- | :--- |
| `AuthProvider` | session, tokens in secure storage, profile, account changes |
| `MarketplaceProvider` | service directory, booking, the customer's orders, ratings |
| `EmployeeJobsProvider`, `EmployeeLocationProvider` | the courier's jobs, and live location while on a job |
| `OwnerProvider`, `ReconciliationProvider` | team, orders, wallet, plan, and payments that need a review |
| `ChatProvider` | job and ticket chat |
| `MapTrackingProvider` | live courier positions |
| `NotificationsProvider` | notification stream, history and unread count |
| `ThemeProvider`, `LocaleProvider` | light or dark, and language |

Pages with more logic have their own controller next to them, such as
`lib/features/customer/order/order_controller.dart`.

Ratings, notification actions and chat messages show at once and go back if the server refuses, through
`lib/ui/optimistic.dart`. Booking, accepting a job, pickup, delivery and cash wait for the server.

## Talking to the backend

- **REST**: `lib/core/api_client.dart` calls the API gateway with the session token. Server error codes become texts in
  `error_messages.dart`. Endpoints: [docs/APPLICATION_MAP.md](../APPLICATION_MAP.md).
- **Chat and live positions**: WebSocket at `/chat/ws`, with the channels `job:<job_id>`, `fleet:<owner_id>` and the
  ticket channels.
- **Notifications**: a server-sent event stream at `/notifications/stream` (`lib/core/sse_stream.dart`). It reconnects
  however it ends, resumes with `Last-Event-ID`, and gives up on a connection whose heartbeats stop. Firebase brings
  notifications while the app is closed ([frontend/docs/PUSH.md](../../frontend/docs/PUSH.md)).

## Maps and addresses

Pages use the `AppMap` wrapper in `lib/core/maps/`, never Google's widget directly
([ADR-0032](../adr/0032-google-maps-platform.md)). Address search goes through our own server (`lib/core/geo/`). In the
place picker the pin and the address move together. Without a Maps key in the build, map areas say "Map unavailable";
without the server key, the customer types the address.
