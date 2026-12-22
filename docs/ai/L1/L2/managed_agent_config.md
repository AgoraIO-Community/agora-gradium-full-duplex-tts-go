> **When to Read This:** Load this document when you are changing the agent's prompt, speakers, voices, model selection, session options, or the Gradium Full-Duplex TTS early access (ephemeral session) handling on the Go side.

# Agent Config (Ares ASR → managed OpenAI → Gradium Full-Duplex TTS)

## Where It Lives

All agent configuration is in `server/agent.go`. The browser sends `{ channelName, rtcUid, userUid }` to `POST /startAgent`, which calls `agentService.start(...)`. That function builds an SDK-driven agent and starts a session. `newAgentService` reads the Gradium env once (`gradiumConfigFromEnv`) and fails with `missing required Gradium settings: ...` when the key or a voice ID is missing.

## The Agent Builder Chain

`agentkit.NewAgent` takes functional options. The prompt (`WithInstructions`), greeting (`WithGreeting`) and turn detection language are options on the agent, not on the session. The pipeline is cascaded: ASR, LLM and TTS.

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

- **ASR:** `AresSTT` is Agora's built-in ASR and needs no key. The language comes from `TurnDetectionConfig.Language` and is sent as `asr.language`.
- **LLM:** `NewOpenAI` with only `Model` set runs in Agora-managed mode. The supported managed models are `gpt-4o-mini`, `gpt-4.1-mini`, `gpt-5-nano` and `gpt-5-mini`; the SDK panics if `BaseURL` is set without `APIKey`. On the wire the SDK sends an `llm` block with `credential.mode: managed`, `vendor: openai` and the model, but no key or URL. If you add `Temperature` or `TopP`, use at most one decimal place; the v3 API rejects values such as `0.95`.
- **TTS:** `GradiumTTSOptions.Speakers` is sent in order as `tts.params.speakers`. Untagged text at the start of a reply is spoken by the first speaker; a `{Name}` tag in the LLM output switches voice until the next tag. The prompt asks for a tag at the start of every reply, so either speaker may open. `NewGradiumTTS` panics on empty, blank, duplicate or brace-containing names, and on `VoiceID` set together with `Speakers`; `gradiumConfigFromEnv` checks the names first so misconfiguration is an error, not a panic.
- **Early access:** on `Start`, the SDK sees `tts.vendor: gradium` with a non-empty `speakers` list, starts an ephemeral session (`POST /v1/projects/{appid}/sessions/ephemeral`) and adds `agora-feature: avatar-actions` (`agentkit.PreviewFeatureGradiumSpeakers`). Single-voice Gradium needs no header. `server/go.mod` requires `agora-agents-go/v3` v3.0.0.

## Session Options

`CreateSession` takes the session options struct (the client is already on the agent). `session.Start(ctx)` is called separately and returns the v3 session ID, which the API returns as `agent_id`.

| Option            | Effect                                                                      |
| ----------------- | --------------------------------------------------------------------------- |
| `Channel`         | The RTC channel the agent joins.                                            |
| `AgentUID`        | UID the agent occupies; the backend returns this as `agent_uid` for the web client. |
| `RemoteUIDs`      | Restricts the agent to the requester's UID; prevents cross-channel sniping. |
| `AudioScenario`   | `chorus`, sent as `transport.audio_scenario`.                               |
| `IdleTimeout`     | Seconds of silence before the session ends.                                 |
| `MaxDuration`     | Hard ceiling on session length in seconds (3600), mirrors the 1-hour token. |

v3 always delivers transcripts, agent state, metrics and errors over RTM, so the v2 `DataChannel`, `EnableRtm`, `EnableMetrics`, `EnableErrorMessage` and `EnableStringUID` settings no longer exist.

## Editing Each Surface

### Change the prompt

Edit `buildSystemPrompt(first, second)` in `server/agent.go`; it is sent as `agent.instructions`. The prompt keeps the hosts on planning a voice AI agent. Keep the format rules: a `{Name}` tag at the start of every reply and before each speaker's words, plain punctuation, and no other braces or markdown. Follow Gradium's full-duplex guidance (https://docs.gradium.ai/guides/full-duplex-tts): short turns, frequent switches, each line adds something, numbers as words, and no quoted example phrases. Update `server/testdata/system-prompt.txt` with the new default; `TestSystemPromptMatchesGolden` checks it.

### Change the greeting

Edit `buildGreeting(first, second)`. The cascaded pipeline speaks the greeting through Gradium, so keep it tagged.

### Change the speakers, voices or model

Voices default to Sydney (`jtEKaLYNn6iif5PR`) and John (`KWJiFWu2O9nMPYcR`). Set `GRADIUM_VOICE_ID_1` / `GRADIUM_VOICE_ID_2` to override them, or change `gradiumConfigFromEnv` to pick voices another way (per-user choice, database, UI picker) and `GRADIUM_SPEAKER_1_NAME` / `GRADIUM_SPEAKER_2_NAME` for the names. Change `managedLLMModel` to another managed model, or pass `APIKey` and `BaseURL` for BYOK.

### Session-Level Tuning

- Lower `IdleTimeout` (e.g. 15) for short demos. It is a pointer field (`&idleTimeout`).
- Raise or lower `MaxDuration` (`&maxDuration`, seconds) together with the client token lifetime.
- There is no data channel, error message or metrics setting: v3 always delivers these over RTM (see above). Agent behaviour is set with the `agentkit.NewAgent(...)` options in `agent()`, not in `CreateSessionOptions`.

## Response Contract

`startAgent` returns:

```json
{
  "code": 0,
  "msg": "success",
  "data": {
    "agent_id": "string",
    "channel_name": "string",
    "status": "started"
  }
}
```

The client stores `agent_id` in `agoraData` and passes it to `/api/stopAgent`. The response carries no speaker names: the transcript does not say which voice spoke, so the client labels every agent line `Agents`.

Stop is best-effort from the browser perspective: `LandingPage` catches and logs stop failures. On the server, `agentService.stop` tries `session.Stop(ctx)` on the in-memory session first (mutex-protected), then falls back to `v3SessionStopper`, which calls `client.Sessions.Stop` (`sessions/{id}:stop`). A 404 or a 409 `TaskNotRunning`/`TaskConflict` is treated as already stopped.

## Verification

`server/main_test.go` exercises:

- `newAgentService` Agora env requirement.
- Routes returning `500` with the configuration error when the service failed to initialize.
- `generateConfig` UID generation behavior.
- `start` / `stop` validation behavior.

`server/agent_test.go` covers the Gradium key error, default and overridden voices and names (blank counts as unset), invalid names, the prompt (against `testdata/system-prompt.txt`) and greeting, and uses a local Platform API stub (`AGORA_AGENTS_V3_BASE_URL`) to assert the start body (`asr` ares + en-US, the managed LLM with no key or URL, `tts.params.speakers` in order with no `voice_id`, no v2-only fields), the ephemeral path and `avatar-actions` header, and stop by session ID with 409 `TaskNotRunning` as already stopped. `TestDryRunStartBody` logs the full body: `go test -run TestDryRunStartBody -v .`

After editing `agent.go`, run `make fmt && make verify-backend`.

## Failure Modes

| Symptom                                              | Cause                                                                  |
| ---------------------------------------------------- | ---------------------------------------------------------------------- |
| `500 Service not configured: missing required Gradium settings` | Missing `GRADIUM_API_KEY`. |
| `500 Service not properly configured`                | Missing Agora env vars in `server/.env`.                               |
| Agent joins but never speaks                         | Wrong `GRADIUM_API_KEY` or voice IDs.                                  |
| One voice only, or names read aloud                  | The LLM dropped the `{Name}` tags; restore the prompt's format rules.  |
| Agent state stuck in `IDLE`                          | RTM subscribed before login, or the client is not subscribed to the channel. |
| Metrics events missing                               | RTM login failed or the client is not subscribed to the channel, or the service emitted no metrics for that turn. |
| Build fails: `unknown field`                         | SDK version mismatch; run `go mod tidy` and check `server/go.mod`.      |

## See Also

- [Back to Architecture](../02_architecture.md)
- [Back to Workflows](../05_workflows.md)
- [Session Lifecycle](session_lifecycle.md)
