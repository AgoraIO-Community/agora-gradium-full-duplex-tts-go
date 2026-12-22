# 02 Architecture

> Split frontend + backend in one repo: Next.js browser app proxies `/api/*` to a Go Gin service that drives the Agora Conversational AI managed agent.

## High-Level Topology

```
   Browser tab                       Next.js (client/)              Go (server/)
   ┌────────────────────┐    fetch  ┌──────────────────────┐ HTTP  ┌─────────────────────┐
   │ LandingPage.tsx    │──────────▶│ /api/get_config      │──────▶│ GET  /get_config    │
   │ ConversationCmp.tsx│           │ /api/startAgent      │──────▶│ POST /startAgent    │
   │ AgoraVoiceAI       │◀──────────│ /api/stopAgent       │──────▶│ POST /stopAgent     │
   │ agora-rtc-react    │  JSON     │ next.config.ts       │       │ Gin + CORS          │
   │ agora-rtm          │           │  rewrites()          │       │ Agent Server SDK    │
   └─────┬──────┬───────┘           └──────────────────────┘       └──────────┬──────────┘
         │      │ RTM data                                                    │ HTTPS
         │ RTC  │                                                             ▼
         ▼      ▼                                                  Agora Conversational AI
   Agora media + RTM cloud                                  (ASR → LLM → Full-Duplex TTS)
```

## Voice Session Lifecycle

1. `LandingPage` calls `getConfig()` → `GET /api/get_config` → Gin returns `data: { app_id, token, uid, channel_name, agent_uid }`.
2. In parallel:
   - `startAgent(channel_name, Number(agent_uid), Number(uid))` → `POST /api/startAgent` → Gin starts the managed agent and returns `{ agent_id, channel_name, status }`.
   - `new AgoraRTM.RTM(appId, uid).login({ token })` → `subscribe(channel_name)`.
3. `ConversationComponent` mounts inside a dynamic `AgoraRTCProvider` (client held in `useRef` for StrictMode safety) and:
   - `useJoin` joins the RTC channel.
   - `AgoraVoiceAI.init({ rtcEngine, rtmEngine: rtmClient })` wires transcripts, state, metrics.
   - `subscribeMessage(channel_name)` opens the toolkit's RTM channel for events.
4. End: `stopAgent(agentId)` → `POST /api/stopAgent` → Gin stops the agent. `rtmClient.logout()` follows.
5. Renewal: on RTC `token-privilege-will-expire`, the client fetches `getConfig()` twice (once for RTC `client.uid`, once for the stored `agoraData.uid`) and renews RTC + RTM separately.

## How `/api/*` Reaches Gin

`client/next.config.ts`:

```ts
async rewrites() {
  const backendUrl = (process.env.AGENT_BACKEND_URL ?? '').trim();
  if (!backendUrl) return [];
  return [
    { source: '/api/get_config',   destination: `${backendUrl}/get_config` },
    { source: '/api/startAgent',   destination: `${backendUrl}/startAgent` },
    { source: '/api/stopAgent',    destination: `${backendUrl}/stopAgent` },
  ];
}
```

If `AGENT_BACKEND_URL` is unset/empty, **no rewrites register** — the client cannot reach the backend. `make dev` exports `AGENT_BACKEND_URL=http://localhost:8000` before starting Next.

`client/scripts/verify-api-contracts.ts` also asserts that **no `client/app/api/**/route.ts` files exist** — this client is rewrite-only.

## Go Backend Shape

`server/main.go`:

- `gin.Default()` with `cors.AllowAll`-style middleware.
- Routes: `GET /get_config`, `POST /startAgent`, `POST /stopAgent`.
- `loadEnvFiles` reads `.env` from the current working directory.
- Handlers wrap responses as `gin.H{ "code": 0, "data": ..., "msg": "success" }`.

`server/agent.go`:

- `agentService` holds the `agentkit.AgoraClient` built with app ID / app certificate credentials; the default host is `https://agents.api.agora.io`.
- `generateConfig(channel, uid)` treats missing, zero, and negative UIDs as "generate a usable UID", then calls `agentkit.GenerateClientToken` with `ExpiresInHours(1)`.
- `start(...)` constructs `agentkit.NewAgent(...)` with `WithStt(vendors.NewAresSTT())`, `WithLlm(vendors.NewOpenAI(...))` (managed `gpt-4o-mini`), `WithTts(vendors.NewGradiumTTS(...))` (two `Speakers`), server-side RTM/error parameters, then `agent.CreateSession(...)` + `session.Start(ctx)`. The result adds `speakers` (names in order).
- `stop(agentId)` ends the session via the SDK; the fallback `v3SessionStopper` calls `client.Sessions.Stop`; 404 and 409 `TaskNotRunning` count as already stopped.

## Agent Defaults (server/agent.go)

| Stage | Vendor           | Config highlights |
| ----- | ---------------- | ----------------- |
| ASR   | `AresSTT` (Agora ASR) | No key. `asr.language: en-US` comes from `TurnDetectionConfig.Language`. |
| LLM   | `OpenAI`, Agora-managed | `Model: gpt-4o-mini` only; `credential.mode: managed`, no key or URL. `agent.instructions` from `buildSystemPrompt(first, second)`, tagged `agent.greeting` from `buildGreeting(first, second)`. |
| TTS   | `GradiumTTS` | `APIKey: $GRADIUM_API_KEY`, `Speakers: [{first, $GRADIUM_VOICE_ID_1 or default}, {second, $GRADIUM_VOICE_ID_2 or default}]`, sent in order as `tts.params.speakers`. No `VoiceID`. |

Speaker names come from `GRADIUM_SPEAKER_1_NAME` / `GRADIUM_SPEAKER_2_NAME` (default Sydney / John). The LLM tags each speaker's words as `{Name}`, Gradium switches voice on each tag, and every reply starts with a tag; either speaker may open. Because the Gradium config has speakers, the SDK starts an ephemeral session with `agora-feature: avatar-actions` (`agentkit.PreviewFeatureGradiumSpeakers`).

Session options: `IdleTimeout: 30`, `MaxDuration: 3600`, `AudioScenario: "chorus"`. v3 always uses RTM for transcripts, state, metrics and errors, so there are no v2 `parameters` or `advanced_features`.

## Why This Shape

- Backend in Go gives a tested production-style host for Agora's Conversational AI calls.
- Next.js rewrites hide backend placement from the browser — `/api/*` is the only URL the client knows.
- Single repo keeps client and backend changes reviewable together while preserving deploy separation.

## Related Deep Dives

- [Managed Agent Config](L2/managed_agent_config.md) — Full `agent.go` chain and tunable fields.
- [Session Lifecycle](L2/session_lifecycle.md) — Detailed client orchestration including renewal.
- [Verification Scripts](L2/verification_scripts.md) — How the contract harness asserts the proxy boundary.
