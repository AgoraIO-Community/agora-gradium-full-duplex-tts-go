---
recipe_version: 0.1.0
recipe_status: experimental
recipe_slug: agora-gradium-full-duplex-tts-go
recipe_name: Agora Gradium Full-Duplex TTS Agent (Go)
extension_points:
  - id: agent.pipeline
    name: cascaded session (Ares ASR, Agora-managed OpenAI LLM, Gradium TTS with two speakers)
  - id: agent.persona
    name: speaker names, voice-agent planning prompt and tagged greeting
  - id: api.routes
    name: Go backend routes exposed through Next rewrites
  - id: ui.conversation
    name: pre-call, conversation, transcript (agent lines labelled Agents), metrics, and microphone UI
  - id: verification.contracts
    name: API, proxy, local Go, backend and client unit-test harnesses
invariants:
  - id: api.browser-paths
    summary: browser code calls /api/* and never the Go backend URL directly
  - id: routing.rewrite-only
    summary: Next rewrites proxy /api/* to Go; no client/app/api route handlers exist
  - id: secrets.server-only
    summary: AGORA_APP_CERTIFICATE and GRADIUM_API_KEY stay on the Go server
  - id: uid.concrete-rtm
    summary: RTM login and renewal use concrete non-zero UIDs
  - id: agent.speaker-tags
    summary: the system prompt makes the LLM start every reply with a {Name} tag and tag every speaker turn; either speaker may open; the greeting is tagged too
  - id: agent.gradium-preview-route
    summary: Gradium Full-Duplex TTS uses Speakers (never VoiceID), so the SDK routes it to the preview endpoint; stop-by-ID uses PreviewRequestOptions(PreviewFeatureGradiumSpeakers)
  - id: client.agent-label
    summary: every agent transcript line is labelled Agents and stripSpeakerTags removes any {Name} tags; speaker-tags.ts and its test stay identical across the Go, Python and Next.js versions of this recipe
  - id: audio.mute-sends-silence
    summary: muting sends silence before releasing the mic so turn detection can end the user's turn
stable_contracts:
  - id: env.required
    summary: AGORA_APP_ID, AGORA_APP_CERTIFICATE, GRADIUM_API_KEY is required by the Go server; GRADIUM_VOICE_ID_1, GRADIUM_VOICE_ID_2, GRADIUM_SPEAKER_1_NAME, GRADIUM_SPEAKER_2_NAME and PORT are optional
  - id: api.config
    summary: GET /api/get_config returns app_id, token, uid, channel_name, and agent_uid
  - id: api.lifecycle
    summary: POST /api/startAgent starts a session and returns agent_id, channel_name and status; POST /api/stopAgent stops it by agentId
  - id: verification.make
    summary: root Make targets are the canonical setup, dev, build, test, and verification interface
---

# Build a Gradium Full-Duplex TTS agent with Agora (Go)

## Goal

Add a voice agent with two assistants to a Go application. In this repo they help the caller plan and brainstorm a voice AI agent. The pipeline is cascaded: Agora's built-in ASR (Ares) transcribes the caller, an Agora-managed OpenAI model writes a reply in which each assistant's words are tagged `{Name}`, and Gradium text-to-speech speaks each part in that assistant's voice. A Go backend issues Agora tokens and starts the agent in an Agora channel through the Agora Go Agent SDK. A browser client joins the same channel over RTC, publishes the microphone, and receives transcripts, agent state and metrics over RTM. The transcript does not say which voice spoke, so the client labels every agent line Agents.

This repo is a complete working example: a Gin backend plus a Next.js client. Gradium Full-Duplex TTS is a preview feature; the SDK routes it to the preview endpoint automatically.

## Stack and prerequisites

- Go 1.23 or newer (`server/go.mod` declares `go 1.23.0`).
- Node.js 22 or newer and pnpm for the example client (`packageManager` is `pnpm@10.23.0`). GNU Make.
- Go SDK: `github.com/AgoraIO/agora-agents-go/v2` v2.21.0 or newer, the first release with `GradiumTTSOptions.Speakers`. Install it in your own app:

  ```bash
  go get github.com/AgoraIO/agora-agents-go/v2@v2.21.0
  ```

- An Agora project with an App ID, an App Certificate and Conversational AI enabled ([Agora Console](https://console.agora.io/)).
- A Gradium API key and two Gradium voice IDs. ASR and LLM are Agora-managed and need no keys.

## Quick start

Run the example:

```bash
agora init my-full-duplex-tts-agent --recipe agora-gradium-full-duplex-tts-go
cd my-full-duplex-tts-agent
# add GRADIUM_API_KEY to server/.env
make setup
make dev
```

`agora init` writes `server/.env` with the Agora App ID and certificate. Without `agora init`, clone `https://github.com/AgoraIO-Community/agora-gradium-full-duplex-tts-go`, `cp server/.env.example server/.env`, then run `agora project env write server/.env` (or `agora quickstart env write .`) and fill in the Gradium values.

| Variable | Required | Description |
| -------- | -------- | ----------- |
| `AGORA_APP_ID` | yes | Agora App ID. |
| `AGORA_APP_CERTIFICATE` | yes | Agora App Certificate. Server-side only. |
| `GRADIUM_API_KEY` | yes | Gradium API key. Server-side only. |
| `GRADIUM_VOICE_ID_1` | no | Gradium voice ID for the first speaker. Defaults to `jtEKaLYNn6iif5PR`. |
| `GRADIUM_VOICE_ID_2` | no | Gradium voice ID for the second speaker. Defaults to `KWJiFWu2O9nMPYcR`. |
| `GRADIUM_SPEAKER_1_NAME` | no | First speaker's name. Defaults to `Sydney`. |
| `GRADIUM_SPEAKER_2_NAME` | no | Second speaker's name. Defaults to `John`. |
| `PORT` | no | Go backend port. Defaults to `8000`. |

The client needs `AGENT_BACKEND_URL` so Next can rewrite `/api/*` to Go; `make dev` sets it to `http://localhost:8000`. Open `http://localhost:3000` and start a conversation.

## Architecture

- [`server/main.go`](../../server/main.go): Gin routes `GET /get_config`, `POST /startAgent`, `POST /stopAgent`, CORS, `.env` loading, and the configuration error response.
- [`server/agent.go`](../../server/agent.go): env validation, token generation, the system prompt and greeting, the cascaded agent, session start and stop, and the preview stop fallback.
- [`client/next.config.ts`](../../client/next.config.ts): rewrites `/api/*` to `AGENT_BACKEND_URL`.
- [`client/src/services/api.ts`](../../client/src/services/api.ts): browser calls to `/api/*`.
- [`client/src/components/LandingPage.tsx`](../../client/src/components/LandingPage.tsx): bootstrap, RTM login and token renewal.
- [`client/src/components/ConversationComponent.tsx`](../../client/src/components/ConversationComponent.tsx): RTC join, `AgoraVoiceAI`, transcript, metrics and microphone.
- [`client/src/lib/speaker-tags.ts`](../../client/src/lib/speaker-tags.ts): the `Agents` label and `stripSpeakerTags`, which removes any `{Name}` tags from agent text.

Flow:

1. The browser calls `GET /api/get_config`. Go returns `app_id`, a token, the user `uid`, a channel name and an `agent_uid`.
2. The browser joins RTC, logs in to RTM with the same token and user UID, subscribes to the channel, and publishes the microphone.
3. The browser calls `POST /api/startAgent`. Go builds the agent and starts a session; the response carries `agent_id`.
4. The agent joins the channel. Transcripts, agent state, metrics and errors reach the browser over RTM.
5. On hangup the browser calls `POST /api/stopAgent` with the `agentId`.

## How the agent is configured

### Generate RTC + RTM tokens

One token from `GenerateConvoAIToken` carries both RTC and RTM privileges. The UID must be concrete and non-zero, because RTM login is bound to it ([`server/agent.go`](../../server/agent.go)):

```go
expiry, err := agentkit.ExpiresInHours(1)
token, err := agentkit.GenerateConvoAIToken(agentkit.GenerateConvoAITokenOptions{
	AppID:          s.appID,
	AppCertificate: s.certificate,
	ChannelName:    channelName,
	UID:            userUID,
	TokenExpire:    expiry,
})
```

Create the SDK client once at startup:

```go
agoraClient := agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
	Area:           option.AreaUS,
	AppID:          appID,
	AppCertificate: certificate,
})
```

### Read the Gradium settings

`gradiumConfigFromEnv` in [`server/agent.go`](../../server/agent.go) requires `GRADIUM_API_KEY` (`missing required Gradium settings: GRADIUM_API_KEY (set it in server/.env)`) and picks the two speakers. Voices default to Sydney (`jtEKaLYNn6iif5PR`) and John (`KWJiFWu2O9nMPYcR`); `GRADIUM_VOICE_ID_1/2` and `GRADIUM_SPEAKER_1/2_NAME` override them, and blank values count as unset. This function is the one place to swap in another source (per-user choice, database, UI picker): the SDK just takes a `speakers` list. Speaker names must differ, and must not contain `{` or `}`. Validate before calling `NewGradiumTTS`, which panics on bad speakers.

### Build and start the agent

```go
first, second := s.speakers[0].Name, s.speakers[1].Name

agent := agentkit.NewAgent(
	s.sessionClient,
	// RTM delivers transcripts, agent state, metrics and errors to the browser.
	agentkit.WithAdvancedFeatures(&agentkit.AdvancedFeatures{
		EnableRtm: &enableRTM,
	}),
	agentkit.WithParameters(&agentkit.SessionParams{
		DataChannel:        &dataChannel, // "rtm"
		EnableErrorMessage: &enableErrorMessage,
		EnableMetrics:      &enableMetrics,
	}),
	// The turn detection language is sent as asr.language.
	agentkit.WithTurnDetectionConfig(&agentkit.TurnDetectionConfig{
		Language: &asrLanguage, // Agora.AsrLanguageEnUs
	}),
).
	WithStt(vendors.NewAresSTT()).
	WithLlm(vendors.NewOpenAI(vendors.OpenAIOptions{
		Model:           "gpt-4o-mini", // Agora-managed: no APIKey, BaseURL or Vendor
		GreetingMessage: buildGreeting(first, second),
		SystemMessages: []map[string]interface{}{
			{"role": "system", "content": buildSystemPrompt(first, second)},
		},
	})).
	WithTts(vendors.NewGradiumTTS(vendors.GradiumTTSOptions{
		APIKey: s.gradiumAPIKey,
		Speakers: []vendors.GradiumSpeaker{
			{Name: "Sydney", VoiceID: voiceID1},
			{Name: "John", VoiceID: voiceID2},
		},
	}))

session := agent.CreateSession(agentkit.CreateSessionOptions{
	Channel:         channelName,
	AgentUID:        strconv.Itoa(agentUID),
	RemoteUIDs:      []string{strconv.Itoa(userUID)},
	EnableStringUID: &enableStringUID, // false
	IdleTimeout:     &idleTimeout,     // 30 seconds
	ExpiresIn:       expiresIn,
})
agentID, err := session.Start(ctx)
```

`enableRTM`, `enableErrorMessage` and `enableMetrics` are `true`, and `dataChannel` is `agentkit.ParametersDataChannel("rtm")`. Keep the returned `agentID`; the client needs it to stop the session. This repo also keeps the `session` in memory, keyed by agent ID.

### The prompt and greeting

The LLM decides who speaks by tagging. `buildSystemPrompt(first, second)` keeps both assistants on helping the caller plan and brainstorm a voice AI agent: its purpose and users, persona and prompt, cascading pipeline or speech-to-speech, vendors and voices, latency and turn-taking, tools and data, and testing and launch. If the caller drifts, they answer in a sentence and steer back, and they do not get pulled into debates. The first is the planner, who turns what the caller wants into a goal, constraints and a next step; the second is the ideas person, who suggests concrete options, an unexpected angle or a friendly counterpoint. Either can speak first. They talk to each other, hand the choice back to the caller, and know a short summary of Agora's Conversational AI Engine. They have no tools or live data, so they point to the Agora documentation instead of inventing prices or limits. The rules:

- Start every reply with a speaker tag and put the speaker's name in braces before each turn, for example `{Sydney} Hi! {John} Hello.`
- Only the two names go in braces; no other braces, square brackets or tags.
- Use only full stops, commas, question marks and exclamation marks; no quotation marks, colons, semicolons, markdown, lists, emoji or symbols. Write numbers, percentages and units as words.
- End with at most one question to the caller.

The greeting is spoken through the TTS, so it is tagged as well: `{Sydney} Hi, I'm Sydney. {John} And I'm John. We help you plan and brainstorm voice agents. What would you like to build?`

`server/testdata/system-prompt.txt` holds the default prompt rendered with Sydney and John. The Python and Next.js versions of this recipe keep a byte-identical copy, and each repo's tests check the builder against it.

### Prompting two voices

The prompt follows Gradium's [full-duplex TTS guidance](https://docs.gradium.ai/guides/full-duplex-tts):

- Short turns, and switch speakers often: one to three sentences, no more than about thirty-five words a turn.
- Every line adds something; no empty agreement.
- Plain punctuation (full stops, commas, question marks and exclamation marks), contractions, and a plain ending.
- Numbers, percentages and units written as words.
- No quoted example phrases in the prompt, because the model tends to repeat them.

Gradium only needs each reply to start with a tag, so either speaker may open. That makes the hand-offs more fluid than always starting with the same voice.

### What the SDK does for you

- `NewAresSTT()` sends `asr.vendor: ares`; the turn detection language becomes `asr.language: en-US`.
- `NewOpenAI` with only `Model` set is Agora-managed. The SDK sends the top-level `preset: openai_gpt_4o_mini` and an `llm` block with the system message and greeting but no key, URL or model. Managed models: `gpt-4o-mini`, `gpt-4.1-mini`, `gpt-5-nano`, `gpt-5-mini`.
- `GradiumTTSOptions.Speakers` is sent in order as `tts.params.speakers: [{name, voice_id}, ...]`. Gradium switches voice at each `{Name}` tag; untagged text at the start of a reply is spoken in the first speaker's voice.
- Because the resolved `tts` block is Gradium with a non-empty `speakers` list, the SDK routes the whole session lifecycle to the preview endpoint with `agentkit.PreviewFeatureGradiumSpeakers`. No headers or extra code are needed for start. Single-voice Gradium (`VoiceID`) stays on production.

To see the exact request without calling Agora, run `cd server && go test -run TestDryRunStartBody -v .`

### Transcripts and the Agents label

Caller transcripts come from Ares. Agent transcripts carry the spoken text, which does not say which voice spoke. The client uses `AgoraVoiceAI.init({ rtcEngine, rtmEngine, renderMode: TranscriptHelperMode.TEXT })` from `agora-agent-client-toolkit`, then listens for `TRANSCRIPT_UPDATED`, `AGENT_STATE_CHANGED`, `AGENT_METRICS`, `MESSAGE_ERROR` and `AGENT_ERROR`, and calls `ai.subscribeMessage(channel)`. Map caller and agent by the actual UIDs, not heuristics.

The agent transcript text does not say which voice spoke, so `QuickstartTranscriptPanel` shows each agent message as one bubble labelled `AGENT_LABEL` (`Agents`). If `{Name}` tags ever appear in the text, `stripSpeakerTags` in `client/src/lib/speaker-tags.ts` removes them, so braces never show:

```ts
stripSpeakerTags('{Sydney} Hi! {John} Hello.') // 'Hi! Hello.'
```

It also hides an unfinished tag at the end of a streaming message and drops stray braces.

### Stop by agent ID

`session.Stop` is tried first. If the in-memory session is gone, for example after a restart, stop by ID. `client.StopAgent` targets production only and does not know preview agents, so call `Agents.Stop` with a ConvoAI token and the preview request options:

```go
token, err := agentkit.GenerateConvoAIToken(agentkit.GenerateConvoAITokenOptions{
	AppID:          p.client.AppID(),
	AppCertificate: p.client.AppCertificate(),
	ChannelName:    "stop",
	UID:            0,
})
opts := append([]option.RequestOption{option.WithToken(token)},
	p.client.PreviewRequestOptions(agentkit.PreviewFeatureGradiumSpeakers)...)
err = p.client.Agents.Stop(ctx, &Agora.StopAgentsRequest{Appid: p.client.AppID(), AgentID: agentID}, opts...)
var apiErr *core.APIError
if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
	return nil // already stopped
}
```

### Client side

1. Fetch `/api/get_config`, then create the RTC client (`mode: "rtc"`) and join with the token, channel and `uid`.
2. Create `new AgoraRTM.RTM(appId, uid)`, `login({ token })`, and `subscribe(channel)` before starting the agent.
3. Publish the microphone track, then call `/api/startAgent` and keep `agent_id`. Mute by sending silence first, then releasing the mic (see Gotchas).
4. Initialize `AgoraVoiceAI` with the RTC and RTM clients and subscribe to the channel.
5. Renew both tokens on `token-privilege-will-expire` with separate RTC and RTM token requests.
6. On hangup, unsubscribe from `AgoraVoiceAI`, leave the channel, and call `/api/stopAgent` with the `agentId`.

## API contract

The browser calls these through Next at `/api/*`. Go serves them without the `/api` prefix.

| Endpoint | Request | Response |
| -------- | ------- | -------- |
| `GET /api/get_config?channel=&uid=` | Both optional. A missing channel gets a generated name; a `uid` of 0 or less gets a random UID. | `{ code, msg, data: { app_id, token, uid, channel_name, agent_uid } }` |
| `POST /api/startAgent` | `{ channelName, rtcUid, userUid }` | `{ code, msg, data: { agent_id, channel_name, status } }` |
| `POST /api/stopAgent` | `{ agentId }` | `{ code, msg }` |

Validation errors return 400 with `{ "detail": "..." }` (empty `channelName`, `rtcUid` or `userUid` at 0 or less, empty `agentId`). If the server is missing configuration, every route returns 500 with `{ "detail": "Service not configured: ..." }` naming what is missing.

## Customize

| Change | Where |
| ------ | ----- |
| Voices | `GRADIUM_VOICE_ID_1` and `GRADIUM_VOICE_ID_2` in `server/.env`, or edit `gradiumConfigFromEnv`. |
| Speaker names | `GRADIUM_SPEAKER_1_NAME` and `GRADIUM_SPEAKER_2_NAME`. The prompt and greeting follow. |
| Personas, topic and rules | `buildSystemPrompt` in `server/agent.go`. Keep the `{Name}` format rules, and update `server/testdata/system-prompt.txt`. |
| Greeting | `buildGreeting` in `server/agent.go`. Keep it tagged. |
| LLM | `managedLLMModel` in `server/agent.go` (another managed model), or `APIKey` + `BaseURL` for BYOK. |
| ASR language | `asrLanguage` in `server/agent.go`. |
| RTM, metrics, idle timeout, expiry | `WithParameters`, `WithAdvancedFeatures` and `CreateSessionOptions` in `server/agent.go`. |
| Request or response fields | `server/main.go`, `client/src/services/api.ts` and `client/scripts/verify-api-contracts.ts`. Change all three together. |
| UI | `client/src/components/`, `client/src/lib/conversation.ts`, `client/src/lib/speaker-tags.ts`, `client/src/types/conversation.ts`. |

Update `server/agent_test.go`, `server/main_test.go` and `client/src/lib/speaker-tags.test.ts` when you change validation, the agent options, the prompt or the tag format.

## Verify

```bash
make fmt
make test            # Go tests and client unit tests
make typecheck-web   # tsc and Biome
make build-backend
make verify-web      # doctor, client tests, API contract checks, Next build
cd server && go vet ./... && go test -count=1 ./...
```

These need no live credentials. For a live check, put your `GRADIUM_API_KEY` in `server/.env`, run `make dev`, open the client, allow the microphone and speak. Both assistants greet you in their own voices, the transcript shows your turns and the agent replies labelled Agents, and ending the call stops the agent.

## Gotchas

- Set `Speakers`, not `VoiceID`. The SDK rejects both together, and a single `VoiceID` leaves the preview route, so the reply is spoken in one voice with the tags stripped or read out.
- Speaker names are case-sensitive, must be unique, and must not contain braces. The names in the prompt must match the names in `Speakers` exactly.
- If you edit the prompt, keep the tag rules. Without tags, the whole reply is spoken by the first speaker.
- The transcript text does not say which voice spoke, so do not try to label agent lines by speaker; the client labels them all Agents.
- Stop-by-ID must use `PreviewRequestOptions(agentkit.PreviewFeatureGradiumSpeakers)` plus a ConvoAI token. `AgoraClient.StopAgent` is production-only and cannot find a preview agent.
- Keep `AGORA_APP_CERTIFICATE` and `GRADIUM_API_KEY` on the server. Never put them in `client/` or `NEXT_PUBLIC_*` variables.
- Managed OpenAI accepts only the supported models and no `BaseURL` or `Vendor`. Pass `APIKey` and `BaseURL` for any other model.
- Tokens: the user UID must be non-zero for RTM. Tokens last one hour in this repo; renew RTC and RTM before expiry.
- `idle_timeout` is 30 seconds here (`IdleTimeout` in `CreateSessionOptions`). It is how long the session may sit idle before the service ends it, so an abandoned call ends on its own. Raise it if quiet pauses should not end the call.
- Do not add `client/app/api/**/route.ts`. Route handlers shadow the rewrites and `make verify` fails.
- `AGENT_BACKEND_URL` must be set for the client, or every `/api/*` call returns 404.
- CORS allows all origins in this demo. Restrict it before exposing the Go service publicly.
- The Conversational AI preview must be reachable from your Agora project. A `503` on join usually means the preview route was dropped.
- A mute control must not stop or unpublish the mic track immediately. Send silence first (`track.setVolume(0)` for about 1.5 s), then call `track.setEnabled(false)` to release the device. Otherwise the user's turn never ends if they mute mid-sentence, because turn detection never hears the pause. Clear the pending release timer on unmute and on unmount. Do not unpublish to mute. See `client/src/components/ConversationComponent.tsx`:

```ts
const MUTE_RELEASE_DELAY_MS = 1500

// mute
track.setVolume(0) // still published, so silence is sent
muteReleaseTimer.current = setTimeout(() => {
  muteReleaseTimer.current = null
  track.setEnabled(false).catch((error) => {
    console.error('Failed to release microphone:', error)
  })
}, MUTE_RELEASE_DELAY_MS)

// unmute (also clear any pending release timer first)
await track.setEnabled(true)
track.setVolume(100)
```

## Related docs

- [L0 repo card](L0_repo_card.md)
- [Setup and commands](L1/01_setup.md)
- [Architecture](L1/02_architecture.md)
- [Code map](L1/03_code_map.md)
- [Conventions](L1/04_conventions.md)
- [Common workflows](L1/05_workflows.md)
- [Interfaces and events](L1/06_interfaces.md)
- [Gotchas](L1/07_gotchas.md)
- [Security](L1/08_security.md)
- [Managed agent config](L1/L2/managed_agent_config.md)
- [Session lifecycle](L1/L2/session_lifecycle.md)
- [Verification scripts](L1/L2/verification_scripts.md)
- [From-scratch bootstrap](L1/L2/from_scratch_bootstrap.md)
