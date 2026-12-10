# Worklog: CHAT-WEFT2 — run the weft chat port in production

## Task and scope
- Task ID: CHAT-WEFT2, the second half of the owner's request of 2026-12-10 to replace
  chat-service with the weft port (`omarmaarouf18/weft`, `ports/saas-chat`).
- Stacked on `agent/CHAT-WEFT-ed25519-weft-chat` @ 8b60db5e (Ed25519 tokens and the
  `chat-service` certificate callers). Merge this branch only after CHAT-WEFT is deployed, the
  production keys are set, and HS256 tokens have expired (the rollout plan given to the owner).
- Hot paths owned by this task (owner request): `infrastructure/deploy/**`,
  `.github/workflows/build-and-publish.yml`.
- Agent branch: `agent/CHAT-WEFT2-prod-weft-chat`.

## Changes
1. `infrastructure/deploy/docker-compose.prod.yml`:
   - `chat-service` runs `ghcr.io/omarmaarouf18/weft-saas-chat`, published by weft's
     `images.yml`. Pinned to `sha-2c9b44b@sha256:b8933a53…5387`, built from weft `dev` @ 2c9b44b
     (PR 76 merged) by a manual `images.yml` run; the package is public (anonymous manifest
     pull answered 200). The placeholder guard in `build-and-publish.yml` stays for later edits.
   - Certificates are mounted at `/certs`, and attachments live on a new `weft_chat_data` volume.
     `attachments_data` is kept for a rollback.
   - Environment: `MONGO_DATABASE` is the old database. `JWT_PUBLIC_KEYS` and
     `CHAT_ALLOWED_ORIGINS` are required, so compose fails before touching anything if either is
     missing. The removed shared secrets are blanked, and `GATEWAY_IDENTITY=api-gateway`.
   - A Docker healthcheck runs `/app -healthcheck`.
2. `infrastructure/deploy/deploy.yml`:
   - The `--check-env` preflight blanks `JWT_SECRET`, `INTERNAL_SERVICE_TOKEN` and
     `GATEWAY_SECRET` for the port image only. The port refuses them, and compose blanks them too.
   - The post-deploy and post-rollback health loops fall back to `docker exec <c> /app
     -healthcheck`, because the distroless port image has no curl.
3. `.github/workflows/build-and-publish.yml`: the sync to `saas-core-deploy` fails while the port
   tag is still the placeholder.
4. `docs/DEPLOYMENT.md`: `CHAT_ALLOWED_ORIGINS`.

## Decisions taken
- The port's tag is pinned in the template, not read from `.env`. The preflight reads image names
  with `grep -A2`, which does not expand variables, and a pinned tag makes every chat version
  change a reviewed commit.
- One service name and container name (`chat-service`, `saas-chat-service`), so callers, DNS and
  the certificate SAN are unchanged.
- No side-by-side run. The port's Redis fan-out channels differ from the original's, so both
  instances would split WebSocket delivery.

## Verification (literal output)
See the final report.

## Not verified
- Not deployed. The weft image does not exist yet (no weft release since the port changes).
- The workflow changes are checked only locally: both files parse as YAML and every `run:` block
  passes `bash -n`. The port's `--check-env` was run the way the preflight runs it (blanked
  secrets: ok; `JWT_SECRET` set: refused). The `make check` gate does not lint workflows, and
  nothing ran on the VM or in GitHub Actions.
