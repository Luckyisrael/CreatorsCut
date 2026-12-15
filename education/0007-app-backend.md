# 0007 — Backend-for-app: everything a mobile client needs

Phase 1's app shell splits into backend (this note) and Flutter (later). The
backend now covers the full mobile flow without a single line of Dart.

## The mobile flow, end to end (all verified over real HTTP)

```
POST /projects                        → project id
POST /projects/{id}/uploads           → {upload_id, chunk_size, total_chunks}
PUT  /projects/{id}/uploads/{u}/chunks/{n}   (raw bytes, repeatable)
POST /projects/{id}/uploads/{u}/complete      → {source_path}
POST /projects/{id}/jobs             {source_path} → job id
GET  /jobs/{id}                      → poll status (queued→…→awaiting_approval)
GET  /jobs/{id}/review               → cut list + overlays + facts summary
GET  /jobs/{id}/thumb/seg-000.jpg    → poster frame per segment
POST /jobs/{id}/approve | /reject    → render or terminate
GET  /jobs/{id}/video                → final mp4
POST /devices                        → register push token
```

Verified live: 13.5MB fixture uploaded as 2 chunks, assembled (size
verified), job ran to `awaiting_approval`, review returned 1 segment with a
real JPEG thumb, approve → `done`, video streamed (3.4MB, 8.4s).

## Design decisions

**Chunked upload as parts-on-disk + JSON session.** Chunks land as
`part-000000` files; `Complete` concatenates and verifies total size —
a corrupt part can't silently produce a bad video. Re-sending a chunk index
overwrites, so retries are free. Session state lives in the same JSON store
as jobs; Postgres migration swaps the store, not this logic.

**Review payload is UI-shaped, not IR-shaped.** `Manager.Review` translates
`plan.json` into what an approval screen actually needs: cumulative
output-timeline positions per segment (the IR only stores source times +
order), duration, reason, transition, and a `thumb_url`. Poster frames are
extracted once at each segment's source midpoint via ffmpeg and cached —
the cut-list-with-frames UX from PLAN.md without a transcoding service.

**`Overlay.At` semantics enforced at the schema.** Now documented as
output-timeline seconds — the approval UI and renderer agree by contract.

**Notify is an interface, not a vendor.** `jobs.Manager.Notify` fires on
`awaiting_approval`/`done`/`failed`/`rejected`. Today it's `LogNotifier`
(stdout). Device tokens already register via `POST /devices`; swapping in
an FCM/APNs sender later touches one file, zero call sites.

**Reject is a first-class terminal state.** The approval gate needs a "no"
button, not just silence — `StatusRejected` ends the job cleanly.

## Edge cases verified

- Path-traversal filename (`../evil.mp4`) → rejected at upload create
- Chunk after completion → 409-style envelope error
- Reject on a `done` job → truthful 409 "not awaiting approval"
- Thumb names regex-validated (`seg-NNN.jpg` only) — no path traversal
- Missing chunks at complete → error listing have/need counts

## What's deliberately NOT here

- **FCM/APNs sender** — needs Firebase/APNs credentials (Phase 2). The
  seam is ready; tokens are stored.
- **SSE/WebSocket job stream** — mobile polls `GET /jobs/{id}`; a push
  channel replaces polling once notify is real.
- **Auth** — single-user dev mode; tokens come with accounts (Phase 2).
- **Presigned S3 uploads** — parts-on-disk is the local-dev equivalent;
  the session/chunk protocol maps 1:1 onto S3 multipart later.
