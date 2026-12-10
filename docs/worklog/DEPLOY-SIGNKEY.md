# DEPLOY-SIGNKEY: preflight passes JWT_SIGNING_KEYS to the auth-service only

Branch `agent/DEPLOY-SIGNKEY-preflight-signing-key`, from `logic-exploitation` @ 4df5da9e.

## Why

The production deploy of 4df5da9e (saas-core-deploy run 48579685067) stopped in "Pre-Flight
Environment Validation":

    PREFLIGHT FAILED: config: JWT_SIGNING_KEYS is for the auth-service only; verifiers take JWT_PUBLIC_KEYS

The preflight runs each image with `--env-file .env`, so every service saw the Ed25519 seed that
`/home/deploybot/.env` now holds. Compose gives `JWT_SIGNING_KEYS` to the auth-service only (no
service uses `env_file`), and every verifier refuses it on purpose (CHAT-WEFT). The deploy stopped
before `docker compose up`, so production kept running b6fd2b13.

## Change

`infrastructure/deploy/deploy.yml`: the preflight adds `-e JWT_SIGNING_KEYS=` for every service
except `auth-service`, the same as compose. `docker run -e` overrides `--env-file`.

## Checks

- The EXTRA_ENV block, extracted from deploy.yml and run in bash per service: api-gateway,
  notification-service and user-service get `-e JWT_SIGNING_KEYS=`; chat-service gets it plus the
  three blanked secrets; auth-service gets nothing.
- `make check`.

## Not verified

- The deploy itself on the VM: it runs when the owner releases.
