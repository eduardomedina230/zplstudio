# Security

## Reporting a vulnerability

Please report vulnerabilities privately through [GitHub Security Advisories](https://github.com/eduardomedina230/zplstudio/security/advisories/new). Do not open a public issue for a security report.

Include the version, a minimal ZPL or request that shows the problem, and the impact you expect. The maintainer will acknowledge the report and coordinate a fix before any public disclosure.

## Deployment

zplstudio does not authenticate callers. A request body is a label, and labels contain customer names and addresses. Do not expose the service on the public internet without a reverse proxy and an authentication layer in front of it.

The process does not call out to other services and it does not log ZPL bodies. Logs keep the body size and a SHA-256 only. Request size, timeout, and label count are capped by `ZPLSTUDIO_MAX_BODY_BYTES`, `ZPLSTUDIO_TIMEOUT`, and `ZPLSTUDIO_MAX_LABELS`.
