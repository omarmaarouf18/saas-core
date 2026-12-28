# Worklog: CHAT-WEFT-ROLES — the chat image that knows custom console roles

## Task and scope
- Pin the weft chat image that has the ticket trends (weft PR 197) and the custom console roles (weft PR 200).
- Touched: `infrastructure/deploy/docker-compose.prod.yml`, this file.
- Branch: `claude/chat-image-02299f5`, from `logic-exploitation`.

## Decisions taken
- Compose pins `sha-02299f5` by the digest weft's `images.yml` run reported when it pushed the image.
- Against `b1088a1` it needs no new variable, volume or certificate: only `ports/saas-chat`'s ticket and reviewer code changed.
- Release it with or after the auth-service that has custom roles, and before the first custom role is made: `b1088a1` reads `custom` as `support` (ADR-0033 section 7).

## Verification
- GHCR serves `sha-02299f5` with the pinned digest.
- weft's own gate and CI passed on the commit the image is built from, the store tests on MongoDB 6 to 9 included.

## Unverified
- The published image itself was not run here, and neither was the deploy workflow on the production VM.
