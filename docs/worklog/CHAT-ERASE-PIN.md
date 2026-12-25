# CHAT-ERASE-PIN: production chat-service from the weft image that can erase an account

## Scope
- Branch: `claude/chat-erase-pin`, from `logic-exploitation` (base `32c5acc0`). Touched: `infrastructure/deploy/deploy.yml`,
  `infrastructure/deploy/docker-compose.prod.yml` and this file. The owner approved the change; it deploys nothing.

## Why
- Account deletion (issue #61) calls `POST /chat/internal/account/erase`. The pinned image (weft `c01e05a`) answers 404,
  so in production the erase would be retried every hour and never finish.
- weft `dev` has also become stricter since that image, so the pin alone would not deploy.

## Changes
- `docker-compose.prod.yml`: `MONGO_ALLOW_PLAINTEXT` and `REDIS_ALLOW_PLAINTEXT` are `"true"` for chat-service. Outside
  dev the new port refuses datastores without TLS unless this is set. Nothing changes on the wire: every service already
  talks to mongo and redis without TLS on `saas-net`.
- `deploy.yml` preflight: the same two variables, and the real certificate files mounted at `/certs` for the weft chat
  image only. Its `--check-env` now reads those files, so the dummy paths would abort every deploy.

## Verification
- The real preflight step, cut to chat-service, run with images built locally from both weft versions and an `.env` with
  the variable names of `infrastructure/.env.example`: before the change the new version aborts (exit 1), after it both
  the current and the new version pass (exit 0).

## Unverified
- Not run on the production VM. `certs/chat-service.key` has to be readable by uid 65532, as the running container already
  needs; with mode 600 and another owner the preflight now stops the deploy and names the file.
