> **When to Read This:** Load this document when you are changing the agent's prompt, speakers, voices, model selection, session options, or the two-voice Gradium preview routing on the Go side.

# Agent Config (Ares ASR → managed OpenAI → two-voice Gradium TTS)

## Where It Lives

All agent configuration is in `server/agent.go`. The browser sends `{ channelName, rtcUid, userUid }` to `POST /startAgent`, which calls `agentService.start(...)`. That function builds an SDK-driven agent and starts a session. `newAgentService` reads the Gradium env once (`gradiumConfigFromEnv`) and fails with `missing required Gradium settings: ...` when the key or a voice ID is missing.

## The Agent Builder Chain

`agentkit.NewAgent` takes functional options. `AdvancedFeatures`, `Parameters` and the turn detection language are options on the agent, not on the session. The pipeline is cascaded: ASR, LLM and TTS.

```go
first, second := s.speakers[0].Name, s.speakers[1].Name

agent := agentkit.NewAgent(
    s.sessionClient,
    agentkit.WithAdvancedFeatures(&agentkit.AdvancedFeatures{
        EnableRtm: &enableRTM, // true
    }),
    agentkit.WithParameters(&agentkit.SessionParams{
        DataChannel:        &dataChannel,        // "rtm"
        EnableErrorMessage: &enableErrorMessage, // true
        EnableMetrics:      &enableMetrics,      // true
    }),
    agentkit.WithTurnDetectionConfig(&agentkit.TurnDetectionConfig{
        Language: &asrLanguage, // en-US, sent as asr.language
    }),
).
    WithStt(vendors.NewAresSTT()).
    WithLlm(vendors.NewOpenAI(vendors.OpenAIOptions{
        Model:           managedLLMModel, // "gpt-4o-mini"
        GreetingMessage: buildGreeting(first, second),
        SystemMessages:  []map[string]interface{}{{"role": "system", "content": buildSystemPrompt(first, second)}},
    })).
    WithTts(vendors.NewGradiumTTS(vendors.GradiumTTSOptions{
        APIKey:   s.gradiumAPIKey, // GRADIUM_API_KEY
        Speakers: s.speakers,      // [{Sydney, GRADIUM_VOICE_ID_1 or default}, {John, GRADIUM_VOICE_ID_2 or default}]
    }))
```

- **ASR:** `AresSTT` is Agora's built-in ASR and needs no key. The language comes from `TurnDetectionConfig.Language` and is sent as `asr.language`.
- **LLM:** `NewOpenAI` with only `Model` set runs in Agora-managed mode. The supported managed models are `gpt-4o-mini`, `gpt-4.1-mini`, `gpt-5-nano` and `gpt-5-mini`; the SDK panics if `BaseURL` or `Vendor` is set without `APIKey`. On the wire the SDK sends the top-level `preset: openai_gpt_4o_mini` and an `llm` block with no key, URL or model.
- **TTS:** `GradiumTTSOptions.Speakers` is sent in order as `tts.params.speakers`. Untagged text at the start of a reply is spoken by the first speaker; a `{Name}` tag in the LLM output switches voice until the next tag. The prompt asks for a tag at the start of every reply, so either speaker may open. `NewGradiumTTS` panics on empty, blank, duplicate or brace-containing names, and on `VoiceID` set together with `Speakers`; `gradiumConfigFromEnv` checks the names first so misconfiguration is an error, not a panic.
- **Preview routing:** on `Start`, the SDK sees `tts.vendor: gradium` with a non-empty `speakers` list and binds the session to the preview endpoint with `agentkit.PreviewFeatureGradiumSpeakers`. Single-voice Gradium stays on production. `server/go.mod` requires v2.21.0, the first SDK release with this; a local `replace` stands in until it is published.

## Session Options

`CreateSession` takes the `AgoraClient` as its first argument, then the session options struct. `session.Start(ctx)` is called separately and returns the `agentID`.

```go
session := agent.CreateSession(s.sessionClient, agentkit.CreateSessionOptions{
    Channel:         channelName,
    AgentUID:        strconv.Itoa(agentUID),
    RemoteUIDs:      []string{strconv.Itoa(userUID)},
    EnableStringUID: &enableStringUID,  // false
    IdleTimeout:     &idleTimeout,      // 30
    ExpiresIn:       expiresIn,
})

agentID, err := session.Start(ctx)
```

| Option            | Effect                                                                      |
| ----------------- | --------------------------------------------------------------------------- |
| `Channel`         | The RTC channel the agent joins.                                            |
| `AgentUID`        | UID the agent occupies; the backend returns this as `agent_uid` for the web client. |
| `RemoteUIDs`      | Restricts the agent to the requester's UID; prevents cross-channel sniping. |
| `EnableStringUID` | `false` keeps UIDs numeric for both RTC and RTM.                            |
| `IdleTimeout`     | Seconds of silence before the session ends.                                 |
| `ExpiresIn`       | Hard ceiling on session length, mirrors the 1-hour token.                   |

`DataChannel`, `EnableRtm`, and `EnableErrorMessage` are **not** session options — they live on the agent via `agentkit.WithAdvancedFeatures` and `agentkit.WithParameters`.

## Editing Each Surface

### Change the prompt

Edit `buildSystemPrompt(first, second)` in `server/agent.go`; it is sent as the LLM system message. The prompt keeps the hosts on planning a voice AI agent. Keep the format rules: a `{Name}` tag at the start of every reply and before each speaker's words, plain punctuation, and no other braces or markdown. Follow Gradium's full-duplex guidance (https://docs.gradium.ai/guides/full-duplex-tts): short turns, frequent switches, each line adds something, numbers as words, and no quoted example phrases. Update `server/testdata/system-prompt.txt` with the new default; `TestSystemPromptMatchesGolden` checks it.

### Change the greeting

Edit `buildGreeting(first, second)`. The cascaded pipeline speaks the greeting through Gradium, so keep it tagged.

### Change the speakers, voices or model

Voices default to Sydney (`jtEKaLYNn6iif5PR`) and John (`KWJiFWu2O9nMPYcR`). Set `GRADIUM_VOICE_ID_1` / `GRADIUM_VOICE_ID_2` to override them, or change `gradiumConfigFromEnv` to pick voices another way (per-user choice, database, UI picker) and `GRADIUM_SPEAKER_1_NAME` / `GRADIUM_SPEAKER_2_NAME` for the names. Change `managedLLMModel` to another managed model, or pass `APIKey` and `BaseURL` for BYOK.

### Session-Level Tuning

- Lower `IdleTimeout` (e.g. 15) for short demos. It is a pointer field (`&idleTimeout`).
- `DataChannel`, `EnableErrorMessage`, and `EnableMetrics` are set via `agentkit.WithParameters(&agentkit.SessionParams{...})` on the agent, not in `CreateSessionOptions`.
- Switch `DataChannel` to `"sct"` only if you are not relying on RTM transcripts or the current RTM event handlers.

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

Stop is best-effort from the browser perspective: `LandingPage` catches and logs stop failures. On the server, `agentService.stop` tries `session.Stop(ctx)` on the in-memory session first (mutex-protected), then falls back to `previewStopper`, which calls `Agents.Stop` with `PreviewRequestOptions(PreviewFeatureGradiumSpeakers)` and a ConvoAI token (`AgoraClient.StopAgent` is production-only and cannot stop preview agents). A 404 is treated as already stopped.

## Verification

`server/main_test.go` exercises:

- `newAgentService` Agora env requirement.
- Routes returning `500` with the configuration error when the service failed to initialize.
- `generateConfig` UID generation behavior.
- `start` / `stop` validation behavior.

`server/agent_test.go` covers the Gradium key error, default and overridden voices and names (blank counts as unset), invalid names, the prompt (against `testdata/system-prompt.txt`) and greeting, and uses a recording HTTP client to assert the start body (`asr` ares + en-US, the managed LLM preset with no key or URL, `tts.params.speakers` in order with no `voice_id`), the preview base URL and `PreviewFeatureGradiumSpeakers` gate on start and stop, and the 404-as-stopped stop behavior. `TestDryRunStartBody` logs the full body: `go test -run TestDryRunStartBody -v .`

After editing `agent.go`, run `make fmt && make verify-backend`.

## Failure Modes

| Symptom                                              | Cause                                                                  |
| ---------------------------------------------------- | ---------------------------------------------------------------------- |
| `500 Service not configured: missing required Gradium settings` | Missing `GRADIUM_API_KEY`. |
| `500 Service not properly configured`                | Missing Agora env vars in `server/.env`.                               |
| Agent joins but never speaks                         | Wrong `GRADIUM_API_KEY` or voice IDs.                                  |
| One voice only, or names read aloud                  | The LLM dropped the `{Name}` tags; restore the prompt's format rules.  |
| Agent state stuck in `IDLE`                          | `EnableRtm` is `false` in `WithAdvancedFeatures`, or RTM subscribed before login. |
| Metrics events missing                               | `EnableMetrics` is not true, `DataChannel` is not `"rtm"`, or the service did not emit metrics. |
| Build fails: `unknown field`                         | SDK version mismatch; run `go mod tidy` and check `server/go.mod`.      |

## See Also

- [Back to Architecture](../02_architecture.md)
- [Back to Workflows](../05_workflows.md)
- [Session Lifecycle](session_lifecycle.md)
