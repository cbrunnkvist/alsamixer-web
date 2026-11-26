# alsamixer-web

A web-based remake of the venerable `alsamixer` [terminal UI](assets/alsamixer.png) for Linux ALSA sound cards. It just allows you to tune hardware & software audio mixer settings from any browser.

![Desktop Linux Console](assets/desktop-linux-console.png)

**[View Screenshot Gallery →](SCREENSHOT-GALLERY.md)**

## What is this?

alsamixer-web brings the classic alsamixer experience to the web. It's a Go backend that interfaces with ALSA mixer controls, paired with a lightweight HTMX-powered frontend. Think of it as a remote control for your sound card. I wrote this as a convenience for my homelab use, where a Linux boxen running [shairport-sync](/mikebrady/shairport-sync) drives the sound system.

## Features

- **Multiple themes** — Linux Console, Ice, Modern, Muji, Creative, Mobile
- **Real-time sync** — Server-Sent Events keep the UI in sync with ALSA state
- **Responsive** — Works on desktop and mobile browsers
- **Playback/Capture views** — Filter controls by type (matching alsamixer behavior)

## Requirements

- Linux with ALSA (`libasound2-dev`)
- Go 1.23+

## Building

```bash
make alsamixer-web        # Build local binary
make build-linux-amd64    # Cross-compile for Linux AMD64
make build-linux-arm64    # Cross-compile for Linux ARM64
```

## Running

```bash
./alsamixer-web
```

By default runs on `0.0.0.0:8080`. Override with `--bind` and `--port`:

```bash
./alsamixer-web --bind 127.0.0.1 --port 9000
```

## Deployment

The included systemd service file (`alsamixer-web.service`) runs alsamixer-web as a user service:

```bash
cp alsamixer-web.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now alsamixer-web
```

## Testing

```bash
make test                 # Unit tests
E2E_BASE_URL=http://localhost:8080 node e2e.test.js  # E2E tests
```

E2E tests require [Playwright](https://playwright.dev/) and a browser (configured for Brave on macOS).

## Project Structure

```
alsamixer-web/
├── cmd/alsamixer-web/    # Main entry point
├── internal/
│   ├── alsa/             # ALSA mixer interface
│   ├── config/           # Configuration
│   ├── server/           # HTTP server + handlers
│   └── sse/              # Server-Sent Events hub
├── web/
│   ├── static/           # CSS, JS, themes
│   └── templates/        # HTML templates
├── references/           # alsamixer source for reference
└── e2e*.js              # Playwright tests
```

## Credits

- Built to match [alsamixer](https://github.com/alsa-project/alsa-utils) behavior
- Uses [gen2brain/alsa](https://github.com/gen2brain/alsa) for ALSA bindings
- Frontend powered by [HTMX](https://htmx.org/)

## License

MIT

## Control layout

Run `alsamixer-web --preview-layout` on the machine with the sound cards to
list each card's current controls, short IDs, and Playback and Capture ordering.
The actual number of controls visible above the fold depends on the theme and
window size. IDs derive from control names and do not depend on the card index.

Use a repeatable `--override-layout` flag to select and order controls per exact
card name. Controls omitted from that card's list are hidden; other cards keep
their default layout. For example:

```sh
alsamixer-web --override-layout='PCH=pre-amp,master-playback-volume,speaker-playback-volume'
```

Add `--preview-layout` to that command to inspect the resulting order without
starting the web server. The same order is filtered for Playback and Capture
views. Invalid, duplicate or ambiguous card names and IDs fail at startup;
run the preview without overrides to see available IDs. To make an override
persistent under systemd, add the flag to the application's service command.
The bundled LeMox wrapper currently passes only `--port`; update it to pass the
chosen override when configuring the service.
