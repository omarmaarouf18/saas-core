# Worklog: MONGO-PIN — pin production's MongoDB version

## Task and scope
- Owner's decision, 2026-12-26: MongoDB must not upgrade by itself. The server release that day pulled a newer `mongo:7` and restarted the database.
- Touched: `infrastructure/deploy/docker-compose.prod.yml`, this file.
- Branch: `claude/mongo-pin`, from `logic-exploitation`.

## Decisions taken
- Pinned to 7.0.50 by tag and digest, the version and digest running on the production VM when this was written. Data format and settings do not change.
- CI, staging and the restore script keep `mongo:7`.

## Verification
- `make check` (production compose validation).

## Unverified
- The deploy itself. Compose sees a changed image reference, so it restarts MongoDB once on the first deploy with this change.
