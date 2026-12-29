# OPS-HARDEN: Caddy inside the compose stack

The one-time move of Caddy from a hand-started container into the compose stack. The steps no longer apply and were
removed. To read them: `git show 4e35e0b3:docs/runbooks/OPS-HARDEN-cutover.md`. What was done and tested is in
[worklog/OPS-HARDEN.md](../worklog/OPS-HARDEN.md); the decision is [ADR-0011](../adr/0011-containerized-caddy-in-compose-stack.md).

What still holds:

- Caddy is the compose service `saas-caddy` and the only container that publishes 80 and 443. The gateway has no host
  port. The certificates are in the external volume `caddy_data`: without that volume, `docker compose up` fails.
- `/api/v1/admin/*` answers 404 from the internet. On the VM, call it inside the gateway container ([DEPLOYMENT.md](../DEPLOYMENT.md) has
  the command).
- When `deploy.yml` has to restore or regenerate the internal certificates, it runs `docker compose down` first. The site is
  then down until the end of that deploy, and stays down if the pre-flight fails.
- A service killed for memory (`docker inspect --format '{{.State.OOMKilled}}' <container>`) needs a higher `mem_limit` in
  `infrastructure/deploy/docker-compose.prod.yml`. An edit on the VM is overwritten by the next release.
