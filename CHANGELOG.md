# Changelog

## [2.0.0](https://github.com/xraph/forge/compare/v1.12.4...v2.0.0) (2026-12-16)


### ⚠ BREAKING CHANGES

* **consensus:** remove the unused TracingManager
* **telemetry:** a sampler or a span processor's OnStart no longer sees http.request.method, url.scheme, url.path, network.protocol.version, http.request.method_original, server.address, user_agent.original or pyroscope.profile.id. They're on the span by OnEnd and in every export. None of forge's samplers read attributes, but a processor you added with forge.RegisterSpanProcessor that reads them in OnStart has to move that to OnEnd.
* **metrics:** delete the StatsD and Influx formatters
* **grpc:** the gRPC port opens when app.Start returns, not when the extension starts. An extension Start or a lifecycle hook that dials the local gRPC server, or reads GetServer, IsRunning or GetServices, now sees a server that isn't serving yet. Do that after app.Start returns. A listen or TLS error still fails app.Start, now from the "grpc-serve" hook, and at that point the app counts as started, so call app.Stop as you would after any other failed after-start hook.
* **router:** an error returned by a UseGlobal middleware used to be dropped by the PureMiddleware wrapper around it, so the client got an empty 200 and the HTTP metrics and span recorded 200. The error now goes through the router's error handler. An extension middleware that returns forge.Unauthorized gives you a 401, and metrics and tracing record the 401. A test that expected the empty 200 needs the real status. Middleware that writes its own response and returns nil sees no change.
* **grpc:** an app whose TLS files don't load used to come up serving plaintext and now fails to start. Fix the paths or turn enable_tls off. Clients that were connecting with -plaintext to such a server were never getting the TLS you configured.
* **grpc:** record rpc.server.call.duration in place of the grpc_* series
* **metrics:** on a WebSocket, SSE or WebTransport route, http_server_request_duration_seconds used to cover the whole connection, and http_server_active_requests counted every open stream. Now the histogram covers the handshake only (status 101 for a WebSocket, 200 for SSE), and an open stream is counted in forge_stream_connections_active instead. If you chart stream lifetime through the HTTP histogram, or alert on active requests as a proxy for connected clients, move those panels to forge_stream_connection_duration_seconds and forge_stream_connections_active. Your request latency percentiles drop on apps with long-lived streams, since those observations are now handshakes measured in milliseconds.
* **metrics:** semconv HTTP server metrics replace the unlabelled forge_http series

### Features

* **cli:** add forge dev --observability to send an app's telemetry to the local stack ([64bbf0a](https://github.com/xraph/forge/commit/64bbf0a99198a928f99476f1b19fde6bc6774f48))
* **cli:** add forge observability up, down, status and export ([c5ad464](https://github.com/xraph/forge/commit/c5ad464e8517ce712953a23c7d0831eef413286b))
* **client:** per-media-type response schemas, and file downloads returned as Blobs ([#139](https://github.com/xraph/forge/issues/139)) ([248c5fb](https://github.com/xraph/forge/commit/248c5fbf844e65217987c2c3b35372d970b7df05))
* **client:** request streams for SSE operations that send a request ([#138](https://github.com/xraph/forge/issues/138)) ([868b344](https://github.com/xraph/forge/commit/868b3447c72dc3dc5340ae9d80e3f08e5ae04f5e))
* **client:** resolve deployment endpoints and bounded runtime retries ([4ae9fc0](https://github.com/xraph/forge/commit/4ae9fc0ae5fc15c1e7bd991a91ed1f216924053c))
* **cli:** export the Forge Service dashboard and rules for your own Grafana ([a822add](https://github.com/xraph/forge/commit/a822add2a7f8cf0abc54fd4b9c4291fac0d74997))
* **cli:** generate grove v1.10 Add migrations from create-go ([c04cb2d](https://github.com/xraph/forge/commit/c04cb2d3f037ec4caeaf63ce809315567b1ee2f1))
* **cli:** generate the Grafana stack's provisioning and scrape targets ([ffab61d](https://github.com/xraph/forge/commit/ffab61d31a125cfd53c0b7ab5f21a63ebbbf6100))
* **cli:** render the Forge Service dashboard and Prometheus alert rules ([a6c2f43](https://github.com/xraph/forge/commit/a6c2f43c6184399f752e6b5588d61d9fd1511959))
* **cli:** run the grafana/otel-lgtm stack as one long-lived container ([ddfe4f1](https://github.com/xraph/forge/commit/ddfe4f1ae45514d52904947a97b68594bbdbfd51))
* **cmd/forge:** let apps share a main package through app.main and dev.env ([7ad8a35](https://github.com/xraph/forge/commit/7ad8a35fbea459ae5adef91010d8e7fa279e950a))
* **conduit:** add a leased service registry to Redis Streams ([8d2247e](https://github.com/xraph/forge/commit/8d2247e960c84762fa6578458afe336a09193aec))
* **conduit:** add a leased service registry to the PostgreSQL provider ([103030f](https://github.com/xraph/forge/commit/103030f18aba8646d28bb65bd2b13f853689b3d9))
* **conduit:** add broker consumer controls and resumable backfill ([48acc83](https://github.com/xraph/forge/commit/48acc831ec67fe6048bc2ea77ab1b09975d1b7fb))
* **conduit:** add consumer controls and backfill to Redis Streams ([41ac764](https://github.com/xraph/forge/commit/41ac76443d92403c32094c87432dca522f42c488))
* **conduit:** add consumer controls and backfill to the PostgreSQL provider ([6d76b8d](https://github.com/xraph/forge/commit/6d76b8d1a5f96f873dc9e3a2e530bc239115f627))
* **conduit:** add dead letters and retention to the PostgreSQL provider ([26852dc](https://github.com/xraph/forge/commit/26852dc1ee1aa31d88cc5102e7a1942744b5f061))
* **conduit:** add Redis Streams and Kafka providers with broker conformance ([eaf38a4](https://github.com/xraph/forge/commit/eaf38a4824c74ab2467e3cd0355688c52e6e7cf8))
* **conduit:** add request and reply RPC to Redis Streams ([4c2bb0e](https://github.com/xraph/forge/commit/4c2bb0e74ea1bc3885db9ad6c514a6f1aace0f22))
* **conduit:** add request and reply RPC to the PostgreSQL provider ([54717e4](https://github.com/xraph/forge/commit/54717e45116608e333f7918e3a2c564cbbbe1de7))
* **conduit:** add service messaging and discovery ([eff3491](https://github.com/xraph/forge/commit/eff34915ed06f19cdfbe3dc62a5e2edf9de9e0a7))
* **conduit:** add the PostgreSQL provider's schema and streams ([5c54cba](https://github.com/xraph/forge/commit/5c54cba7ad6dfa1597c171b5188a7aa216c5b3bc))
* **conduit:** add typed broker RPC and graceful request draining ([dff5843](https://github.com/xraph/forge/commit/dff5843bea87d206fceb40f51e0268ce1141657c))
* **conduit:** carry trace context in envelope headers from prepare to handler ([c70a094](https://github.com/xraph/forge/commit/c70a094d97a1eb100c1a2d5f0486ae81033d5721))
* **conduit:** deliver PostgreSQL messages in commit-safe order ([49b999b](https://github.com/xraph/forge/commit/49b999b32a800571ad0a9c7bc79ac570741fc571))
* **conduit:** infer Forge identity and load service configuration ([4714fb6](https://github.com/xraph/forge/commit/4714fb6abf5c75c21443d2742f3fadbf22df7ded))
* **conduit:** log PostgreSQL listener outages ([d612aae](https://github.com/xraph/forge/commit/d612aae4a36b117438825a1e7c726c1972f1dfd5))
* **conduit:** publish to PostgreSQL with transactional wakeups ([f7b2dcb](https://github.com/xraph/forge/commit/f7b2dcb0c1f1955968b76da68683bc2448c7649d))
* **conduit:** read PostgreSQL messages after a position ([4222652](https://github.com/xraph/forge/commit/42226524924941d9b06400d38c79b272417bf18f))
* **conduit:** repair a restored PostgreSQL database with Rebase ([05e4a48](https://github.com/xraph/forge/commit/05e4a4803f329edd82de6f6bd6c27d8d770d225f))
* **dashboard:** add a span processor that feeds the trace store from OTel spans ([39ee763](https://github.com/xraph/forge/commit/39ee763e5989ecb891a706d0b6836247e7946c81))
* **dashboard:** enforce local dispatch admission before caching ([da20c5c](https://github.com/xraph/forge/commit/da20c5ce5113bb1a30c6f50a36063b88224576f4))
* **dashboard:** expose command envelope identity to handlers ([97dbf04](https://github.com/xraph/forge/commit/97dbf04160fd5a1eb696926dae73859608bac246))
* **dashboard:** feed the trace viewer from the app's OTel spans ([d054454](https://github.com/xraph/forge/commit/d05445469fc981425f956ece3372d5fc72d142b1))
* **deploy:** accept an observability block on kubernetes targets ([70b31c7](https://github.com/xraph/forge/commit/70b31c78bdda02d7e3f5fea1230be345d4020d7e))
* **deploy:** apply and observe approved Kubernetes plans ([82e4245](https://github.com/xraph/forge/commit/82e4245eec82eb715f382db2414f586570bb441e))
* **deploy:** apply reviewed Compose plans with durable infrastructure ([3233a7c](https://github.com/xraph/forge/commit/3233a7c38c348e5e8935d5ad01b4b2815f6dce4a))
* **deploy:** embed deployment workspace with saved target profiles ([4466e70](https://github.com/xraph/forge/commit/4466e702654d9767adeff72a8c7b729665ef2700))
* **deploy:** export reviewed Kubernetes controller handoffs ([79600a3](https://github.com/xraph/forge/commit/79600a30a5975bbd7dd3659fdcc6da0f9a4562bf))
* **deploy:** inspect registered infrastructure requirements ([90f6f0b](https://github.com/xraph/forge/commit/90f6f0b9aebf0ed014fc283dd8e29bd3a34a2011))
* **deploy:** persist settings and state with fenced SQL authority ([7f22003](https://github.com/xraph/forge/commit/7f22003503ab9a7fbaf06bdff5eb2905fc44dcd9))
* **deploy:** publish approved images without changing workloads ([fc2f763](https://github.com/xraph/forge/commit/fc2f763967029f20a4d1ef896aeea9bfd621820c))
* **deploy:** render Kubernetes services and durable backend recipes ([871eb85](https://github.com/xraph/forge/commit/871eb8549e1fd4870069c8013493819d0debf2f6))
* **deploy:** render ServiceMonitors and OTEL_* env for kubernetes observability ([8aef1f9](https://github.com/xraph/forge/commit/8aef1f91aaaaaeaa1ea1223cf181737b54b28bef))
* **deploy:** run authenticated local deployment workbench ([79359ad](https://github.com/xraph/forge/commit/79359adb802a7e3c3075e6af14dc483c81b1f40d))
* **deploy:** share authoritative settings and connections across CLI and UI ([7aa8533](https://github.com/xraph/forge/commit/7aa8533cd084db6e0fe185ea2cf292e73491bf05))
* **deploy:** share immutable image builds and registry delivery ([9d3ec64](https://github.com/xraph/forge/commit/9d3ec64420736a32a0809b966a22337bca81d3ee))
* **deploy:** validate Render and DigitalOcean deployment exports ([6ea1305](https://github.com/xraph/forge/commit/6ea130576a4d4ed36e8b344c7ffb9d6e8ca51dfb))
* **deploy:** wire gateways and portable hosted handoffs ([73bfa1a](https://github.com/xraph/forge/commit/73bfa1ade231f62f9e58a75451fbdd05c3260446))
* **discovery:** load deployment config and advertise reachable addresses ([b62611c](https://github.com/xraph/forge/commit/b62611c584e2a46508069ba1b25b73deec1ffcc4))
* **discovery:** send each route's body size and timeout limits over FARP ([#135](https://github.com/xraph/forge/issues/135)) ([e78ef33](https://github.com/xraph/forge/commit/e78ef33a5a3b9233518b71a0e37073b9d300f262))
* **events:** trace events from publish to handler and switch to semconv durations ([f326f24](https://github.com/xraph/forge/commit/f326f2428635a3de8f031c5f35784709e8bb31c0))
* **extensions:** read the config file in features and auth ([8836a2a](https://github.com/xraph/forge/commit/8836a2a7610f222316c4b1de2073954d481492d5))
* **extensions:** use snake_case config keys in mcp, cache and security ([61034d4](https://github.com/xraph/forge/commit/61034d455f06e96a99378072badd7e6fdb0f0d6d))
* **grpc:** record rpc.server.call.duration in place of the grpc_* series ([04dd2c1](https://github.com/xraph/forge/commit/04dd2c1c70a17d22d6ebdef905e703f73207bba8))
* **grpc:** register app services with WithService and WithServiceRegistrar ([acf3cd3](https://github.com/xraph/forge/commit/acf3cd3bea2880bfa6dcf8307c51440d84a1abe7))
* **grpc:** report checker changes from health Watch and statuses from List ([d6d69b8](https://github.com/xraph/forge/commit/d6d69b88ef9e22cb98d418d99df7f05e0487c2ae))
* **grpc:** start the server at the end of app.Start so other extensions can register ([c96d1d9](https://github.com/xraph/forge/commit/c96d1d9d970a959b01afe4a7b55a069503472f51))
* **grpc:** trace outbound gRPC calls from conduit and ClientDialOptions ([6a83e26](https://github.com/xraph/forge/commit/6a83e26ca86d6a00096a110f3aad048ff85534a2))
* **grpc:** trace served calls with otelgrpc and put trace IDs on the log context ([78e33f3](https://github.com/xraph/forge/commit/78e33f33a6f9125cdaa8a3cbaff7b135a72d335c))
* histogram units in HistogramOpts and span ID log helpers in forge ([f9f3148](https://github.com/xraph/forge/commit/f9f3148e02e50b92806c2bf9f41e2fa64cdc5de4))
* **kafka:** trace records from send to handler and record semconv durations ([e275ff3](https://github.com/xraph/forge/commit/e275ff34700891ab6984dfc8090c618ce909cea0))
* **metrics:** add an OTLP producer over the registry stream ([c143e1f](https://github.com/xraph/forge/commit/c143e1f332a234a01f360dd456538a098012f3ba))
* **metrics:** cap series per metric and register WithLabels children ([54cf85c](https://github.com/xraph/forge/commit/54cf85c8a6a49c7d2b008b1c373779a64bb5ba35))
* **metrics:** export semconv names unprefixed with unit suffixes and exemplars ([103a23d](https://github.com/xraph/forge/commit/103a23d588aeef7722dde69d3a6e2419ed4cb116))
* **metrics:** label vectors for custom metrics ([fb16bb2](https://github.com/xraph/forge/commit/fb16bb25eeeab53e8f0f4b3ff02e6e27a583f6cd))
* **metrics:** let the collector hand out an OTLP producer ([0f36f31](https://github.com/xraph/forge/commit/0f36f31a6faa6ec9c06eb9f2ea34a44165f2a78e))
* **metrics:** push Go and process collector families with their scrape names ([78fdb85](https://github.com/xraph/forge/commit/78fdb856f5d7af2fac9ee8783afa242bb5772fa2))
* **metrics:** push metrics over OTLP when an endpoint is configured ([2b0990e](https://github.com/xraph/forge/commit/2b0990e561e8baa61ae3f5692111946b5e4d3fa0))
* **metrics:** report delta temporality from the OTLP producer ([b589d88](https://github.com/xraph/forge/commit/b589d88d834727d0253d831aaf7e4e09be286f07))
* **metrics:** semconv HTTP server metrics keyed by matched route ([0276c4b](https://github.com/xraph/forge/commit/0276c4b7ce8f6027603774d87aea901c30cbfc60))
* **metrics:** semconv HTTP server metrics replace the unlabelled forge_http series ([3f0b55a](https://github.com/xraph/forge/commit/3f0b55ab255de20bbc2299488cd495a804525fa9))
* **metrics:** stream connection metrics, with stream routes timed by their handshake ([d463379](https://github.com/xraph/forge/commit/d4633798ef173639304fbff583ba0f746e6d23ed))
* **profiling:** push profiles to Pyroscope through grafana/pyroscope-go ([bf818fb](https://github.com/xraph/forge/commit/bf818fb81d6cadfffc93aba0fd85e594864bc922))
* **profiling:** resolve profiling config from code, forge config and PYROSCOPE_* env ([646cf80](https://github.com/xraph/forge/commit/646cf80a9315803653edab1c85bcff8bd78b645a))
* push profiles to Pyroscope and link sampled spans to their CPU profile ([2c9d05c](https://github.com/xraph/forge/commit/2c9d05ceebe652451ebb0030218903b184020e74))
* **queue:** trace messages from publish to handler and record messaging durations ([35e5019](https://github.com/xraph/forge/commit/35e50193f2b2e504107850aa6b55dfedbddbcb5d))
* **router:** mark stream routes established after upgrade or first flush ([7c4648b](https://github.com/xraph/forge/commit/7c4648b0184bce6ac2791cbd614002e241fca20d))
* **router:** record 5xx errors and recovered panics on the request span ([ab7a043](https://github.com/xraph/forge/commit/ab7a0430540eb5456e0c98041f17675c8e9e893a))
* **router:** report a stream route's kind and establishment to outer middleware ([05ea988](https://github.com/xraph/forge/commit/05ea988ecefb6fd9903373ce843dafa63856654d))
* **router:** report stream open, close and messages to a stream observer ([afa7096](https://github.com/xraph/forge/commit/afa7096ea96811bedd8402934be0ce0c91981d52))
* **router:** report the matched route pattern to outer middleware ([325bb6d](https://github.com/xraph/forge/commit/325bb6de0a4c63f783123f3bfcd1253bc76785be))
* **shared:** report the matched route through RouteMatch.OnMatched ([724272e](https://github.com/xraph/forge/commit/724272e6667a4a605d3116bda65cdf7e4594b4b8))
* **telemetry:** bridge go-utils log lines to OTLP ([03b675a](https://github.com/xraph/forge/commit/03b675a732ed631efd248324721447a7521ceca1))
* **telemetry:** export logs over OTLP when an endpoint is set ([56d1ffb](https://github.com/xraph/forge/commit/56d1ffb833972531403297a4229a6b3f1c3f0085))
* **telemetry:** instrumented outbound HTTP client and transport ([68dc4e2](https://github.com/xraph/forge/commit/68dc4e205374eb871ffb3e2f6266977a466ba948))
* **telemetry:** keep log export off in test binaries unless enabled ([9f62214](https://github.com/xraph/forge/commit/9f62214fe37d80f8e85add6fdad21451b79f55c8))
* **telemetry:** label sampled requests with span_id and span_name for the CPU profiler ([8246fed](https://github.com/xraph/forge/commit/8246fed603985414ca9c220ef9e8d0056bcd38b7))
* **telemetry:** OTLP/HTTP tracer provider with rate-limited export errors ([258dc92](https://github.com/xraph/forge/commit/258dc92b27b62476f40ab686f1f73ccd9d47f2dd))
* **telemetry:** push metrics over OTLP/HTTP from a private meter provider ([ba6f9c6](https://github.com/xraph/forge/commit/ba6f9c688d184b33d21cea0fc2fdbf23f0e2c1bd))
* **telemetry:** resolve OTLP log export settings ([9cfe479](https://github.com/xraph/forge/commit/9cfe47994f87942de92e6b4fdb0ed3e361e2dcf5))
* **telemetry:** resolve OTLP metrics export settings from code, config and env ([3efb70a](https://github.com/xraph/forge/commit/3efb70a7ae856739a95f500c5a65bf55295b346b))
* **telemetry:** resolve tracing config from code, file and OTEL env ([781a643](https://github.com/xraph/forge/commit/781a6435cb28b916761f1fb1c8576f981e8fc839))
* **telemetry:** server span middleware named after the matched route ([f168762](https://github.com/xraph/forge/commit/f168762187e0a39687f8d98270e02e2696590e23))
* **telemetry:** shared resource and parent-based sampler ([7311718](https://github.com/xraph/forge/commit/7311718e0858721c4c3ace6bf959e7e091ed6257))
* trace every request and export over OTLP when an endpoint is set ([117182f](https://github.com/xraph/forge/commit/117182fc88eaaeaa30d08ed6d16af18569dbc9b5))
* **tracing:** add the messaging package and trace context helpers for message headers ([e3a2f7f](https://github.com/xraph/forge/commit/e3a2f7f7f853c7b1cac4f0f75fdd35a2ae550cb8))
* **tracing:** always sample lifecycle roots and let processors ask for unsampled spans ([a9f80f8](https://github.com/xraph/forge/commit/a9f80f836a2dc3c38dcc7c2b76c90f07c830cfef))
* **tracing:** trace extension register, start and stop ([1f45347](https://github.com/xraph/forge/commit/1f4534760cb580588fa6ccff547ee9fc939595e5))


### Bug Fixes

* bumped confy version ([23956ac](https://github.com/xraph/forge/commit/23956acc2994e5b71c156146ae03cc726bdf5df6))
* **cli:** catch ports Docker Desktop holds and clean up after a failed stack start ([f9ddbb4](https://github.com/xraph/forge/commit/f9ddbb41c022443941a90be4d256642c2f530326))
* **client:** escape spec text in generated clients and harden the CLI ([#129](https://github.com/xraph/forge/issues/129)) ([1fde00c](https://github.com/xraph/forge/commit/1fde00c3f73bde661e50ec0f379ac839c84adbfd))
* **client:** keep cache tags on pointer-slice envelopes and renamed stream entities ([#133](https://github.com/xraph/forge/issues/133)) ([be91306](https://github.com/xraph/forge/commit/be91306f8dc198b160d8270fadf0f1f9c5f237d2))
* **client:** keep codec imports and files right when schemas differ by case ([#118](https://github.com/xraph/forge/issues/118)) ([f4f3172](https://github.com/xraph/forge/commit/f4f3172995288ef01d7f00cb73d32110691c0646))
* **client:** keep streams out of REST clients, and add refetchInterval ([#121](https://github.com/xraph/forge/issues/121)) ([0c56e66](https://github.com/xraph/forge/commit/0c56e66525fc5739a21962b135595635aced42a0)), closes [#100](https://github.com/xraph/forge/issues/100)
* **client:** preserve nullable array item types ([70db6cf](https://github.com/xraph/forge/commit/70db6cfd612ccba7db16396689a43ea7f6797ed6))
* **client:** preserve streaming protocols and omit unused helpers ([a52b18c](https://github.com/xraph/forge/commit/a52b18c93e8e3faa64a2002e42a0c3a54771bd64))
* **cli:** keep metrics on the scrape path when forge sends traces to the stack ([71de4a6](https://github.com/xraph/forge/commit/71de4a6600a8e0775cc16e2789a02d21b5416f89))
* **cli:** let forge dev --docker build projects with local replaces ([0473f1c](https://github.com/xraph/forge/commit/0473f1cd0f3ff16229ace17e1c1b60a736bbec58))
* **cli:** pin streaming client generator fixes ([b0f1622](https://github.com/xraph/forge/commit/b0f1622a9bcf2cf75833f0e456d44cf1517f3fd5))
* **cli:** pin the forge release with nullable array item types ([a070a2e](https://github.com/xraph/forge/commit/a070a2ee3ea2830363343c5564036ebbf42fcb7a))
* **cli:** point the busy-port hint at forge obs up ([97938c1](https://github.com/xraph/forge/commit/97938c156fe257abbff30ec1182d020526182e20))
* **cli:** wire forge dev --docker -O to the stack over a shared docker network ([62ab4f4](https://github.com/xraph/forge/commit/62ab4f413edf6c071cc1acf8daa727ab881e093d))
* **cmd/forge:** build before stopping the running app in forge dev ([0fbd4dd](https://github.com/xraph/forge/commit/0fbd4dde4cb13b324566290b29da8584463c1a4c))
* **cmd/forge:** build the app's main package in forge dev, not main.go alone ([2f92420](https://github.com/xraph/forge/commit/2f92420b770259d99daffe962b0d0ba7e4360bd8))
* **conduit:** accept pool settings in the PostgreSQL listener URL ([ffe531f](https://github.com/xraph/forge/commit/ffe531f1d2c2a9c96ab1de589b750d35e67740e2))
* **conduit:** allow periodic Redis fsync to confirm durable writes ([75b115f](https://github.com/xraph/forge/commit/75b115f81861422b2c2f29609c0108d8ab983c93))
* **conduit:** back off a PostgreSQL listener whose connection keeps dropping ([4ab0246](https://github.com/xraph/forge/commit/4ab02468a3fba3f5b80b6a470aa176ab46bc6598))
* **conduit:** back off PostgreSQL re-polls while a transaction holds the horizon ([020f0ae](https://github.com/xraph/forge/commit/020f0ae8e63207a96c56bb3de849f4bc146b9995))
* **conduit:** bound the PostgreSQL backlog window in the index scan ([70cb250](https://github.com/xraph/forge/commit/70cb25031809e30e8f0b4ea1b63ef965af38bf6a))
* **conduit:** close PostgreSQL replay, stale reply and empty subject gaps ([72afed7](https://github.com/xraph/forge/commit/72afed762ec699d9ffcb8c0d1962ac31eb07c4a3))
* **conduit:** fail loudly when a PostgreSQL cursor is ahead of the cluster ([a411066](https://github.com/xraph/forge/commit/a411066c0ca8f22715c3d7ba8910bb9e8743b865))
* **conduit:** give a retried PostgreSQL RPC its own reply ([16485af](https://github.com/xraph/forge/commit/16485afa31d329842a62bf0623248a74857c168c))
* **conduit:** keep automatic discovery and RPC choices working on upgrade ([66854d0](https://github.com/xraph/forge/commit/66854d0f8667dcf8ec4595e850eee2245ee9e28e))
* **conduit:** keep the app's notification handler off the PostgreSQL listener ([c8cfb1b](https://github.com/xraph/forge/commit/c8cfb1b3b225955494d06edad8bc7ebcfb0180bc))
* **conduit:** leave the memory provider out of automatic RPC selection ([7afd612](https://github.com/xraph/forge/commit/7afd6128d7bf6e02df4033a94118fcb4a10c7d95))
* **conduit:** let the PostgreSQL listener connect to a direct URL ([6aefa96](https://github.com/xraph/forge/commit/6aefa96d1f7ae006ef978e2bec5064834f0b5f7c))
* **conduit:** migrate PostgreSQL without the database CREATE privilege ([e699e92](https://github.com/xraph/forge/commit/e699e92fc304501db223b0bc17351cd59d186e7c))
* **conduit:** order PostgreSQL delivery by transaction ID, not its text ([d68aa70](https://github.com/xraph/forge/commit/d68aa7029fb41ac7e23ffa78228c84bd4520a9fc))
* **conduit:** patch dependencies and bound cluster polls ([728f493](https://github.com/xraph/forge/commit/728f49368348cbb556ead9815671af3933499de7))
* **conduit:** prune only below the visibility horizon ([80d916b](https://github.com/xraph/forge/commit/80d916b595c90f9b24050de02acee067daf69910))
* **conduit:** reject a conflicting PostgreSQL backfill before claiming it ([2ca61cc](https://github.com/xraph/forge/commit/2ca61cc3b08f0fcb10029b756fedfe95efe7bbb8))
* **conduit:** repair start snapshots and reroute Redis requests from closing servers ([f3917e5](https://github.com/xraph/forge/commit/f3917e557da4a2b9e15306d7158fa22a825ab24b))
* **conduit:** report a Redis read that hits the caller's deadline as a deadline ([59cb9cd](https://github.com/xraph/forge/commit/59cb9cd5adfbfcc794eee2ca93d2bf43b114aa16))
* **conduit:** report the whole PostgreSQL listener outage and skip its PG13-only test ([0ce2989](https://github.com/xraph/forge/commit/0ce29899b36f64c59d6e963b9bc46d1b4edb95ee))
* **conduit:** retry Kafka rejections before append during topic startup ([d5bbb15](https://github.com/xraph/forge/commit/d5bbb15d59c02f0b6ea34751180fc064e08aeabc))
* **conduit:** route Redis RPC replies to the call that sent them ([d4987f1](https://github.com/xraph/forge/commit/d4987f15119b6d70456001bc8964516b0ef7b6d8))
* **conduit:** scope backfill recovery and gate broker fault integration ([4d7f71e](https://github.com/xraph/forge/commit/4d7f71ee1e0a75d9709d306b2565d536f22642b0))
* **conduit:** serve every Redis RPC procedure from one reader ([2f80c1e](https://github.com/xraph/forge/commit/2f80c1ed38419c01a9e7bc977de0d94b22e40c22))
* **conduit:** skip PostgreSQL DDL when the schema is current ([07df295](https://github.com/xraph/forge/commit/07df2952853ebd4c5c225557ea17305c8ea01cc7))
* **conduit:** stop idle PostgreSQL subscribers from busy polling and pinning the horizon ([9cc08fb](https://github.com/xraph/forge/commit/9cc08fbddd5868e811990b310fb9a8a241d41f5a))
* **conduit:** stop Redis RPC from starting a reply reader after Close ([cc31742](https://github.com/xraph/forge/commit/cc31742c3053fb656991b85223ed1a0fbbb9495f))
* **conduit:** sweep every aged-out PostgreSQL message on each pass ([77de49c](https://github.com/xraph/forge/commit/77de49cf3bb95721910f7c99e71606b34a3ca5dc))
* **conduit:** track pruned positions so a read after one is never wrongly resumable ([0b2f776](https://github.com/xraph/forge/commit/0b2f776602817c05843d3cb3036f08e3fdf6a4d3))
* **conduit:** wake only the PostgreSQL caller a reply belongs to ([6ad41dd](https://github.com/xraph/forge/commit/6ad41dddb4849843251c5d195b30497122a48519))
* **conduit:** walk large PostgreSQL backlogs in bounded windows ([40d916a](https://github.com/xraph/forge/commit/40d916a8d0b4f0a255807c193b4b636c2bbf8e0b))
* **config:** ignore config values that don't convert and log a warning ([79f6e9f](https://github.com/xraph/forge/commit/79f6e9f93c14e2e371ccab6e09631c5cce83cae1))
* **config:** let an option set a field to its zero value ([69857c6](https://github.com/xraph/forge/commit/69857c6c33c5a320d65e6beb042951d5795d732b))
* **config:** let config files override extension defaults ([eb8f1c6](https://github.com/xraph/forge/commit/eb8f1c67a2437154f47961cc0f9e942c72e04a80))
* **consensus:** make raft safe and wire the service, verify farp schemas ([#130](https://github.com/xraph/forge/issues/130)) ([2a6c517](https://github.com/xraph/forge/commit/2a6c517cef406502503d274493ff9d10072dc20f))
* **dart-client:** export the SSE parser, keep mutation bodies out of devtools ([#116](https://github.com/xraph/forge/issues/116)) ([941cbf0](https://github.com/xraph/forge/commit/941cbf0bfaaf2ac6a9480894a78107df27fcda74))
* **dart:** port nullable referenced field codecs from TypeScript ([368bd84](https://github.com/xraph/forge/commit/368bd844f40a0ac231190e12624dad2c5a502b17))
* **dashboard:** bind generic command replay to trusted scope ([81e035c](https://github.com/xraph/forge/commit/81e035c4e0412fa8e8a315edf54fb4f3f629cf71))
* **dashboard:** consume claims after typed output encoding fails ([921b236](https://github.com/xraph/forge/commit/921b2364020debf4c547cdffb25ef1b6d6d1e2f3))
* **dashboard:** enforce auth and CSRF everywhere, and lock down HLS and WebRTC ([#127](https://github.com/xraph/forge/issues/127)) ([7d6cff6](https://github.com/xraph/forge/commit/7d6cff6297c78d19573a99dfa120e67fe21fd97c))
* **dashboard:** match typed encoding failures by exact identity ([217abff](https://github.com/xraph/forge/commit/217abffa75f0e4f28325d86b6d25697acf6aef98))
* **dashboard:** preserve contract authorization errors ([1f46924](https://github.com/xraph/forge/commit/1f46924d22f76482376fcf7f6d025a476f80c8cb))
* **dashboard:** read the stream broker atomically and register the span processor last ([eb2d938](https://github.com/xraph/forge/commit/eb2d938002de5831ae3027966c092da076f3a8ce))
* **dashboard:** stop GetTrace writing shared spans and add an exchange side channel ([c2d6c33](https://github.com/xraph/forge/commit/c2d6c33230cef45c5a00d4e21c91f0458a7a3644))
* **deploy:** enforce runtime identity and export boundaries ([3ed25d8](https://github.com/xraph/forge/commit/3ed25d8e44d7e9ee6b3dd447bd126c7eb1df7938))
* **deploy:** find the ServiceMonitor API through discovery instead of reading CRDs ([c8dff6f](https://github.com/xraph/forge/commit/c8dff6f850a5c7de951fd9b0a8aa9aa750606a18))
* **deploy:** isolate SQL settings and protect workbench edits ([a78177c](https://github.com/xraph/forge/commit/a78177c6f2da4409a792825f9fa2ee461c8c8a22))
* **deploy:** preserve active workloads and reject stale approvals ([32a59e0](https://github.com/xraph/forge/commit/32a59e08318bb2ca2a2d95eabaf5a4fb978873a7))
* **deploy:** preserve Kubernetes lifecycle safety ([58f7a12](https://github.com/xraph/forge/commit/58f7a12e381d703566dad2a5f45db872ddfb6a6f))
* **deploy:** preserve managed export endpoints and secret scope ([e0c7221](https://github.com/xraph/forge/commit/e0c72214eae9e41e341f0c77a34d7fb15bdc45cd))
* **deploy:** show imported resource choices during initialization ([d202e91](https://github.com/xraph/forge/commit/d202e91988244a196ae99420202f4838df37573b))
* **discovery:** keep internal and unencodable metadata out of the route table ([#137](https://github.com/xraph/forge/issues/137)) ([e962ce7](https://github.com/xraph/forge/commit/e962ce7ee77993f9b635ce479a1d870e724fb0d3))
* **events:** declare durability and preserve subscription removal ([32559d4](https://github.com/xraph/forge/commit/32559d4783225c9bd12d8c8690f1c3d2179cb7f3))
* **events:** recover durable delivery and drain shutdown safely ([3e5fdf5](https://github.com/xraph/forge/commit/3e5fdf5e062e12f707eace7320638d2fd77f04d5))
* **events:** retain anonymous subscription cleanup across retries ([582eadc](https://github.com/xraph/forge/commit/582eadcb1a159c6dcc74c372d6e6a40d22760366))
* fixed confy config bug ([73b7d2f](https://github.com/xraph/forge/commit/73b7d2fae4eef7b2a3d96853a2a17c1e38114e53))
* fixed forge cli version ([73ac884](https://github.com/xraph/forge/commit/73ac884f32460ff1f157587bd1132fee761123ea))
* **grpc:** drop the server when Start fails to listen ([92adeee](https://github.com/xraph/forge/commit/92adeee320b03e56de175ec880da5913a3baf8ad))
* **grpc:** fail Start when TLS is on and the credentials don't load ([fa11e8f](https://github.com/xraph/forge/commit/fa11e8f88954a83c6ed2c9d58d09d5d9f2c06c9d))
* **grpc:** keep services registered before Start ([977f62f](https://github.com/xraph/forge/commit/977f62f2e10b2e62b69d38f6b383764477b944a5))
* **grpc:** put trace_id and span_id on the server's own log lines ([d03e129](https://github.com/xraph/forge/commit/d03e129cdbb733f7b6ce6ec61d8005f32d32a7e3))
* **grpc:** register the example's services before the server starts ([f867897](https://github.com/xraph/forge/commit/f8678975b07258994027abf73448443bcc7886db))
* **grpc:** stop GracefulStop deadlocking on calls in flight ([ca6120b](https://github.com/xraph/forge/commit/ca6120b1a2e12b5a8ab71f942201ba769dafd0c3))
* **health:** stop doubling the forge_ prefix and give durations seconds buckets ([70c8fbf](https://github.com/xraph/forge/commit/70c8fbfe7e4b8c71714dd33e8c7f2b9cd2327485))
* **kafka:** inject the async send span's context into the record ([b4c986b](https://github.com/xraph/forge/commit/b4c986b2e0193d9dad6b0f60a018cff2c1ddd13b))
* **kafka:** send the headers and timestamp SendMessages was dropping, add ctx-aware calls ([502586c](https://github.com/xraph/forge/commit/502586c8c7a3d4c134922ce6c83be10c440a3584))
* **kafka:** skip telemetry for an empty batch, bound conduit tracing test waits ([0b29c58](https://github.com/xraph/forge/commit/0b29c5858ceba58951ce831c8fffd355f90c17bb))
* lock down observability endpoints, bound shutdown and stop leaking internal errors ([#125](https://github.com/xraph/forge/issues/125)) ([420b317](https://github.com/xraph/forge/commit/420b317ca71e1e556fab236e23368b0353e2cf1b))
* **metrics:** ask go-utils for timer quantiles as fractions ([2979f1b](https://github.com/xraph/forge/commit/2979f1bd27b505c5ebef628674312f9af46f83d5))
* **metrics:** count a write to a vanished stream client as a clean close ([e4b0835](https://github.com/xraph/forge/commit/e4b08355d6d023f47ef35cbb4be8012110d0d62a))
* **metrics:** count Winsock resets as a client leaving on Windows ([0eedc90](https://github.com/xraph/forge/commit/0eedc9047e6b8d28041244c48bf19b1c1f40f6f0))
* **metrics:** honour limits.max_metrics and warn once when it is reached ([4e3a215](https://github.com/xraph/forge/commit/4e3a2156abea79b7a0f6ba75e02aaf691c604d34))
* **metrics:** keep a cut-short OTLP produce from letting a colliding series flip owner ([416df98](https://github.com/xraph/forge/commit/416df98dfc228e8395b75180b8d100eda31cbfe4))
* **metrics:** keep series state when a producer walk is cut short ([e7cf20d](https://github.com/xraph/forge/commit/e7cf20d598bf2dd662c5d8186e55f37f77925411))
* **metrics:** let the config file change metrics defaults when code sets none ([2b42bc0](https://github.com/xraph/forge/commit/2b42bc0068ae2749496867ddca1863b25237d5dc))
* **metrics:** record only the handshake of a stream route as an HTTP request ([4ebe8ce](https://github.com/xraph/forge/commit/4ebe8ce4f0b97964fb673eef56877da54da93f7f))
* **metrics:** record stream connections when HTTP metrics are off ([34a74a8](https://github.com/xraph/forge/commit/34a74a858a5a806d570788fb98ad52a836b35114))
* **metrics:** settle OTLP series collisions and bucket edge cases before touching state ([eec946f](https://github.com/xraph/forge/commit/eec946f8dc6e83da4c2202186a3e5fefcb701d25))
* **metrics:** start the collector from app.Start and export host series with labels ([a7cfa59](https://github.com/xraph/forge/commit/a7cfa59b34fac197524ea1f63ac09874197f9e6f))
* **middleware:** keep context values in the handler behind Compress ([7cc7cca](https://github.com/xraph/forge/commit/7cc7ccae1f0f8ec864caa4d829ac5ccf73d8593c))
* **middleware:** recover Timeout panics, fix rate limiter refill, pool gzip writers ([#124](https://github.com/xraph/forge/issues/124)) ([6dfef51](https://github.com/xraph/forge/commit/6dfef51496fcf594610db143836ec6b0e80fff63))
* preserve nullable referenced API fields in generated clients ([ca11677](https://github.com/xraph/forge/commit/ca116770eb6e02d48acfaf152b8aa551b4765938))
* **profiling:** cap the final upload at 5 seconds and clean tag values ([00e97a4](https://github.com/xraph/forge/commit/00e97a467de1ab50bc6c50b4cd2321538eb89399))
* **queue:** merge credential escaping and log redaction ([b3bbf6d](https://github.com/xraph/forge/commit/b3bbf6d92dddde7bde11edfe3afeca36641b958f))
* **release:** keep module checks portable and warm canonical Go versions ([192a6f0](https://github.com/xraph/forge/commit/192a6f03ab1a8e82c6e1646ec700c5f330082456))
* **release:** tag the CLI module so go install reports a real version ([c342904](https://github.com/xraph/forge/commit/c342904533d5d75da28c1cfce45449030d71ef54))
* **router:** cap WebTransport uni streams with MaxUniStreams ([6d8c62e](https://github.com/xraph/forge/commit/6d8c62e4a4b347caa27d8184d746ee971db36472))
* **router:** close streams before reporting them closed and guard nil observer handles ([ce4850f](https://github.com/xraph/forge/commit/ce4850f57454e6f7be8ea22c6f8ab867bd3c03b9))
* **router:** deprecate WebTransportConfig.EnableDatagrams ([bf128d7](https://github.com/xraph/forge/commit/bf128d73c8b6a1f25a3a5559736d54958470caf8))
* **router:** document json.RawMessage as any JSON ([#117](https://github.com/xraph/forge/issues/117)) ([f4db396](https://github.com/xraph/forge/commit/f4db3964ebd8ddae48077edae0f463078722d5d0))
* **router:** don't let a stalled socket hold up the shutdown drain ([9122add](https://github.com/xraph/forge/commit/9122add9784a07b0abd6587e1917933adab17ed2))
* **router:** end open streams when a graceful shutdown starts ([8517d90](https://github.com/xraph/forge/commit/8517d9089b04ee3266722faae2e48442d1b62238))
* **router:** enforce WebTransportConfig.MaxDatagramFrameSize ([a49f64b](https://github.com/xraph/forge/commit/a49f64b07ee22a9fe917e6adcecf5183a832b4c1))
* **router:** fail closed in interceptors, cap bodies early, scope idempotency per principal ([#123](https://github.com/xraph/forge/issues/123)) ([39f7779](https://github.com/xraph/forge/commit/39f7779056965dc854c2b6ead0e9beee437054f9))
* **router:** keep a prefix-less controller's middleware on its own routes ([0fde898](https://github.com/xraph/forge/commit/0fde8984640c31c4620fb0be0041fb2a4215efa5))
* **router:** keep WebTransport stream JSON values apart on read and write ([759bd5c](https://github.com/xraph/forge/commit/759bd5ca36d02804f69454a0a0dacb8ac99753dc))
* **router:** let handlers read what middleware stores with ctx.Set ([d59f6f9](https://github.com/xraph/forge/commit/d59f6f98a4dc350100d87e34550ab6318014b3ee))
* **router:** make WebTransport upgrades work on forge's HTTP/3 server ([1d52782](https://github.com/xraph/forge/commit/1d52782ffeff3127fc1ae996d1b87431237698bc))
* **router:** refuse a nil middleware when you register it ([efb2a6c](https://github.com/xraph/forge/commit/efb2a6c00c98a402da4d5c7ec2d9ee7cd9b4b3f7))
* **router:** serve "/" when you mount a handler at the root ([c96a107](https://github.com/xraph/forge/commit/c96a1075c07aabb7865cfaa3921f7a0c43abbb69))
* **scheduler:** keep a panicking panic handler from taking the process down ([0929de5](https://github.com/xraph/forge/commit/0929de597bfec7e0e960c06acf480aaf5de0136d))
* **scheduler:** merge cancellation handling for dispatched jobs ([00d4c81](https://github.com/xraph/forge/commit/00d4c81e83dda711037f07c5c816d3df1ac7e532))
* **scheduler:** report recovered job panics with the job name and stack ([c316528](https://github.com/xraph/forge/commit/c316528a2b4a7f8002d3b0e31f3feabd27f6f0a4))
* **security:** make logout, CSRF, rate limiting, JWT and CORS safe ([#126](https://github.com/xraph/forge/issues/126)) ([44bd379](https://github.com/xraph/forge/commit/44bd37944ee6cc4f07fea3c42d61657594e1fbe7))
* stop started extensions when Start fails ([#115](https://github.com/xraph/forge/issues/115)) ([cc8027a](https://github.com/xraph/forge/commit/cc8027a7f1b364bc9599c69a612d6aae59d57027))
* **streaming:** merge lifecycle frame follow-ups ([ce20853](https://github.com/xraph/forge/commit/ce20853858035daed485ca21cee58682e872a169))
* **streaming:** stop connection leaks, authorize channels and make bans work ([#128](https://github.com/xraph/forge/issues/128)) ([380baf5](https://github.com/xraph/forge/commit/380baf5e556773469bef90cce9b161dc47312d13))
* **system:** validate filesystem counters before calculating disk usage ([6fb5a7a](https://github.com/xraph/forge/commit/6fb5a7abadecd179d117e4d9ab42a774d45b75fc))
* **telemetry:** detach log export when Start fails early ([3f4c4b1](https://github.com/xraph/forge/commit/3f4c4b162c68d9254041ea9822cde7df8fa427f3))
* **telemetry:** drop stream kind from rejected upgrades and skip excluded paths ([36effde](https://github.com/xraph/forge/commit/36effdefa430c6210d83e4fcf3214680d0287583))
* **telemetry:** end a stream route's span at the handshake ([c75cd99](https://github.com/xraph/forge/commit/c75cd99237db04f71884dcfa25e7764caa58aac4))
* **telemetry:** export the reason a boot failed before detaching logs ([f7eb218](https://github.com/xraph/forge/commit/f7eb218dbcff9a0de9420b3417d06c30be8794a5))
* **telemetry:** flush exported logs when Start fails ([e198cba](https://github.com/xraph/forge/commit/e198cba7375b26ceafb19d37b65c024a832c3e45))
* **telemetry:** keep error text off lifecycle spans ([159b1f1](https://github.com/xraph/forge/commit/159b1f1d94ef80f2a2530af712f09ce7d1c5eb9c))
* **telemetry:** keep nested dispatch off the outer span and propagate when disabled ([10e1b87](https://github.com/xraph/forge/commit/10e1b87ba4d0b7e7e5588b47de33979763e1b936))
* **telemetry:** keep raw paths, query strings and user agents off server spans ([3e07aa3](https://github.com/xraph/forge/commit/3e07aa3be800fa937f4eb62fa54eb7be88783efb))
* **telemetry:** push metrics only while the app runs, from Start to Stop ([f6a8d67](https://github.com/xraph/forge/commit/f6a8d6748bd8e928c95b31d1051930178f776621))
* **telemetry:** redact bare query keys unless they are allowed ([ef2c489](https://github.com/xraph/forge/commit/ef2c4898a15c595767bcb37a98d19ec1c359fc90))
* **telemetry:** reject NaN sample ratios and keep literal plus in header values ([5e2623e](https://github.com/xraph/forge/commit/5e2623ee203b16811f1d541f9522114ee17adc3a))
* **telemetry:** reject OTLP endpoints that are not http or https URLs ([bbb8ff6](https://github.com/xraph/forge/commit/bbb8ff6f117769ded95eb904e7b1568a9cfe88cf))
* **telemetry:** scrub query values and transport errors from client spans ([0bb0fee](https://github.com/xraph/forge/commit/0bb0fee5576f3e65a34c61d2470b23b1bc89f945))
* **telemetry:** trim OTLP endpoint env, copy headers and only warn when metrics push is on ([296c8f6](https://github.com/xraph/forge/commit/296c8f6b0f6dc4fce961d05ff78599676a116e23))
* **telemetry:** warn when tracing config can't be read ([94169ce](https://github.com/xraph/forge/commit/94169ce7ca123dedf087fb567c62123d60ea1260))
* **tracing:** keep error text off request, messaging and dashboard spans ([308515b](https://github.com/xraph/forge/commit/308515b385cd7510cf7462e4a4cd85ca80ec73f3))
* **tracing:** let errors.Is reach a panicked error value ([9bf4159](https://github.com/xraph/forge/commit/9bf4159f00e3d5dfa999dc7acd6206c6b24a85ad))
* **workbench:** replace theme dropdown with an icon button ([f301ade](https://github.com/xraph/forge/commit/f301aded158645aea04292ec9f92b92298862036))


### Performance Improvements

* **dashboard:** read the trace ingest gate without taking the store lock ([5df4f44](https://github.com/xraph/forge/commit/5df4f441e375a3979f0f6f159c6f77e780815a46))
* **metrics:** cut the HTTP server metrics middleware to one allocation of state ([f4bef5f](https://github.com/xraph/forge/commit/f4bef5fa1cb05082ee914dd9ab940fbd34782189))
* **metrics:** let ObserveWithExemplar stamp the exemplar time ([c39239f](https://github.com/xraph/forge/commit/c39239faf86e3fe6f9a2e1b356c15b92a0bd0257))
* **metrics:** look up vec children without allocating the key ([b53757e](https://github.com/xraph/forge/commit/b53757e7ebe6f8c90581a66938d65c151dcedd8c))
* **metrics:** skip the request copy when the route holder is already set ([69f2671](https://github.com/xraph/forge/commit/69f26717ad5a77314e16b4b6803966af25d63d2e))
* **router:** run tracing and HTTP metrics outside the forge global chain ([75d06cf](https://github.com/xraph/forge/commit/75d06cf189b71adc74ece2156ae6962ecc1df387))
* **shared:** give OnEstablished a third inline slot ([12efdf5](https://github.com/xraph/forge/commit/12efdf50d25804b5b554dfe03b0a29368e413543))
* **shared:** keep the first OnMatched callback inline ([30ff05f](https://github.com/xraph/forge/commit/30ff05f04b2f02f4def7413d781b00d3dbf30d25))
* **telemetry:** cut the tracing middleware's own allocations ([3c1ac98](https://github.com/xraph/forge/commit/3c1ac98b60c395b8c580b06b5cbf2c6917e0133a))
* **telemetry:** set a server span's request attributes when it ends ([7d9b116](https://github.com/xraph/forge/commit/7d9b11639c9d380b25f2fd652b9b1663c52d1243))
* **telemetry:** skip the write lock once the scope cache is full ([b0d49dc](https://github.com/xraph/forge/commit/b0d49dc9bb5bac6d7dacda5600cf24726a812c26))
* **telemetry:** trim the tracing middleware's per-request work ([8b690f0](https://github.com/xraph/forge/commit/8b690f055a0282d429d59d2c4d48a122bc9ed4a9))


### Documentation

* add a dashboard migration page for the semconv metric renames ([5c6d8fd](https://github.com/xraph/forge/commit/5c6d8fd7cdc678bb369f546275bc17285e6fe107))
* add a Grafana in five minutes guide ([94ff67c](https://github.com/xraph/forge/commit/94ff67cc95139f0fbadc526f5d0ca5d281b42458))
* add a reference for every series on /_/metrics ([b190d43](https://github.com/xraph/forge/commit/b190d438a613668c1151e8044993dc9477ee17b9))
* add per-backend OTLP trace settings and metric scrape setups ([4ca24bc](https://github.com/xraph/forge/commit/4ca24bc1414d93136aadff308097bb454b026ef5))
* **changelog:** move the 1.12.10 behaviour changes into its section ([ee47d12](https://github.com/xraph/forge/commit/ee47d124039ffa362cfc1994fc9ed051206cba1d))
* **changelog:** say which spans carry the error class and that gRPC still has its message ([82676cd](https://github.com/xraph/forge/commit/82676cd50674eaa0092ecf56ccba55890ffc8a79))
* **changelog:** update CHANGELOG.md for v1.12.10 ([3ad8dc6](https://github.com/xraph/forge/commit/3ad8dc6c47d0aca071157d14109b43fbed7388c2))
* **changelog:** update CHANGELOG.md for v1.12.5 ([2fdf782](https://github.com/xraph/forge/commit/2fdf782807232c38f13034d2f75310c3150dbba1))
* **changelog:** update CHANGELOG.md for v1.12.6 ([34be6dd](https://github.com/xraph/forge/commit/34be6dd7f8d1b6debc32130311ce6661dcd8776d))
* **changelog:** update CHANGELOG.md for v1.12.7 ([ff8300f](https://github.com/xraph/forge/commit/ff8300fdf70b8f5a5c92888465b448a7185de298))
* **changelog:** update CHANGELOG.md for v1.12.8 ([2149cbb](https://github.com/xraph/forge/commit/2149cbb211784134fe64e39d473477d7900bf9b0))
* **changelog:** update CHANGELOG.md for v1.12.9 ([5fe1934](https://github.com/xraph/forge/commit/5fe1934c115398c61ac9ca43deb4aa3d574aa227))
* **changelog:** update CHANGELOG.md for v1.13.0 ([35acdc2](https://github.com/xraph/forge/commit/35acdc293d3428596da2420d2606ff5685424101))
* **changelog:** update CHANGELOG.md for v1.13.1 ([949b816](https://github.com/xraph/forge/commit/949b8160a6416f68ba5f28f885f276bbd136883f))
* **changelog:** update CHANGELOG.md for v1.13.2 ([c6eaeaf](https://github.com/xraph/forge/commit/c6eaeaffcc74f161468e109215018f2e0ab0a5ea))
* **changelog:** update CHANGELOG.md for v1.13.3 ([7c2638a](https://github.com/xraph/forge/commit/7c2638a57cb0f10c194deca08cdc739c7706511d))
* **changelog:** update CHANGELOG.md for v1.13.4 ([3c55570](https://github.com/xraph/forge/commit/3c55570db61654181104b3c94d35d242dcc48748))
* **changelog:** update CHANGELOG.md for v1.13.5 ([c365bd9](https://github.com/xraph/forge/commit/c365bd9580e2fd1a6f66b910f98b735fb5862cd5))
* **changelog:** update CHANGELOG.md for v1.13.6 ([699026b](https://github.com/xraph/forge/commit/699026b132bfecced5f216d2b2f8c11176e62f07))
* **changelog:** update CHANGELOG.md for v1.13.7 ([dd71346](https://github.com/xraph/forge/commit/dd71346f7ce686ed121a5567e658d8253354b059))
* **changelog:** update CHANGELOG.md for v1.14.0 ([a331321](https://github.com/xraph/forge/commit/a331321423bab35a1fec8d61fa669e2207a67749))
* **changelog:** update CHANGELOG.md for v1.14.1 ([3075e62](https://github.com/xraph/forge/commit/3075e620b2823deb7ecbb7a6f46b3fe5af30803c))
* **changelog:** update CHANGELOG.md for v1.14.2 ([35e1cd5](https://github.com/xraph/forge/commit/35e1cd5153c553adc6ded2b3fe847ad4218ebc45))
* **changelog:** update CHANGELOG.md for v1.14.3 ([994a72a](https://github.com/xraph/forge/commit/994a72af8a903718cc1ce9b87bbf3901f2037cf6))
* **changelog:** update CHANGELOG.md for v1.15.0 ([f26d2b7](https://github.com/xraph/forge/commit/f26d2b7047ce3c0eec67e129101bfdc6fb7a6a19))
* **changelog:** update CHANGELOG.md for v1.15.1 ([b89db7d](https://github.com/xraph/forge/commit/b89db7d9becdcc5d8eb3bd1bfc3462b82e05d222))
* **changelog:** update CHANGELOG.md for v1.15.2 ([ddae450](https://github.com/xraph/forge/commit/ddae450440ac529bdc77a93dd747db9b496a2765))
* **changelog:** update CHANGELOG.md for v1.15.3 ([bb29699](https://github.com/xraph/forge/commit/bb2969997d37ad0a1b02f567d50c4c762da2bb05))
* **cli:** document forge observability and the deploy observability block ([479f075](https://github.com/xraph/forge/commit/479f075ad129a95a0a02b5f296c0c402db655e30))
* **client:** preserve the leftover design branches as archives ([5e64a22](https://github.com/xraph/forge/commit/5e64a228f791e93527e358f198121c03d6b6bdc4))
* **cli:** note the stack's docker network in llm.txt ([1c53cdb](https://github.com/xraph/forge/commit/1c53cdb53c46e742c9db15692475cb2a760389b9))
* **cli:** show the Add migration create-go writes ([ec511fc](https://github.com/xraph/forge/commit/ec511fcb9e0be500c1b06a13c6640912b3c15a5a))
* **conduit:** clarify RPC connections, Rebase limits and benchmark data ([b6bdf48](https://github.com/xraph/forge/commit/b6bdf4810510980ede2d64cf968f29f225cec229))
* **conduit:** correct provider guarantees and PostgreSQL operations notes ([946f198](https://github.com/xraph/forge/commit/946f198a9794c4b4ce6bb4da25356eda25d13c54))
* **conduit:** document PostgreSQL and the providers at JetStream parity ([7f49963](https://github.com/xraph/forge/commit/7f4996396470244a72b59a00f2552a93e471b452))
* **conduit:** document service messaging and broker guarantees ([4dc3270](https://github.com/xraph/forge/commit/4dc32704386d659a2df6620c625a7475e908f82d))
* **conduit:** fix the restore repair and provider wording ([da0efc7](https://github.com/xraph/forge/commit/da0efc7537a75747e43400bb9501c741ac6634ce))
* **conduit:** list postgres among the configurable provider types ([17d97a8](https://github.com/xraph/forge/commit/17d97a89fcc4e20027ab44c861ecdc273f0fe374))
* **conduit:** match the README's RPC selection to the memory rule ([8bc75fd](https://github.com/xraph/forge/commit/8bc75fd0ba7ef31b5300f323deae64d23dec8eb8))
* correct messaging panic, label and header notes ([37552ba](https://github.com/xraph/forge/commit/37552bae92cce4c507a47cf313c8b9236b996973))
* correct what RegisterSpanProcessor is used for ([54d7823](https://github.com/xraph/forge/commit/54d782335987e6af76e18cb4e54bec5ccac01aad))
* **deploy:** document runtime inspection and deployment handoffs ([d972a3e](https://github.com/xraph/forge/commit/d972a3e7e1ed0b54e9674324c41815bef762c4c9))
* **deploy:** scope the ServiceMonitor cleanup command to one project ([2f9a89a](https://github.com/xraph/forge/commit/2f9a89ad54940d563643252b19c41cd8b47630da))
* describe RegisterSpanProcessor by what it does ([2a62639](https://github.com/xraph/forge/commit/2a6263938a1a94e0103152a09ccd7a4b5e0261a5))
* describe tracing as it actually works ([6361c12](https://github.com/xraph/forge/commit/6361c12670806af60381925652be67f89770b441))
* document messaging traces and the semconv messaging durations ([0c67df7](https://github.com/xraph/forge/commit/0c67df76e270d3a877bee08970e0f803c9c77b6e))
* document semconv HTTP metrics, exemplars and label vectors ([53933c8](https://github.com/xraph/forge/commit/53933c8316ddb63a66970da22c4707bc3540c5b3))
* document stream connection metrics and handshake-scoped stream spans ([89c5cea](https://github.com/xraph/forge/commit/89c5ceab98169b62399084a68ee13d915737a2de))
* **examples:** point the observability example at forge obs ([309aae1](https://github.com/xraph/forge/commit/309aae1b7bc7a7aeb8f7190bfa04411bbff0ad79))
* **examples:** regenerate the observability dashboard and add alert rules ([aba276a](https://github.com/xraph/forge/commit/aba276a90efbdd596c490c101b5b8965e69bfcd4))
* **extensions:** drop the advice to put false values in the config file ([25a985f](https://github.com/xraph/forge/commit/25a985fb070f8becf40f63f582c1f3cd01eebdc0))
* **features:** say flag values can come from YAML now ([eef42c4](https://github.com/xraph/forge/commit/eef42c469fe3494e271d7a8f67a9f09d26bf7fe4))
* **grpc:** document gRPC tracing, rpc.server.call.duration and client dial options ([5f02880](https://github.com/xraph/forge/commit/5f0288076eea739742fcb7a3ae691693730fc17a))
* **grpc:** fix the interceptor order and note the observability edge cases ([1369316](https://github.com/xraph/forge/commit/1369316640f7b385ee2703e9db0a1e09dba725ae))
* link the new observability pages and correct the system metrics claim ([61757e5](https://github.com/xraph/forge/commit/61757e5704d9647b8a746e2ad49ebeb183a361e2))
* list every client-gone stream error and warn off goroutine middleware ([73757b9](https://github.com/xraph/forge/commit/73757b97432efd1f9242d92ae6f8cc95326f232b))
* make the extension docs and llm.txt files match the code ([552b7f6](https://github.com/xraph/forge/commit/552b7f68c69390721388413d45a9039af15ab64a))
* **metrics:** add an upgrade note and say which trace settings turn metrics push on ([399b709](https://github.com/xraph/forge/commit/399b709a63e26824a4edd3d68e954083180b452a))
* **metrics:** document OTLP metrics push and drop StatsD and Influx ([cda2f37](https://github.com/xraph/forge/commit/cda2f37c524fc9733d4b8829db93b4621bc48048))
* **metrics:** state the real config precedence and fix the cap and exemplar notes ([65919c9](https://github.com/xraph/forge/commit/65919c964d4966c82b28dfb2b4821440a44d3cbb))
* **metrics:** tell Agent-free Datadog users that metrics push is on ([bba46b8](https://github.com/xraph/forge/commit/bba46b8d92fa06010d1020f212dc86fa7ad5cbf6))
* **metrics:** tie metrics push to app.Start and app.Stop, hedge exemplars, fix a table reference ([6e8a822](https://github.com/xraph/forge/commit/6e8a8227576530b42ddce8ffb2f1380144c103df))
* **mqtt:** deprecate the tracing flag MQTT 3.1.1 can't honour ([f0f9d09](https://github.com/xraph/forge/commit/f0f9d09ce27ba212e0f4c4745f6181bf08e77c9f))
* **observability:** call the trace-to-logs link Related logs ([96fb13c](https://github.com/xraph/forge/commit/96fb13c5ae71afa7eff99b9d867e222152b49c95))
* **observability:** cover boot and shutdown traces and the dashboard's OTel trace viewer ([1c49a49](https://github.com/xraph/forge/commit/1c49a494c8328fd423b68ae3e48886c5f7ff8b22))
* **observability:** describe OTLP log export ([24ddd4b](https://github.com/xraph/forge/commit/24ddd4b7e59e19400cefdc5c93cfdcf7ee09169f))
* **observability:** drop the claim that forge never ships logs ([72f2e3d](https://github.com/xraph/forge/commit/72f2e3d1b643604f3e4db149ee10ae6cdb236e79))
* **observability:** fix the profiling link wording and cover pull, env and stream limits ([426d42c](https://github.com/xraph/forge/commit/426d42c060f1e18927e18995f747b1875c04c4d9))
* **observability:** lead the Grafana guide with forge dev --observability ([681057c](https://github.com/xraph/forge/commit/681057ca9fc252e8ebcd9c2253ba43a33f88161e))
* **observability:** say span processors see request attributes in OnEnd ([35a2009](https://github.com/xraph/forge/commit/35a2009ccebd232147c4a9d276c7abd0b134e614))
* **observability:** say that every span processor sees recorded unsampled spans ([8b70e05](https://github.com/xraph/forge/commit/8b70e05a23b1e553d0375eaf289b62a21fbb8b50))
* **observability:** say what log export does to traces-only backends and tests ([409692f](https://github.com/xraph/forge/commit/409692f91fb6f6e40597215832338ffc7dad1ebc))
* point the metric reference at the OTLP push naming rules ([c3bc9cc](https://github.com/xraph/forge/commit/c3bc9ccf5eefe38ec5a41b7b280f717209cbe9a8))
* refresh README with dashboard screenshots and extension guides ([1853ef6](https://github.com/xraph/forge/commit/1853ef629976ed326112abfe66a79b6bebdea3e2))
* rewrite the extension READMEs and give each one a banner ([f46be9c](https://github.com/xraph/forge/commit/f46be9c36a345092de60c7e466dc0bf69cbfb1ce))
* **router:** describe the WebTransport stream limits in llm.txt ([6778280](https://github.com/xraph/forge/commit/6778280c36cfe456b1af1cd76603c201671421b0))
* say what a graceful shutdown does to open streams ([b78721f](https://github.com/xraph/forge/commit/b78721fbdea0f43970f036e6101c35c10ac8f8da))
* say what happens to a stream handler that ignores shutdown ([fd55f04](https://github.com/xraph/forge/commit/fd55f04dbe52807ca1309460e823ea2e008f0daf))
* say which shipping-telemetry rows were checked against vendor docs ([f3781a1](https://github.com/xraph/forge/commit/f3781a1e0aceadd7522ef80e5f02dfea5fbf037b))
* **telemetry:** describe the metrics push lifecycle from Start to Stop in llm.txt ([b95b8b3](https://github.com/xraph/forge/commit/b95b8b38d739565ddcdfe7079af814052cdc6d0e))
* **telemetry:** say that forge.New takes over the OpenTelemetry globals ([460c133](https://github.com/xraph/forge/commit/460c133883864f43ce094b3722a89363a551a52b))
* **telemetry:** say the server middleware sits in the router's outer slot ([2ce2d6c](https://github.com/xraph/forge/commit/2ce2d6c390f9bf5edabaf1b0d9fb8c3a617db0e0))
* **tracing:** correct llm.txt for the forge sampler and add UnsampledSpanProcessor ([c7421a7](https://github.com/xraph/forge/commit/c7421a71411102a42550f9f2743e04420367f272))
* **tracing:** say what stays off forge's spans and how to opt back in ([ed67bd7](https://github.com/xraph/forge/commit/ed67bd773e9bbc9f0a73ea2b1caa211d3d65dc3c))
* **webtransport:** show the real setup and what each config field does ([2e2e59c](https://github.com/xraph/forge/commit/2e2e59c94f8459fca15eb4a095f9bd3cad72642d))


### Code Refactoring

* **consensus:** remove the unused TracingManager ([364e9db](https://github.com/xraph/forge/commit/364e9dbf4e821377bbb12170ccae099b836d8646))
* **metrics:** delete the StatsD and Influx formatters ([786e126](https://github.com/xraph/forge/commit/786e1266ae3939b1d9ec633cbed120919f2ddef3))

## [1.15.3](https://github.com/xraph/forge/compare/v1.15.2...v1.15.3) (2026-12-09)


### Features

* **client:** per-media-type response schemas, and file downloads returned as Blobs (#139) ([248c5fbf](https://github.com/xraph/forge/commit/248c5fbf))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.15.2 ([ddae4504](https://github.com/xraph/forge/commit/ddae4504))

## [1.15.2](https://github.com/xraph/forge/compare/v1.15.1...v1.15.2) (2026-12-09)


### Features

* **client:** request streams for SSE operations that send a request (#138) ([868b3447](https://github.com/xraph/forge/commit/868b3447))


### Bug Fixes

* **discovery:** keep internal and unencodable metadata out of the route table (#137) ([e962ce7e](https://github.com/xraph/forge/commit/e962ce7e))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.15.1 ([b89db7d9](https://github.com/xraph/forge/commit/b89db7d9))

## [1.15.1](https://github.com/xraph/forge/compare/v1.15.0...v1.15.1) (2026-12-08)


### Features

* **discovery:** send each route's body size and timeout limits over FARP (#135) ([e78ef33a](https://github.com/xraph/forge/commit/e78ef33a))


### Bug Fixes

* **cmd/forge:** build the app's main package in forge dev, not main.go alone ([2f92420b](https://github.com/xraph/forge/commit/2f92420b))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.15.0 ([f26d2b70](https://github.com/xraph/forge/commit/f26d2b70))

## [1.15.0](https://github.com/xraph/forge/compare/v1.14.3...v1.15.0) (2026-12-07)


### Features

* **cmd/forge:** let apps share a main package through app.main and dev.env ([7ad8a35f](https://github.com/xraph/forge/commit/7ad8a35f))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.14.3 ([994a72af](https://github.com/xraph/forge/commit/994a72af))

## [1.14.3](https://github.com/xraph/forge/compare/v1.14.2...v1.14.3) (2026-11-20)


### Maintenance

* **cmd/forge:** require forge v1.14.2 (#134) ([c3600228](https://github.com/xraph/forge/commit/c3600228))
* **changelog:** update CHANGELOG.md for v1.14.2 ([35e1cd51](https://github.com/xraph/forge/commit/35e1cd51))

## [1.14.2](https://github.com/xraph/forge/compare/v1.14.1...v1.14.2) (2026-11-20)


### Bug Fixes

* **client:** keep cache tags on pointer-slice envelopes and renamed stream entities (#133) ([be91306f](https://github.com/xraph/forge/commit/be91306f))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.14.1 ([3075e620](https://github.com/xraph/forge/commit/3075e620))

## [1.14.1](https://github.com/xraph/forge/compare/v1.14.0...v1.14.1) (2026-11-18)


### Maintenance

* **deps:** bump vessel to v1.0.8 (#132) ([07d3ea4f](https://github.com/xraph/forge/commit/07d3ea4f))
* **changelog:** update CHANGELOG.md for v1.14.0 ([a3313214](https://github.com/xraph/forge/commit/a3313214))

## [1.14.0](https://github.com/xraph/forge/compare/v1.13.7...v1.14.0) (2026-11-18)


### Bug Fixes

* **consensus:** make raft safe and wire the service, verify farp schemas (#130) ([2a6c517c](https://github.com/xraph/forge/commit/2a6c517c))
* lock down observability endpoints, bound shutdown and stop leaking internal errors (#125) ([420b317c](https://github.com/xraph/forge/commit/420b317c))
* **streaming:** stop connection leaks, authorize channels and make bans work (#128) ([380baf5e](https://github.com/xraph/forge/commit/380baf5e))
* **router:** fail closed in interceptors, cap bodies early, scope idempotency per principal (#123) ([39f77790](https://github.com/xraph/forge/commit/39f77790))
* **client:** escape spec text in generated clients and harden the CLI (#129) ([1fde00c3](https://github.com/xraph/forge/commit/1fde00c3))
* **middleware:** recover Timeout panics, fix rate limiter refill, pool gzip writers (#124) ([6dfef514](https://github.com/xraph/forge/commit/6dfef514))
* **client:** keep streams out of REST clients, and add refetchInterval (#121) ([0c56e665](https://github.com/xraph/forge/commit/0c56e665))


### Maintenance

* **deps:** bump vessel to v1.0.7 (#122) ([24a1c790](https://github.com/xraph/forge/commit/24a1c790))
* **deps:** bump vessel to v1.0.6 (#120) ([8b255311](https://github.com/xraph/forge/commit/8b255311))
* **dart:** pin grove_crdt to the 1.10.3 release (#119) ([ff8416b4](https://github.com/xraph/forge/commit/ff8416b4))
* **changelog:** update CHANGELOG.md for v1.13.7 ([dd71346f](https://github.com/xraph/forge/commit/dd71346f))

## [1.13.7](https://github.com/xraph/forge/compare/v1.13.6...v1.13.7) (2026-11-12)


### Bug Fixes

* **client:** keep codec imports and files right when schemas differ by case (#118) ([f4f31729](https://github.com/xraph/forge/commit/f4f31729))


### Maintenance

* **cli:** pin the root at the case-collision fix ([de3091fc](https://github.com/xraph/forge/commit/de3091fc))
* **changelog:** update CHANGELOG.md for v1.13.6 ([699026b1](https://github.com/xraph/forge/commit/699026b1))

## [1.13.6](https://github.com/xraph/forge/compare/v1.13.5...v1.13.6) (2026-11-10)


### Bug Fixes

* **router:** document json.RawMessage as any JSON (#117) ([f4db3964](https://github.com/xraph/forge/commit/f4db3964))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.13.5 ([c365bd95](https://github.com/xraph/forge/commit/c365bd95))

## [1.13.5](https://github.com/xraph/forge/compare/v1.13.4...v1.13.5) (2026-11-06)


### Bug Fixes

* **dart-client:** export the SSE parser, keep mutation bodies out of devtools (#116) ([941cbf0b](https://github.com/xraph/forge/commit/941cbf0b))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.13.4 ([3c55570d](https://github.com/xraph/forge/commit/3c55570d))

## [1.13.4](https://github.com/xraph/forge/compare/v1.13.3...v1.13.4) (2026-11-06)


### Bug Fixes

* stop started extensions when Start fails (#115) ([cc8027a7](https://github.com/xraph/forge/commit/cc8027a7))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.13.3 ([7c2638a5](https://github.com/xraph/forge/commit/7c2638a5))

## [1.13.3](https://github.com/xraph/forge/compare/v1.13.2...v1.13.3) (2026-11-05)


### Maintenance

* **deps:** move off the retracted mimetype v1.4.15 ([ae0f0539](https://github.com/xraph/forge/commit/ae0f0539))
* **changelog:** update CHANGELOG.md for v1.13.2 ([c6eaeaff](https://github.com/xraph/forge/commit/c6eaeaff))

## [1.13.2](https://github.com/xraph/forge/compare/v1.13.1...v1.13.2) (2026-10-28)


### Maintenance

* **changelog:** update CHANGELOG.md for v1.13.1 ([949b8160](https://github.com/xraph/forge/commit/949b8160))

## [1.13.1](https://github.com/xraph/forge/compare/v1.13.0...v1.13.1) (2026-10-25)


### Features

* **cli:** generate grove v1.10 Add migrations from create-go ([c04cb2d3](https://github.com/xraph/forge/commit/c04cb2d3))


### Bug Fixes

* **router:** keep a prefix-less controller's middleware on its own routes ([0fde8984](https://github.com/xraph/forge/commit/0fde8984))
* **router:** inherit group middleware in nested groups ([ce77f899](https://github.com/xraph/forge/commit/ce77f899))


### Maintenance

* **cli:** show the Add migration create-go writes ([ec511fcb](https://github.com/xraph/forge/commit/ec511fcb))
* **router:** pin nested group middleware for controllers and late Use ([e4948676](https://github.com/xraph/forge/commit/e4948676))
* **changelog:** update CHANGELOG.md for v1.13.0 ([35acdc29](https://github.com/xraph/forge/commit/35acdc29))

## [1.13.0](https://github.com/xraph/forge/compare/v1.12.10...v1.13.0) (2026-10-22)


### Features

* **telemetry:** keep log export off in test binaries unless enabled ([9f62214f](https://github.com/xraph/forge/commit/9f62214f))
* **telemetry:** export logs over OTLP when an endpoint is set ([56d1ffb8](https://github.com/xraph/forge/commit/56d1ffb8))
* **telemetry:** bridge go-utils log lines to OTLP ([03b675a7](https://github.com/xraph/forge/commit/03b675a7))
* **telemetry:** resolve OTLP log export settings ([9cfe4799](https://github.com/xraph/forge/commit/9cfe4799))


### Bug Fixes

* **telemetry:** export the reason a boot failed before detaching logs ([f7eb218d](https://github.com/xraph/forge/commit/f7eb218d))
* **telemetry:** detach log export when Start fails early ([3f4c4b16](https://github.com/xraph/forge/commit/3f4c4b16))
* **telemetry:** flush exported logs when Start fails ([e198cba7](https://github.com/xraph/forge/commit/e198cba7))
* **release:** tag the CLI module so go install reports a real version ([c3429045](https://github.com/xraph/forge/commit/c3429045))


### Maintenance

* **observability:** say what log export does to traces-only backends and tests ([409692f9](https://github.com/xraph/forge/commit/409692f9))
* **telemetry:** skip the write lock once the scope cache is full ([b0d49dc9](https://github.com/xraph/forge/commit/b0d49dc9))
* **deps:** bump go-utils to v1.5.0 ([782729bb](https://github.com/xraph/forge/commit/782729bb))
* **changelog:** move the 1.12.10 behaviour changes into its section ([ee47d124](https://github.com/xraph/forge/commit/ee47d124))
* **changelog:** update CHANGELOG.md for v1.12.10 ([3ad8dc6c](https://github.com/xraph/forge/commit/3ad8dc6c))

## [1.12.10](https://github.com/xraph/forge/compare/v1.12.9...v1.12.10) (2026-10-20)


### Behaviour changes

If a dashboard, alert or span processor of yours reads `url.path`, `user_agent.original`, query values in `url.full` or `exception.message` off Forge's spans, this release changes what it sees. Each change below says how to get the old value back where there's a way.

* **tracing:** server spans stop recording the raw request path and the user agent. `url.path` holds the matched route pattern, the same value as `http.route`, and a request that matched no route has no `url.path`. `user_agent.original` is off. `url.query` stays off as before. To opt back in, set `record_raw_path: true`, `record_user_agent: true` or `allowed_query_keys: [page, sort]` in the `tracing` block, or the matching `forge.TracingConfig` fields. With `allowed_query_keys` set, `url.query` is recorded, and every value whose key isn't listed reads `REDACTED`, as does an unlisted key sent without a value.
* **tracing:** Forge's own spans stop carrying error text. Where a lifecycle (`forge.start`, `start <ext>` and friends), request, messaging or dashboard dispatch span records an error, it records the error's class in place of the message: `context.Canceled`, `context.DeadlineExceeded`, a panic class, or the Go type of the innermost error. The class goes in the status description or in `exception.type`, and `exception.message` is never set. Callers still get the full error. gRPC spans are the exception for now, since otelgrpc still puts the gRPC status message in their status. There's no switch for this one; call `span.RecordError` yourself where a message is safe to keep.
* **tracing:** `forge.HTTPClient()` and `forge.InstrumentTransport` scrub their client spans. `url.full` loses the userinfo and fragment, every query value and every bare query key reads `REDACTED`, and a transport or body read error reaches the span as its class. There's no switch for the client side. The request on the wire and the error you get back are unchanged. The path is kept, so a URL with a secret in its path needs a transport of your own in front.


### Bug Fixes

* **telemetry:** redact bare query keys unless they are allowed ([ef2c4898](https://github.com/xraph/forge/commit/ef2c4898))
* **tracing:** keep error text off request, messaging and dashboard spans ([308515b3](https://github.com/xraph/forge/commit/308515b3))
* **telemetry:** scrub query values and transport errors from client spans ([0bb0fee5](https://github.com/xraph/forge/commit/0bb0fee5))
* **telemetry:** keep raw paths, query strings and user agents off server spans ([3e07aa3b](https://github.com/xraph/forge/commit/3e07aa3b))
* **telemetry:** keep error text off lifecycle spans ([159b1f1d](https://github.com/xraph/forge/commit/159b1f1d))


### Maintenance

* **changelog:** say which spans carry the error class and that gRPC still has its message ([82676cd5](https://github.com/xraph/forge/commit/82676cd5))
* **tracing:** say what stays off forge's spans and how to opt back in ([ed67bd77](https://github.com/xraph/forge/commit/ed67bd77))
* **client-grove:** pin grove_crdt to its 1.2.0 release ([7b3358ec](https://github.com/xraph/forge/commit/7b3358ec))
* **changelog:** update CHANGELOG.md for v1.12.9 ([5fe1934c](https://github.com/xraph/forge/commit/5fe1934c))

## [1.12.9](https://github.com/xraph/forge/compare/v1.12.8...v1.12.9) (2026-10-16)


### Features

* **tracing:** trace extension register, start and stop ([1f453476](https://github.com/xraph/forge/commit/1f453476))
* **tracing:** always sample lifecycle roots and let processors ask for unsampled spans ([a9f80f83](https://github.com/xraph/forge/commit/a9f80f83))
* **tracing:** add the messaging package and trace context helpers for message headers ([e3a2f7f7](https://github.com/xraph/forge/commit/e3a2f7f7))
* **deploy:** render ServiceMonitors and OTEL_* env for kubernetes observability ([8aef1f91](https://github.com/xraph/forge/commit/8aef1f91))
* **deploy:** accept an observability block on kubernetes targets ([70b31c78](https://github.com/xraph/forge/commit/70b31c78))
* **cli:** add forge dev --observability to send an app's telemetry to the local stack ([64bbf0a9](https://github.com/xraph/forge/commit/64bbf0a9))
* **cli:** add forge observability up, down, status and export ([c5ad464e](https://github.com/xraph/forge/commit/c5ad464e))
* **cli:** export the Forge Service dashboard and rules for your own Grafana ([a822add2](https://github.com/xraph/forge/commit/a822add2))
* **cli:** run the grafana/otel-lgtm stack as one long-lived container ([ddfe4f1a](https://github.com/xraph/forge/commit/ddfe4f1a))
* **cli:** generate the Grafana stack's provisioning and scrape targets ([ffab61d3](https://github.com/xraph/forge/commit/ffab61d3))
* **cli:** render the Forge Service dashboard and Prometheus alert rules ([a6c2f43c](https://github.com/xraph/forge/commit/a6c2f43c))
* **metrics:** push metrics over OTLP when an endpoint is configured ([2b0990e5](https://github.com/xraph/forge/commit/2b0990e5))
* **telemetry:** push metrics over OTLP/HTTP from a private meter provider ([ba6f9c68](https://github.com/xraph/forge/commit/ba6f9c68))
* **telemetry:** resolve OTLP metrics export settings from code, config and env ([3efb70a7](https://github.com/xraph/forge/commit/3efb70a7))
* push profiles to Pyroscope and link sampled spans to their CPU profile ([2c9d05ce](https://github.com/xraph/forge/commit/2c9d05ce))
* **metrics:** let the collector hand out an OTLP producer ([0f36f31a](https://github.com/xraph/forge/commit/0f36f31a))
* **metrics:** push Go and process collector families with their scrape names ([78fdb856](https://github.com/xraph/forge/commit/78fdb856))
* **profiling:** push profiles to Pyroscope through grafana/pyroscope-go ([bf818fb8](https://github.com/xraph/forge/commit/bf818fb8))
* **profiling:** resolve profiling config from code, forge config and PYROSCOPE_* env ([646cf80a](https://github.com/xraph/forge/commit/646cf80a))
* **metrics:** report delta temporality from the OTLP producer ([b589d88d](https://github.com/xraph/forge/commit/b589d88d))
* **metrics:** add an OTLP producer over the registry stream ([c143e1f3](https://github.com/xraph/forge/commit/c143e1f3))
* **telemetry:** label sampled requests with span_id and span_name for the CPU profiler ([8246fed6](https://github.com/xraph/forge/commit/8246fed6))
* **shared:** report the matched route through RouteMatch.OnMatched ([724272e6](https://github.com/xraph/forge/commit/724272e6))
* histogram units in HistogramOpts and span ID log helpers in forge ([f9f3148e](https://github.com/xraph/forge/commit/f9f3148e))
* **metrics:** feat(metrics)!: stream connection metrics, with stream routes timed by their handshake ([d4633798](https://github.com/xraph/forge/commit/d4633798))
* **extensions:** use snake_case config keys in mcp, cache and security ([61034d45](https://github.com/xraph/forge/commit/61034d45))
* **router:** report stream open, close and messages to a stream observer ([afa7096e](https://github.com/xraph/forge/commit/afa7096e))
* **router:** mark stream routes established after upgrade or first flush ([7c4648b0](https://github.com/xraph/forge/commit/7c4648b0))
* **router:** report a stream route's kind and establishment to outer middleware ([05ea988e](https://github.com/xraph/forge/commit/05ea988e))
* **metrics:** feat(metrics)!: semconv HTTP server metrics replace the unlabelled forge_http series ([3f0b55ab](https://github.com/xraph/forge/commit/3f0b55ab))
* **metrics:** semconv HTTP server metrics keyed by matched route ([0276c4b7](https://github.com/xraph/forge/commit/0276c4b7))
* **metrics:** label vectors for custom metrics ([fb16bb25](https://github.com/xraph/forge/commit/fb16bb25))
* **metrics:** export semconv names unprefixed with unit suffixes and exemplars ([103a23d5](https://github.com/xraph/forge/commit/103a23d5))
* **metrics:** cap series per metric and register WithLabels children ([54cf85c8](https://github.com/xraph/forge/commit/54cf85c8))
* trace every request and export over OTLP when an endpoint is set ([117182fc](https://github.com/xraph/forge/commit/117182fc))
* **telemetry:** instrumented outbound HTTP client and transport ([68dc4e20](https://github.com/xraph/forge/commit/68dc4e20))
* **router:** record 5xx errors and recovered panics on the request span ([ab7a0430](https://github.com/xraph/forge/commit/ab7a0430))
* **telemetry:** server span middleware named after the matched route ([f1687621](https://github.com/xraph/forge/commit/f1687621))
* **telemetry:** OTLP/HTTP tracer provider with rate-limited export errors ([258dc92b](https://github.com/xraph/forge/commit/258dc92b))
* **telemetry:** shared resource and parent-based sampler ([7311718e](https://github.com/xraph/forge/commit/7311718e))
* **telemetry:** resolve tracing config from code, file and OTEL env ([781a6435](https://github.com/xraph/forge/commit/781a6435))
* **router:** report the matched route pattern to outer middleware ([325bb6de](https://github.com/xraph/forge/commit/325bb6de))


### Bug Fixes

* **tracing:** let errors.Is reach a panicked error value ([9bf4159f](https://github.com/xraph/forge/commit/9bf4159f))
* **scheduler:** keep a panicking panic handler from taking the process down ([0929de59](https://github.com/xraph/forge/commit/0929de59))
* **scheduler:** report recovered job panics with the job name and stack ([c316528a](https://github.com/xraph/forge/commit/c316528a))
* **telemetry:** push metrics only while the app runs, from Start to Stop ([f6a8d674](https://github.com/xraph/forge/commit/f6a8d674))
* **telemetry:** trim OTLP endpoint env, copy headers and only warn when metrics push is on ([296c8f6b](https://github.com/xraph/forge/commit/296c8f6b))
* **metrics:** keep a cut-short OTLP produce from letting a colliding series flip owner ([416df98d](https://github.com/xraph/forge/commit/416df98d))
* **metrics:** settle OTLP series collisions and bucket edge cases before touching state ([eec946f8](https://github.com/xraph/forge/commit/eec946f8))
* **config:** ignore config values that don't convert and log a warning ([79f6e9f9](https://github.com/xraph/forge/commit/79f6e9f9))
* **cli:** let forge dev --docker build projects with local replaces ([0473f1cd](https://github.com/xraph/forge/commit/0473f1cd))
* **cli:** wire forge dev --docker -O to the stack over a shared docker network ([62ab4f41](https://github.com/xraph/forge/commit/62ab4f41))
* **deploy:** find the ServiceMonitor API through discovery instead of reading CRDs ([c8dff6f8](https://github.com/xraph/forge/commit/c8dff6f8))
* **cli:** keep metrics on the scrape path when forge sends traces to the stack ([71de4a66](https://github.com/xraph/forge/commit/71de4a66))
* **cli:** point the busy-port hint at forge obs up ([97938c15](https://github.com/xraph/forge/commit/97938c15))
* **cli:** catch ports Docker Desktop holds and clean up after a failed stack start ([f9ddbb41](https://github.com/xraph/forge/commit/f9ddbb41))
* **profiling:** cap the final upload at 5 seconds and clean tag values ([00e97a46](https://github.com/xraph/forge/commit/00e97a46))
* **metrics:** keep series state when a producer walk is cut short ([e7cf20d5](https://github.com/xraph/forge/commit/e7cf20d5))
* **metrics:** start the collector from app.Start and export host series with labels ([a7cfa59b](https://github.com/xraph/forge/commit/a7cfa59b))
* **health:** stop doubling the forge_ prefix and give durations seconds buckets ([70c8fbfe](https://github.com/xraph/forge/commit/70c8fbfe))
* **metrics:** ask go-utils for timer quantiles as fractions ([2979f1bd](https://github.com/xraph/forge/commit/2979f1bd))
* **router:** deprecate WebTransportConfig.EnableDatagrams ([bf128d73](https://github.com/xraph/forge/commit/bf128d73))
* **metrics:** count Winsock resets as a client leaving on Windows ([0eedc904](https://github.com/xraph/forge/commit/0eedc904))
* **router:** enforce WebTransportConfig.MaxDatagramFrameSize ([a49f64b0](https://github.com/xraph/forge/commit/a49f64b0))
* fixed confy config bug ([73b7d2fa](https://github.com/xraph/forge/commit/73b7d2fa))
* bumped confy version ([23956acc](https://github.com/xraph/forge/commit/23956acc))
* **router:** cap WebTransport uni streams with MaxUniStreams ([6d8c62e4](https://github.com/xraph/forge/commit/6d8c62e4))
* **router:** keep WebTransport stream JSON values apart on read and write ([759bd5ca](https://github.com/xraph/forge/commit/759bd5ca))
* **router:** make WebTransport upgrades work on forge's HTTP/3 server ([1d52782f](https://github.com/xraph/forge/commit/1d52782f))
* **telemetry:** drop stream kind from rejected upgrades and skip excluded paths ([36effdef](https://github.com/xraph/forge/commit/36effdef))
* **metrics:** count a write to a vanished stream client as a clean close ([e4b08355](https://github.com/xraph/forge/commit/e4b08355))
* **metrics:** record stream connections when HTTP metrics are off ([34a74a85](https://github.com/xraph/forge/commit/34a74a85))
* **router:** close streams before reporting them closed and guard nil observer handles ([ce4850f5](https://github.com/xraph/forge/commit/ce4850f5))
* **metrics:** record only the handshake of a stream route as an HTTP request ([4ebe8ce4](https://github.com/xraph/forge/commit/4ebe8ce4))
* **telemetry:** end a stream route's span at the handshake ([c75cd992](https://github.com/xraph/forge/commit/c75cd992))
* **config:** let an option set a field to its zero value ([69857c6c](https://github.com/xraph/forge/commit/69857c6c))
* **metrics:** honour limits.max_metrics and warn once when it is reached ([4e3a2156](https://github.com/xraph/forge/commit/4e3a2156))
* **metrics:** let the config file change metrics defaults when code sets none ([2b42bc00](https://github.com/xraph/forge/commit/2b42bc00))
* **telemetry:** warn when tracing config can't be read ([94169ce7](https://github.com/xraph/forge/commit/94169ce7))
* **telemetry:** keep nested dispatch off the outer span and propagate when disabled ([10e1b87b](https://github.com/xraph/forge/commit/10e1b87b))
* **telemetry:** reject OTLP endpoints that are not http or https URLs ([bbb8ff6f](https://github.com/xraph/forge/commit/bbb8ff6f))
* **middleware:** keep context values in the handler behind Compress ([7cc7ccae](https://github.com/xraph/forge/commit/7cc7ccae))
* **router:** let handlers read what middleware stores with ctx.Set ([d59f6f98](https://github.com/xraph/forge/commit/d59f6f98))
* **config:** let config files override extension defaults ([eb8f1c67](https://github.com/xraph/forge/commit/eb8f1c67))
* **telemetry:** reject NaN sample ratios and keep literal plus in header values ([5e2623ee](https://github.com/xraph/forge/commit/5e2623ee))
* **router:** don't let a stalled socket hold up the shutdown drain ([9122add9](https://github.com/xraph/forge/commit/9122add9))
* **router:** end open streams when a graceful shutdown starts ([8517d908](https://github.com/xraph/forge/commit/8517d908))
* **cli:** pin streaming client generator fixes ([b0f1622a](https://github.com/xraph/forge/commit/b0f1622a))
* **client:** preserve streaming protocols and omit unused helpers ([a52b18c9](https://github.com/xraph/forge/commit/a52b18c9))
* **system:** validate filesystem counters before calculating disk usage ([6fb5a7ab](https://github.com/xraph/forge/commit/6fb5a7ab))
* **cli:** find grove's migrations when central migrations are on ([c8f5fcc3](https://github.com/xraph/forge/commit/c8f5fcc3))
* **router:** refuse a nil middleware when you register it ([efb2a6c0](https://github.com/xraph/forge/commit/efb2a6c0))
* **router:** serve "/" when you mount a handler at the root ([c96a1075](https://github.com/xraph/forge/commit/c96a1075))
* **cli:** pin the forge release with nullable array item types ([a070a2ee](https://github.com/xraph/forge/commit/a070a2ee))
* fixed forge cli version ([73ac884f](https://github.com/xraph/forge/commit/73ac884f))


### Refactoring

* **metrics:** refactor(metrics)!: delete the StatsD and Influx formatters ([786e1266](https://github.com/xraph/forge/commit/786e1266))
* **logger:** share the rate-limited warn logger tracing uses for export errors ([c13b7226](https://github.com/xraph/forge/commit/c13b7226))
* **metrics:** read custom collector values in one place ([9591a16b](https://github.com/xraph/forge/commit/9591a16b))
* **telemetry:** remove the unused observability package and Jaeger exporter ([5fa4b1bb](https://github.com/xraph/forge/commit/5fa4b1bb))


### Maintenance

* **observability:** say that every span processor sees recorded unsampled spans ([8b70e05a](https://github.com/xraph/forge/commit/8b70e05a))
* **tracing:** correct llm.txt for the forge sampler and add UnsampledSpanProcessor ([c7421a71](https://github.com/xraph/forge/commit/c7421a71))
* **metrics:** fail the failed-start test when push never began ([919e8e8b](https://github.com/xraph/forge/commit/919e8e8b))
* **metrics:** tie metrics push to app.Start and app.Stop, hedge exemplars, fix a table reference ([6e8a8227](https://github.com/xraph/forge/commit/6e8a8227))
* **telemetry:** describe the metrics push lifecycle from Start to Stop in llm.txt ([b95b8b38](https://github.com/xraph/forge/commit/b95b8b38))
* **client:** widen the backoff abort test so a slow runner can't fail it ([0bbcb7ce](https://github.com/xraph/forge/commit/0bbcb7ce))
* **metrics:** cover the OTLP collector's runtime families, namespace and error sentinel ([8d5434fa](https://github.com/xraph/forge/commit/8d5434fa))
* **metrics:** look for the root volume of the running OS in the system series test ([8c837c01](https://github.com/xraph/forge/commit/8c837c01))
* **deploy:** re-pin the atlas fixtures so go list can resolve them ([65d43f48](https://github.com/xraph/forge/commit/65d43f48))
* **deps:** require forge v1.12.9 in every module that replaces it locally ([18f74462](https://github.com/xraph/forge/commit/18f74462))
* small ci tools ([2479c5e7](https://github.com/xraph/forge/commit/2479c5e7))
* **cli:** note the stack's docker network in llm.txt ([1c53cdb5](https://github.com/xraph/forge/commit/1c53cdb5))
* **deps:** bump go-utils to v1.4.1 and confy to v1.1.0 in every module ([95179a19](https://github.com/xraph/forge/commit/95179a19))
* **metrics:** add an upgrade note and say which trace settings turn metrics push on ([399b709a](https://github.com/xraph/forge/commit/399b709a))
* **observability:** fix the profiling link wording and cover pull, env and stream limits ([426d42c0](https://github.com/xraph/forge/commit/426d42c0))
* **examples:** point the observability example at forge obs ([309aae1b](https://github.com/xraph/forge/commit/309aae1b))
* **cli:** document forge observability and the deploy observability block ([479f075a](https://github.com/xraph/forge/commit/479f075a))
* **cli:** check the stack's files with promtool and run it end to end behind a gate ([8b589c8b](https://github.com/xraph/forge/commit/8b589c8b))
* tidy sub-module go.mod files for the pyroscope and OTLP metrics requirements ([064d7dfd](https://github.com/xraph/forge/commit/064d7dfd))
* **examples:** regenerate the observability dashboard and add alert rules ([aba276a9](https://github.com/xraph/forge/commit/aba276a9))
* **telemetry:** perf(telemetry)!: set a server span's request attributes when it ends ([7d9b1163](https://github.com/xraph/forge/commit/7d9b1163))
* describe push profiling and trace-to-profile links ([e02b3158](https://github.com/xraph/forge/commit/e02b3158))
* **metrics:** make the cut-short runtime test catch a prune ([d4026f51](https://github.com/xraph/forge/commit/d4026f51))
* **metrics:** pin delta start times, third produces and the bucket clamp ([ae3f11d8](https://github.com/xraph/forge/commit/ae3f11d8))
* **telemetry:** pin span_id across a handler's own pprof.Do on a matched route ([a07cbf91](https://github.com/xraph/forge/commit/a07cbf91))
* **telemetry:** cut the tracing middleware's own allocations ([3c1ac98b](https://github.com/xraph/forge/commit/3c1ac98b))
* **shared:** give OnEstablished a third inline slot ([12efdf50](https://github.com/xraph/forge/commit/12efdf50))
* **router:** bind the WebTransport test client to 127.0.0.1 ([0a94bed1](https://github.com/xraph/forge/commit/0a94bed1))
* **metrics:** let ObserveWithExemplar stamp the exemplar time ([c39239fa](https://github.com/xraph/forge/commit/c39239fa))
* **shared:** keep the first OnMatched callback inline ([30ff05f0](https://github.com/xraph/forge/commit/30ff05f0))
* **router:** keep WebTransport sessions open until the client has its reply ([278967ed](https://github.com/xraph/forge/commit/278967ed))
* **telemetry:** say the server middleware sits in the router's outer slot ([2ce2d6c3](https://github.com/xraph/forge/commit/2ce2d6c3))
* **metrics:** cut the HTTP server metrics middleware to one allocation of state ([f4bef5fa](https://github.com/xraph/forge/commit/f4bef5fa))
* **metrics:** look up vec children without allocating the key ([b53757e7](https://github.com/xraph/forge/commit/b53757e7))
* **router:** perf(router)!: run tracing and HTTP metrics outside the forge global chain ([75d06cf1](https://github.com/xraph/forge/commit/75d06cf1))
* **router:** describe the WebTransport stream limits in llm.txt ([6778280c](https://github.com/xraph/forge/commit/6778280c))
* **webtransport:** show the real setup and what each config field does ([2e2e59c9](https://github.com/xraph/forge/commit/2e2e59c9))
* count stream lifetimes with strconv.Itoa in the concurrency test ([048c954b](https://github.com/xraph/forge/commit/048c954b))
* list every client-gone stream error and warn off goroutine middleware ([73757b97](https://github.com/xraph/forge/commit/73757b97))
* cover concurrent stream connections and an app with metrics off ([1d921570](https://github.com/xraph/forge/commit/1d921570))
* document stream connection metrics and handshake-scoped stream spans ([89c5ceab](https://github.com/xraph/forge/commit/89c5ceab))
* **router:** drain raw bytes in the late-send WebSocket observer test ([1205df90](https://github.com/xraph/forge/commit/1205df90))
* **graphql:** build against this checkout's root like the other extensions ([bea17ec1](https://github.com/xraph/forge/commit/bea17ec1))
* **telemetry:** wait for the hijacking handler before reading its span ([ad28472f](https://github.com/xraph/forge/commit/ad28472f))
* **metrics:** state the real config precedence and fix the cap and exemplar notes ([65919c96](https://github.com/xraph/forge/commit/65919c96))
* **metrics:** skip the request copy when the route holder is already set ([69f26717](https://github.com/xraph/forge/commit/69f26717))
* **metrics:** benchmark observability per request and pin route parity ([81b4b096](https://github.com/xraph/forge/commit/81b4b096))
* document semconv HTTP metrics, exemplars and label vectors ([53933c83](https://github.com/xraph/forge/commit/53933c83))
* **telemetry:** say that forge.New takes over the OpenTelemetry globals ([460c1338](https://github.com/xraph/forge/commit/460c1338))
* **telemetry:** trim the tracing middleware's per-request work ([8b690f05](https://github.com/xraph/forge/commit/8b690f05))
* describe RegisterSpanProcessor by what it does ([2a626393](https://github.com/xraph/forge/commit/2a626393))
* correct what RegisterSpanProcessor is used for ([54d78233](https://github.com/xraph/forge/commit/54d78233))
* describe tracing as it actually works ([6361c126](https://github.com/xraph/forge/commit/6361c126))
* fix lint findings left by the tracing work ([1e46bd79](https://github.com/xraph/forge/commit/1e46bd79))
* tidy sibling modules for the tracing dependencies ([6562d441](https://github.com/xraph/forge/commit/6562d441))
* pin go-utils with span_id log context ([aa75231a](https://github.com/xraph/forge/commit/aa75231a))
* rewrite the extension READMEs and give each one a banner ([f46be9c3](https://github.com/xraph/forge/commit/f46be9c3))
* refresh README with dashboard screenshots and extension guides ([1853ef62](https://github.com/xraph/forge/commit/1853ef62))
* **lint:** stop gosec flagging the Statfs block size on Linux ([f8769239](https://github.com/xraph/forge/commit/f8769239))
* **lint:** clear the golangci-lint backlog in all 39 modules ([b2033d08](https://github.com/xraph/forge/commit/b2033d08))
* **changelog:** update CHANGELOG.md for v1.12.8 ([2149cbb2](https://github.com/xraph/forge/commit/2149cbb2))

## [1.12.8](https://github.com/xraph/forge/compare/v1.12.7...v1.12.8) (2026-10-12)


### Bug Fixes

* **client:** preserve nullable array item types ([70db6cfd](https://github.com/xraph/forge/commit/70db6cfd))


### Maintenance

* updated agwnts.md ([3db9f67b](https://github.com/xraph/forge/commit/3db9f67b))
* **changelog:** update CHANGELOG.md for v1.12.7 ([ff8300fd](https://github.com/xraph/forge/commit/ff8300fd))

## [1.12.7](https://github.com/xraph/forge/compare/v1.12.6...v1.12.7) (2026-10-11)


### Bug Fixes

* **dart:** port nullable referenced field codecs from TypeScript ([368bd844](https://github.com/xraph/forge/commit/368bd844))
* preserve nullable referenced API fields in generated clients ([ca116770](https://github.com/xraph/forge/commit/ca116770))


### Maintenance

* **dart:** match go.yml toolchain pins whatever the YAML quoting ([ba1aca19](https://github.com/xraph/forge/commit/ba1aca19))
* ship nullable API repair in Forge CLI ([a2625abb](https://github.com/xraph/forge/commit/a2625abb))
* **changelog:** update CHANGELOG.md for v1.12.6 ([34be6dd7](https://github.com/xraph/forge/commit/34be6dd7))

## [1.12.6](https://github.com/xraph/forge/compare/v1.12.5...v1.12.6) (2026-10-10)


### Bug Fixes

* **deploy:** show imported resource choices during initialization ([d202e919](https://github.com/xraph/forge/commit/d202e919))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.12.5 ([2fdf7828](https://github.com/xraph/forge/commit/2fdf7828))

## [1.12.5](https://github.com/xraph/forge/compare/v1.12.4...v1.12.5) (2026-10-10)


### Features

* **deploy:** wire gateways and portable hosted handoffs ([73bfa1ad](https://github.com/xraph/forge/commit/73bfa1ad))
* **deploy:** inspect registered infrastructure requirements ([90f6f0b9](https://github.com/xraph/forge/commit/90f6f0b9))
* **deploy:** export reviewed Kubernetes controller handoffs ([79600a30](https://github.com/xraph/forge/commit/79600a30))
* **deploy:** publish approved images without changing workloads ([fc2f7639](https://github.com/xraph/forge/commit/fc2f7639))
* **deploy:** validate Render and DigitalOcean deployment exports ([6ea13057](https://github.com/xraph/forge/commit/6ea13057))
* **deploy:** embed deployment workspace with saved target profiles ([4466e702](https://github.com/xraph/forge/commit/4466e702))
* **deploy:** run authenticated local deployment workbench ([79359adb](https://github.com/xraph/forge/commit/79359adb))
* **deploy:** share authoritative settings and connections across CLI and UI ([7aa8533c](https://github.com/xraph/forge/commit/7aa8533c))
* **deploy:** persist settings and state with fenced SQL authority ([7f220035](https://github.com/xraph/forge/commit/7f220035))
* **conduit:** add Redis Streams and Kafka providers with broker conformance ([eaf38a48](https://github.com/xraph/forge/commit/eaf38a48))
* **deploy:** apply and observe approved Kubernetes plans ([82e4245e](https://github.com/xraph/forge/commit/82e4245e))
* **deploy:** render Kubernetes services and durable backend recipes ([871eb854](https://github.com/xraph/forge/commit/871eb854))
* **deploy:** share immutable image builds and registry delivery ([9d3ec644](https://github.com/xraph/forge/commit/9d3ec644))
* **client:** resolve deployment endpoints and bounded runtime retries ([4ae9fc0a](https://github.com/xraph/forge/commit/4ae9fc0a))
* **deploy:** apply reviewed Compose plans with durable infrastructure ([3233a7c3](https://github.com/xraph/forge/commit/3233a7c3))


### Bug Fixes

* **workbench:** replace theme dropdown with an icon button ([f301aded](https://github.com/xraph/forge/commit/f301aded))
* **deploy:** enforce runtime identity and export boundaries ([3ed25d8e](https://github.com/xraph/forge/commit/3ed25d8e))
* **deploy:** preserve managed export endpoints and secret scope ([e0c72214](https://github.com/xraph/forge/commit/e0c72214))
* **deploy:** isolate SQL settings and protect workbench edits ([a78177c6](https://github.com/xraph/forge/commit/a78177c6))
* **release:** keep module checks portable and warm canonical Go versions ([192a6f03](https://github.com/xraph/forge/commit/192a6f03))
* **deploy:** preserve Kubernetes lifecycle safety ([58f7a12e](https://github.com/xraph/forge/commit/58f7a12e))
* **conduit:** scope backfill recovery and gate broker fault integration ([4d7f71ee](https://github.com/xraph/forge/commit/4d7f71ee))
* **deploy:** preserve active workloads and reject stale approvals ([32a59e08](https://github.com/xraph/forge/commit/32a59e08))
* **scheduler:** stop a cancelled job that was already dispatched ([3023af8c](https://github.com/xraph/forge/commit/3023af8c))


### Maintenance

* **deploy:** build the runtime fixture with workspaces off ([e93d4695](https://github.com/xraph/forge/commit/e93d4695))
* **deploy:** tidy the atlas-v2 fixture and add its go.sum ([1fa683d3](https://github.com/xraph/forge/commit/1fa683d3))
* **deps:** tidy cmd/forge, discovery, auth and conduit ([48f1ac37](https://github.com/xraph/forge/commit/48f1ac37))
* **deps:** catch streaming, webrtc and webtransport up with auth ([d20f6cb3](https://github.com/xraph/forge/commit/d20f6cb3))
* **deploy:** document runtime inspection and deployment handoffs ([d972a3e7](https://github.com/xraph/forge/commit/d972a3e7))
* **deploy:** qualify workbench lifecycle and SQL plan handoff ([ef44f2eb](https://github.com/xraph/forge/commit/ef44f2eb))
* **conduit:** prepare the first published module release ([c9b5e718](https://github.com/xraph/forge/commit/c9b5e718))
* **conduit:** add module publishing and pinned library releases ([142a3385](https://github.com/xraph/forge/commit/142a3385))
* **deploy:** qualify Kubernetes lifecycle and retained data ([413c589f](https://github.com/xraph/forge/commit/413c589f))

## Unreleased

- Config: `FORGE_CONFIG_OVERLAY` and `FORGE_CONFIG_OVERLAY_YAML` load deployment bindings after local files and before environment overrides.

## [1.12.3](https://github.com/xraph/forge/compare/v1.12.2...v1.12.3) (2026-10-08)


### Bug Fixes

* **client-grove:** pin grove_crdt to grove main and run the late-stamp tests ([109d78d2](https://github.com/xraph/forge/commit/109d78d2))
* **ci:** refuse a taken release version, tag all modules at one commit, start npm and pub.dev ([7c9bdb40](https://github.com/xraph/forge/commit/7c9bdb40))


### Maintenance

* **deps:** clear every open Dependabot alert (#112) ([12d86b28](https://github.com/xraph/forge/commit/12d86b28))
* **changelog:** update CHANGELOG.md for v1.12.2 ([5875d0e7](https://github.com/xraph/forge/commit/5875d0e7))

## [1.12.2](https://github.com/xraph/forge/compare/v1.12.1...v1.12.2) (2026-10-08)


### Features

* **client-dart-devtools:** add the outbox, sync and network control panels ([43d4a5b0](https://github.com/xraph/forge/commit/43d4a5b0))
* **client-dart-devtools:** add the events, frames and requests panels ([d196a674](https://github.com/xraph/forge/commit/d196a674))
* **client-dart-devtools:** add the tags and explain panel ([c142abd3](https://github.com/xraph/forge/commit/c142abd3))
* **client-dart-devtools:** add the paged entities panel and window the paged list ([03fed070](https://github.com/xraph/forge/commit/03fed070))
* **client-dart-devtools:** add the DevTools extension shell and queries panel ([b94abc39](https://github.com/xraph/forge/commit/b94abc39))
* **client-offline:** let OfflineClient.open attach the devtools under the outbox ([fd7c83ee](https://github.com/xraph/forge/commit/fd7c83ee))
* **client-dart:** attach the devtools from configureClient in debug builds ([6e862061](https://github.com/xraph/forge/commit/6e862061))
* **client-dart:** expose the devtools as ext.forge service extensions ([ba85243b](https://github.com/xraph/forge/commit/ba85243b))
* **client-dart:** add devtools outbox and sync mirrors ([906c9157](https://github.com/xraph/forge/commit/906c9157))
* **client-dart:** add the devtools offline and latency simulator ([0ae2694e](https://github.com/xraph/forge/commit/0ae2694e))
* **client-dart:** port the devtools request log without headers or bodies ([4fd29594](https://github.com/xraph/forge/commit/4fd29594))
* **client-dart:** port devtools inspection and actions ([5eda0d92](https://github.com/xraph/forge/commit/5eda0d92))
* **client-dart:** port the devtools recorder and refetch explanations ([f21a6307](https://github.com/xraph/forge/commit/f21a6307))
* **client-dart:** port the devtools event log and frame ring ([61edb7bb](https://github.com/xraph/forge/commit/61edb7bb))
* **client-dart:** port devtools value types and tag near misses ([2ac69101](https://github.com/xraph/forge/commit/2ac69101))
* **client-dart:** add the devtools seam over cache internals ([6b728ec6](https://github.com/xraph/forge/commit/6b728ec6))
* **client-grove:** GroveSyncSource with runtime datasets, fenced per principal ([86f0a16c](https://github.com/xraph/forge/commit/86f0a16c))
* **client-grove:** project grove replica documents into the entity store ([9b9a5a1a](https://github.com/xraph/forge/commit/9b9a5a1a))
* **client-grove:** grove sync configuration, endpoints and mutation mapping ([6095811d](https://github.com/xraph/forge/commit/6095811d))
* **client-grove:** scaffold forge_client_grove with its grove replica space ([59998ff3](https://github.com/xraph/forge/commit/59998ff3))
* **client:** forge.WithSync route option emits x-forge-sync ([28489a6d](https://github.com/xraph/forge/commit/28489a6d))
* **client-offline:** restore and persist snapshots, add open, sign-out and the outbox inspector ([df2c5123](https://github.com/xraph/forge/commit/df2c5123))
* **client-offline:** queue offline writes and replay them in order ([d69ce3b5](https://github.com/xraph/forge/commit/d69ce3b5))
* **client-offline:** add outbox failures, entries, overlay intents and network classification ([ce5dced7](https://github.com/xraph/forge/commit/ce5dced7))
* **client-offline:** encrypt each principal's database and crypto-shred on sign-out ([3e90a50b](https://github.com/xraph/forge/commit/3e90a50b))
* **client-offline:** add the SQLite schema, storage session and conformance harness ([69f1de3a](https://github.com/xraph/forge/commit/69f1de3a))
* **client-offline:** add keystore and passphrase key providers ([f095c135](https://github.com/xraph/forge/commit/f095c135))
* **client-offline:** scaffold forge_client_offline on sqlite3mc ([ead36a9e](https://github.com/xraph/forge/commit/ead36a9e))
* **middleware:** add forge.WithIdempotency and emit x-forge-idempotent ([3571452e](https://github.com/xraph/forge/commit/3571452e))
* **middleware:** replay stored responses for a repeated Idempotency-Key ([7240b92c](https://github.com/xraph/forge/commit/7240b92c))
* **middleware:** add a shared idempotency store with leases ([11747e6c](https://github.com/xraph/forge/commit/11747e6c))
* **client-riverpod:** add mutationProvider notifiers and the full README ([24a69e0d](https://github.com/xraph/forge/commit/24a69e0d))
* **client-dart:** tell watchPrincipalChanging listeners before setPrincipal clears the cache ([66ffb97b](https://github.com/xraph/forge/commit/66ffb97b))
* **client-riverpod:** add queryProvider families keyed on the query key ([6bbc8b39](https://github.com/xraph/forge/commit/6bbc8b39))
* **client-riverpod:** add the package and the client providers ([65b639b1](https://github.com/xraph/forge/commit/65b639b1))
* **client-flutter:** add the restore boundary, the outbox listener and the full README ([1049e4f3](https://github.com/xraph/forge/commit/1049e4f3))
* **client-flutter:** add scope-owned ForgeState and ForgeComputed ([1686d45a](https://github.com/xraph/forge/commit/1686d45a))
* **client-flutter:** add ForgeQueriesBuilder and ForgeListener ([ac73cdb5](https://github.com/xraph/forge/commit/ac73cdb5))
* **client-flutter:** add invalidation by binding from a BuildContext ([f9dc9688](https://github.com/xraph/forge/commit/f9dc9688))
* **client-flutter:** add ForgeMutationBuilder whose mutate never throws ([1d25ff48](https://github.com/xraph/forge/commit/1d25ff48))
* **client-flutter:** add ForgeQueryBuilder keyed on the query key, deferring mid-build updates ([01c970af](https://github.com/xraph/forge/commit/01c970af))
* **client-flutter:** add ForgeScope with explicit, scoped and global resolution ([a9c9bf2e](https://github.com/xraph/forge/commit/a9c9bf2e))
* **client-flutter:** add the package and its frame, focus and reconnect seams ([b4877313](https://github.com/xraph/forge/commit/b4877313))
* **client:** generate dart clients from the cli ([909834b8](https://github.com/xraph/forge/commit/909834b8))
* **client:** generate the dart readme and tables ([3f0810ff](https://github.com/xraph/forge/commit/3f0810ff))
* **client:** give dart streaming clients state, reconnect, offline queue and auth ([869d9b94](https://github.com/xraph/forge/commit/869d9b94))
* **client:** generate dart streaming clients ([582fce7c](https://github.com/xraph/forge/commit/582fce7c))
* **client:** generate dart capabilities and pagination ([5ee3e922](https://github.com/xraph/forge/commit/5ee3e922))
* **client:** generate dart ops tables and bindings ([e64b0fcd](https://github.com/xraph/forge/commit/e64b0fcd))
* **client:** generate the dart rest client and errors ([cb2b7b60](https://github.com/xraph/forge/commit/cb2b7b60))
* **client:** generate dart wire codecs ([f9bd0be9](https://github.com/xraph/forge/commit/f9bd0be9))
* **client:** generate dart models and support over a gated package ([7288b757](https://github.com/xraph/forge/commit/7288b757))
* **client:** port the generator helpers into a dart package ([9b2b4f20](https://github.com/xraph/forge/commit/9b2b4f20))
* **client:** add dart config, parity tables and the ts idempotent flag ([d2e61f05](https://github.com/xraph/forge/commit/d2e61f05))
* **client:** read x-forge-idempotent and x-forge-sync into the IR ([81c1a4f6](https://github.com/xraph/forge/commit/81c1a4f6))
* **client-dart:** own the principal's session and route owned entities to sync sources ([cfbf2d39](https://github.com/xraph/forge/commit/cfbf2d39))
* **client-dart:** add the sync seam types ([e3405f55](https://github.com/xraph/forge/commit/e3405f55))
* **client-dart:** add the storage seam and memory storage ([e6aa9f62](https://github.com/xraph/forge/commit/e6aa9f62))
* **client-dart:** dehydrate and hydrate cache snapshots ([6d2f558d](https://github.com/xraph/forge/commit/6d2f558d))
* **client-dart:** encode snapshot payloads ([e21ce5a8](https://github.com/xraph/forge/commit/e21ce5a8))
* **client-dart:** decode the Forge streaming envelope ([c1af065e](https://github.com/xraph/forge/commit/c1af065e))
* **client-dart:** bind channels to live queries ([3ea9c10d](https://github.com/xraph/forge/commit/3ea9c10d))
* **client-dart:** apply stream frames to the cache ([f3931569](https://github.com/xraph/forge/commit/f3931569))
* **client-dart:** open stream connections in the browser ([f3a25a76](https://github.com/xraph/forge/commit/f3a25a76))
* **client-dart:** parse server-sent events and open native stream connections ([ea45e400](https://github.com/xraph/forge/commit/ea45e400))
* **client-dart:** add stream bindings and the subscription manager ([3131b1f5](https://github.com/xraph/forge/commit/3131b1f5))
* **client-dart:** keep typed models identical and gate queries on enabled ([186c61d7](https://github.com/xraph/forge/commit/186c61d7))
* **client-dart:** add typed query and mutation bindings ([aed9f277](https://github.com/xraph/forge/commit/aed9f277))
* **client-dart:** add focus, reconnect and poll revalidation ([f59c4a0e](https://github.com/xraph/forge/commit/f59c4a0e))
* **client-dart:** port the query cache ([1431b0d4](https://github.com/xraph/forge/commit/1431b0d4))
* **client-dart:** add query state, sync status and cache events ([b6efc809](https://github.com/xraph/forge/commit/b6efc809))
* **client-dart:** port the optimistic overlay stack ([b4f90add](https://github.com/xraph/forge/commit/b4f90add))
* **client-dart:** add the REST transport on package:http ([f74169bf](https://github.com/xraph/forge/commit/f74169bf))
* **client-dart:** port the query registry and invalidator ([9fd83833](https://github.com/xraph/forge/commit/9fd83833))
* **client-dart:** add operation values and the tag resolver ([90e11889](https://github.com/xraph/forge/commit/90e11889))
* **client-dart:** port the normalizer and entity store ([b97d0b65](https://github.com/xraph/forge/commit/b97d0b65))
* **client-dart:** scaffold the forge_client package ([3330034a](https://github.com/xraph/forge/commit/3330034a))


### Bug Fixes

* **client:** keep declared invalidates on entity-less routes and drop malformed tags with a warning ([d58496e4](https://github.com/xraph/forge/commit/d58496e4))
* **client-offline:** close test connections before a reset deletes, and pin close before delete ([be163f68](https://github.com/xraph/forge/commit/be163f68))
* **client-offline:** treat the Win32 refusal codes Dart reports on Windows as notSent ([b948a73f](https://github.com/xraph/forge/commit/b948a73f))
* **client:** report a literal optimistic patch on a POST action instead of minting a create ([2158977e](https://github.com/xraph/forge/commit/2158977e))
* **client-dart:** keep value objects exact when edited in place and trust no reordering codec ([8c3feba8](https://github.com/xraph/forge/commit/8c3feba8))
* **client:** report an untargeted optimistic patch instead of minting a phantom create ([f8fee74a](https://github.com/xraph/forge/commit/f8fee74a))
* **client-dart:** pair optimistic merges by entity identity and keep undo references ([f23f4558](https://github.com/xraph/forge/commit/f23f4558))
* **client-dart:** seal optimistic views and promote only what the caller changed ([02aaa6a5](https://github.com/xraph/forge/commit/02aaa6a5))
* **client-dart:** keep optimistic folds linear and promote embedded edits as references ([2121796f](https://github.com/xraph/forge/commit/2121796f))
* **client-dart:** name key: in the untargeted optimistic errors ([3ea5292a](https://github.com/xraph/forge/commit/3ea5292a))
* **client-dart:** resolve embedded entities before an optimistic merge ([4888d6cc](https://github.com/xraph/forge/commit/4888d6cc))
* **client-dart-devtools:** accept only protocol 2 and ask a mismatched app nothing more ([bf0e1831](https://github.com/xraph/forge/commit/bf0e1831))
* **client-dart:** bump the devtools protocol to 2 for the changed wire shapes ([4011e1f7](https://github.com/xraph/forge/commit/4011e1f7))
* **client-dart-devtools:** show capped and stale explain answers and hold the pages in view ([fd15c77c](https://github.com/xraph/forge/commit/fd15c77c))
* **client-dart:** require a session on devtools changes, cap explain lists, drop the principal value ([8ef301b7](https://github.com/xraph/forge/commit/8ef301b7))
* **client-dart-devtools:** say hello again when a cache attaches, detaches or is refused as gone ([d5fd802a](https://github.com/xraph/forge/commit/d5fd802a))
* **client-dart:** keep a request a principal change orphaned aborted when a release wakes it ([ba3ffd78](https://github.com/xraph/forge/commit/ba3ffd78))
* **client-dart-devtools:** keep the open frame by what identifies it, and aim capture at a session ([c1098c92](https://github.com/xraph/forge/commit/c1098c92))
* **client-dart:** report a simulated offline to connectivity listeners before the setter returns ([9d968cbb](https://github.com/xraph/forge/commit/9d968cbb))
* **client-dart-devtools:** refresh empty lists, hold what the viewport shows, say switching ([9f034881](https://github.com/xraph/forge/commit/9f034881))
* **client-dart:** mark queries, query, entities and entity answers stale while the principal changes ([f20b347e](https://github.com/xraph/forge/commit/f20b347e))
* **client-dart-devtools:** follow isolate changes and refresh lists in place ([85935665](https://github.com/xraph/forge/commit/85935665))
* **client:** ignore Dart tooling files in client check ([53f85831](https://github.com/xraph/forge/commit/53f85831))
* **client:** rename Dart fields that shadow generated code and drop unused imports ([d653c7d8](https://github.com/xraph/forge/commit/d653c7d8))
* **client-dart:** say which devtools entry points are gated and test the fills-slots recipe ([f1596eff](https://github.com/xraph/forge/commit/f1596eff))
* **client-dart:** send devtools identifiers whole and refuse stale sessions on every write ([69c1709d](https://github.com/xraph/forge/commit/69c1709d))
* **client-dart:** cap the devtools outbox listing and show failed writes the session no longer holds ([3f785423](https://github.com/xraph/forge/commit/3f785423))
* **client-dart:** release the simulator on dispose instead of aborting its delayed writes ([1e89fef1](https://github.com/xraph/forge/commit/1e89fef1))
* **client-dart:** abort a request delayed by the simulator when the principal changes ([d196af7c](https://github.com/xraph/forge/commit/d196af7c))
* **client-dart:** test the unheld-key fold across a switch and rollback on an owned key ([84175d2e](https://github.com/xraph/forge/commit/84175d2e))
* **client-dart:** drop the overlay fold memo with the records it was folded from ([fa092f9c](https://github.com/xraph/forge/commit/fa092f9c))
* **client-dart:** settle a principal change from the cache, and drain held log entries in order ([1db30712](https://github.com/xraph/forge/commit/1db30712))
* **client-dart:** purge a disposed inspector and hold the principal marker until the clear ([d47cd087](https://github.com/xraph/forge/commit/d47cd087))
* **client-dart:** test that a nested prior capture is counted against the budget and depth ([d297e5c6](https://github.com/xraph/forge/commit/d297e5c6))
* **client-dart:** reuse a prior capture only at the top level of a bounded copy ([64f5c4a2](https://github.com/xraph/forge/commit/64f5c4a2))
* **client-dart:** bound devtools copies by size, cycles and strings, and make them read-only ([8ee68312](https://github.com/xraph/forge/commit/8ee68312))
* **client-grove:** a queued erase on a fenced run fails as a principal change; harness holds stdin ([2263dfbb](https://github.com/xraph/forge/commit/2263dfbb))
* **client-grove:** keep the ws path prefix, queue an early join, add flush and document the fence ([ffd531fd](https://github.com/xraph/forge/commit/ffd531fd))
* **client-grove:** refuse a whole mutation past the pending bound and validate it before any write ([915657b2](https://github.com/xraph/forge/commit/915657b2))
* **client-grove:** a 404, 410, 401 or 403 on the change stream drives the gone or unauthorized state ([01d3b678](https://github.com/xraph/forge/commit/01d3b678))
* **client-grove:** retry interrupted runs with backoff and push replica() writes on any live channel ([41db8ab5](https://github.com/xraph/forge/commit/41db8ab5))
* **client-grove:** keep a rejoin that waits on an erase with the principal that made it ([cb46b632](https://github.com/xraph/forge/commit/cb46b632))
* **client-grove:** make a rejoin wait for an erase in flight and report a replica load failure once ([5220f720](https://github.com/xraph/forge/commit/5220f720))
* **client-grove:** credit window joins to cache.principal and let leave work during the load ([ebb13994](https://github.com/xraph/forge/commit/ebb13994))
* **client-grove:** tie pending joins to their principal and load replicas after start returns ([19fb2331](https://github.com/xraph/forge/commit/19fb2331))
* **client-grove:** queue ReplicaSpace.open per session so concurrent first opens share one node id ([e03a541c](https://github.com/xraph/forge/commit/e03a541c))
* **client-grove:** take a dataset route's trailing param as the row only after the body id ([954b8740](https://github.com/xraph/forge/commit/954b8740))
* **client-grove:** drop fields the replica lost when projecting a record ([74ef7bd9](https://github.com/xraph/forge/commit/74ef7bd9))
* **client-grove:** never take the dataset path param as a row id, validate codecs ([81843aa3](https://github.com/xraph/forge/commit/81843aa3))
* **client-grove:** surface a closed session through ReplicaSpace.erase's future ([e63886ba](https://github.com/xraph/forge/commit/e63886ba))
* **client-dart:** reject an async edit in SyncContext.write ([f97ccf4f](https://github.com/xraph/forge/commit/f97ccf4f))
* **client:** normalize SyncDataset, reject unplaceable WithSync declarations at registration ([df94c80b](https://github.com/xraph/forge/commit/df94c80b))
* **client-offline:** rotate keys after final statuses, bound replays by the window, persist first ([f2d34c5b](https://github.com/xraph/forge/commit/f2d34c5b))
* **client-dart:** never send a request cancelled during its credential wait, expose response headers ([f20429e3](https://github.com/xraph/forge/commit/f20429e3))
* **middleware:** flag skipped anonymous keys, store oversized replies truncated, scope by provider ([0fca828b](https://github.com/xraph/forge/commit/0fca828b))
* **client-offline:** clean the keychain after the macOS test, correct the Argon2id RFC note ([17f92569](https://github.com/xraph/forge/commit/17f92569))
* **client-offline:** restore past owned rows, say why a replay stayed queued, document open waits ([84f0f7b2](https://github.com/xraph/forge/commit/84f0f7b2))
* **client-offline:** count principal changes for stale writes and never resend source-owned writes ([7c90a3f4](https://github.com/xraph/forge/commit/7c90a3f4))
* **client-offline:** refuse stale writes, jitter and cap retries, strip more credential headers ([12a2385d](https://github.com/xraph/forge/commit/12a2385d))
* **client-dart:** repeat the key for each item of a form list value ([643321f5](https://github.com/xraph/forge/commit/643321f5))
* **client-offline:** classify TLS errors and OS codes, validate overlay decode and failed state ([2f60e67f](https://github.com/xraph/forge/commit/2f60e67f))
* **client-offline:** publish passphrase salts by exclusive directory rename ([392058cb](https://github.com/xraph/forge/commit/392058cb))
* **client-offline:** own a storage subdirectory, set busy timeout first, recover salt leftovers ([dd3879bb](https://github.com/xraph/forge/commit/dd3879bb))
* **client-offline:** keep the key out of errors, refuse lone surrogates, re-read migration version ([fa438ecb](https://github.com/xraph/forge/commit/fa438ecb))
* **client-offline:** tighten keystore identity, passphrase salt races and test-only parameters ([215e9bb6](https://github.com/xraph/forge/commit/215e9bb6))
* **client-offline:** isolate keystore names, share one salt, salt passphrase keys ([bbe0ee9e](https://github.com/xraph/forge/commit/bbe0ee9e))
* **middleware:** let a stacked idempotency layer defer to the outer one ([9ff88ed2](https://github.com/xraph/forge/commit/9ff88ed2))
* **middleware:** release retryable statuses, skip anonymous keys, mark busy 409s retryable ([dd15de4a](https://github.com/xraph/forge/commit/dd15de4a))
* **middleware:** fence idempotency claims by holder token and sweep abandoned ones ([be75cec2](https://github.com/xraph/forge/commit/be75cec2))
* **client-riverpod:** rebuild .state providers on setPrincipal and pin disposal mid-fetch ([c9597d98](https://github.com/xraph/forge/commit/c9597d98))
* **client-flutter:** reset ForgeMutationBuilder on a principal or client change and pin git refs ([febf03fb](https://github.com/xraph/forge/commit/febf03fb))
* **client-flutter:** mask a query's state from the previous principal until its clear notification ([89ceca78](https://github.com/xraph/forge/commit/89ceca78))
* **client-dart:** stop a superseded setPrincipal once a listener has switched principal again ([00938fe6](https://github.com/xraph/forge/commit/00938fe6))
* **client-riverpod:** pin git refs in the README and test failures in flight across a change ([7523b51a](https://github.com/xraph/forge/commit/7523b51a))
* **client-dart:** reinstate every watched record before clear notifies any of them ([a349f8cf](https://github.com/xraph/forge/commit/a349f8cf))
* **client-riverpod:** mark the value provider stale before setPrincipal clears the cache ([8c9d2200](https://github.com/xraph/forge/commit/8c9d2200))
* **client-riverpod:** start the value provider fresh on a principal change or client swap ([2e17fe2a](https://github.com/xraph/forge/commit/2e17fe2a))
* **client-flutter:** match the README to the generated shapes, harden restore and outbox ([b23bc163](https://github.com/xraph/forge/commit/b23bc163))
* **client-flutter:** recompute a dirty computed when it is read inside a batch ([549073d0](https://github.com/xraph/forge/commit/549073d0))
* **client-flutter:** fail a computed whose recompute throws during a client swap ([2d0b355e](https://github.com/xraph/forge/commit/2d0b355e))
* **client-flutter:** batch computed recomputes per scope and report recompute errors ([c7d09c41](https://github.com/xraph/forge/commit/c7d09c41))
* **client-flutter:** make the placement test discriminate and pin the held-rebuild paths ([76ca8289](https://github.com/xraph/forge/commit/76ca8289))
* **client-flutter:** drop events from a superseded query stream in QuerySubscription ([fb5febec](https://github.com/xraph/forge/commit/fb5febec))
* **client:** decode and type +json responses in the TypeScript client ([5c038c9e](https://github.com/xraph/forge/commit/5c038c9e))
* **client-flutter:** seed connectivity, flush frame commits when hidden ([dc64b2be](https://github.com/xraph/forge/commit/dc64b2be))
* **client:** keep int64 list params in their parameter form ([be4f9b74](https://github.com/xraph/forge/commit/be4f9b74))
* **client:** tell a missing has_more from false, keep a bad frame off the socket, pin connect() ([681bdbb5](https://github.com/xraph/forge/commit/681bdbb5))
* **client:** keep generator ports, stream order and method case in step across languages ([b5ec57ce](https://github.com/xraph/forge/commit/b5ec57ce))
* **client:** reserve dart helper names, cancel rest calls and check per-client int64 ([565e21fe](https://github.com/xraph/forge/commit/565e21fe))
* **client:** encode a dart int64 in the shape its schema declares ([77f5dd04](https://github.com/xraph/forge/commit/77f5dd04))
* **client:** send non-json binding bodies as their declared content type ([ee7084a8](https://github.com/xraph/forge/commit/ee7084a8))
* **client:** own every dart generated directory and render the streaming connect arguments ([72103c17](https://github.com/xraph/forge/commit/72103c17))
* **client:** keep a poison send from stalling the queue and retry a drop during setup ([9b24692d](https://github.com/xraph/forge/commit/9b24692d))
* **client:** end dart live sockets cleanly, cancel stale attempts and keep sends in order ([61b6d77a](https://github.com/xraph/forge/commit/61b6d77a))
* **client:** keep dart page walkers from shadowing call paths and honour has_more ([d7fce42b](https://github.com/xraph/forge/commit/d7fce42b))
* **client:** qualify members in generated equality so a field named other works ([a858e1ac](https://github.com/xraph/forge/commit/a858e1ac))
* **client:** apply one media-type rule, keep declared body types and bound the whole rest exchange ([cefd9b97](https://github.com/xraph/forge/commit/cefd9b97))
* **client-dart:** classify response bodies as json, text or bytes by one rule ([a351936a](https://github.com/xraph/forge/commit/a351936a))
* **client:** treat +json media types as JSON when choosing codecs ([3c8f7c47](https://github.com/xraph/forge/commit/3c8f7c47))
* **client-dart:** return bytes for binary responses and honour a text charset ([c9847e7b](https://github.com/xraph/forge/commit/c9847e7b))
* **client:** drop the redundant cast on enum branches of a union ([b5b05819](https://github.com/xraph/forge/commit/b5b05819))
* **client:** keep unknown enum values by generating enums as extension types ([5fee9c40](https://github.com/xraph/forge/commit/5fee9c40))
* **client:** keep sync-only entities through path filters ([c4cfdfaa](https://github.com/xraph/forge/commit/c4cfdfaa))
* **client-dart:** match native SSE event filtering to web and finish a failed socket close ([e70d248d](https://github.com/xraph/forge/commit/e70d248d))
* **client-dart:** close a storage batch when its builder returns and pin scan order ([d02e35ed](https://github.com/xraph/forge/commit/d02e35ed))
* **client-dart:** cover mid-hydrate clears in both modes and document denormalized owned data ([8e924f8f](https://github.com/xraph/forge/commit/8e924f8f))
* **client-dart:** drop stream frames while manager and cache principals disagree ([b33046b4](https://github.com/xraph/forge/commit/b33046b4))
* **client-dart:** fence old sync sources on principal change and expose cache idle ([85b9df4e](https://github.com/xraph/forge/commit/85b9df4e))
* **client-dart:** fence owned rows across principals, clears, collection and snapshots ([ca97779d](https://github.com/xraph/forge/commit/ca97779d))
* **client-dart:** keep unconfirmed recoveries and report principal wiring mismatches ([46307182](https://github.com/xraph/forge/commit/46307182))
* **client-dart:** stop the WebTransport read loop after close and prove EventSource cleanup ([ba41eae1](https://github.com/xraph/forge/commit/ba41eae1))
* **client-dart:** follow browser semantics for SSE ids and scope resume ids by principal ([11563385](https://github.com/xraph/forge/commit/11563385))
* **client-dart:** drop frames from a previous principal and port the repartition release case ([92fc1c11](https://github.com/xraph/forge/commit/92fc1c11))
* **client-dart:** compare sync statuses by value ([9e435430](https://github.com/xraph/forge/commit/9e435430))
* **client-dart:** guard request observers and close an owned http client ([e7bb0537](https://github.com/xraph/forge/commit/e7bb0537))
* **client-dart:** skip commits for writes that land after a clear and end polling on dispose ([e044cd69](https://github.com/xraph/forge/commit/e044cd69))
* **client-dart:** apply typed optimistic specs safely and keep the last good model while optimistic ([031c7af8](https://github.com/xraph/forge/commit/031c7af8))
* **client-dart:** keep a retrying query's state stable and release live bindings once ([7fafb7bd](https://github.com/xraph/forge/commit/7fafb7bd))
* **client-dart:** restore cancel aborts and pin timeout and error-body behaviour ([ed29136b](https://github.com/xraph/forge/commit/ed29136b))
* **client-dart:** keep the status of unparseable error bodies and bound each attempt ([508a3be9](https://github.com/xraph/forge/commit/508a3be9))
* **client-dart:** compare string and double children by value in the store ([f4ff0b0b](https://github.com/xraph/forge/commit/f4ff0b0b))
* **client-core:** route a release after repartition to the live socket ([28abe13d](https://github.com/xraph/forge/commit/28abe13d))


### Refactoring

* **client-riverpod:** share one noRetry, drop the value notifier export, fake the retry wait ([dc8a98f3](https://github.com/xraph/forge/commit/dc8a98f3))


### Maintenance

* **dart-publish:** refuse real prerelease publishes, keep the devtools build a week ([77c05171](https://github.com/xraph/forge/commit/77c05171))
* **dart-publish:** publish only from the matching tag, fresh token per pub call, devtools apart ([9edd69a5](https://github.com/xraph/forge/commit/9edd69a5))
* **dart-publish:** reject leading zeros and recognise every common changelog heading ([0e2d4085](https://github.com/xraph/forge/commit/0e2d4085))
* **dart-publish:** publish the dart packages to pub.dev on a version tag through oidc ([a9a17157](https://github.com/xraph/forge/commit/a9a17157))
* **dart-publish:** stamp one release version on every package and its changelog ([4a968236](https://github.com/xraph/forge/commit/4a968236))
* keep generated flutter runners out of language detection so codeql skips swift ([1572a7aa](https://github.com/xraph/forge/commit/1572a7aa))
* **dart-packages:** run on web-client pages and router changes, check docs components ([32a313ce](https://github.com/xraph/forge/commit/32a313ce))
* **docs:** report the missing excerpt line from the closest generated client ([46303995](https://github.com/xraph/forge/commit/46303995))
* **dart-packages:** let pub's validator pass on the runner and run on typescript generator changes ([1653f6e3](https://github.com/xraph/forge/commit/1653f6e3))
* **client-dart:** format the packages for the CI format check and keep README examples verbatim ([90dd53fc](https://github.com/xraph/forge/commit/90dd53fc))
* **dart-packages:** add the repository url pub's validator requires ([7a34809e](https://github.com/xraph/forge/commit/7a34809e))
* **dart-packages:** run the dart packages, generator gate and docs checks on the pinned flutter ([0a8135a5](https://github.com/xraph/forge/commit/0a8135a5))
* point the web client and generator readme at the dart client ([a3285e78](https://github.com/xraph/forge/commit/a3285e78))
* **docs:** add a grove-backed note to the catalog spec and let snippets import grove_crdt ([2eacf78a](https://github.com/xraph/forge/commit/2eacf78a))
* **client-dart:** give the README stubs the invalidates a generated client emits ([7f5160f1](https://github.com/xraph/forge/commit/7f5160f1))
* **client-dart:** pass key: in the optimistic README samples ([e6ddccab](https://github.com/xraph/forge/commit/e6ddccab))
* **docs:** compile the dart docs against a catalog client and check pasted excerpts ([d6a58b4b](https://github.com/xraph/forge/commit/d6a58b4b))
* **client-dart:** pin a list row and the single-record read to one model ([b699714c](https://github.com/xraph/forge/commit/b699714c))
* **release:** install the TypeScript toolchain before the release tests ([179b264b](https://github.com/xraph/forge/commit/179b264b))
* **docs:** make the dart docs extractor and link checker fail closed ([8d351cc4](https://github.com/xraph/forge/commit/8d351cc4))
* **docs:** compile the dart docs samples against the real packages ([0f163276](https://github.com/xraph/forge/commit/0f163276))
* **client-dart-devtools:** add the extension build script and README ([e16590da](https://github.com/xraph/forge/commit/e16590da))
* **client-offline:** pin devtools privacy, README recipes and the OfflineClient.open release fold ([a817f5a8](https://github.com/xraph/forge/commit/a817f5a8))
* **client-grove:** compare whole records to the server and harden conformance teardown ([e79b588e](https://github.com/xraph/forge/commit/e79b588e))
* **client-grove:** two devices converge through the grove go server ([44686394](https://github.com/xraph/forge/commit/44686394))
* **client:** round-trip x-forge-sync; record raw-route sync paths as {param} ([4493ebbf](https://github.com/xraph/forge/commit/4493ebbf))
* **client-offline:** call authPrincipal a pre-send check, not cover for swapping credentials first ([6e617614](https://github.com/xraph/forge/commit/6e617614))
* **client-offline:** count salt puts across equal stores, kill the writer on a held hot journal ([b735e742](https://github.com/xraph/forge/commit/b735e742))
* **client-offline:** document the idempotency seams and say web is not yet supported ([ee6cb53d](https://github.com/xraph/forge/commit/ee6cb53d))
* **client-flutter:** show forge_client_offline in the Offline section, compiled ([37d62be7](https://github.com/xraph/forge/commit/37d62be7))
* **client-offline:** exercise the real macOS Keychain and document the package ([c3e9e858](https://github.com/xraph/forge/commit/c3e9e858))
* **middleware:** give each idempotency auth-order case its own store ([3cf548dc](https://github.com/xraph/forge/commit/3cf548dc))
* **client-flutter:** pin bind ordering and the microtask rethrow, make forgeRefetch reject ([55913a50](https://github.com/xraph/forge/commit/55913a50))
* **client-riverpod:** pin a cross-key read during setPrincipal to one fetch and the kept record ([ecc63a57](https://github.com/xraph/forge/commit/ecc63a57))
* **client-riverpod:** pin reinstall on change and no provider retry ([d649e591](https://github.com/xraph/forge/commit/d649e591))
* **client-flutter:** pin the combined getters and reorder behaviour of ForgeQueriesBuilder ([d4b69ebd](https://github.com/xraph/forge/commit/d4b69ebd))
* **client-flutter:** pin principal, fail-closed, toggle-off and reconnect in live tests ([e160d94c](https://github.com/xraph/forge/commit/e160d94c))
* **client-flutter:** port the live query suite against the stream runtime ([3851bd10](https://github.com/xraph/forge/commit/3851bd10))
* **client-flutter:** pin rebuild counts for identity and select ([903599f6](https://github.com/xraph/forge/commit/903599f6))
* **client:** satisfy makezero and usestdlibvars in the new parity tests ([2c43a901](https://github.com/xraph/forge/commit/2c43a901))
* **client:** share one media-type vector table across go, forge_client and generated dart ([7df257d9](https://github.com/xraph/forge/commit/7df257d9))
* **client:** harden the dart table and codec parity checks ([725b34f0](https://github.com/xraph/forge/commit/725b34f0))
* **client:** pin dart and typescript table and codec parity ([712eb1f9](https://github.com/xraph/forge/commit/712eb1f9))
* **client:** pin same-member tags and named-enum passthrough in dart codecs ([e88278fc](https://github.com/xraph/forge/commit/e88278fc))
* **client-core:** hydrate the snapshot the Dart runtime writes ([1e4b9cdc](https://github.com/xraph/forge/commit/1e4b9cdc))
* **client-dart:** verify the cross-runtime fixtures ([df9821ea](https://github.com/xraph/forge/commit/df9821ea))
* **client-core:** export cross-runtime client fixtures ([8460bfce](https://github.com/xraph/forge/commit/8460bfce))
* **client-dart:** pin the core surface the stream layer consumes ([16dfcc84](https://github.com/xraph/forge/commit/16dfcc84))
* **client-dart:** correct the key parity and private parameter claims ([d6fb9c56](https://github.com/xraph/forge/commit/d6fb9c56))
* **client-dart:** make the cancel test fail on a dropped cancel ([c66a5e80](https://github.com/xraph/forge/commit/c66a5e80))
* **client-dart:** prove caller cancel and timeouts abort the request ([f87bec55](https://github.com/xraph/forge/commit/f87bec55))
* **changelog:** update CHANGELOG.md for v1.12.1 ([41994dae](https://github.com/xraph/forge/commit/41994dae))

## [1.12.1](https://github.com/xraph/forge/compare/v1.12.0...v1.12.1) (2026-10-07)


### Maintenance

* **changelog:** update CHANGELOG.md for v1.12.0 ([d95f626b](https://github.com/xraph/forge/commit/d95f626b))

## [1.12.0](https://github.com/xraph/forge/compare/v1.11.2...v1.12.0) (2026-10-02)


### Refactoring

* **dashboard:** refactor(dashboard)!: serve data only and remove templ ([b5506660](https://github.com/xraph/forge/commit/b5506660))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.11.2 ([7a28ecfa](https://github.com/xraph/forge/commit/7a28ecfa))

## [1.11.2](https://github.com/xraph/forge/compare/v1.11.1...v1.11.2) (2026-09-29)


### Features

* redesign startup banner (#110) ([7138b061](https://github.com/xraph/forge/commit/7138b061))
* **client:** add generated cache and stream metadata (#109) ([745441d1](https://github.com/xraph/forge/commit/745441d1))


### Bug Fixes

* **client:** read a duplex channel's directions from the operations that speak them (#108) ([ce59927e](https://github.com/xraph/forge/commit/ce59927e))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.11.1 ([974ab534](https://github.com/xraph/forge/commit/974ab534))

## [1.11.1](https://github.com/xraph/forge/compare/v1.11.0...v1.11.1) (2026-09-15)


### Features

* **client:** duplex stream channels with a send path (#107) ([d5c970e3](https://github.com/xraph/forge/commit/d5c970e3))
* **client-devtools:** feat(client-devtools)!: make /overlay the full panel, move the lean view to /mini (#104) ([1c23a5c6](https://github.com/xraph/forge/commit/1c23a5c6))
* **cli:** scaffold a Next.js dashboard with forge dashboard new --target=next (#103) ([9523267b](https://github.com/xraph/forge/commit/9523267b))
* **client-devtools:** close the gap to the panel design (#102) ([a4c59755](https://github.com/xraph/forge/commit/a4c59755))
* **client-devtools:** causal trace, network view and control rail (#101) ([a84dc2dc](https://github.com/xraph/forge/commit/a84dc2dc))


### Bug Fixes

* **client-devtools:** stop table columns collapsing, deprecate the lean view (#105) ([d96026cc](https://github.com/xraph/forge/commit/d96026cc))
* **deps:** move the last three modules onto forge v1.11.0 ([4ee53c37](https://github.com/xraph/forge/commit/4ee53c37))


### Refactoring

* **dashboard:** refactor(dashboard)!: replace the server-rendered UI with React plugins (#99) ([4f29ed01](https://github.com/xraph/forge/commit/4f29ed01))

## [1.11.0](https://github.com/xraph/forge/compare/v1.10.0...v1.11.0) (2026-09-06)


### Features

* **dashboard:** gate trace ingest on recent dashboard use ([82e3626](https://github.com/xraph/forge/commit/82e3626e898294959585663667e210b0e6114ce9))
* **dashboard:** let the trace store gate ingest on demand ([d75b6e5](https://github.com/xraph/forge/commit/d75b6e5c01a97530078a5cdb227bc8f6e3a35b4c))
* **logger:** adopt the rewritten logger with automatic format selection ([0c0b5de](https://github.com/xraph/forge/commit/0c0b5dee6180228e5d830447a9398bcfe7d1d2c0))


### Bug Fixes

* **ci:** reconcile release-please with the repository's real tags ([29a4655](https://github.com/xraph/forge/commit/29a4655a5b3f26d04ba4720a9c6b057098e05531))
* **dashboard:** bound caller-controlled span attribute values ([167819b](https://github.com/xraph/forge/commit/167819bd4630b4836e2798eab521325833b1f783))
* **dashboard:** bound the remaining span fields and wire the per-trace cap ([2d271ee](https://github.com/xraph/forge/commit/2d271ee57c0efc0cefe50a269e0263105817ca84))
* **dashboard:** cap the spans a single trace can retain ([2c78625](https://github.com/xraph/forge/commit/2c78625e2e5a3d9ef995ae74bfe4cd0550aaaa4b))
* **dashboard:** drain trace notifications on one goroutine, not one per span ([87ed904](https://github.com/xraph/forge/commit/87ed90492d91f2b44173c328f9267309250e75b3))
* **dashboard:** handle edge cases in truncateAttr and add comprehensive tests ([adef783](https://github.com/xraph/forge/commit/adef7831e0f4d867b82d4f0b3557697b4cb861cf))
* **dashboard:** keep gate open for SSE viewers, tighten dashboard path match ([cb87fb8](https://github.com/xraph/forge/commit/cb87fb893ff8d6b32c5aafa3b408ee7ca7235c90))
* **dashboard:** make goroutine-per-span regression test discriminate reliably ([306999f](https://github.com/xraph/forge/commit/306999f01c4e3dcfe8c3c42970b12856c135d3fb))
* **dashboard:** stop the trace collector retaining spans nobody is watching ([351fbf1](https://github.com/xraph/forge/commit/351fbf14b04e42c146cefedab07046175dbb6daf))


### Documentation

* **changelog:** update CHANGELOG.md for v1.10.0 ([8dd10aa](https://github.com/xraph/forge/commit/8dd10aa7cd661dfe6a4fdc7092ca0bba6278fa78))

## [1.10.0](https://github.com/xraph/forge/compare/v1.9.16...v1.10.0) (2026-09-02)


### Features

* **client-core:** carry the settle time across hydration ([4201b402](https://github.com/xraph/forge/commit/4201b402))
* **client-vue,client-angular:** read staleTime reactively ([0b03fc2d](https://github.com/xraph/forge/commit/0b03fc2d))
* **client-core:** carry a codec reference, not only an id ([384dfbaa](https://github.com/xraph/forge/commit/384dfbaa))
* **client:** classify a changed staleTime as compatible in diff ([5f78f6d8](https://github.com/xraph/forge/commit/5f78f6d8))
* **client:** emit staleTime into the generated manifest ([1c31d3dc](https://github.com/xraph/forge/commit/1c31d3dc))
* **client:** carry staleTime through x-forge-stale-time ([2e3ccb68](https://github.com/xraph/forge/commit/2e3ccb68))
* **client:** declare a per-endpoint staleTime on a route ([3e4d813b](https://github.com/xraph/forge/commit/3e4d813b))
* **core:** add a shared scheduler for periodic work ([c7bdd23d](https://github.com/xraph/forge/commit/c7bdd23d))
* **client:** accept a per-call staleTime in all three adapters ([2e0d08c6](https://github.com/xraph/forge/commit/2e0d08c6))
* **client-core:** add poll, an interval refetch on an injected clock ([fc35e716](https://github.com/xraph/forge/commit/fc35e716))
* **client-core:** revalidate on focus and on reconnect, opt in ([0b98dd45](https://github.com/xraph/forge/commit/0b98dd45))
* **client-core:** add revalidate, the seam ambient triggers drive ([18518df6](https://github.com/xraph/forge/commit/18518df6))
* **client-core:** refetch a time-expired query when it mounts ([53968779](https://github.com/xraph/forge/commit/53968779))
* **client-core:** resolve a staleTime per subscriber, strictest wins ([feb56ada](https://github.com/xraph/forge/commit/feb56ada))
* **client-core:** stamp a settle time from an injected clock ([428da9ed](https://github.com/xraph/forge/commit/428da9ed))
* **client-react-devtools:** mount the devtools from React ([f95d8d10](https://github.com/xraph/forge/commit/f95d8d10))
* **client-devtools:** add the streams and frames tabs ([0ec69690](https://github.com/xraph/forge/commit/0ec69690))
* **client-devtools:** add the query detail pane and the action bar ([f3d8c08f](https://github.com/xraph/forge/commit/f3d8c08f))
* **client-devtools:** add the panel shell beside the lean overlay ([cde5b0ac](https://github.com/xraph/forge/commit/cde5b0ac))
* **client-devtools:** add opt-in stream frame capture ([060a9bc8](https://github.com/xraph/forge/commit/060a9bc8))
* **client-devtools:** add the action layer, kept separate from the reads ([1afd051e](https://github.com/xraph/forge/commit/1afd051e))
* **client-devtools:** add the query detail and stream binder reads ([38727fd5](https://github.com/xraph/forge/commit/38727fd5))
* **client-core:** add binderSnapshot for stream inspection ([23f42507](https://github.com/xraph/forge/commit/23f42507))
* **client-core:** carry the frame batch on the frames observer event ([a31a03ee](https://github.com/xraph/forge/commit/a31a03ee))
* **client-core:** add drop(key), clear() narrowed to one query ([b42ce4df](https://github.com/xraph/forge/commit/b42ce4df))
* **client-core:** expose tracked records for the inspector ([3d3485de](https://github.com/xraph/forge/commit/3d3485de))
* **client:** emit one module per operation and per hook ([75367d04](https://github.com/xraph/forge/commit/75367d04))
* **client:** resolve the entity behind an undeclared collection envelope ([d20fdba4](https://github.com/xraph/forge/commit/d20fdba4))
* **client-vue,client-angular:** refresh a query the component does not hold ([947f246f](https://github.com/xraph/forge/commit/947f246f))
* **client-react:** refresh a query the component does not hold ([bb53b3a2](https://github.com/xraph/forge/commit/bb53b3a2))


### Bug Fixes

* **client:** make a dropped extension declaration say so ([404f2df6](https://github.com/xraph/forge/commit/404f2df6))
* **deps:** move every module to grpc 1.83.2 ([79ae3278](https://github.com/xraph/forge/commit/79ae3278))
* **client:** say something when a $ref names a component that isn't there ([9c48e0e4](https://github.com/xraph/forge/commit/9c48e0e4))
* **client:** two ways the generated entity table came out wrong ([db3861d8](https://github.com/xraph/forge/commit/db3861d8))
* **client:** return two InferEntity call sites to their author ([484983eb](https://github.com/xraph/forge/commit/484983eb))
* **client:** warn on a GET/HEAD x-forge-stale-time that isn't usable ([c91495d9](https://github.com/xraph/forge/commit/c91495d9))
* **client:** warn instead of silently dropping staleTime on a write ([9915b499](https://github.com/xraph/forge/commit/9915b499))
* **client-devtools:** give the panel's entity rows a detail pane of their own ([fd4f47f9](https://github.com/xraph/forge/commit/fd4f47f9))
* **client-devtools:** cap object width in the bounded copy walkers ([6ddccd9d](https://github.com/xraph/forge/commit/6ddccd9d))
* **client-react-devtools:** declare the client-devtools peer ([9edba921](https://github.com/xraph/forge/commit/9edba921))
* **client-react-devtools:** address review findings ([854d3fd7](https://github.com/xraph/forge/commit/854d3fd7))
* **client-devtools:** revert bucket-count ruling, restore rAF coalescing ([8448ccda](https://github.com/xraph/forge/commit/8448ccda))
* **client-devtools:** document refetch's rejection and pin the guard with a test ([ae484e98](https://github.com/xraph/forge/commit/ae484e98))
* **client-core:** separate drop(key) from discardInflight(record) to keep Record_ internal ([000cd2d9](https://github.com/xraph/forge/commit/000cd2d9))
* **client:** strip every service prefix, not just the client's own ([d9545099](https://github.com/xraph/forge/commit/d9545099))
* **client-core:** refuse to request a URL with an unsubstituted path parameter ([f3ce3c5d](https://github.com/xraph/forge/commit/f3ce3c5d))


### Maintenance

* go mod tidy ([670d8b66](https://github.com/xraph/forge/commit/670d8b66))
* **client:** emit one module per codec ([966484ba](https://github.com/xraph/forge/commit/966484ba))
* **client-core:** drop the em dashes from the README ([2a1afe00](https://github.com/xraph/forge/commit/2a1afe00))
* bump go-utils to v1.2.2, and benchmark a realistic request ([66b3e0aa](https://github.com/xraph/forge/commit/66b3e0aa))
* **client-core:** bring the size budget section back in step with the config ([3c859094](https://github.com/xraph/forge/commit/3c859094))
* **client-core:** raise the REST-only budget from 9417 B to 9700 B ([44409faa](https://github.com/xraph/forge/commit/44409faa))
* **client-core:** raise the query engine budget from 9.32 kB to 9.6 kB ([f7bc6f1d](https://github.com/xraph/forge/commit/f7bc6f1d))
* **client-packages:** bump the committed versions to 1.9.10 ([b2f80c51](https://github.com/xraph/forge/commit/b2f80c51))
* **client-packages:** publish client-react-devtools ([7c973401](https://github.com/xraph/forge/commit/7c973401))
* **app:** serve health probes from cache, and start extensions in levels ([dd204d37](https://github.com/xraph/forge/commit/dd204d37))
* **health:** stop discovery registering a check per container service ([0163c45a](https://github.com/xraph/forge/commit/0163c45a))
* **metrics:** stream the scrape instead of building it as maps ([2fd1b49d](https://github.com/xraph/forge/commit/2fd1b49d))
* **metrics:** keep the time-series store from rescanning itself ([8832b4df](https://github.com/xraph/forge/commit/8832b4df))
* **router:** install extension middleware as one chain ([c8c635a6](https://github.com/xraph/forge/commit/c8c635a6))
* **client-packages:** correct two budget notes that said the wrong thing ([f314c8da](https://github.com/xraph/forge/commit/f314c8da))
* **client-core:** cover poll's hidden-document branch ([037f5692](https://github.com/xraph/forge/commit/037f5692))
* **client-core:** isolate revalidate's three skip conditions ([704e9c23](https://github.com/xraph/forge/commit/704e9c23))
* **client-devtools:** raise the combined budget from 8.5 kB to 9 kB ([8f013ea1](https://github.com/xraph/forge/commit/8f013ea1))
* **client-packages:** run client-react-devtools in the adapter matrix ([4a601f0d](https://github.com/xraph/forge/commit/4a601f0d))
* **client-packages:** drop two unused type imports from tests ([f1e87e95](https://github.com/xraph/forge/commit/f1e87e95))
* **client-devtools:** describe the panel, the action layer and seven core changes ([8c225ae4](https://github.com/xraph/forge/commit/8c225ae4))
* **client-packages:** filter the streams budget, raise the inspection one ([530f74bb](https://github.com/xraph/forge/commit/530f74bb))
* **client-devtools:** add a bulk record read and use it for the header buckets ([61541c25](https://github.com/xraph/forge/commit/61541c25))
* **client-react-devtools:** make the zero-cost test able to fail ([fc7e8324](https://github.com/xraph/forge/commit/fc7e8324))
* **client-devtools:** prove the panel and the React entry cost production nothing ([8ad02b4b](https://github.com/xraph/forge/commit/8ad02b4b))
* **client-devtools:** cover the populated streams and frames tabs ([d3a0841f](https://github.com/xraph/forge/commit/d3a0841f))
* **client-devtools:** cover the stream binder snapshot ([0ba97cdd](https://github.com/xraph/forge/commit/0ba97cdd))
* bump go-utils to v1.2.1 for the binder allocation work ([3e495184](https://github.com/xraph/forge/commit/3e495184))
* **router:** hand reflect an interface-typed context argument ([69e1fc84](https://github.com/xraph/forge/commit/69e1fc84))
* **router:** call standard and context handlers directly, not through reflect ([1fb696ab](https://github.com/xraph/forge/commit/1fb696ab))
* **router:** stop publishing the legacy params map from the bunrouter adapter ([62f24198](https://github.com/xraph/forge/commit/62f24198))
* **changelog:** update CHANGELOG.md for v1.9.16 ([05aa9bb4](https://github.com/xraph/forge/commit/05aa9bb4))
* **changelog:** update CHANGELOG.md for v1.9.15 ([0653ed2b](https://github.com/xraph/forge/commit/0653ed2b))

## [1.9.16](https://github.com/xraph/forge/compare/v1.9.15...v1.9.16) (2026-09-01)


### Maintenance

* Minor updates and improvements ([*](https://github.com/xraph/forge/commit/*))

## [1.9.15](https://github.com/xraph/forge/compare/v1.9.14...v1.9.15) (2026-09-01)


### Features

* **router:** make forgemux the default adapter ([91d74ddd](https://github.com/xraph/forge/commit/91d74ddd))
* **router:** error on constraint-erasure collisions, warn on degradation ([349c545b](https://github.com/xraph/forge/commit/349c545b))
* expose NewForgeMuxAdapter ([f3b19312](https://github.com/xraph/forge/commit/f3b19312))
* **forgemux:** ExtendedAdapter with pooled params and 405 reporting ([6e28153a](https://github.com/xraph/forge/commit/6e28153a))
* **forgemux:** backtracking walk with leaf-bound parameter names ([8c97238b](https://github.com/xraph/forge/commit/8c97238b))
* **forgemux:** segment trie with shape-based conflict detection ([9f16978a](https://github.com/xraph/forge/commit/9f16978a))
* **router:** publish path params through the typed carrier ([145d54e9](https://github.com/xraph/forge/commit/145d54e9))
* **router:** register through HandleRoute when the adapter is wide ([c75023b1](https://github.com/xraph/forge/commit/c75023b1))
* **router:** detect and configure a wide adapter at construction ([d98e9f90](https://github.com/xraph/forge/commit/d98e9f90))
* **router:** classify routes with a typed RouteKind ([beeaa213](https://github.com/xraph/forge/commit/beeaa213))
* re-export the wide adapter types from the root package ([b9300028](https://github.com/xraph/forge/commit/b9300028))
* **shared:** add the optional ExtendedAdapter interface and RouteKind ([4f6569ef](https://github.com/xraph/forge/commit/4f6569ef))
* **openapi:** derive path parameters from the parsed pattern ([b6e01617](https://github.com/xraph/forge/commit/b6e01617))
* **router:** reject unroutable paths at registration ([6d690df5](https://github.com/xraph/forge/commit/6d690df5))
* **pathspec:** render patterns into colon, brace and OpenAPI dialects ([a12d88d4](https://github.com/xraph/forge/commit/a12d88d4))
* **pathspec:** wildcards, terminal-position and duplicate-name validation ([b7930517](https://github.com/xraph/forge/commit/b7930517))
* **pathspec:** parse brace parameters and the constraint vocabulary ([341dd7b5](https://github.com/xraph/forge/commit/341dd7b5))
* **pathspec:** closed constraint vocabulary with match predicates ([9814911f](https://github.com/xraph/forge/commit/9814911f))
* **pathspec:** parse static and colon-style path parameters ([4fbcf7bf](https://github.com/xraph/forge/commit/4fbcf7bf))
* added support for before hook to router ([85f2f7cd](https://github.com/xraph/forge/commit/85f2f7cd))


### Bug Fixes

* **router:** read route kind from the typed field, not a metadata string ([3a303541](https://github.com/xraph/forge/commit/3a303541))


### Refactoring

* **extras:** render chi and bunrouter paths through pathspec ([a21d2607](https://github.com/xraph/forge/commit/a21d2607))
* **router:** render bunrouter paths through pathspec ([0099cce7](https://github.com/xraph/forge/commit/0099cce7))


### Maintenance

* bump go-utils to v1.2.0 in modules that use local forge ([5be5b412](https://github.com/xraph/forge/commit/5be5b412))
* **router:** head-to-head adapter benchmarks ([c0f11530](https://github.com/xraph/forge/commit/c0f11530))
* **router:** differential fuzz forgemux against bunrouter ([67268d1d](https://github.com/xraph/forge/commit/67268d1d))
* **router:** run the full suite against either adapter ([14ade63c](https://github.com/xraph/forge/commit/14ade63c))
* **router:** shared conformance suite across adapters ([2e02d250](https://github.com/xraph/forge/commit/2e02d250))
* **forgemux:** pin the zero-allocation walk ([2e2bc7bf](https://github.com/xraph/forge/commit/2e2bc7bf))
* **pathspec:** fuzz the parse and render round trip ([0f0b9ec8](https://github.com/xraph/forge/commit/0f0b9ec8))
* fixed race issue with beforewrite ([baebf25d](https://github.com/xraph/forge/commit/baebf25d))
* **changelog:** update CHANGELOG.md for v1.9.14 ([1077bc27](https://github.com/xraph/forge/commit/1077bc27))

## [1.9.14](https://github.com/xraph/forge/compare/v1.9.13...v1.9.14) (2026-08-27)


### Maintenance

* **cmd/forge:** require a forge that has the symbols it calls ([813cae82](https://github.com/xraph/forge/commit/813cae82))
* require nested modules at versions that exist ([5c26a7e3](https://github.com/xraph/forge/commit/5c26a7e3))
* **changelog:** update CHANGELOG.md for v1.9.13 ([96b43252](https://github.com/xraph/forge/commit/96b43252))

## [1.9.13](https://github.com/xraph/forge/compare/v1.9.12...v1.9.13) (2026-08-25)


### Maintenance

* bumped go utils version ([caa62ef5](https://github.com/xraph/forge/commit/caa62ef5))
* bumped go utils ([7efe6fcb](https://github.com/xraph/forge/commit/7efe6fcb))
* **changelog:** update CHANGELOG.md for v1.9.12 ([26e4b56b](https://github.com/xraph/forge/commit/26e4b56b))

## [1.9.12](https://github.com/xraph/forge/compare/v1.9.11...v1.9.12) (2026-08-25)


### Bug Fixes

* **openapi:** let WithParameter reach the document ([3408d5cf](https://github.com/xraph/forge/commit/3408d5cf))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.9.11 ([e62f75fd](https://github.com/xraph/forge/commit/e62f75fd))

## [1.9.11](https://github.com/xraph/forge/compare/v1.9.10...v1.9.11) (2026-08-24)


### Bug Fixes

* **openapi:** log why generation failed instead of dropping the error ([1d033db2](https://github.com/xraph/forge/commit/1d033db2))
* **openapi:** key unnamed types by shape, not by the word "Object" ([7c27b165](https://github.com/xraph/forge/commit/7c27b165))


### Maintenance

* bumped go-utils vers ([3192afd0](https://github.com/xraph/forge/commit/3192afd0))
* **changelog:** update CHANGELOG.md for v1.9.10 ([7aa820ad](https://github.com/xraph/forge/commit/7aa820ad))

## [1.9.10](https://github.com/xraph/forge/compare/v1.9.8...v1.9.10) (2026-08-23)


### Bug Fixes

* **client-core:** answer the streaming keepalive and recover an abandoned socket ([a4db78ac](https://github.com/xraph/forge/commit/a4db78ac))
* **client:** emit the operation manifest for a client made of channels ([d9f23194](https://github.com/xraph/forge/commit/d9f23194))
* **client:** report what the filter dropped, and agree on what a $ref names ([54f7592e](https://github.com/xraph/forge/commit/54f7592e))
* **client:** give a stream's message envelope a routing row ([dbaba028](https://github.com/xraph/forge/commit/dbaba028))
* **router:** sort SSE message references in the AsyncAPI document ([2205a271](https://github.com/xraph/forge/commit/2205a271))
* **client:** sort every map walk that reaches generated bytes ([01c85efd](https://github.com/xraph/forge/commit/01c85efd))
* **client:** filter streams and tags along with the endpoints ([5efab7b2](https://github.com/xraph/forge/commit/5efab7b2))
* **client-packages:** make published tarballs installable and Node-loadable ([dabb9440](https://github.com/xraph/forge/commit/dabb9440))
* **client:** prune the entity table to the path-filtered slice ([604939d4](https://github.com/xraph/forge/commit/604939d4))


### Maintenance

* **client-packages:** publish the manifest, declare no side effects, link the source ([ff006b6c](https://github.com/xraph/forge/commit/ff006b6c))
* **changelog:** update CHANGELOG.md for v1.9.8 ([841470a6](https://github.com/xraph/forge/commit/841470a6))

## [1.9.8](https://github.com/xraph/forge/compare/v1.9.7...v1.9.8) (2026-08-20)


### ⚠ BREAKING CHANGES

* docs(cli): document the grove migration commands and the breaking changes
* docs(client): document the generated auth surface and its breaking change


### Features

* **models:** feat(models)!: port the nine base models to grove ([ccca2ba8](https://github.com/xraph/forge/commit/ccca2ba8))
* **cli:** add forge db adopt to carry bun migration state to grove ([c095f251](https://github.com/xraph/forge/commit/c095f251))
* **cli:** run lock, unlock and mark-applied through grove ([9aec2b17](https://github.com/xraph/forge/commit/9aec2b17))
* **cli:** run db migration commands through the grove runner ([af970fae](https://github.com/xraph/forge/commit/af970fae))
* **cli:** build the migration runner on grove instead of bun ([8a104686](https://github.com/xraph/forge/commit/8a104686))
* **cli:** emit grove migrations from create-go ([22872635](https://github.com/xraph/forge/commit/22872635))
* **cli:** register SQL migrations with grove via go:embed ([eef46028](https://github.com/xraph/forge/commit/eef46028))
* **cli:** scaffold the migrations package on grove's registry ([dd0db736](https://github.com/xraph/forge/commit/dd0db736))
* **cli:** split bun migration names into grove name and version ([37633728](https://github.com/xraph/forge/commit/37633728))
* **cli:** resolve grove drivers from a DSN scheme ([68539b47](https://github.com/xraph/forge/commit/68539b47))
* **client:** give the Go capability surface CanCall and MissingCapabilities ([5921c2a2](https://github.com/xraph/forge/commit/5921c2a2))
* **client:** add roles and permissions to the TypeScript capability surface ([50fdd0a7](https://github.com/xraph/forge/commit/50fdd0a7))
* **client:** give the Go client a capability surface ([ac88a097](https://github.com/xraph/forge/commit/ac88a097))
* **client:** collect declared roles and permissions for the generators ([f1dd8a89](https://github.com/xraph/forge/commit/f1dd8a89))
* **client:** resolve declared authorization into the IR ([524161e9](https://github.com/xraph/forge/commit/524161e9))
* **router:** carry declared roles and permissions as x-forge-authz ([fb869c74](https://github.com/xraph/forge/commit/fb869c74))
* **router:** declare role and permission requirements on routes ([d48ae310](https://github.com/xraph/forge/commit/d48ae310))
* **client-core:** close six of the runtime's known gaps ([45063890](https://github.com/xraph/forge/commit/45063890))
* **client:** let a transport send cross-origin cookies ([71d04c81](https://github.com/xraph/forge/commit/71d04c81))
* **client:** emit the security scheme table the manifest already declared ([c660dbab](https://github.com/xraph/forge/commit/c660dbab))
* **client:** one auth path for every transport, and opt-in session jars ([7ec7c585](https://github.com/xraph/forge/commit/7ec7c585))
* **client:** emit one auth field per scheme and apply each in its own location ([8e156b8f](https://github.com/xraph/forge/commit/8e156b8f))
* **client:** derive Go field names that survive camelCase scheme keys ([8e8c2922](https://github.com/xraph/forge/commit/8e8c2922))


### Bug Fixes

* **auth:** fix(auth)!: restore the module go.mod deleted in a7d5e338 ([7386f70a](https://github.com/xraph/forge/commit/7386f70a))
* **cli:** port forge generate to grove ([810dd4ab](https://github.com/xraph/forge/commit/810dd4ab))
* **cli:** make forge db adopt work on real bun tables and reachable after an upgrade ([450fd408](https://github.com/xraph/forge/commit/450fd408))
* **cli:** pin the generated runner's grove version and normalize DSN scheme case ([5e0e9235](https://github.com/xraph/forge/commit/5e0e9235))
* **cli:** let dry-run adopt survive a missing grove migration table ([c91d814b](https://github.com/xraph/forge/commit/c91d814b))
* **cli:** scope adopt's applied-check by group and stop losing partial reads ([cf49ce01](https://github.com/xraph/forge/commit/cf49ce01))
* **cli:** thread the resolved DSN into the grove runner ([2462cfd7](https://github.com/xraph/forge/commit/2462cfd7))
* **cli:** scope grove migration groups by app instead of table names ([e081ee41](https://github.com/xraph/forge/commit/e081ee41))
* **cli:** gofmt database_grove_test.go ([52d8454e](https://github.com/xraph/forge/commit/52d8454e))
* **client:** skip apiKey schemes whose location apply cannot encode ([88c4e37c](https://github.com/xraph/forge/commit/88c4e37c))
* **client:** normalise roles and permissions in EndpointAuthorization ([bcd4df74](https://github.com/xraph/forge/commit/bcd4df74))
* **router:** read subject scopes from "auth.subject.scopes" ([396f5340](https://github.com/xraph/forge/commit/396f5340))
* **client:** stop citing WithRequiredRole/WithRequiredPermission in generated comments ([127d1f65](https://github.com/xraph/forge/commit/127d1f65))
* **client:** populate Authorization on the fallback IR path ([8b9b8b5f](https://github.com/xraph/forge/commit/8b9b8b5f))
* **client:** warn instead of silently dropping colliding capability identifiers ([14e607fd](https://github.com/xraph/forge/commit/14e607fd))
* **client:** read the auth metadata key the router actually writes ([3f9ac55d](https://github.com/xraph/forge/commit/3f9ac55d))
* **client:** make the generated Go client compile in every configuration ([fb6fe635](https://github.com/xraph/forge/commit/fb6fe635))
* **client:** close the gaps the whole-branch review found in generated auth ([be0c40c8](https://github.com/xraph/forge/commit/be0c40c8))
* **client:** make the generated Go client compile ([225a63ca](https://github.com/xraph/forge/commit/225a63ca))
* **client:** revert auth field collision detection to exact-match ([38300ada](https://github.com/xraph/forge/commit/38300ada))
* **client:** handle multi-byte UTF-8 in goFieldName; add non-ASCII and all-digit regression tests ([0553f880](https://github.com/xraph/forge/commit/0553f880))
* **client:** keep cookie parameters in the introspector's own IR builder too ([2f6a7bf5](https://github.com/xraph/forge/commit/2f6a7bf5))
* **client:** keep cookie parameters, warn on unknown locations, sort introspected security schemes ([41c2dcc9](https://github.com/xraph/forge/commit/41c2dcc9))
* **client:** document the real apiKey parameter name, not the scheme key ([352d24c9](https://github.com/xraph/forge/commit/352d24c9))
* **client:** keep an apiKey scheme's wire name through the parser ([3b30f77c](https://github.com/xraph/forge/commit/3b30f77c))


### Refactoring

* **extensions:** refactor(extensions)!: remove the database, ai and gateway extensions ([7715de1e](https://github.com/xraph/forge/commit/7715de1e))
* **cli:** remove the last uptrace/bun dependency from database.go ([ce31c850](https://github.com/xraph/forge/commit/ce31c850))
* **cli:** drop the database extension connection code ([64a11572](https://github.com/xraph/forge/commit/64a11572))
* **extensions:** refactor(extensions)!: remove storage and cron, move hls onto trove ([c0a21853](https://github.com/xraph/forge/commit/c0a21853))
* **auth:** read roles from one place ([d3e9cf6a](https://github.com/xraph/forge/commit/d3e9cf6a))


### Maintenance

* **release:** drop removed extensions from every release surface ([84d0f8aa](https://github.com/xraph/forge/commit/84d0f8aa))
* gen go mods update ([38f6795b](https://github.com/xraph/forge/commit/38f6795b))
* **cli:** correct the go.work setup in cmd/forge/go.mod ([345a9c8e](https://github.com/xraph/forge/commit/345a9c8e))
* **cli:** exercise the generated grove runner end to end ([f6afa234](https://github.com/xraph/forge/commit/f6afa234))
* ignore browser automation scratch at the repo root ([cb4227ac](https://github.com/xraph/forge/commit/cb4227ac))
* **client:** cover the permissions-only arm of capabilitiesNeeded's gate ([afeb76da](https://github.com/xraph/forge/commit/afeb76da))
* **router:** cover WithGroup* role/permission options and sortedUniqueStrings ([c76ab8a2](https://github.com/xraph/forge/commit/c76ab8a2))
* **router:** stop implying WithAnyRole/WithAllPermissions enforce anything ([2ad4b787](https://github.com/xraph/forge/commit/2ad4b787))
* **client:** pin authorization parity between the two IR builders ([890d5d43](https://github.com/xraph/forge/commit/890d5d43))
* stop a degraded GitHub API from failing commit validation ([7b36deca](https://github.com/xraph/forge/commit/7b36deca))
* ran go fix ([43d20ad2](https://github.com/xraph/forge/commit/43d20ad2))
* **client-core:** raise two size budgets for the runtime gap-closing work ([cd335ed8](https://github.com/xraph/forge/commit/cd335ed8))
* ignore node_modules at any depth ([53c360d8](https://github.com/xraph/forge/commit/53c360d8))
* **client:** cover the security dedup and omission branches review flagged ([f17c217d](https://github.com/xraph/forge/commit/f17c217d))
* **changelog:** update CHANGELOG.md for v1.9.7 ([7a10d76d](https://github.com/xraph/forge/commit/7a10d76d))

## [1.9.7](https://github.com/xraph/forge/compare/v1.9.6...v1.9.7) (2026-08-14)


### Bug Fixes

* improved the client gen with service splitting output ([cd4a8ffb](https://github.com/xraph/forge/commit/cd4a8ffb))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.9.6 ([faaca269](https://github.com/xraph/forge/commit/faaca269))

## [1.9.6](https://github.com/xraph/forge/compare/v1.9.5...v1.9.6) (2026-08-14)


### Maintenance

* Revert "chore: relicense Forge under MIT" ([a0f6e766](https://github.com/xraph/forge/commit/a0f6e766))
* **changelog:** update CHANGELOG.md for v1.9.5 ([07fe2904](https://github.com/xraph/forge/commit/07fe2904))

## [1.9.5](https://github.com/xraph/forge/compare/v1.9.4...v1.9.5) (2026-08-09)


### Features

* **react:** hydrate during render, and emit real markup from a server render ([de92a9a9](https://github.com/xraph/forge/commit/de92a9a9))
* **client:** give a query handle a real server snapshot, and export the SSR surface ([2d63f3d6](https://github.com/xraph/forge/commit/2d63f3d6))
* **client:** add hydrate, reviving a payload into a warm cache ([3464fb3e](https://github.com/xraph/forge/commit/3464fb3e))
* **client:** add dehydrate, emitting only entities the exported queries reach ([f3e41d48](https://github.com/xraph/forge/commit/f3e41d48))
* **client:** add peek, settledQueries and restore to the query cache ([9db6836d](https://github.com/xraph/forge/commit/9db6836d))
* **client:** let a settle supply resolved tags instead of a response ([b5f2075b](https://github.com/xraph/forge/commit/b5f2075b))
* **client:** add the SSR wire encoding, with reference-shaped data escaped ([443a0552](https://github.com/xraph/forge/commit/443a0552))
* **client:** emit response and entity types on mutation bindings ([a3a71825](https://github.com/xraph/forge/commit/a3a71825))
* **client:** surface pending optimistic state through every adapter ([addca460](https://github.com/xraph/forge/commit/addca460))
* **client:** project pending placements onto a query's value ([ab38624d](https://github.com/xraph/forge/commit/ab38624d))
* **client:** show a mutation's declared change before the server answers ([d59189f5](https://github.com/xraph/forge/commit/d59189f5))
* **client:** derive a mutation's optimistic target from its tags ([af135637](https://github.com/xraph/forge/commit/af135637))
* **client:** add the overlay stack's entity plane ([3041e0c7](https://github.com/xraph/forge/commit/3041e0c7))
* **client:** open one overlay resolution point in the entity store ([9957bf06](https://github.com/xraph/forge/commit/9957bf06))
* **client:** emit declared scopes as typed capabilities and can() ([0637c181](https://github.com/xraph/forge/commit/0637c181))
* **client:** rank introspected specs with OpenAPI ([7332ab16](https://github.com/xraph/forge/commit/7332ab16))
* **cli:** watch every spec source ([3a840ea9](https://github.com/xraph/forge/commit/3a840ea9))
* **cli:** merge several spec sources into one package ([be85a544](https://github.com/xraph/forge/commit/be85a544))
* **cli:** accept several spec sources ([2b4e8437](https://github.com/xraph/forge/commit/2b4e8437))
* **client:** add ParseFileUnresolved for multi-source merging ([9c1366c0](https://github.com/xraph/forge/commit/9c1366c0))
* **client-core:** skip gap recovery when the server replayed it ([ae33e82c](https://github.com/xraph/forge/commit/ae33e82c))
* **client:** report merge collisions through spec.Warnings ([18706d92](https://github.com/xraph/forge/commit/18706d92))
* **router:** replay missed SSE events on reconnect ([87b97323](https://github.com/xraph/forge/commit/87b97323))
* **router:** WithEventLog route option ([06fbb603](https://github.com/xraph/forge/commit/06fbb603))
* **client:** add MergeSpecs and SourceKind ([3d5bbd71](https://github.com/xraph/forge/commit/3d5bbd71))
* **router:** bounded in-memory event log with honest gap reporting ([f704934d](https://github.com/xraph/forge/commit/f704934d))
* **client:** add MergeSpecs and SourceKind ([25b79ce4](https://github.com/xraph/forge/commit/25b79ce4))
* **router:** event log position codec ([f2e1dea2](https://github.com/xraph/forge/commit/f2e1dea2))


### Bug Fixes

* **client:** thread the entity type through all three adapters ([c19688c5](https://github.com/xraph/forge/commit/c19688c5))
* **client:** do not import a mutation type that types.ts never exports ([57f94934](https://github.com/xraph/forge/commit/57f94934))
* **client:** keep a frame's value when an optimistic overlay is promoted ([794ba2ef](https://github.com/xraph/forge/commit/794ba2ef))
* **client:** stop canonicalising mutation binding type names ([f93b98b0](https://github.com/xraph/forge/commit/f93b98b0))
* **client:** keep client-react buildable and close the size gate ([6cc3fe8f](https://github.com/xraph/forge/commit/6cc3fe8f))
* **client:** keep placement's shape check and entry.value entity-plane only ([acf431e0](https://github.com/xraph/forge/commit/acf431e0))
* **client:** close the optimistic-overlay leak into base, and two related hazards ([b80d2ff8](https://github.com/xraph/forge/commit/b80d2ff8))
* **client:** make touch bump version only on real invalidation ([a281f91f](https://github.com/xraph/forge/commit/a281f91f))
* **client:** keep a schema named Capability from breaking the package ([2f4be706](https://github.com/xraph/forge/commit/2f4be706))
* **client-core:** decode the streaming extension's envelope ([954ed4b2](https://github.com/xraph/forge/commit/954ed4b2))
* **cli:** refresh every source's tracker after a watch regeneration ([7dd06e59](https://github.com/xraph/forge/commit/7dd06e59))
* **cli:** say which source `client list` used when given several ([eb8ba847](https://github.com/xraph/forge/commit/eb8ba847))
* **client:** carry spec warnings through the Go generator ([4d1e71f6](https://github.com/xraph/forge/commit/4d1e71f6))
* **client:** drop the duplicate declarations the merge only warned about ([3099edae](https://github.com/xraph/forge/commit/3099edae))
* **router:** warn once when another layer's event IDs are refused ([f4baf78c](https://github.com/xraph/forge/commit/f4baf78c))
* **router:** make event log sequence numbers global to the log ([4255314e](https://github.com/xraph/forge/commit/4255314e))
* **cli:** stop the shared watch debouncer from dropping a source's change ([54fe56ca](https://github.com/xraph/forge/commit/54fe56ca))
* **cli:** restore loud config-source validation and cover the merge path ([67a9e07a](https://github.com/xraph/forge/commit/67a9e07a))
* **sse-replay:** close the seams between log, replay wiring, and client ([5df0814f](https://github.com/xraph/forge/commit/5df0814f))
* **client:** correct ParseFileUnresolved rationale and test after review ([8fb48181](https://github.com/xraph/forge/commit/8fb48181))
* **client-core:** key deferred gap recovery by endpoint, validate resumed payload ([56feb1b0](https://github.com/xraph/forge/commit/56feb1b0))
* **client:** widen sameSchemaShape to catch enum, ref, and polymorphism drift ([9108b64b](https://github.com/xraph/forge/commit/9108b64b))
* **streaming:** survive an SSE route that owns its own event IDs ([a1d8889e](https://github.com/xraph/forge/commit/a1d8889e))
* **router:** reject caller IDs and serialize append-send on resumable streams ([42dc940e](https://github.com/xraph/forge/commit/42dc940e))
* **client-core:** read event before type in the default frame decoder ([4d7e91ef](https://github.com/xraph/forge/commit/4d7e91ef))
* **streaming:** decode the extension's envelope on the client ([cb773c34](https://github.com/xraph/forge/commit/cb773c34))
* **router:** binary frames, write deadlines, and SSE event IDs ([095a3887](https://github.com/xraph/forge/commit/095a3887))


### Refactoring

* **client:** drop the Forge prefix from the adapter APIs ([72dc7be4](https://github.com/xraph/forge/commit/72dc7be4))
* **react:** name the boundary HydrationBoundary, not ForgeHydrationBoundary ([6501d7c5](https://github.com/xraph/forge/commit/6501d7c5))


### Maintenance

* relicense Forge under MIT ([bb9df170](https://github.com/xraph/forge/commit/bb9df170))
* allow CONTRIBUTING.md past the blanket markdown ignore ([b9eb1540](https://github.com/xraph/forge/commit/b9eb1540))
* delete LICENSING.md, add CONTRIBUTING.md, drop the roadmap ([6f783cce](https://github.com/xraph/forge/commit/6f783cce))
* rewrite the README against what the repo actually contains ([c2bcf19c](https://github.com/xraph/forge/commit/c2bcf19c))
* **client:** document SSR dehydrate/hydrate and retire the not-yet-shipped section ([2f3601e4](https://github.com/xraph/forge/commit/2f3601e4))
* **client:** assert the SSR round trip, with reference-shaped keys generated ([f1a8801a](https://github.com/xraph/forge/commit/f1a8801a))
* **client:** document isOptimistic and the OPTIMISTIC symbol ([812430e2](https://github.com/xraph/forge/commit/812430e2))
* **client:** correct two claims that shipped wrong in the last commit ([6d2be467](https://github.com/xraph/forge/commit/6d2be467))
* **client:** document optimistic overlays as shipped ([10b6e169](https://github.com/xraph/forge/commit/10b6e169))
* **client:** cover promote's raw-base evaluation of computed sources ([ecc888c0](https://github.com/xraph/forge/commit/ecc888c0))
* stop tracking superpowers workflow artifacts ([a7e37502](https://github.com/xraph/forge/commit/a7e37502))
* **web-client:** say which field names a stream frame ([8b9e11ee](https://github.com/xraph/forge/commit/8b9e11ee))
* **client:** document repeatable sources, append semantics and watch ([da493008](https://github.com/xraph/forge/commit/da493008))
* **client:** name the merge-resolve test after what it asserts ([efab6068](https://github.com/xraph/forge/commit/efab6068))
* **client:** make the un-decoded parse guard fixture-independent ([eb8f713b](https://github.com/xraph/forge/commit/eb8f713b))
* **web-client:** the default decoder now reads event first ([edd2d665](https://github.com/xraph/forge/commit/edd2d665))
* **web-client:** say which field names a stream frame ([5463788c](https://github.com/xraph/forge/commit/5463788c))
* **deps:** bring the three drifted submodules up to current versions ([aca683fa](https://github.com/xraph/forge/commit/aca683fa))
* **changelog:** update CHANGELOG.md for v1.9.4 ([75ce08b7](https://github.com/xraph/forge/commit/75ce08b7))
* **web-client:** drop the unpublished-packages caveats ([e30a4cf0](https://github.com/xraph/forge/commit/e30a4cf0))

## Unreleased

### Features

* **cmd/forge:** merge several `--from-spec`/`--from-url` sources (and a `.forge-client.yml` `source.sources` list) into one generated client package, so a REST document and a stream document produce a package whose `ops.ts` `streams` table is actually populated instead of staying empty under `--hooks`. `--from-spec`/`--from-url` flag values now **append** to a configured `source.path`/`source.url`/`source.sources` instead of replacing it — a `.forge-client.yml` naming one source plus a flag naming another now generates from both, where previously the flag would have silently dropped the configured source. A source that fails to parse, or a merged specification with neither endpoints nor streams, aborts the run rather than degrading to a partial package; `forge client check` follows generate's merge exactly, so it can never under-verify a multi-source configuration. `forge client watch` now watches **every** configured source rather than only the first — a change to any one of them regenerates from all of them, and a burst of simultaneous changes costs one regeneration rather than one per source.

### Bug Fixes

* **cmd/forge:** drop, rather than merely warn about, a route or stream endpoint declared by more than one source. The warning said the first declaration won, but both survived into the generated package — duplicated operations and hooks in TypeScript, and two identically named methods in Go, which does not compile. Collision warnings now also reach the Go generator's output (previously only TypeScript printed them, so the default language was silent), and name the document the kept definition actually came from. `forge client list`, which inspects a single document, now says which source it used when given more than one instead of silently describing the first.

## [1.9.4](https://github.com/xraph/forge/compare/v1.9.2...v1.9.4) (2026-08-07)


### Bug Fixes

* **release:** skip the docker pipe so the CLI release can ship ([47820280](https://github.com/xraph/forge/commit/47820280))

## [1.9.1](https://github.com/xraph/forge/compare/v1.9.0...v1.9.1) (2026-07-31)


### Bug Fixes

* **metrics:** name the expfmt validation scheme after prometheus bump ([ccb6ac88](https://github.com/xraph/forge/commit/ccb6ac88))


### Maintenance

* bumped forge deps versions ([c31078f6](https://github.com/xraph/forge/commit/c31078f6))
* **changelog:** update CHANGELOG.md for v1.9.0 ([5084c97f](https://github.com/xraph/forge/commit/5084c97f))

## [1.9.0](https://github.com/xraph/forge/compare/v1.8.3...v1.9.0) (2026-07-30)


### Features

* **app:** add body-size, WebSocket-origin and pprof-guard config ([800a2dde](https://github.com/xraph/forge/commit/800a2dde))


### Bug Fixes

* **router:** validate upgrade origins and harden streaming paths ([dfa114ec](https://github.com/xraph/forge/commit/dfa114ec))
* **router:** prevent cross-request context and interceptor corruption ([ee076e16](https://github.com/xraph/forge/commit/ee076e16))
* **errors:** stop echoing internal error detail to clients ([f3948086](https://github.com/xraph/forge/commit/f3948086))
* **middleware:** close CORS, rate-limit and recovery security gaps ([e5eeac95](https://github.com/xraph/forge/commit/e5eeac95))
* **router:** map middleware errors like handler errors ([0ba5d843](https://github.com/xraph/forge/commit/0ba5d843))


### Maintenance

* updated go mods ([0c6ac3c4](https://github.com/xraph/forge/commit/0c6ac3c4))
* **deps:** bump go-utils to v1.1.2 for pooled-context ownership ([1d220562](https://github.com/xraph/forge/commit/1d220562))
* **changelog:** update CHANGELOG.md for v1.8.3 ([1c087b0b](https://github.com/xraph/forge/commit/1c087b0b))

## [1.8.3](https://github.com/xraph/forge/compare/v1.8.2...v1.8.3) (2026-07-29)


### Bug Fixes

* **cmd/forge:** drop replace directives so go install works ([71e51b11](https://github.com/xraph/forge/commit/71e51b11))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.8.2 ([b9002d0f](https://github.com/xraph/forge/commit/b9002d0f))

## [1.8.2](https://github.com/xraph/forge/compare/v1.8.1...v1.8.2) (2026-07-29)


### ⚠ BREAKING CHANGES

* docs(client): document FieldNaming/FieldOverrides and the breaking rename


### Features

* **cmd/forge:** add --field-naming and --field-overrides to client generate ([31026fdf](https://github.com/xraph/forge/commit/31026fdf))
* **client/typescript:** skip codec emission under preserve naming ([70984530](https://github.com/xraph/forge/commit/70984530))
* **client/typescript:** encode and decode payloads at the HTTP boundary ([30bacdd4](https://github.com/xraph/forge/commit/30bacdd4))
* **client/typescript:** feat(client/typescript)!: derive client-side property names from FieldNaming ([819b86b2](https://github.com/xraph/forge/commit/819b86b2))
* **client/typescript:** resolve undiscriminated unions structurally ([30db1c37](https://github.com/xraph/forge/commit/30db1c37))
* **client/typescript:** fail generation on field-name collisions ([c0ecef10](https://github.com/xraph/forge/commit/c0ecef10))
* **client:** add FieldNaming and FieldOverrides configuration ([1afb487d](https://github.com/xraph/forge/commit/1afb487d))
* **client/typescript:** generate the per-schema codec table ([86b262ca](https://github.com/xraph/forge/commit/86b262ca))
* **client/typescript:** support multipart, binary and text request bodies ([4d9b41df](https://github.com/xraph/forge/commit/4d9b41df))
* **client/typescript:** type all 2xx responses including non-JSON bodies ([8c94d228](https://github.com/xraph/forge/commit/8c94d228))
* **client/typescript:** emit polymorphic schemas as unions ([463b9464](https://github.com/xraph/forge/commit/463b9464))
* **client/typescript:** emit additionalProperties as index types ([cfdf6c20](https://github.com/xraph/forge/commit/cfdf6c20))
* **client/typescript:** support numeric and boolean enums with escaped literals ([172c41a5](https://github.com/xraph/forge/commit/172c41a5))
* **client/typescript:** map binary and 64-bit integer formats to precise types ([48bb49ec](https://github.com/xraph/forge/commit/48bb49ec))
* **client/typescript:** emit property descriptions and deprecations as JSDoc ([a84b237a](https://github.com/xraph/forge/commit/a84b237a))


### Bug Fixes

* **ci:** install esbuild and skip runtime tests when it is unavailable ([8a1d5cfe](https://github.com/xraph/forge/commit/8a1d5cfe))
* **client/typescript:** emit WebTransport stream classes unconditionally ([033537f9](https://github.com/xraph/forge/commit/033537f9))
* **client/typescript:** register array-of-$ref codecs for streaming endpoints ([91ba992e](https://github.com/xraph/forge/commit/91ba992e))
* **client/typescript:** decode and encode WebTransport payloads ([8f501253](https://github.com/xraph/forge/commit/8f501253))
* **client/typescript:** decode and encode streaming payloads ([5c3b4b2f](https://github.com/xraph/forge/commit/5c3b4b2f))
* **client/typescript:** catch FieldOverrides collisions under preserve naming ([47790027](https://github.com/xraph/forge/commit/47790027))
* **client/typescript:** try every candidate discriminator tag name on encode ([29edb979](https://github.com/xraph/forge/commit/29edb979))
* **client/typescript:** rename union tags/required by TS name when encoding ([974ae4d4](https://github.com/xraph/forge/commit/974ae4d4))
* **client/typescript:** propagate allOf namespace through inline members and fix two data-loss gaps ([8c869a5e](https://github.com/xraph/forge/commit/8c869a5e))
* **client/typescript:** key allOf $ref-member renames under the ref target, not the composition ([e9ea554f](https://github.com/xraph/forge/commit/e9ea554f))
* **client/typescript:** stop printing phantom FieldOverrides keys for nested allOf collisions ([db2d1edc](https://github.com/xraph/forge/commit/db2d1edc))
* **client/typescript:** detect field collisions across the flattened allOf namespace ([d01dd116](https://github.com/xraph/forge/commit/d01dd116))
* **client:** print generation warnings after the CLI spinner stops ([7df1d3b5](https://github.com/xraph/forge/commit/7df1d3b5))
* **client/typescript:** close two codec-table safety gaps found in review ([2c718c5d](https://github.com/xraph/forge/commit/2c718c5d))
* **client/typescript:** recognize allOf as compositional in the codec table ([dd2ec34a](https://github.com/xraph/forge/commit/dd2ec34a))
* **client/typescript:** detect field-name collisions inside nested composites ([1d91bd2c](https://github.com/xraph/forge/commit/1d91bd2c))
* **client/typescript:** split runs of capitals when converting case ([da836c39](https://github.com/xraph/forge/commit/da836c39))
* **client/typescript:** complete the request-body type enumeration ([aa24043a](https://github.com/xraph/forge/commit/aa24043a))
* **client/typescript:** keep fetch timeout/abort live through the body read ([3dd4863a](https://github.com/xraph/forge/commit/3dd4863a))
* **client/typescript:** gate empty-body-to-undefined conversion on the spec, not the bytes ([f2f961eb](https://github.com/xraph/forge/commit/f2f961eb))
* **client/typescript:** resolve empty response bodies to undefined, not {}/Blob ([a72cf07f](https://github.com/xraph/forge/commit/a72cf07f))
* **shared:** tag OAuthFlows fields and close yaml-tag-parity guard blind spot ([f53569b1](https://github.com/xraph/forge/commit/f53569b1))
* **shared:** replace hardcoded struct list with AST walk in yaml tag guard ([c9db9e92](https://github.com/xraph/forge/commit/c9db9e92))
* **shared:** add yaml tags so OpenAPI/AsyncAPI YAML specs parse correctly ([fd795fc8](https://github.com/xraph/forge/commit/fd795fc8))
* **client:** normalise additionalProperties raw decoder output at the parser ([5788bd50](https://github.com/xraph/forge/commit/5788bd50))
* **client/typescript:** fail generation on schema names reserved by streaming types ([1f576617](https://github.com/xraph/forge/commit/1f576617))
* **client/typescript:** gate AuthConfig in websocket.go and sse.go generators ([865c6cf9](https://github.com/xraph/forge/commit/865c6cf9))
* **client/typescript:** gate auth in the generated example test ([97d12567](https://github.com/xraph/forge/commit/97d12567))
* **client/typescript:** gate AuthConfig in the streaming generators ([20ccca8d](https://github.com/xraph/forge/commit/20ccca8d))
* **client/typescript:** dispose fallback abort listeners to stop them leaking on reused signals ([8587005c](https://github.com/xraph/forge/commit/8587005c))
* **client/typescript:** forward abort signals manually when AbortSignal.any is missing ([dc615cb6](https://github.com/xraph/forge/commit/dc615cb6))
* **client/typescript:** keep timeouts with caller signals, throw real errors ([6b5fbbea](https://github.com/xraph/forge/commit/6b5fbbea))
* **client/typescript:** slice first rune, not first byte, in case conversion ([69aa504a](https://github.com/xraph/forge/commit/69aa504a))
* **client/typescript:** preserve interior caps in case conversion ([032caac8](https://github.com/xraph/forge/commit/032caac8))
* **client/typescript:** stop leaf insertion from discarding a namespace ([bfbb5eb8](https://github.com/xraph/forge/commit/bfbb5eb8))
* **client/typescript:** url-encode path parameters ([84545c05](https://github.com/xraph/forge/commit/84545c05))
* **client/typescript:** sort map iteration for deterministic output ([4cf62b0a](https://github.com/xraph/forge/commit/4cf62b0a))
* **client/typescript:** declare require in the Node fallback path ([b93b8f26](https://github.com/xraph/forge/commit/b93b8f26))
* **client/typescript:** escape quotes and backslashes in property keys ([7812acb3](https://github.com/xraph/forge/commit/7812acb3))
* **client/typescript:** quote non-identifier property keys in types.ts ([c8e873c2](https://github.com/xraph/forge/commit/c8e873c2))
* **client/typescript:** extend the configured client class in rest.ts ([99d2d119](https://github.com/xraph/forge/commit/99d2d119))
* **client/typescript:** emit AuthConfig whenever it is referenced ([c89efa11](https://github.com/xraph/forge/commit/c89efa11))
* fixed tests bug ([ada23f6a](https://github.com/xraph/forge/commit/ada23f6a))


### Refactoring

* **router:** remove unreachable ValidateQueryParams ([232cbbf4](https://github.com/xraph/forge/commit/232cbbf4))


### Maintenance

* **client/typescript:** pin codec-id escaping against hostile schema names ([0ee3373e](https://github.com/xraph/forge/commit/0ee3373e))
* **client/typescript:** pin warning-order determinism; fix stale comments ([b6a3da60](https://github.com/xraph/forge/commit/b6a3da60))
* **client/typescript:** add a WebTransport gate fixture ([ab530a38](https://github.com/xraph/forge/commit/ab530a38))
* **client/typescript:** add a NamingPreserve x WS/SSE gate fixture ([0cc62ab3](https://github.com/xraph/forge/commit/0cc62ab3))
* **client/typescript:** use case-shape-sensitive record keys in the e2e proof ([cac5b145](https://github.com/xraph/forge/commit/cac5b145))
* **client/typescript:** prove the naming codec end to end ([f47dfee4](https://github.com/xraph/forge/commit/f47dfee4))
* **client/typescript:** require generated clients to type-check in CI ([3357b4fa](https://github.com/xraph/forge/commit/3357b4fa))
* **client/typescript:** cover websocket and sse generation in the gate ([b84ed6b2](https://github.com/xraph/forge/commit/b84ed6b2))
* **client/typescript:** remove unreachable generateEndpointMethod ([e314ed9b](https://github.com/xraph/forge/commit/e314ed9b))
* **client/typescript:** add generator fixture corpus ([b8fe3f65](https://github.com/xraph/forge/commit/b8fe3f65))
* **client/typescript:** add tsc type-check harness ([351dda71](https://github.com/xraph/forge/commit/351dda71))
* **changelog:** update CHANGELOG.md for v1.8.1 ([b6150470](https://github.com/xraph/forge/commit/b6150470))

## [1.8.1](https://github.com/xraph/forge/compare/v1.8.0...v1.8.1) (2026-07-24)


### Bug Fixes

* **client/typescript:** emit valid TypeScript from the client generator ([cc3364ed](https://github.com/xraph/forge/commit/cc3364ed))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.8.0 ([887f65b5](https://github.com/xraph/forge/commit/887f65b5))

## [1.8.0](https://github.com/xraph/forge/compare/v1.7.2...v1.8.0) (2026-06-17)


### Features

* **metrics:** serve /_/metrics via promhttp with content negotiation ([9483b3c8](https://github.com/xraph/forge/commit/9483b3c8))
* **metrics:** route prometheus export through the bridge; drop forge runtime collector ([51191931](https://github.com/xraph/forge/commit/51191931))
* **metrics:** per-family label union and dedup in prometheus bridge ([364d3cfe](https://github.com/xraph/forge/commit/364d3cfe))
* **metrics:** map forge timers to prometheus summaries ([a12cc0b2](https://github.com/xraph/forge/commit/a12cc0b2))
* **metrics:** map forge histograms to cumulative prometheus buckets ([43319be3](https://github.com/xraph/forge/commit/43319be3))
* **metrics:** client_golang prometheus bridge with counter/gauge mapping ([a467b113](https://github.com/xraph/forge/commit/a467b113))


### Bug Fixes

* **metrics:** _total counter detection, runtime-metrics flag wiring, dashboard metric names ([b1405740](https://github.com/xraph/forge/commit/b1405740))
* **metrics:** nil-guard PrometheusHandler for consistency with Export ([55eda8e7](https://github.com/xraph/forge/commit/55eda8e7))
* **metrics:** last-wins dedup in prometheus bridge collect ([175de970](https://github.com/xraph/forge/commit/175de970))
* **metrics:** skip histogram emission when count is missing ([a1210618](https://github.com/xraph/forge/commit/a1210618))


### Refactoring

* **observability:** retire duplicate prometheus exporter stack ([1146cbb6](https://github.com/xraph/forge/commit/1146cbb6))
* **metrics:** remove dead exporter push loop and legacy prometheus serializer ([d321a1e8](https://github.com/xraph/forge/commit/d321a1e8))


### Maintenance

* fixed mod version ([4b766d7c](https://github.com/xraph/forge/commit/4b766d7c))
* **metrics:** remove dead runtime collector ([6c4a3d91](https://github.com/xraph/forge/commit/6c4a3d91))
* **observability:** add prometheus scrape config, servicemonitor, grafana dashboard ([8f254c53](https://github.com/xraph/forge/commit/8f254c53))
* **changelog:** update CHANGELOG.md for v1.7.2 ([1475ed45](https://github.com/xraph/forge/commit/1475ed45))

## [1.7.2](https://github.com/xraph/forge/compare/v1.7.1...v1.7.2) (2026-06-17)


### Features

* **app:** CentralMigrator interface + CLI central-mode migrate routing ([1d6db7b](https://github.com/xraph/forge/commit/1d6db7b))
* **app:** opt-in CentralMigrations split-phase startup (Register-all -> migrate -> Start-all) ([a87eeed](https://github.com/xraph/forge/commit/a87eeed))


### Bug Fixes

* **cli:** keep default status output unchanged; test central migrate routing ([32bd21b](https://github.com/xraph/forge/commit/32bd21b))


### Refactoring

* refactored migrations to avoid process locks ([8044099](https://github.com/xraph/forge/commit/8044099))


### Maintenance

* **app:** gofmt central migrations files ([d11e40c](https://github.com/xraph/forge/commit/d11e40c))
* **changelog:** update CHANGELOG.md for v1.7.1 ([f8007e2](https://github.com/xraph/forge/commit/f8007e2))

## [1.7.1](https://github.com/xraph/forge/compare/v1.7.0...v1.7.1) (2026-06-16)


### Maintenance

* **changelog:** update CHANGELOG.md for v1.7.0 ([45a5635](https://github.com/xraph/forge/commit/45a5635))

## [1.7.0](https://github.com/xraph/forge/compare/v1.6.9...v1.7.0) (2026-06-13)


### Maintenance

* fixed mods ([4cf17e9](https://github.com/xraph/forge/commit/4cf17e9))
* bumped confy ([9c23773](https://github.com/xraph/forge/commit/9c23773))
* **changelog:** update CHANGELOG.md for v1.6.9 ([0785c9a](https://github.com/xraph/forge/commit/0785c9a))

## [1.6.9](https://github.com/xraph/forge/compare/v1.6.8...v1.6.9) (2026-06-11)


### Maintenance

* **changelog:** update CHANGELOG.md for v1.6.8 ([83d2286](https://github.com/xraph/forge/commit/83d2286))

## [1.6.8](https://github.com/xraph/forge/compare/v1.6.6...v1.6.8) (2026-06-04)


### Maintenance

* updated mods ([ea91617](https://github.com/xraph/forge/commit/ea91617))
* **changelog:** update CHANGELOG.md for v1.6.6 ([2a042b5](https://github.com/xraph/forge/commit/2a042b5))

## [1.6.6](https://github.com/xraph/forge/compare/v1.6.5...v1.6.6) (2026-06-01)


### Features

* add HTTP response wrapper methods for WebSocket hijacking, flushing, and HTTP/2 push support ([10c789d](https://github.com/xraph/forge/commit/10c789d))


### Bug Fixes

* improve PR title and commit validation logic in workflow ([c5a6b49](https://github.com/xraph/forge/commit/c5a6b49))


### Refactoring

* streamline Go module caching in CI workflow ([7783bec](https://github.com/xraph/forge/commit/7783bec))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.6.5 ([3362108](https://github.com/xraph/forge/commit/3362108))
* **deps:** update Kubernetes dependencies to v0.35.5 across multiple extensions ([5099528](https://github.com/xraph/forge/commit/5099528))

## [1.6.5](https://github.com/xraph/forge/compare/v1.6.4...v1.6.5) (2026-06-01)


### Maintenance

* update console message to match CLI command syntax for app generation in multiple plugins ([adb5fea](https://github.com/xraph/forge/commit/adb5fea))
* **changelog:** update CHANGELOG.md for v1.6.4 ([253de3c](https://github.com/xraph/forge/commit/253de3c))

## [1.6.4](https://github.com/xraph/forge/compare/v1.6.2...v1.6.4) (2026-05-14)


### Features

* add OpenTelemetry dependencies for tracing and metrics ([2b49ce7](https://github.com/xraph/forge/commit/2b49ce7))
* **streaming:** implement contract-based dashboard integration ([89b4d7b](https://github.com/xraph/forge/commit/89b4d7b))
* **dashboard/contract/shell:** minimal React app skeleton ([83eee34](https://github.com/xraph/forge/commit/83eee34))
* **cmd:** add dashboard-contract-probe CLI for raw envelope testing ([4b05bb8](https://github.com/xraph/forge/commit/4b05bb8))


### Maintenance

* Add initial HTML structure for Forge Dashboard in dist/index.html ([8a25863](https://github.com/xraph/forge/commit/8a25863))
* **dashboard/contract/shell:** expanded README + ARCHITECTURE.md ([1a3268a](https://github.com/xraph/forge/commit/1a3268a))
* **dashboard/contract:** add slice-a design spec and implementation plan ([30f166c](https://github.com/xraph/forge/commit/30f166c))
* **changelog:** update CHANGELOG.md for v1.6.2 ([1b85cc9](https://github.com/xraph/forge/commit/1b85cc9))

## [1.6.2](https://github.com/xraph/forge/compare/v1.6.1...v1.6.2) (2026-05-05)


### Maintenance

* **changelog:** update CHANGELOG.md for v1.6.1 ([e3ad829](https://github.com/xraph/forge/commit/e3ad829))

## [1.6.1](https://github.com/xraph/forge/compare/v1.6.0...v1.6.1) (2026-05-01)


### Maintenance

* **changelog:** update CHANGELOG.md for v1.6.0 ([dfb1d91](https://github.com/xraph/forge/commit/dfb1d91))

## [1.6.0](https://github.com/xraph/forge/compare/v1.4.5...v1.6.0) (2026-04-13)


### Features

* **pprof:** add pprofIndexPage for runtime profiling visualization ([074bfc7](https://github.com/xraph/forge/commit/074bfc7))
* **metrics:** add time-series storage and querying capabilities ([1109d4c](https://github.com/xraph/forge/commit/1109d4c))


### Bug Fixes

* **health:** update service health check to return healthy status for registered services ([0adf268](https://github.com/xraph/forge/commit/0adf268))


### Maintenance

* Update vessel dependency to v1.0.2 across multiple extensions and examples ([9b0d86a](https://github.com/xraph/forge/commit/9b0d86a))
* Update vessel dependency to v1.0.1 across multiple extensions ([6733054](https://github.com/xraph/forge/commit/6733054))
* **changelog:** update CHANGELOG.md for v1.4.5 ([fc08cce](https://github.com/xraph/forge/commit/fc08cce))

## [1.4.5](https://github.com/xraph/forge/compare/v1.4.4...v1.4.5) (2026-04-03)


### Refactoring

* **cli:** Refactor CLI to support lazy app resolution and enhance migration command handling ([43df33e](https://github.com/xraph/forge/commit/43df33e))


### Maintenance

* Update dependencies across multiple modules to latest versions ([d4285a1](https://github.com/xraph/forge/commit/d4285a1))
* Update dependencies in go.mod and go.sum ([a7d5e33](https://github.com/xraph/forge/commit/a7d5e33))
* **changelog:** update CHANGELOG.md for v1.4.4 ([ae5f172](https://github.com/xraph/forge/commit/ae5f172))

## [1.4.4](https://github.com/xraph/forge/compare/v1.4.3...v1.4.4) (2026-03-31)


### Features

* add health grace period to improve startup stability ([a607adf](https://github.com/xraph/forge/commit/a607adf))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.4.3 ([de7c82d](https://github.com/xraph/forge/commit/de7c82d))

## [1.4.3](https://github.com/xraph/forge/compare/v1.4.2...v1.4.3) (2026-03-30)


### Features

* add panic recovery middleware to enhance server stability ([fbd9743](https://github.com/xraph/forge/commit/fbd9743))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.4.2 ([c54c6f9](https://github.com/xraph/forge/commit/c54c6f9))

## [1.4.2](https://github.com/xraph/forge/compare/v1.4.1...v1.4.2) (2026-03-30)


### Bug Fixes

* update forgeui dependency version to v1.4.1 ([1f32a00](https://github.com/xraph/forge/commit/1f32a00))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.4.1 ([6ab5469](https://github.com/xraph/forge/commit/6ab5469))

## [1.4.1](https://github.com/xraph/forge/compare/v1.4.0...v1.4.1) (2026-03-29)


### Bug Fixes

* update confy dependency version to v0.5.0 across all modules ([8374cea](https://github.com/xraph/forge/commit/8374cea))
* update confy dependency version to v0.5.0 ([ab669be](https://github.com/xraph/forge/commit/ab669be))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.4.0 ([0c24688](https://github.com/xraph/forge/commit/0c24688))

## [1.4.0](https://github.com/xraph/forge/compare/v1.3.1...v1.4.0) (2026-03-28)


### Features

* **discovery:** add HTTP polling-based service discovery configuration ([f0fc074](https://github.com/xraph/forge/commit/f0fc074))
* update dependencies in go.mod and add new extensions to the documentation ([8adbf19](https://github.com/xraph/forge/commit/8adbf19))


### Bug Fixes

* go mod update ([ff97b31](https://github.com/xraph/forge/commit/ff97b31))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.3.1 ([97f66ef](https://github.com/xraph/forge/commit/97f66ef))

## [1.3.1](https://github.com/xraph/forge/compare/v1.3.0...v1.3.1) (2026-03-14)


### Features

* implement SchemaTyper and SchemaFormatter interfaces for enhanced OpenAPI schema generation ([aaf8990](https://github.com/xraph/forge/commit/aaf8990))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.3.0 ([edea267](https://github.com/xraph/forge/commit/edea267))

## [1.3.0](https://github.com/xraph/forge/compare/v1.2.0...v1.3.0) (2026-03-12)


### Features

* update dependencies and improve dashboard extension ([f2dced3](https://github.com/xraph/forge/commit/f2dced3))
* Introduce streaming hooks and enhance connection management ([4e92fe3](https://github.com/xraph/forge/commit/4e92fe3))


### Maintenance

* **changelog:** update CHANGELOG.md for v1.2.0 release ([86e7232](https://github.com/xraph/forge/commit/86e7232))
* Update dependencies to version 1.2.0 for various extensions and examples ([504ff77](https://github.com/xraph/forge/commit/504ff77))
* **changelog:** update CHANGELOG.md for v1.2.0 ([c945502](https://github.com/xraph/forge/commit/c945502))

## [1.2.0](https://github.com/xraph/forge/compare/v1.0.0...v1.2.0) (2026-03-07)


### Features

* **metrics:** Update metrics collectors and exporters to support HTTP metrics ([59cd526](https://github.com/xraph/forge/commit/59cd526))


### Bug Fixes

* **router:** fix trailing slash normalization in BunRouter adapter to prevent 301 redirects for paths like `/dashboard/` when route is registered as `/dashboard`, ensuring consistent behavior for both forms and fixing 404s on API endpoints with trailing slashes


### Maintenance

* Merge branch 'main' of github.com:xraph/forge ([f52633d](https://github.com/xraph/forge/commit/f52633d))
* **changelog:** update CHANGELOG.md for v1.0.0 ([120f1ef](https://github.com/xraph/forge/commit/120f1ef))

## [1.0.0](https://github.com/xraph/forge/compare/v0.10.0...v1.0.0) (2026-03-01)


### Features

* update config discovery to support multiple paths and improve logging ([c1ea988](https://github.com/xraph/forge/commit/c1ea988))
* add configuration files, schemas, and icons for Forge app and contributor ([f84964c](https://github.com/xraph/forge/commit/f84964c))
* add Ctrl Plane extension and update routing name handling for OpenAPI spec ([d75fb29](https://github.com/xraph/forge/commit/d75fb29))
* add MIT License to the project ([5143257](https://github.com/xraph/forge/commit/5143257))
* update SVG graphic to new design ([54b07fa](https://github.com/xraph/forge/commit/54b07fa))
* add .gitignore to exclude build artifacts and dependencies ([0b321ad](https://github.com/xraph/forge/commit/0b321ad))


### Maintenance

* Update dependencies and improve health check functionality ([6300c71](https://github.com/xraph/forge/commit/6300c71))
* Update confy dependency to v0.1.0 across multiple extensions ([f6cd3f3](https://github.com/xraph/forge/commit/f6cd3f3))
* removed node modules ([a1b0610](https://github.com/xraph/forge/commit/a1b0610))
* **changelog:** update CHANGELOG.md for v0.10.0 ([c38e18d](https://github.com/xraph/forge/commit/c38e18d))

## [0.10.0](https://github.com/xraph/forge/compare/v0.9.12...v0.10.0) (2026-02-24)


### Features

* add GitHub Actions workflow for VSCode extension validation and publishing ([61f5320](https://github.com/xraph/forge/commit/61f5320))
* update dependencies and add lifecycle helper functions ([6554ee1](https://github.com/xraph/forge/commit/6554ee1))
* **streaming:** implement in-memory session store for connection resumption ([bc7fec1](https://github.com/xraph/forge/commit/bc7fec1))
* add contributor adapters for Astro and Next.js frameworks ([4021ec2](https://github.com/xraph/forge/commit/4021ec2))
* **auth:** implement authentication and authorization framework for dashboard ([0f40da2](https://github.com/xraph/forge/commit/0f40da2))


### Bug Fixes

* **go.mod:** revert Go version to 1.25.3 ([4600bfe](https://github.com/xraph/forge/commit/4600bfe))


### Refactoring

* **webtransport:** simplify stream logging and remove StreamID method ([9cc86f6](https://github.com/xraph/forge/commit/9cc86f6))
* clean up code by adding missing newlines and improving comments for clarity ([d7dccb3](https://github.com/xraph/forge/commit/d7dccb3))


### Maintenance

* Update dependencies in go.mod and go.sum ([a989efd](https://github.com/xraph/forge/commit/a989efd))
* **changelog:** update CHANGELOG.md for v0.9.12 ([e54fcb3](https://github.com/xraph/forge/commit/e54fcb3))

## [0.9.12](https://github.com/xraph/forge/compare/v0.9.11...v0.9.12) (2026-02-18)


### Maintenance

* **deps:** remove gorilla/websocket dependency from go.mod and go.sum ([3457e7c](https://github.com/xraph/forge/commit/3457e7c))
* **changelog:** update CHANGELOG.md for v0.9.11 ([39f418c](https://github.com/xraph/forge/commit/39f418c))
* add .worktrees/ to gitignore ([ed4ad90](https://github.com/xraph/forge/commit/ed4ad90))

## [0.9.11](https://github.com/xraph/forge/compare/v0.9.10...v0.9.11) (2026-02-18)


### Features

* **build:** add build-modules target and enhance CI workflow ([05ae5c5](https://github.com/xraph/forge/commit/05ae5c5))


### Maintenance

* Merge branch 'main' of github.com:xraph/forge ([2b900fd](https://github.com/xraph/forge/commit/2b900fd))
* **changelog:** update CHANGELOG.md for v0.9.10 ([67abd3e](https://github.com/xraph/forge/commit/67abd3e))

## [0.9.10](https://github.com/xraph/forge/compare/v0.9.9...v0.9.10) (2026-02-16)


### Features

* **database:** implement app-scoped migration management and configuration ([58eb2bd](https://github.com/xraph/forge/commit/58eb2bd))


### Refactoring

* enhance dependency injection with new methods and update documentation ([cee3d89](https://github.com/xraph/forge/commit/cee3d89))
* streamline dependency injection with Provide and update FARP configuration ([8215292](https://github.com/xraph/forge/commit/8215292))


### Maintenance

* **changelog:** update CHANGELOG.md for v0.9.9 ([0706004](https://github.com/xraph/forge/commit/0706004))

## [0.9.9](https://github.com/xraph/forge/compare/v0.9.8...v0.9.9) (2026-02-15)


### Features

* **discovery:** add FARP and mDNS configuration options with comprehensive tests ([33d74ab](https://github.com/xraph/forge/commit/33d74ab))


### Maintenance

* **changelog:** update CHANGELOG.md for v0.9.8 ([e955a2e](https://github.com/xraph/forge/commit/e955a2e))

## [0.9.8](https://github.com/xraph/forge/compare/v0.9.7...v0.9.8) (2026-02-14)


### Features

* **config:** add configuration validation for Forge projects ([e76119d](https://github.com/xraph/forge/commit/e76119d))
* **docs:** enhance build, deploy, and development command documentation ([1e14b5d](https://github.com/xraph/forge/commit/1e14b5d))
* **docker:** integrate Docker support into development configuration ([c9d0681](https://github.com/xraph/forge/commit/c9d0681))


### Maintenance

* simplify test execution in CI workflow ([aba63f6](https://github.com/xraph/forge/commit/aba63f6))
* Add new dependencies and build artifacts to the project. ([13e51ff](https://github.com/xraph/forge/commit/13e51ff))
* Update dependencies and build artifacts. ([692f9de](https://github.com/xraph/forge/commit/692f9de))

## [0.9.7](https://github.com/xraph/forge/compare/v0.9.6...v0.9.7) (2026-02-10)


### Features

* **makefile:** enhance formatting and vetting for all Go modules ([5c25cc5](https://github.com/xraph/forge/commit/5c25cc5))


### Refactoring

* **config:** standardize formatting and improve readability in configuration files ([3907b6e](https://github.com/xraph/forge/commit/3907b6e))

## [0.9.6](https://github.com/xraph/forge/compare/v0.9.5...v0.9.6) (2026-02-10)


### Features

* **gateway:** add new gateway extension with access logging, authentication, caching, and circuit breaker ([c11ca75](https://github.com/xraph/forge/commit/c11ca75))

## [0.9.5](https://github.com/xraph/forge/compare/v0.9.4...v0.9.5) (2026-02-10)


### Bug Fixes

* **health:** reduce log noise by changing periodic health reports to DEBUG level ([bf23a23](https://github.com/xraph/forge/commit/bf23a23))

## [0.9.4](https://github.com/xraph/forge/compare/v0.9.3...v0.9.4) (2026-02-10)


### Bug Fixes

* **cli:** add missing app_config.go file and update .gitignore ([d205473](https://github.com/xraph/forge/commit/d205473))

## [0.9.3](https://github.com/xraph/forge/compare/v0.9.2...v0.9.3) (2026-02-10)


### Features

* **config:** implement loading of .forge.yaml for app-level configuration ([6ef25cd](https://github.com/xraph/forge/commit/6ef25cd))


### Maintenance

* **dependencies:** update forge and ai-sdk versions across multiple modules ([04ffee4](https://github.com/xraph/forge/commit/04ffee4))

## [0.9.2](https://github.com/xraph/forge/compare/v0.9.1...v0.9.2) (2026-02-09)


### Features

* **generate:** add CLI command generation and improve app structure handling ([bce139e](https://github.com/xraph/forge/commit/bce139e))

## [0.9.1](https://github.com/xraph/forge/compare/v0.9.0...v0.9.1) (2026-02-08)


### Features

* **release:** enhance release management for extensions and update workflows ([beb1b34](https://github.com/xraph/forge/commit/beb1b34))
* **database:** integrate dotenv for environment variable management ([837433b](https://github.com/xraph/forge/commit/837433b))


### Bug Fixes

* **workflows:** improve test command in GitHub Actions workflow ([5b36d70](https://github.com/xraph/forge/commit/5b36d70))
* **manifest:** correct formatting in release-please manifest file ([6e74d3f](https://github.com/xraph/forge/commit/6e74d3f))
* **dev:** ensure goroutine completion in file watcher implementation ([f090469](https://github.com/xraph/forge/commit/f090469))


### Refactoring

* **router:** migrate to vessel for dependency injection ([6acc086](https://github.com/xraph/forge/commit/6acc086))
* **router:** enhance router functionality and improve test coverage ([de411d0](https://github.com/xraph/forge/commit/de411d0))
* **router:** introduce Any method for multi-method route registration ([7b5cdef](https://github.com/xraph/forge/commit/7b5cdef))
* **http:** replace di context with http context in tests and middleware ([732475a](https://github.com/xraph/forge/commit/732475a))
* **extensions:** overhaul AI extension structure and improve modularity ([4bf291c](https://github.com/xraph/forge/commit/4bf291c))
* **extensions:** enhance modularity and update dependencies across multiple extensions ([25d3f34](https://github.com/xraph/forge/commit/25d3f34))
* **dependencies:** migrate to vessel and update dependencies ([e029f3e](https://github.com/xraph/forge/commit/e029f3e))
* **tests:** update error handling tests and remove deprecated code ([0a47571](https://github.com/xraph/forge/commit/0a47571))


### Maintenance

* **goreleaser:** update build configuration and pre-build hooks ([c026e47](https://github.com/xraph/forge/commit/c026e47))
* **dependencies:** update forge dependency and clean up go.sum ([dc280e8](https://github.com/xraph/forge/commit/dc280e8))
* **dependencies:** update Go version and quic-go dependencies ([fc67b88](https://github.com/xraph/forge/commit/fc67b88))
* **dependencies:** update forgeui dependency and enhance README documentation ([83a7a40](https://github.com/xraph/forge/commit/83a7a40))
* **dependencies:** update toml and k8s libraries across examples ([e151c50](https://github.com/xraph/forge/commit/e151c50))
* **examples:** remove outdated example binaries from the repository ([2a7ea5a](https://github.com/xraph/forge/commit/2a7ea5a))
* **examples:** remove database-demo example and related resources ([c31a35d](https://github.com/xraph/forge/commit/c31a35d))

## [0.9.0](https://github.com/xraph/forge/compare/v0.8.6...v0.9.0) (2026-02-08)


### ⚠ BREAKING CHANGES

* **router:** Migrated dependency injection from custom DI to Vessel. HTTP context is now used instead of DI context in middleware and handlers.

### Refactoring

* **router:** migrate to vessel for dependency injection ([6acc086](https://github.com/xraph/forge/commit/6acc086))
* **http:** replace di context with http context in tests and middleware ([732475a](https://github.com/xraph/forge/commit/732475a))


### Bug Fixes

* **goreleaser:** wrap CLI tidy hook in shell invocation ([22b1827](https://github.com/xraph/forge/commit/22b1827))
* **goreleaser:** use shell command for CLI module tidy hook ([5202498](https://github.com/xraph/forge/commit/5202498))

## [0.8.6](https://github.com/xraph/forge/compare/v0.8.5...v0.8.6) (2026-01-03)


### Refactoring

* **database:** enhance database config loading with ConfigManager ([05de831](https://github.com/xraph/forge/commit/05de831))

## [0.8.5](https://github.com/xraph/forge/compare/v0.8.4...v0.8.5) (2026-01-03)


### Features

* **config:** add environment variable expansion with defaults ([25c7546](https://github.com/xraph/forge/commit/25c7546))

## [0.8.4](https://github.com/xraph/forge/compare/v0.8.3...v0.8.4) (2026-01-02)


### Bug Fixes

* **database:** implement lazy migration discovery for improved startup in Docker ([1c1b9de](https://github.com/xraph/forge/commit/1c1b9de))

## [0.8.3](https://github.com/xraph/forge/compare/v0.8.2...v0.8.3) (2026-01-02)


### Features

* **config:** add environment variable source configuration options ([3089e74](https://github.com/xraph/forge/commit/3089e74))

## [0.8.2](https://github.com/xraph/forge/compare/v0.8.1...v0.8.2) (2025-12-31)


### Maintenance

* Minor dependency updates and internal improvements.

## [0.8.1](https://github.com/xraph/forge/compare/v0.8.0...v0.8.1) (2025-12-31)


### Features

* **database:** improve migration path handling and directory creation ([e0a3f59](https://github.com/xraph/forge/commit/e0a3f59))
* **database:** add migration checks and verbose output ([5ef93a7](https://github.com/xraph/forge/commit/5ef93a7))


### Maintenance

* **go.mod:** downgrade Go version from 1.25.3 to 1.24.4 ([788a5c1](https://github.com/xraph/forge/commit/788a5c1))

## [0.8.0](https://github.com/xraph/forge/compare/v0.7.5...v0.8.0) (2025-12-29)


### Features

* enhance AI extension with streaming support and new SDK features ([b9e03ff](https://github.com/xraph/forge/commit/b9e03ff))
* enhance AI extension with new LLM providers and improved configuration ([62f9d4e](https://github.com/xraph/forge/commit/62f9d4e))


### Maintenance

* **release:** bump version to 0.8.0 ([19f1329](https://github.com/xraph/forge/commit/19f1329))
* update .gitignore to exclude additional files and directories ([9eedded](https://github.com/xraph/forge/commit/9eedded))

## [0.7.5](https://github.com/xraph/forge/compare/v0.7.4...v0.7.5) (2025-12-21)


### Maintenance

* **cleanup:** remove trailing whitespace in client_config.go and client.go ([0333877](https://github.com/xraph/forge/commit/0333877))
* **cleanup:** clean up trailing whitespace in multiple files ([558e1cb](https://github.com/xraph/forge/commit/558e1cb))

## [0.7.4](https://github.com/xraph/forge/compare/v0.7.3...v0.7.4) (2025-12-19)


### Features

* **cron:** add cron extension with job scheduling, execution history, and metrics ([a3101e8](https://github.com/xraph/forge/commit/a3101e8))

## [0.7.3](https://github.com/xraph/forge/compare/v0.7.2...v0.7.3) (2025-12-12)


### Bug Fixes

* **validation:** resolve zero-value validation bug for all primitive types - Fixed critical validation bug where required query/header/path parameters with zero values (`false`, `0`, `0.0`) were incorrectly rejected as missing. The validator now properly skips zero-value validation for parameter fields since they're already validated during binding where we can distinguish between missing and explicit zero values. Adds 9 comprehensive test cases covering all primitive types.

## [0.7.2](https://github.com/xraph/forge/compare/v0.7.1...v0.7.2) (2025-12-10)


### Maintenance

* **cleanup:** remove test artifacts and temporary files from boolean validation fix

## [0.7.1](https://github.com/xraph/forge/compare/v0.7.0...v0.7.1) (2025-12-10)


### Bug Fixes

* **validation:** fix required boolean query parameters incorrectly failing when set to false - Previously, required boolean query parameters would fail validation with "field is required" error when explicitly set to `false`. The validator was incorrectly treating Go's zero value (`false`) as a missing parameter. This fix excludes boolean fields from the zero-value required check since they are already validated during the binding phase.

## [0.7.0](https://github.com/xraph/forge/compare/v0.6.0...v0.7.0) (2025-12-08)


### Features

* enhance JSON response handling with struct tags ([ed6d411](https://github.com/xraph/forge/commit/ed6d411f3f5edb488124e1d2591a567ea80d34bb))
* enhance logging and configuration in tests and examples ([75273c6](https://github.com/xraph/forge/commit/75273c6a3608cc3ae9d0cbbaa353f058fa0862a4))
* implement sensitive field cleaning in JSON responses ([f1985cf](https://github.com/xraph/forge/commit/f1985cfeff3c7ad5c8f158c1d3f8573957962ba2))


### Bug Fixes

* add comprehensive documentation for Context and Error Handling ([9f3b27e](https://github.com/xraph/forge/commit/9f3b27e5f8ef49fae77dc4c749b991472d3600cd))
* initialize appWatcher with configuration in tests ([42d7458](https://github.com/xraph/forge/commit/42d7458b7ad58c5cef964016d509749aece95c7c))
* make OpenAPIServer fields optional in OpenAPI spec ([32bc9da](https://github.com/xraph/forge/commit/32bc9da6280b6691ec8eb2f50daabd3df52b6e1c))
* replace NoopLogger with TestLogger in WebRTC and router benchmarks ([e797f9f](https://github.com/xraph/forge/commit/e797f9f79ee21f4a8221413ed1f430326ff71b01))

## [0.6.0](https://github.com/xraph/forge/compare/forge-v0.5.0...forge-v0.6.0) (2025-11-19)


### ⚠ BREAKING CHANGES

* **ci:** Release automation now uses Release Please instead of custom workflow. Version tracking moved from .github/version.json to .release-please-manifest.json.

### Features

* add initial documentation structure and configuration files ([a14bc4f](https://github.com/xraph/forge/commit/a14bc4fdaf5db9c6689edc08a7fc7e35751edfad))
* **app:** introduce functional options for AppConfig and update app creation methods ([69e2319](https://github.com/xraph/forge/commit/69e2319b8265b71865af2614d163983ff09ef20c))
* **banner:** implement startup banner display with configuration options ([c1faf4d](https://github.com/xraph/forge/commit/c1faf4d53311a3226c923b58b083bf1d1a713df8))
* **ci:** implement comprehensive CI/CD workflows and documentation ([5e3c81e](https://github.com/xraph/forge/commit/5e3c81e571812b50ed8d2a172b8cabeab8d7cd54))
* **ci:** migrate to Release Please for automated releases ([412e43b](https://github.com/xraph/forge/commit/412e43ba39e9b69056076cd9c0a523225dcbf46f))
* **config:** enhance DI container integration and update license ([f41a2ba](https://github.com/xraph/forge/commit/f41a2babbc20ddf7647e8d3e8387332ec2031efd))
* **consensus:** enhance RaftNode interface and implement new methods ([75423fe](https://github.com/xraph/forge/commit/75423fe039e2bd51b097544fd10e9a0b9a3b52ed))
* **dev:** implement hot reload functionality and update command syntax ([5ee99c6](https://github.com/xraph/forge/commit/5ee99c6b725f5347fa749744d3405c48c6b46858))
* **discovery:** remove outdated discovery examples and introduce database helpers ([25f2ab0](https://github.com/xraph/forge/commit/25f2ab07fc7ed7d17a7beb2c476e9e03c2a67f7d))
* **docs:** add comprehensive documentation and branding for Forge framework ([cf770d2](https://github.com/xraph/forge/commit/cf770d205cd5875e94758fe7e14bbb8a8b80621f))
* **docs:** add themed logo component and update extensions documentation ([b6a9838](https://github.com/xraph/forge/commit/b6a98380b1de22d801337220648c988e5fc387bb))
* **docs:** update metrics and add logo assets ([d1e4c55](https://github.com/xraph/forge/commit/d1e4c55f4d3cc5ce982a1cf6996fd44c8d74f1fc))
* enhance client generator with new features and error handling ([51692e5](https://github.com/xraph/forge/commit/51692e573f68a92c60c5948953faeec4f8be7471))
* **extension:** enhance process management with wait channel ([76427c0](https://github.com/xraph/forge/commit/76427c0076cc0505ba9f048643938a38eaa43ea9))
* **farp:** add new FARP extension with initial implementation ([67fed23](https://github.com/xraph/forge/commit/67fed23eb5620914a4b435c083b40698f5a820ca))
* **health:** add Windows-specific disk and system metrics collectors ([d61f475](https://github.com/xraph/forge/commit/d61f475c091df0df11fc33f57eb9fcedec9e22e2))
* introduce new CLI framework and dashboard extension ([c64dac8](https://github.com/xraph/forge/commit/c64dac8351f17444040c26fb65351d648c8474a3))
* **license:** add Forge License Decision Tree for quick licensing guidance ([e73443c](https://github.com/xraph/forge/commit/e73443c683a94e3eb4bfe1cf07ccb7037e16ecbc))
* **lifecycle:** introduce LifecycleManager for managing application lifecycle hooks ([b831e50](https://github.com/xraph/forge/commit/b831e509a2012ed75cd987eb5082ba1744877d17))
* **lifecycle:** introduce LifecycleManager for managing application lifecycle hooks ([52b2cff](https://github.com/xraph/forge/commit/52b2cffeae98b6f7ed53dd782b75bfdb5ceaf7b3))
* **local:** add stubs for presence and room store methods ([fe50c28](https://github.com/xraph/forge/commit/fe50c28107d6151ab7238035af5a63323314cbf9))
* **logger:** introduce BeautifulLogger for enhanced logging experience ([e2415d9](https://github.com/xraph/forge/commit/e2415d993ba143b2a1d25248598f2b610216834a))
* **logo:** add new SVG logo asset ([3103a69](https://github.com/xraph/forge/commit/3103a692b5d04fd4e1adbca9fb93b1d2a8f5ceec))
* **memory:** enhance memory manager with embedding function and consolidation testing ([69a56d5](https://github.com/xraph/forge/commit/69a56d5e81c33ab9ff8c5b456028330e61bdbe52))
* **observability:** add metrics and health endpoints to app ([a253e7d](https://github.com/xraph/forge/commit/a253e7da28bb9537a4ad5fb1f08f66c041c9dc7b))
* **process:** implement platform-specific process management for Unix and Windows ([7ae559e](https://github.com/xraph/forge/commit/7ae559ee3c92d0906b086180d35b75c17cd77cc2))
* **scripts:** add script to fix gosec SARIF file format ([96ce0a0](https://github.com/xraph/forge/commit/96ce0a06f426e5aa3e3392b2d70fe4cf62acf602))
* **tests:** add logger and metrics configuration to runnable extension tests ([4704e6b](https://github.com/xraph/forge/commit/4704e6b318bc5cb4ff13f03786090b64dbbae98e))


### Bug Fixes

* add comprehensive README for Forge v2 framework ([fc02c41](https://github.com/xraph/forge/commit/fc02c41a28b56e55b9853174a3222fdd270c1b3c))
* **app:** enhance error handling for endpoint setup and response writing ([5316849](https://github.com/xraph/forge/commit/531684992b11dbbeabe4f91edab579736116427f))
* cast page.data to any to avoid type errors ([004a2d3](https://github.com/xraph/forge/commit/004a2d320f5781ee15aea51f7879b189e456370f))
* **ci:** add continue-on-error to quality job and improve vulnerability check step ([d295ec6](https://github.com/xraph/forge/commit/d295ec661282de39524dd9e9e1369acb48f60a9a))
* **ci:** disable snapcraft builds in GoReleaser - snapcraft not available in GitHub Actions ([0fffc76](https://github.com/xraph/forge/commit/0fffc7675fbe5b6aee8d399e6afa60c95b2969f6))
* **ci:** enable snapcraft builds and install snapcraft in release workflow ([9ad702e](https://github.com/xraph/forge/commit/9ad702e231215ae5bf7b0b299f8e7fc06cf55d56))
* **ci:** exclude Windows from release tests due to flaky AI extension tests ([27a5b6d](https://github.com/xraph/forge/commit/27a5b6d6e9d25a8a5d6b9050063da900ea5a125d))
* **ci:** improve create-or-update-release-pr workflow robustness ([7301d16](https://github.com/xraph/forge/commit/7301d16a5ad257d418de1619a866955712341d5d))
* **ci:** install snapcraft via snap instead of apt ([4d19aad](https://github.com/xraph/forge/commit/4d19aade361977387b7cc97ddff7ae5a326f6734))
* **ci:** make quality checks non-blocking in release workflow ([e73f75e](https://github.com/xraph/forge/commit/e73f75ee906a3f0393fb2c4390768fb3d30a0aa8))
* **ci:** make Windows tests optional in multi-module release workflow ([1ada987](https://github.com/xraph/forge/commit/1ada9872f81392b920701cf5846f43c49a00d968))
* **ci:** prevent auto-release on direct release commits ([d481cbb](https://github.com/xraph/forge/commit/d481cbb8fa344ffe99402354e244081feb10d32e))
* **ci:** resolve bash syntax error in Release Please workflow summary ([3931722](https://github.com/xraph/forge/commit/393172215af9f8119e0a29c1ec04fd997d7a2f84))
* **ci:** trigger auto-release on PR merge event ([77c635b](https://github.com/xraph/forge/commit/77c635b936fbeba71588c0832a4eec9bfb33c775))
* **config:** add range checks for type conversions in GetInt8, GetInt16, and GetUint8 methods ([e0c7451](https://github.com/xraph/forge/commit/e0c745116d4b710d717cf15926415d69917ede35))
* correct loop iteration and enhance comments for clarity ([500ee2b](https://github.com/xraph/forge/commit/500ee2bb90c1e1e5ef1f81fe9ec588d6176fbae6))
* **docs:** update button variants and type assertions ([08305d6](https://github.com/xraph/forge/commit/08305d641aa7aa008066ec0ac2f7d5eba54b1159))
* fixed tests ([c3e812c](https://github.com/xraph/forge/commit/c3e812c1efa70518ec1c778e9f6bdfe1110da0e4))
* force release v0.0.3 ([29c2674](https://github.com/xraph/forge/commit/29c2674ef46231db26bbc1801513b2e8507b7923))
* forced release ([b3fe39f](https://github.com/xraph/forge/commit/b3fe39fe55e760ae07e9809e31c8428f3f6db908))
* forced release ([5f98a16](https://github.com/xraph/forge/commit/5f98a16fbc93a13275ea852895dec896dfc28617))
* **hero:** correct typo in hero component text ([b6a9838](https://github.com/xraph/forge/commit/b6a98380b1de22d801337220648c988e5fc387bb))
* improve GoReleaser config validation in release workflow ([5e81e7f](https://github.com/xraph/forge/commit/5e81e7f9a4b48cd9b5c893a0f2f068e82e5831ff))
* **init:** correct substring length for single-module layout check in project initialization ([ac12030](https://github.com/xraph/forge/commit/ac12030bbd4afce242c0ca08c3134facd394a3a8))
* resolve cross-platform test timing issues in consensus cluster tests ([6c47900](https://github.com/xraph/forge/commit/6c479001d438eaa6c6cb2d2b5b8a57736815513f))
* resolve deadlock between metrics and health manager during concurrent access ([f1a750d](https://github.com/xraph/forge/commit/f1a750d507b8149a7deb5466469216730d6df434))
* update Go version and GitHub Actions dependencies ([9f1777c](https://github.com/xraph/forge/commit/9f1777cdc86ac1e7582518b9fb87df900e500ae1))
* update TypeScript client generator to use HTTPClient ([f95192c](https://github.com/xraph/forge/commit/f95192c1b109697399650de9e3e497e04aafabbd))


### Documentation

* **ci:** add Release Please migration summary ([802d84b](https://github.com/xraph/forge/commit/802d84be8222f8c10e6a260aade720288e3de9a3))
* **extensions:** add comprehensive documentation for core, consensus, events, and hls extensions ([b6a9838](https://github.com/xraph/forge/commit/b6a98380b1de22d801337220648c988e5fc387bb))
* **forge:** add icons to documentation pages ([2e87a10](https://github.com/xraph/forge/commit/2e87a10da8a7306a0c6dc0578c6482c55939d7df))
* update documentation structure and content ([409dd57](https://github.com/xraph/forge/commit/409dd57a44ddf1b242329b1d972318a3815ae639))

### Bug Fixes

* update TypeScript client generator to use HTTPClient ([f95192c](https://github.com/xraph/forge/commit/f95192c1b109697399650de9e3e497e04aafabbd))
