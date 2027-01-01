# Subprime - The game for real estate sharks

> &#x26A0; This project contains significant AI-generated code. While the core functionality works,
> it has not been thoroughly reviewed yet. Use at your own risk.

Subprime is a online multiplayer real-estate trading board game.

## Installation

Pull from [ghcr.io], download the package from [Releases] or build using `builder/build.sh`

### Guest access and sign-in

| `GUEST_MODE`        | Guest access                                                                    |
| ------------------- | ------------------------------------------------------------------------------- |
| `joining` (default) | Join by room code or link and play. No creation, online listing or invitations. |
| `full`              | Also create rooms, appear online, send and receive invitations.                 |
| `disabled`          | Account required. Guest cookies are ignored.                                    |

Set `COOKIE_SIGNING_KEY` on the **backend only** to a stable, secret, high-entropy value.


| Variable     | Default                                                  |
| ------------ | -------------------------------------------------------- |
| `LOGIN_URL`  | `https://auth.###TOPLEVEL_DOMAIN###/auth-proxy/start`    |
| `LOGOUT_URL` | `https://auth.###TOPLEVEL_DOMAIN###/auth-proxy/sign_out` |

The browser replaces `###TOPLEVEL_DOMAIN###` in the host with the last two DNS labels of the game
hostname.

### Production ingress

Keep the backend private behind external Caddy. Strip client identity headers (including all
`AUTH_HEADER_*` names) **before** authentication. On success copy only verified account data,
including a stable user ID, and keep it through to Go. Allow public game pages, assets,
`/api/health` and `/api/config`, even when guests are disabled. For other `/api/*` requests
including `/api/ws` and `/api/ws/presence`, check the session at `/auth-proxy/auth` without login
redirects. Forward a verified account or, only for explicitly allowed anonymous requests, no
identity headers.

## Development

Use <http://localhost:8003/> as a guest in a browser that allows Secure cookies on localhost. Use
separate browser profiles for different guests: cookies ignore ports. To join a mock account's room
as a guest, enter its code on the guest port or open `http://localhost:8003/room/<code>`. For the
API the dev proxy strips identity headers and keeps cookies. The dev stack has no OAuth2 Proxy.
Configuring links alone does not change mock identities or verify real sign-in or sign-out.

The other ports inject mock accounts and strip cookies for the API:

- Arteon: <http:/127.0.0.1:8000/>
- Beetle: <http://127.0.0.1:8001/>
- Camaro: <http://127.0.0.1:8002/>

### Local stack

You can use `run-dev-local.sh` to run the stack directly:

```bash
./run-dev-local.sh
```

### Container stack

```bash
docker compose --file docker-compose-dev.yaml up
```

### Dev container

This repository contains an Ai Agents
[`devcontainer.json`](.devcontainer/ai-agents/devcontainer.json). To develop using a dev container,
ensure you have Docker or an alternative like Podman installed and open the project in a compatible
editor like VSCode. The dev container setup will automatically configure the development
environment.

[ghcr.io]: https://ghcr.io/DT-Entertainment-Studios/subprime-game
[Releases]: https://github.com/DT-Entertainment-Studios/subprime-game/releases
