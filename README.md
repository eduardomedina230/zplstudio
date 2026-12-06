# zplstudio

Self-hosted ZPL to PNG/PDF. Render Zebra labels on your own machine, with no third-party service in the path.

[![CI](https://github.com/eduardomedina230/zplstudio/actions/workflows/ci.yml/badge.svg)](https://github.com/eduardomedina230/zplstudio/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go 1.27+](https://img.shields.io/badge/go-1.27%2B-00ADD8)](https://go.dev/)

![Web preview](docs/screenshot.png)

## Why

Shipping labels contain names, addresses, and order numbers. Sending that ZPL to a hosted renderer puts customer data on someone else's network. zplstudio runs where you run it: there is no account, no rate limit, no telemetry, and no outbound call at render time. After the image is downloaded it works offline, and it is free under the MIT license.

## Quick start

```bash
docker run -p 8080:8080 ghcr.io/eduardomedina230/zplstudio
```

Open [http://localhost:8080](http://localhost:8080) to preview a label, or render one from the shell:

```bash
curl -X POST "http://localhost:8080/v1/render?format=png" \
  --data-binary @examples/shipping-4x6.zpl -o label.png
```

The container listens on port 8080 as a non-root user. It has no shell, so orchestrators should use `GET /healthz` instead of a Docker `HEALTHCHECK`.

From a checkout:

```bash
docker compose up --build
```

## CLI

The same binary serves HTTP and renders files:

```bash
zplstudio serve
zplstudio render -in label.zpl -out label.png
zplstudio render -in label.zpl -out label.pdf -format pdf -dpmm 8 -width 4 -height 6
zplstudio lint -in label.zpl
zplstudio version
```

`serve` is the default when no command is given. Server settings come from the environment:

| Variable | Default | Meaning |
| --- | --- | --- |
| `ZPLSTUDIO_PORT` | `8080` | Listen port |
| `ZPLSTUDIO_MAX_BODY_BYTES` | `5242880` | Request body limit (`5MB` is also accepted) |
| `ZPLSTUDIO_TIMEOUT` | `10s` | Request timeout |
| `ZPLSTUDIO_MAX_LABELS` | `50` | Maximum labels per request, counting each serialized `^PQ` copy |
| `ZPLSTUDIO_MAX_PIXELS` | `100000000` | Maximum summed label area (dots) per render request |
| `ZPLSTUDIO_MAX_CONCURRENCY` | CPU count | Renders allowed at once; others wait until their timeout, then get 503 |
| `ZPLSTUDIO_CORS_ORIGINS` | empty | Comma-separated origins; empty disables CORS |
| `ZPLSTUDIO_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error` |

Logs are JSON. A request records the body size and a SHA-256, not the ZPL itself.

## API

`POST /v1/render` accepts raw ZPL (`text/plain`, or the `application/x-www-form-urlencoded` content type curl uses with `--data-binary`) or JSON `{"zpl","format","dpmm","width","height"}`. Query parameters override the body: `format=png|pdf`, `dpmm=6|8|12|24`, `width` and `height` in inches, and `index` to pick one PNG when the input has several labels. PDF output includes every label, one page each.

The response is `image/png` or `application/pdf`. `X-ZPLStudio-Warnings` is a count. `?warnings=json` returns `{"warnings":[...],"labels":N}` instead of the file.

`POST /v1/lint` parses only and lists warnings plus the commands it saw. `GET /healthz` and `GET /version` report the process. Errors are JSON `{"error","details"}` with status 400, 413, 415, or 500.

The full contract is in [docs/api.md](docs/api.md).

## Supported ZPL

v0.1 renders text, boxes, circles, diagonals, Code 128, Code 39, EAN-13, QR, and `^GF` graphics (ASCII hex, the `G`–`z` compression shorthand, and Z64). Characters such as á, é, and ñ work with `^CI28` or with `^FH` hex escapes.

Font 0 is ZPL Studio Condensed, built from Barlow Condensed Bold (OFL). Its advance widths are calibrated so a line occupies about the same space as font 0 on a Zebra. The letterforms are not the printer's typeface. Fonts A–H use the monospaced cell sizes from the ZPL manual.

| Command | Status |
| --- | --- |
| `^XA` `^XZ` `^FO` `^FT` `^FD` `^FS` `^FH` `^FR` `^FB` | supported |
| `^FW` `^LH` `^LR` `^PW` `^LL` `^FX` `^CC` `~CC` `^CT` `~CT` | supported |
| `^PR` `^MD` `~SD` `^MM` `^MN` `^MT` `^JU` (printer settings, accepted and ignored) | supported |
| `^GB` `^GC` `^GD` | supported |
| `^FM` `^CI` `^CF` `^A0` `^A@` `^AA`–`^AH` `^BY` `^BC` `^B3` `^BE` `^BQ` `^GF` `^SN` `^SF` `^PQ` | partial |
| DataMatrix, PDF417, MaxiCode, `~DG` / `^XG` | planned |

Details and the limits of each partial command are in [docs/supported-commands.md](docs/supported-commands.md).

## Roadmap

- More barcodes: DataMatrix, PDF417, and MaxiCode for UPS labels
- Stored graphics (`~DG`, `^XG`)
- TypeScript and Python client SDKs
- A Helm chart

## Contributing

Setup, tests, and the path for adding a ZPL command are in [CONTRIBUTING.md](CONTRIBUTING.md). The code of conduct is [Contributor Covenant 2.1](CODE_OF_CONDUCT.md).

## License

[MIT](LICENSE).

## En español

zplstudio convierte etiquetas ZPL (el lenguaje de las impresoras Zebra) a PNG o PDF en tu propio equipo. Esas etiquetas suelen llevar nombres y direcciones; este programa no las envía a ningún servicio externo, no tiene telemetría y no impone límites de uso.

Descarga la imagen y ábrela en el puerto 8080:

```bash
docker run -p 8080:8080 ghcr.io/eduardomedina230/zplstudio
```

Entra a http://localhost:8080, pega el ZPL y descarga el PNG o el PDF. Desde la terminal también sirve `zplstudio render -in etiqueta.zpl -out etiqueta.png`. El proyecto es código abierto (MIT) y, una vez descargado, funciona sin conexión.
