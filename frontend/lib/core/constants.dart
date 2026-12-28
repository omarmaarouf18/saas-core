// Global constants for the Waddify (qd) frontend client.

/// Optional WebSocket Origin header for browser-hosted web builds.
/// Non-browser clients (dart:io WebSocket on Android/iOS) send no Origin header
/// by default, which chat-service admits without CSRF gating.
/// If CHAT_WS_ORIGIN is provided via --dart-define, it is passed explicitly.
const String chatWsOrigin = String.fromEnvironment(
  'CHAT_WS_ORIGIN',
  defaultValue: '',
);
