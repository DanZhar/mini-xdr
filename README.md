# mini-xdr

A minimal XDR-style backend in Go: a Threat Intelligence service that aggregates IoC feeds, and an Incident service that correlates security events into incidents.

## Run locally

You need Go (see `go.mod` for the required version), Docker Compose, Make, and curl. Run the commands from the repository root.

Start PostgreSQL and apply both migrations.

```sh
docker compose up -d --wait postgres
make migrate-ti migrate-incident
```

Start TI on port 8080 in one terminal.

```sh
make run-ti
```

Start Incident on port 8081 in another terminal.

```sh
make run-incident
```

To enable periodic URLhaus imports, set `URLHAUS_AUTH_KEY` in a local `.env` file before starting TI. The demo below works without a key.

## End-to-end demo

Submit an event with a URL that matches a threat indicator. The Incident
service queries TI, saves the incident in PostgreSQL, and returns its ID.
You can use that ID to read the incident back.

In a third terminal, check that both services return `ok`.

```sh
curl -fsS http://127.0.0.1:8080/healthz && printf '\n'
curl -fsS http://127.0.0.1:8081/healthz && printf '\n'
```

Add a synthetic URL indicator to the local TI database.

```sh
docker compose exec -T postgres psql -U xdr -d ti -v ON_ERROR_STOP=1 -c \
  "INSERT INTO indicators (type, value, first_seen, last_seen)
   VALUES ('url', 'https://mvp-check.invalid/', now(), now())
   ON CONFLICT (type, value) DO NOTHING"
```

Submit an event with that URL. The response is HTTP 200 with the saved incident. Repeating the same request returns the same ID.

```sh
curl -fsS http://127.0.0.1:8081/events \
  -H 'Content-Type: application/json' \
  --data '{"event_id":"mvp-check-1","url":"https://mvp-check.invalid/"}'
```

Read the incident by ID. Replace `1` with the `id` from the POST response.

```sh
curl -fsS http://127.0.0.1:8081/incidents/1
```

An event with an unknown URL returns HTTP 204 and creates no incident.

```sh
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8081/events \
  -H 'Content-Type: application/json' \
  --data '{"event_id":"mvp-check-unknown","url":"https://mvp-unknown.invalid/"}'
```
