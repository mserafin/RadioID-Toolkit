# RadioID user data downloaders

This repository contains two command-line downloaders:
`dumps/radioid.go` retrieves static CSV dumps, while `api/radioid.go`
retrieves users from the paginated JSON API.

## Build the dump downloader

From the repository root:

```powershell
go build -o radioid-dumps.exe .\dumps\radioid.go
```

On Linux:

```sh
go build -o radioid-dumps ./dumps/radioid.go
```

Build the file directly because the repository also contains a separate API
program with its own `main` function.

## Dump downloader parameters

| Parameter                  | Default                                    | Description                                                                                                            |
| -------------------------- | ------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------- |
| `-server-url`              | `https://radioid.net/static/`              | Base URL for the CSV dump. Must be an HTTP or HTTPS URL without a query or fragment.                                   |
| `-user-agent`              | `radioid-export/1.0 (contact@example.com)` | Value sent in the `User-Agent` request header. Set a suitable application name and contact address for production use. |
| `-api-type`                | `dmr`                                      | Dump to download: `dmr` (`user.csv`), `nxdn` (`nxdn.csv`), or `cplus` (`cplus.csv`).                                   |
| `-country`                 | `Poland`                                   | Optional comma-separated country filter. A record is included if its country matches any listed name. Empty values are ignored; if all values are empty, all records are included. |
| `-country-match-threshold` | `85`                                       | Minimum country-name similarity percentage, from `0` to `100`. Used only when `-country` contains a non-empty value. |
| `-output-file`             | `./user.csv`                               | Path to the output CSV. Relative paths are resolved from the program's working directory.                              |

The optional `X-API-Token` request header is read from the
`RADIOID_API_TOKEN` environment variable. The request is sent without the
header when the variable is unset or empty.

Country matching ignores case and surrounding whitespace and uses
Jaro-Winkler similarity. Separate multiple names with commas; each non-empty
name must contain at least three characters. For example,
`-country "Poland, Germany"` includes records matching either country, and
`Poland` matches `polend` at the default threshold.

## Dump downloader examples

PowerShell:

```powershell
$env:RADIOID_API_TOKEN = "your-token"
.\radioid-dumps.exe `
  -api-type dmr `
  -country "Poland,Germany" `
  -country-match-threshold 85 `
  -output-file "C:\data\users.csv" `
  -user-agent "radioid-export/1.0 (ops@example.com)"
```

Linux:

```sh
RADIOID_API_TOKEN="your-token" ./radioid-dumps \
  -api-type nxdn \
  -country "Poland" \
  -output-file "/var/lib/radioid/nxdn-poland.csv" \
  -user-agent "radioid-export/1.0 (ops@example.com)"
```

To download all records without country filtering, omit `-country`:

```sh
./radioid-dumps -api-type cplus -output-file ./cplus.csv
```

## Dump downloader cron example

This example runs every day at 03:15. Configure `RADIOID_API_TOKEN` in the
cron job's environment or provide it through a protected secret mechanism;
avoid storing the token directly in the crontab.

```cron
15 3 * * * /opt/radioid/run-dump.sh
```

The wrapper script can contain:

```sh
#!/bin/sh
exec /opt/radioid/radioid-dumps \
  -api-type dmr \
  -country Poland \
  -output-file /var/lib/radioid/users.csv \
  -user-agent "radioid-export/1.0 (ops@example.com)" \
  >> /var/log/radioid-dumps.log 2>&1
```

Ensure the output directory exists and is writable by the account running
the job.

## Dump downloader output and errors

The output CSV has the columns
`RADIO_ID,CALLSIGN,FIRST_NAME,LAST_NAME,CITY,STATE,COUNTRY`. The downloader
checks the HTTP status, exact CSV header, record width, and numeric
`RADIO_ID` values while streaming the response.

The output file is replaced only after a successful download, validation,
and filtering operation. On an HTTP, CSV, or file error—or when the country
filter produces no records—the program reports an error and leaves the
existing output file unchanged.

## JSON API client

`api/radioid.go` retrieves user data from the RadioID JSON API, follows its
pagination, and writes the records as CSV.

Build it separately from the dump downloader:

```powershell
go build -o radioid-api.exe .\api\radioid.go
```

On Linux:

```sh
go build -o radioid-api ./api/radioid.go
```

### API client parameters

| Parameter      | Default                                    | Description                                                                                               |
| -------------- | ------------------------------------------ | --------------------------------------------------------------------------------------------------------- |
| `-server-url`  | `https://radioid.net/api/`                 | Base URL for the JSON API. Must be an HTTP or HTTPS URL without a query or fragment.                      |
| `-user-agent`  | `radioid-export/1.0 (contact@example.com)` | Value sent in the `User-Agent` request header.                                                            |
| `-api-type`    | `dmr`                                      | User API type: `dmr`, `nxdn`, or `cplus`.                                                                 |
| `-country`     | `Poland`                                   | Comma-separated country filter passed as repeated `country` query parameters. Set it to an empty string to omit the filter and request all countries. |
| `-output-file` | `users.csv`                                | Path to the output CSV. Relative paths are resolved from the program's working directory.                 |

The optional `X-API-Token` header is read only from the
`RADIOID_API_TOKEN` environment variable. When unset or empty, the request
is sent without the header.

The API type selects the corresponding endpoint:

| Type    | Endpoint           |
| ------- | ------------------ |
| `dmr`   | `/api/dmr/user/`   |
| `nxdn`  | `/api/nxdn/user/`  |
| `cplus` | `/api/users/cplus` |

When `-country` is empty, no country parameter is sent to the API. Separate
multiple country names with commas; surrounding whitespace is trimmed, empty
values are ignored, and each non-empty name must contain at least three
characters. For example, `-country "Canada, United States"` sends
`country=Canada&country=United+States` (the space is URL-encoded), and the API
applies both filters. The program follows the response `page` and `count`
values until all matching results are fetched.

### API client examples

PowerShell:

```powershell
$env:RADIOID_API_TOKEN = "your-token"
.\radioid-api.exe `
  -api-type dmr `
  -country "Canada,United States" `
  -output-file "C:\data\users.csv" `
  -user-agent "radioid-export/1.0 (ops@example.com)"
```

To request all countries, pass an empty country:

```powershell
.\radioid-api.exe -api-type cplus -country "" -output-file "C:\data\cplus.csv"
```

Linux:

```sh
RADIOID_API_TOKEN="your-token" ./radioid-api \
  -api-type nxdn \
  -country "Poland" \
  -output-file "/var/lib/radioid/nxdn-poland.csv" \
  -user-agent "radioid-export/1.0 (ops@example.com)"
```

### API client cron example

This example runs every day at 03:30. Make `RADIOID_API_TOKEN` available in
the cron job's environment through a protected secret mechanism; avoid
storing the token directly in the crontab.

```cron
30 3 * * * /opt/radioid/run-api.sh
```

The wrapper script can contain:

```sh
#!/bin/sh
exec /opt/radioid/radioid-api \
  -api-type dmr \
  -country Poland \
  -output-file /var/lib/radioid/users.csv \
  -user-agent "radioid-export/1.0 (ops@example.com)" \
  >> /var/log/radioid-api.log 2>&1
```

The API downloader writes the same CSV columns as the dump downloader. If
the request fails or returns no records, it reports an error and leaves
the existing output file unchanged.

## Building Linux binaries

Run these commands from the repository root. The Makefile builds for
Linux/amd64 by default:

```sh
make dumps
```

Build the API program with:

```sh
make api
```

Build both programs with `make`.
To target ARM64, run `make dumps GOARCH=arm64`. GNU Make must be installed.

You can also cross-compile the dump downloader directly with Go, without
Make:

```sh
GOOS=linux GOARCH=amd64 go build -o radioid-dumps-linux-amd64 ./dumps/radioid.go
```

The API downloader can be built the same way:

```sh
GOOS=linux GOARCH=amd64 go build -o radioid-api-linux-amd64 ./api/radioid.go
```

Change `GOARCH` to match the target Linux system, for example `arm64`.
