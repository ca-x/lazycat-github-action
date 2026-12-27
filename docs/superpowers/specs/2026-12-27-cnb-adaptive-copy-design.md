# Adaptive CNB image delivery

## Decision

Adapt the size of ordered [OCI chunk uploads](https://github.com/opencontainers/distribution-spec/blob/v1.1.1/spec.md#pushing-a-blob-in-chunks) on the configured CNB host. Keep `go-containerregistry` in charge of authentication, checking for existing blobs, initiating sessions, committing blobs by digest and publishing the manifest. Do not switch to a different Registry or delivery mode on failure. The runner does not control the LazyCat service's own transfer protocol.

The [Alma failure](https://github.com/lazycat-contrib/alma-lzcapp/actions/runs/52050410839) exposed only `IMAGE_COPY_FAILED`. A read-only check found the config and four layers at the destination, but not the 267,237,131-byte layer or tag. Both v1.4.0 and v1.5.0 send that layer in one PATCH. This is evidence of an interruption, not proof of a particular HTTP status or a v1.5.0 regression.

## Invariants and assumptions

- The selected platform manifest digest, not a moving tag, identifies the source. A completed copy requires the destination tag's HEAD digest to match it. Another writer may move the tag later; the runtime reference includes the digest.
- One upload session has one ordered writer. Keep the current bytes until acknowledged, validate returned ranges, and use the latest same-origin `Location`. A 202 acknowledges a successful PATCH; an explicit range must match exactly. A GET used for recovery must supply a valid range. Never log signed locations, authorization headers or response bodies.
- Read through source verification before sending the final chunk. Leave whole-blob digest validation to the registry's closing PUT. No manifest publication on a failed layer. A failed *final verification* does not imply that a manifest PUT was rolled back.

## Trade-offs and recovery

Whole-layer retries amplify disruptions. A fixed chunk avoids some limits but cannot react to a tighter proxy or a slow link. Instead buffer one window of immutable bytes per active layer. Leave small (≤1 MiB), unknown-length and already-ranged requests to the client. Keep its existing layer concurrency. The following are policy defaults, not measured CNB limits:

- Start at 8 MiB, double after two consecutive full-window ACKs within 4 s each, halve on a response taking ≥15 s or an uncertain write, and stay within 1–16 MiB. Measure only destination requests. A final chunk or a buffered suffix may be smaller.
- On HTTP 413 retry the same offset with a smaller chunk. Share the reduced ceiling across concurrent layers and fresh sessions of this copy, not across runs. Stop at the floor. This trades additional round trips for bounded request sizes.
- Allow one minute per adaptive PATCH or status GET, subject to caller cancellation. On lost ACK, 408, 416, 429, 499 or 5xx, back off, then GET the session status. Respect `Retry-After` up to 30 s and fail on longer delays. Allow at most three probes per session. If the registry stored only a prefix, send just the suffix; if it stored all bytes, advance without replaying them.
- If the session expired, does not support GET (404/405), or the initial `0-0` could mean zero or one byte, reduce the ceiling and let the client's bounded layer retry start a new session (three attempts total). Never guess an offset. Reject inconsistent cursors, unsafe URLs or denied access. On a later run, only completed blobs can be reused. There is no persistent partial-upload state.

## Acceptance and rollout

- Inject a request limit, delayed and lost responses, partial writes, a lost session, inconsistent ranges, cross-origin URLs, cancellation and a failed final chunk. Assert ordered bytes, bounded retries, no premature manifest and no credentials in public diagnostics.
- Locally replaying the original Alma layer against a 4 MiB request limit plus one simulated 504 after a committed chunk verified both the destination layer SHA-256 and the manifest digest. This is a local fault-injection result, not a production CNB write.
- Gate release on tests, CI and artifact checks. Verify the floating Action ref and then run the authorized caller workflow. Compare the selected source digest with the destination tag. If verification fails, stop downstream publication and inspect the failing stage/status. Pin the prior Action version if necessary; do not delete blobs, rewrite tags or infer store success from an upload ACK.

## Source lifetime follow-up (v1.5.2)

The [v1.5.1 caller run](https://github.com/lazycat-contrib/alma-lzcapp/actions/runs/52064083434) narrowed the failure to reading a source layer after 581 seconds. This does not identify the upstream error or prove a service timeout. A slow PATCH pauses consumption of the open source GET. In a test where the source stream expires during that pause, resizing PATCH requests alone does not prevent a read failure.

For compressed blobs from 64 MiB through 1 GiB, consume and verify the upstream stream into a private temporary file before the first PATCH. Close the source and upload from the file, without extracting the layer. Unlink immediately where supported and close on every exit. This costs a sequential disk write/read and up to 4 GiB of scratch with four concurrent uploads. Stream outside this range or if storage is unavailable. Never use scratch files as an authoritative or cross-run cache.

On an early source interruption, reopen the digest-pinned stream at most once per adaptive upload attempt. Read its prefix locally through the original verification scheme; retain any pending bytes and the destination cursor. A terminal verification error, cancellation or another interruption cannot produce a successful upload. In a local replay of the Alma layer with an interrupted GET, a PATCH size limit and a lost PATCH acknowledgement, the target received exactly 267,237,131 accepted bytes and both digests matched.
