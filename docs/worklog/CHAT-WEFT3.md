# CHAT-WEFT3: pin the weft chat image that accepts the app's ticket text

Branch `agent/CHAT-WEFT3-pin-ticket-fix`, from `logic-exploitation` @ eaa97e09.

## Why

In production, opening a support ticket from the app answered 400 `invalid_context_id`: the app
sends the ticket's subject and description as free text in `context_id`, and the chat service
accepted only identifiers (`^[a-zA-Z0-9_\-.:]{1,64}$`). The original chat-service had the same rule
since 3ec5bda3 (2026-10-29), so the bug predates the weft port. Fixed in weft PR 78 (issue 77): up
to 1000 characters, line breaks become spaces, control characters are still refused.

## Change

`infrastructure/deploy/docker-compose.prod.yml`: `chat-service` runs
`ghcr.io/omarmaarouf18/weft-saas-chat:sha-c01e05a@sha256:ce66e29b…f8fd`, built by weft `images.yml`
from `dev` @ c01e05a. An anonymous manifest pull of that digest answered 200.

## Not verified

- The release on the VM and a ticket created from the app: the owner's smoke test.
- The original `services/chat-service` keeps the old rule; it is no longer deployed.
