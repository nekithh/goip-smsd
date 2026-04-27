# GoIP UDP protocol (this project)

## Transport

- UDP payloads are interpreted as **UTF-8** (invalid bytes replaced per Go `ToValidUTF8`).

## Inbound (device → this server)

### Keep-alive / register

If the text contains a token `req:<n>` (regex `(?:^|;)req:(\d+)(?:;|$)`), reply:

```text
reg:<n>;status:0;
```

On every `n` with `n % 10 == 0`, the server also **flushes the spool** to PostgreSQL (same as the old Python service).

### Incoming SMS

```text
RECEIVE:<recvid>;<key:value;…>
```

Tail is semicolon-separated `key:value`. Common keys: `id` (client id, may end with `_<channel>`), `pass`, `srcnum`, `msg` (URL-encoded in many stacks).

On success, reply (note the space after `RECEIVE`):

```text
RECEIVE <recvid> OK
```

## Outbound (this server → device)

> Implemented to match the sequence used in [styryl/node-goip `lib/sms/socket-sms.js`](https://github.com/styryl/node-goip/blob/master/lib/sms/socket-sms.js) (see also [`internal/sender`](https://github.com/sms-server/goip-sms/tree/master/internal/sender) in this repo).

The **device** must be listening on UDP (port often **9991** in the vendor UI, **not** the same as your inbound listen port). Each line is sent with a trailing newline; responses are checked to start with the expected tag and a session id `10000`–`99999`.

1. **MSG** – payload chunk

   `MSG <id> <len> <text>` where `<len>` is the JavaScript `String#length` (UTF-16 code units) of `<text>`, and `<text>` is truncated to 3000 such units (see `internal/protocol/udp_send.go`).

2. Device responds with a line whose prefix is `PASSWORD <id>` (then we send the password line).

3. **PASSWORD** – `PASSWORD <id> <password>`

4. Device responds with prefix `SEND <id>`.

5. **SEND** – `SEND <id> 1 <E.164 or digits>` (second field `1` as in the reference client).

6. Device responds with prefix `OK <id> …` (we parse the next fields for vendor ids and store the full line in the API response).

7. **DONE** – `DONE <id>`

8. Device responds with prefix `DONE <id>`.

**ERROR** lines use prefix `ERROR <id>`; the client aborts and surfaces the string.

This project does not implement the GoIP **HTTP** send API; only the UDP path above.
