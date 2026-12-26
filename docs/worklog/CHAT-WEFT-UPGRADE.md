# Worklog: CHAT-WEFT-UPGRADE — let production run a current weft chat image

## Task and scope
- Step 4 of the release order in `docs/DEPLOYMENT.md` ("Console staff levels"): ticket transfer and staff levels in the production chat.
- Touched: `infrastructure/deploy/{deploy.yml,docker-compose.prod.yml}`, `docs/DEPLOYMENT.md`, this file.
- Branch: `claude/chat-image-upgrade`, from `logic-exploitation`.

## Decisions taken
- The running image is weft `c01e05a`. The current one (`b1088a1`) refuses two things the old one accepted:
  - plaintext Mongo and Redis outside dev, unless `MONGO_ALLOW_PLAINTEXT` and `REDIS_ALLOW_PLAINTEXT` are `true`. Both stay on the internal network of one host, so compose sets them for chat-service.
  - the placeholder certificate paths of the CD preflight: `-check-env` now reads the files. The preflight runs the chat check through `docker compose run`, with the variables and certificates the container starts with.
- Compose pins `sha-b1088a1` by the digest weft's `images.yml` run reported when it pushed the image.
- The new image refuses every token issued before it first sees Redis, because its generation marker is missing. Setting `jwt:store_generation` to 1 before the deploy avoids that. Redis has not lost data: AOF is on and the policy is `noeviction`.

## Verification
- The production compose file with test values: `-check-env` passes for both images, and fails for the new one without the two variables.
- `tests/e2e` against this repo's services built natively, with the console from its `main`, `APP_ENV=production` for the chat, and mTLS: once with weft `c01e05a`, once with `b1088a1`. In both runs only `Item_9b_-_Ticket_Context_Hygiene` fails; the weft port accepts free text there on purpose.
- An hour-old token: 200 with the old chat, 401 with the new one, 200 again after the marker was set.
- Ticket transfer through the console with `b1088a1`: a support reviewer gets 403, a manager 200.

## Unverified
- The published images: both chats were built from source, not pulled from GHCR.
- The deploy workflow itself on the production VM.
