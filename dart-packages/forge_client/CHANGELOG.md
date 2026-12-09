## 1.0.0-dev

- Initial release.
- Export `SseParser` and `SseEvent` from `package:forge_client/forge_client.dart`.
- Devtools no longer record a mutation's request body, in the log or in explain output. The operation, method, path and query still show.
- Request streams: `RestTransport.stream` (the `RequestStreamTransport` interface) sends an operation like any REST call and yields its `text/event-stream` response as raw `SseFrame`s, with `Last-Event-ID`, the transport's credentials and one refresh on a 401 before the stream opens. `SseFrameParser` and `decodeSseFrames` parse frames by the same rules as `SseParser`.
- `HttpStatusError.message` reads the server's JSON `message`, else `error`, else the body text.
