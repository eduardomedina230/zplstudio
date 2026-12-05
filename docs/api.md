# HTTP API

Base URL is the process itself, for example `http://localhost:8080`. There is no authentication in v0.1. Do not expose the port on the public internet without a reverse proxy and an auth layer. See [SECURITY.md](../SECURITY.md).

## `POST /v1/render`

Renders one or more `^XA` … `^XZ` labels.

### Request

Raw ZPL when `Content-Type` is missing, `text/plain`, `text/x-zpl`, `application/octet-stream`, `application/x-www-form-urlencoded`, or any other `text/*` type. `curl --data-binary` sends `application/x-www-form-urlencoded`, and that is accepted as raw ZPL.

ZPL copied out of a JSON payload or a log is accepted too: when the text has no real line breaks but contains literal `\n` sequences (optionally wrapped in double quotes), `\n`, `\r`, `\t`, `\"`, `\\`, and `\uXXXX` are unescaped before parsing and a warning with command `input` says so. Other backslash sequences, such as the `\&` line break inside `^FB` data, are kept.

JSON when `Content-Type` is `application/json`:

```json
{
  "zpl": "^XA^FO50,50^A0N,40,40^FDHello^FS^XZ",
  "format": "png",
  "dpmm": 8,
  "width": 4,
  "height": 6
}
```

`format` is `png` (default) or `pdf`. `dpmm` is `6`, `8`, `12`, or `24` (152, 203, 300, or 600 dpi). The default is 8. `width` and `height` are inches. When they are omitted, `^PW` and `^LL` set the size, and a label with neither is 4 by 6 inches. A provided width or height replaces the matching ZPL value.

Query parameters override the JSON body: `format`, `dpmm`, `width`, `height`, `index`. `index` selects one label for PNG output (0-based). PDF output ignores `index` and writes one page per label. The page size matches the label, and the PNG is embedded at the label's pixel size.

`warnings=json` (any case) returns JSON instead of the file:

```json
{
  "warnings": [
    {"command": "^QQ", "position": 4, "message": "unsupported command"}
  ],
  "labels": 1
}
```

The renderer still runs, so warnings from drawing are included. The response header `X-ZPLStudio-Warnings` is the warning count on both the file and the JSON response.

### Response

| Status | Body |
| --- | --- |
| 200 | `image/png`, `application/pdf`, or the warnings JSON |
| 400 | `{"error":"bad input","details":"..."}` for empty ZPL, no `^XA` label, a bad `dpmm` or `format`, a bad size, an out-of-range `index`, too many labels, or labels whose summed area exceeds `ZPLSTUDIO_MAX_PIXELS` |
| 413 | `{"error":"too large","details":"..."}` when the body exceeds `ZPLSTUDIO_MAX_BODY_BYTES` |
| 415 | `{"error":"unsupported type","details":"..."}` for content types such as `image/*`, `multipart/*`, or `xml` |
| 500 | `{"error":"internal","details":"..."}` |
| 503 | `{"error":"timeout","details":"..."}` when the request exceeds `ZPLSTUDIO_TIMEOUT`, or `{"error":"busy","details":"..."}` with `Retry-After: 1` when no render slot frees up before then |

PNG output is grayscale, then thresholded to 1-bit, and it is deterministic: the same input and options produce the same bytes. PDF output is valid and has a fixed creation date; its bytes are not guaranteed identical across versions of the PDF library.

## `POST /v1/lint`

Parses the body and does not draw. The body rules match `/v1/render`, except only the `zpl` JSON field is read. An empty body is valid and reports zero labels.

```json
{
  "labels": 1,
  "commands": [{"name": "^XA", "position": 0}],
  "warnings": []
}
```

## `GET /healthz`

```json
{"status":"ok","version":"0.1.0"}
```

## `GET /version`

```json
{"version":"0.1.0"}
```

## `GET /`

The preview page, plus `GET /app.js` and `GET /style.css`. The page is static and talks only to this process.

## Limits and logs

`ZPLSTUDIO_MAX_LABELS` (default 50) rejects larger batches with 400 (each serialized `^PQ` copy counts as a label), and so does `ZPLSTUDIO_MAX_PIXELS` (default 100 million dots) when the labels' summed area is larger. `ZPLSTUDIO_MAX_CONCURRENCY` (default: the CPU count) bounds renders in flight; a request that cannot get a slot within `ZPLSTUDIO_TIMEOUT` gets 503 `busy`. Each request gets an `X-Request-ID` (an incoming id is kept when it is 8–64 characters of letters, digits, `.`, `_`, or `-`). Logs include the method, path, status, duration, body size, and body SHA-256. They do not include the query string or the ZPL body.
