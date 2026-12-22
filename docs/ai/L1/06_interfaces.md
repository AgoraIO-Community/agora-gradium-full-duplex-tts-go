# 06 Interfaces

> Boundary contracts: Gin routes, Next rewrites, environment variables, and agent payload.

## Go Backend Routes

`server/main.go` registers these on a Gin router:

| Path           | Method | Request                                                         | Success (200)                                                                                | Errors                                                  |
| -------------- | ------ | --------------------------------------------------------------- | -------------------------------------------------------------------------------------------- | ------------------------------------------------------- |
| `/get_config`  | GET    | Query: optional `channel`, optional `uid`                       | `{ "code": 0, "msg": "success", "data": { app_id, token, uid, channel_name, agent_uid } }`   | `400` invalid uid; `500` `service == nil`; `toHTTPError` |
| `/startAgent`  | POST   | JSON `{ channelName, rtcUid, userUid }` (`startAgentRequest`)   | `{ "code": 0, "msg": "success", "data": { agent_id, channel_name, status } }`                | `400` invalid JSON or validation error; `500` other service errors |
| `/stopAgent`   | POST   | JSON `{ agentId }` (`stopAgentRequest`)                          | `{ "code": 0, "msg": "success" }`                                                            | `400` invalid JSON or validation error; `500` other service errors |

All routes go through `cors.New(...)` with `AllowAllOrigins: true` and methods `GET`/`POST`/`OPTIONS`.

`generateConfig` treats missing, zero, and negative UIDs as "generate a random user UID" and returns the generated value. This keeps the single RTC+RTM token usable for RTM, where `0` is not a valid login subject.

Error responses use `{ "detail": "..." }`, not the success envelope.

## Next.js Rewrites

`client/next.config.ts` registers these only when `AGENT_BACKEND_URL` is set:

| Source              | Destination                                  |
| ------------------- | -------------------------------------------- |
| `/api/get_config`   | `${AGENT_BACKEND_URL}/get_config`             |
| `/api/startAgent`   | `${AGENT_BACKEND_URL}/startAgent`             |
| `/api/stopAgent`    | `${AGENT_BACKEND_URL}/stopAgent`              |

`verify-api-contracts.ts` asserts that no `client/app/api/**/route.ts` files exist. Adding one would create a competing handler in front of the rewrite — don't.

## Environment Variables

| Scope                | Variable                                  |
| -------------------- | ----------------------------------------- |
| Go server (required) | `AGORA_APP_ID`, `AGORA_APP_CERTIFICATE`, `GRADIUM_API_KEY` |
| Go server (optional) | `GRADIUM_VOICE_ID_1` (`jtEKaLYNn6iif5PR`), `GRADIUM_VOICE_ID_2` (`KWJiFWu2O9nMPYcR`), `GRADIUM_SPEAKER_1_NAME` (Sydney), `GRADIUM_SPEAKER_2_NAME` (John), `PORT` |
| Next build           | `AGENT_BACKEND_URL`                       |
| Browser              | `NEXT_PUBLIC_AGENT_UID` (optional override) |

`AGENT_BACKEND_URL` is a Next **server**-time env var (used inside `next.config.ts`), not a `NEXT_PUBLIC_*` value — do not prefix it.

## Token Shape

`generateConfig` returns:

```json
{
  "app_id": "string",
  "token": "string",                // built by agentkit.GenerateClientToken (RTC + RTM)
  "uid": "string",                  // serialized number
  "channel_name": "string",
  "agent_uid": "string"
}
```

Token expiry is `agentkit.ExpiresInHours(1)`. The same token grants RTC and RTM privileges.

## Agent Payload (Ares ASR → managed OpenAI → Gradium Full-Duplex TTS)

The v3 SDK detects the Gradium `speakers` list and starts an ephemeral session (`POST /v1/projects/{appid}/sessions/ephemeral`) with `agora-feature: avatar-actions` (`agentkit.PreviewFeatureGradiumSpeakers`). The Go server does not POST a hand-written JSON payload to Agora — it uses the SDK builder chain in `server/agent.go`:

```go
first, second := s.speakers[0].Name, s.speakers[1].Name

agent := agentkit.NewAgent(
    s.sessionClient,
    agentkit.WithInstructions(buildSystemPrompt(first, second)), // agent.instructions
    agentkit.WithGreeting(buildGreeting(first, second)),         // agent.greeting.text, tagged
    agentkit.WithTurnDetectionConfig(&agentkit.TurnDetectionConfig{
        Language: &asrLanguage, // en-US, sent as asr.language
    }),
).
    WithStt(vendors.NewAresSTT()).
    WithLlm(vendors.NewOpenAI(vendors.OpenAIOptions{
        Model: managedLLMModel, // "gpt-4o-mini", Agora-managed: no APIKey/BaseURL
    })).
    WithTts(vendors.NewGradiumTTS(vendors.GradiumTTSOptions{
        APIKey:   s.gradiumAPIKey, // GRADIUM_API_KEY
        Speakers: s.speakers,      // [{Name, VoiceID}] from GRADIUM_SPEAKER_n_NAME / GRADIUM_VOICE_ID_n
    }))

session := agent.CreateSession(agentkit.CreateSessionOptions{
    Channel:       channelName,
    AgentUID:      strconv.Itoa(agentUID),
    RemoteUIDs:    []string{strconv.Itoa(userUID)},
    IdleTimeout:   &idleTimeout,   // 30 seconds
    MaxDuration:   &maxDuration,   // 3600 seconds
    AudioScenario: "chorus",       // transport.audio_scenario
})
sessionID, err := session.Start(ctx) // returned to the browser as agent_id
```

Resolved start body (abridged; print the full one with `cd server && go test -run TestDryRunStartBody -v .`):

```json
POST /v1/projects/{appid}/sessions/ephemeral
agora-feature: avatar-actions

{
  "agent": {
    "instructions": "...",
    "greeting": { "mode": "text", "text": "{Sydney} Hi, I'm Sydney. {John} And I'm John. We help you plan and brainstorm voice agents. What would you like to build?" },
    "pipeline": {
      "mode": "cascaded",
      "asr": { "vendor": "ares", "language": "en-US", "credential": { "mode": "managed" } },
      "llm": { "vendor": "openai", "style": "openai", "model": "gpt-4o-mini", "credential": { "mode": "managed" } },
      "tts": { "vendor": "gradium", "credential": { "mode": "byok", "fields": { "api_key": "..." } }, "params": { "speakers": [{ "name": "Sydney", "voice_id": "..." }, { "name": "John", "voice_id": "..." }] } }
    }
  },
  "transport": { "type": "rtc", "channel": "...", "uid": "...", "subscribe_uids": ["..."], "audio_scenario": "chorus", "token": "..." },
  "lifecycle": { "idle_timeout_ms": 30000, "max_duration_ms": 3600000 }
}
```

## Agent Transcript Label (Client-Side)

The agent transcript text does not say which voice spoke, so `QuickstartTranscriptPanel` labels every agent line `AGENT_LABEL` (`Agents`). `client/src/lib/speaker-tags.ts` also exports `stripSpeakerTags(text)`, which removes any `{Name}` tags, an unfinished trailing tag such as `{Jo` while streaming, and stray braces, then collapses whitespace. The file and its test are identical in the Go, Python and Next.js versions of this recipe.

## RTM Event Shapes (Client-Side)

`AgoraVoiceAI` emits these toolkit events:

- `TRANSCRIPT_UPDATED` — `{ uid, text, status, timestamp }[]`
- `AGENT_STATE_CHANGED` — `AgentState`
- `AGENT_METRICS` — `{ type, name, value, timestamp }`
- `MESSAGE_ERROR` — `{ module, code, message, send_ts }`
- `MESSAGE_SAL_STATUS` — `{ status, timestamp }`
- `AGENT_ERROR` — SDK error info

`ConversationComponent.tsx` also attaches a raw RTM `message` listener as a fallback for the same `message.error` / `message.sal_status` JSON payloads.

## Internal Types

| Type                          | Lives in                                       | Notes                                            |
| ----------------------------- | ---------------------------------------------- | ------------------------------------------------ |
| `startAgentRequest`           | `server/main.go`                               | `channelName`, `rtcUid`, `userUid`               |
| `stopAgentRequest`            | `server/main.go`                               | `agentId`                                        |
| `configData`                  | `server/agent.go`                              | snake_case JSON tags                              |
| `startAgentResult`            | `server/agent.go`                              | `agent_id` (v3 session ID), `channel_name`, `status` |
| `AgoraTokenData`              | `client/src/types/conversation.ts`             | Used by `LandingPage` + `ConversationComponent`  |
| `AgoraRenewalTokens`          | `client/src/types/conversation.ts`             | Renewal handler payload                          |
| `ConversationComponentProps`  | `client/src/types/conversation.ts`             | Includes RTM client + data                        |

## Related Deep Dives

- [Managed Agent Config](L2/managed_agent_config.md) — Detailed field reference.
- [Verification Scripts](L2/verification_scripts.md) — How the contracts above are enforced in CI.
