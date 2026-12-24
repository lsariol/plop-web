# plop-web

The website for [Plop](https://github.com/lsariol/plop), which sends messages, photos and files
between your phone and your Windows PC, at plop.mobasity.com.

## Features

- `/` explains what Plop is and how it works, with a download button and a sign-in link.
- `/download` offers the newest Windows installer with its version, date and size, shows the
  warning Windows gives for an unsigned installer and how to continue, and says so plainly when
  there's no release yet or GitHub can't be reached.
- `/updates/<file>` is the address installed copies of Plop check for updates. The installer and
  update files are attached to the desktop app's GitHub Releases, and each request is redirected
  there: an update package to the Release of its own version, anything else, such as the feed
  `releases.win.json`, to the newest.
- `/privacy` says what the server can and can't see.
- No cookies, scripts, analytics, request logs or requests to other sites, with a strict content
  security policy. Light and dark, following the visitor's system.

A release counts once it has both `Plop-win-Setup.exe` and `releases.win.json`; drafts and
pre-releases are left out. The site asks GitHub at most every ten minutes, without a token.

## Requirements

- Go 1.27.5
- Docker, to run the test stage or the container

## Getting started

```bash
APP_ENV=dev go run ./cmd/plop-web serve
```

It listens on `:3115`, so open <http://localhost:3115>. `go run ./cmd/plop-web health` exits 0
while it's up, and `go run ./cmd/plop-web help` lists the other commands.

## Configuration

Everything is read from the environment.

| Variable | Default | Meaning |
|---|---|---|
| `APP_ENV` | | `prod`, or `dev` for readable logs |
| `PLOP_WEB_ADDR` | `:3115` | Address to listen on |
| `PLOP_WEB_REPO` | `lsariol/plop-desktop` | The GitHub repository whose Releases hold the installer |
| `PLOP_WEB_VERSION` | `dev` | Version it reports |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |

## Development

```bash
go test -race ./...
docker build --target test .   # gofmt, vet and the tests, as before a deploy
```

What the pages promise about Plop is written in `internal/site/statements.go`, once each.

## Deployment

`docker-compose.yaml` is written for [Lighthouse](https://github.com/lsariol/lighthouse),
which deploys each version tag. It expects an external Docker network named `spark`.

The website shares its address with the Plop server. The reverse proxy sends `plop-web` only
`/`, `/download`, `/privacy`, `/updates/` and `/site/`, and everything else to the server, so
all of the website's own files are under `/site/`. Changes are listed in
[CHANGELOG.md](CHANGELOG.md).

## License

See [LICENSE](LICENSE). The Figtree font has its own,
[the SIL Open Font License](internal/site/static/figtree-license.txt).
