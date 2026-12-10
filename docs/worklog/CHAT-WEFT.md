# Worklog: CHAT-WEFT — Ed25519 tokens and certificate callers for the weft chat port

## Task and scope
- Task ID: CHAT-WEFT. The owner asked (2026-12-10) to replace chat-service with the weft port
  (`omarmaarouf18/weft`, `ports/saas-chat`) and try it in production. Nothing is deployed by this
  branch; the rollout order is the owner's call.
- The port verifies Ed25519 (EdDSA) tokens only and calls auth, user and notification with its
  mTLS certificate and no `X-Internal-Token` (weft ADR 0010). This branch makes saas-core able to
  serve it, without changing anything while the new settings are unset.
- Hot paths owned by this task (owner request): `shared/infra/**`, `infrastructure/**`.
  `go.work`, `go.mod` files, `.github/**` and `Makefile` are untouched.
- Agent branch: `agent/CHAT-WEFT-ed25519-weft-chat`, from `logic-exploitation` @ 7d158f3d.

## Changes
1. `shared/infra/jwtutil`:
   - `KeyConfig`, `Configure` and `KeyConfigFromEnv` read `JWT_SIGNING_KEYS` (`kid:base64(seed)`, the
     first signs), `JWT_PUBLIC_KEYS` (`kid:base64(public key)`) and `JWT_ACCEPT_HS256`. The formats
     are weft's, so one value serves both stacks.
   - With no Ed25519 key set, nothing changes: HS256 with `JWT_SECRET`.
   - With keys, tokens are signed EdDSA with a `kid` header. HS256 is verified only while
     `JWT_ACCEPT_HS256=true`; otherwise it is refused (fail closed).
   - Accepted algorithms are pinned per configuration (`jwt.WithValidMethods`). EdDSA needs a
     known kid, and a public key is never an HMAC secret.
   - Only the auth-service may hold `JWT_SIGNING_KEYS`: any other service with it set refuses to
     start, so a verifier cannot mint tokens.
   - `SignClaims` signs arbitrary claims with the active key, for tests such as already-expired
     tokens.
   - `Init(secret)` keeps its old meaning, legacy HS256.
2. `shared/infra/tlsutil`: `PeerName` (first DNS SAN of the verified client certificate, else CN;
   the same rule as weft's `tlsx.PeerName`), `PeerIs` and `CallerChatService`.
3. Services:
   - All four Go services that verify tokens (auth, user, notification, and the old chat) load
     `JWTKeys` in `config.Load` (so `--check-env` catches bad keys) and call `jwtutil.Configure`.
   - A verified `chat-service` certificate stands in for `X-Internal-Token` on exactly the four
     routes the port calls: `GET /auth/user` (internal view), `GET /auth/reviewer/verify` (the
     reviewer token is still required), `GET /users/jobs/get?id=` (internal view) and
     `POST /notifications/send`.
   - The other reviewer endpoints, and every other internal route, still require the token.
   - `api-gateway` and other certificates are refused as before.
4. Staging:
   - `.env.staging.example` and `scripts/staging_up.sh` generate an Ed25519 pair with openssl.
   - A fresh env file refuses HS256. An env file created before this change gets keys with
     `JWT_ACCEPT_HS256=true`.
   - The seed is masked in CI logs and exported to `GITHUB_ENV` for the e2e suite.
   - The staging compose file passes the variables to every token verifier, and
     `JWT_SIGNING_KEYS` only to auth.
5. Local and production compose templates pass the same variables, defaulting to empty (legacy
   HS256). `infrastructure/.env.example` and `docs/DEPLOYMENT.md` document them, with the openssl
   commands for a production pair and the rotation rule.
6. e2e:
   - `LoadConfig` mints tokens the way auth does (Ed25519 when `JWT_SIGNING_KEYS` is set).
   - `TestSecurity_JWTExpiry` signs its expired token with the real key (`SignClaims`).
   - `push_l10n_test` passes the public keys to the services it spawns.

## Decisions taken
- **Dual verification with an explicit flag.** HS256 stays readable only while
  `JWT_ACCEPT_HS256=true`, so a deployment that sets keys and forgets the flag logs users out
  rather than keeping HS256 open forever.
- **`JWT_SECRET` stays required** in every saas-core service. It is still the HS256 key during the
  switch, and user-service signs service-photo links with it. Retiring it is a follow-up (a
  dedicated photo-link secret first).
- **Certificate, not token, for the port.** Each route names the one certificate allowed
  (`chat-service`) instead of trusting any internal caller, mirroring weft's `ServicesOnly`.
- The production compose still runs the original chat-service image. Swapping it for the port is
  a separate step, done only after the keys are live and old tokens have expired (see the rollout
  plan given to the owner).

## Verification (literal output)
See the final report: unit tests and `make check` output are pasted there, because this file
cannot contain the stamp of the tree it belongs to.

## Not verified
- The staging stack with the port swapped in (`weft/ports/saas-chat/staging/run.sh`) was not run
  here.
- Production: nothing deployed.
