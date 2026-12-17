# agora-gradium-two-voice-go

A voice agent with two assistants, Sydney and John, who answer together in two different Gradium voices. It is built with the [Agora Go Agent SDK](https://github.com/AgoraIO/agora-agents-go). A Next.js voice client talks to a Go Gin backend that issues Agora tokens and starts a cascaded agent: Agora's built-in speech recognition, an Agora-managed OpenAI model and Gradium text-to-speech with two speakers. The client shows live transcripts labelled by speaker, agent state and latency metrics over RTM.

Two-voice Gradium is a preview feature. The SDK routes the whole session to the preview endpoint for you, so no extra code or headers are needed.

## Pipeline

| Stage | Vendor | Configured with | Key needed |
| ----- | ------ | --------------- | ---------- |
| Speech recognition | Agora ASR (Ares), `en-US` | `vendors.NewAresSTT()` | no |
| LLM | OpenAI `gpt-4o-mini`, Agora-managed | `vendors.NewOpenAI` with only `Model` set | no |
| Text-to-speech | Gradium, two speakers | `vendors.NewGradiumTTS` with `Speakers` | `GRADIUM_API_KEY` |

## Prerequisites

- Go 1.23+, Node.js 22+, and [pnpm](https://pnpm.io/).
- The [Agora CLI](https://www.npmjs.com/package/agoraio-cli), for the recommended path.
- An Agora project with an App ID, an App Certificate and Conversational AI enabled ([Agora Console](https://console.agora.io/)).
- A Gradium API key and two Gradium voice IDs, one per speaker.
- `github.com/AgoraIO/agora-agents-go/v2` v2.21.0 or later. Earlier versions have no `Speakers` option on `GradiumTTSOptions`.

## Run with the Agora CLI

```bash
curl -fsSL https://raw.githubusercontent.com/AgoraIO/cli/main/install.sh | sh -s -- --add-to-path
agora login
agora init my-two-voice-agent --recipe agora-gradium-two-voice-go
cd my-two-voice-agent
```

`agora init` clones this repository and writes `server/.env` with your Agora App ID and certificate. Add your Gradium API key to `server/.env`:

```bash
GRADIUM_API_KEY=your_gradium_api_key
```

The two assistants, Sydney and John, already have default Gradium voices. Sydney is the planner (organised and warm, opens every reply, reflects back the goal, constraints and next step) and John is the ideas person (inventive and a little playful, builds on Sydney with concrete ideas or a friendly counterpoint); they also talk to each other, then hand the choice back to you. They have no tools or live data, so they plan around that and never invent prices or bookings. See [Environment variables](#environment-variables) to override them.

Then install dependencies and start both processes:

```bash
make setup
make dev
```

Open [http://localhost:3000](http://localhost:3000) and click **Start conversation**. Gin listens on `http://localhost:8000`.

## Run from a manual clone

1. `git clone https://github.com/AgoraIO-Community/agora-gradium-two-voice-go` and `cd agora-gradium-two-voice-go`
2. `cp server/.env.example server/.env`
3. `agora project env write server/.env` (run `agora project use <project>` first, or pass `--project <name-or-id>`), or `agora quickstart env write .`
4. Fill in `GRADIUM_API_KEY` in `server/.env`.

Run `cp` first: `agora project env write` on a clone without an env file writes only the two Agora keys and no Gradium lines.

Then run `make setup`, `make doctor-local` and `make dev`.

## Environment variables

Set these in `server/.env` (template: [`server/.env.example`](server/.env.example)).

| Variable | Required | Default | Description |
| -------- | :------: | ------- | ----------- |
| `AGORA_APP_ID` | yes | | Agora App ID. |
| `AGORA_APP_CERTIFICATE` | yes | | Agora App Certificate. Server-side only. |
| `GRADIUM_API_KEY` | yes | | Gradium API key. Server-side only. |
| `GRADIUM_VOICE_ID_1` | no | `jtEKaLYNn6iif5PR` | Gradium voice ID for the first speaker (flagship, feminine, en-US, joyful and airy). |
| `GRADIUM_VOICE_ID_2` | no | `KWJiFWu2O9nMPYcR` | Gradium voice ID for the second speaker (flagship, masculine, en-US, warm low radio-broadcaster). |
| `GRADIUM_SPEAKER_1_NAME` | no | `Sydney` | Name of the first speaker. It opens every reply. |
| `GRADIUM_SPEAKER_2_NAME` | no | `John` | Name of the second speaker. |
| `PORT` | no | `8000` | Go backend port. |

Voice IDs are not secrets, so the defaults are hard-coded. Empty or whitespace-only values count as unset. Speaker names must differ and must not contain `{` or `}`. If `GRADIUM_API_KEY` is missing, the server still starts, logs `configuration error: missing required Gradium settings: ...`, and every API route returns `500` with the same message.

Voice selection lives in one function, `gradiumConfigFromEnv` in [`server/agent.go`](./server/agent.go). To choose voices another way (a per-user choice, a database, a UI picker), change that function. The SDK just takes a `speakers` list of names and voice IDs.

The client needs `AGENT_BACKEND_URL` so Next rewrites `/api/*` to the Go backend. `make dev` sets it to `http://localhost:8000`. For client-only runs, see `client/.env.local.example`.

## How it works

1. The browser calls `/api/get_config`. Next rewrites it to Go, which returns the app ID, channel, user UID, agent UID and a combined RTC + RTM token.
2. The browser joins RTC, logs in to RTM and publishes the microphone.
3. The browser calls `/api/startAgent`. The backend builds the cascaded agent (Ares ASR, managed OpenAI, two-voice Gradium TTS) and starts a session. The response includes the speaker names.
4. Transcripts, agent state, metrics and errors reach the browser over RTM.
5. `/api/stopAgent` ends the session. If the in-memory session is gone, for example after a restart, the backend stops the agent by ID with the preview request options.

See [ARCHITECTURE.md](./ARCHITECTURE.md) for the request flow and [docs/ai/RECIPE.md](./docs/ai/RECIPE.md) for a guide to adding a two-voice Gradium agent to your own Go app.

## How two voices work

The LLM writes the speaker's name in braces before that speaker's words:

```text
{Sydney} Good question! {John} Short answer: yes.
```

Gradium switches voice at each tag and does not speak the tags. Every reply starts in the first speaker's voice, so untagged text is spoken by the first speaker. The system prompt in [`server/agent.go`](./server/agent.go) is built from the configured names. It tells the LLM to tag every turn, start with the first speaker, keep replies short and spoken, and use no other braces or markdown. The greeting is spoken through the same TTS, so it is tagged too: `{Sydney} Hi, I'm Sydney. {John} And I'm John. We're here to help you plan and brainstorm — what are you working on?`

The agent transcript keeps the tags. The client splits each agent turn with `parseSpeakerSegments` in [`client/src/lib/speaker-tags.ts`](./client/src/lib/speaker-tags.ts) and shows one bubble per speaker, labelled with the name and without the braces.

Sessions whose TTS is Gradium with a `speakers` list use Agora's preview endpoint. The SDK detects this from the start request and routes the session there automatically; single-voice Gradium stays on the production endpoint. Stopping an agent by ID without its session uses `PreviewRequestOptions(agentkit.PreviewFeatureGradiumSpeakers)`, because `AgoraClient.StopAgent` always targets production.

## Muting

Muting sends about 1.5 s of silence before it releases the microphone, so turn detection hears the pause and ends your turn. Stopping the track instantly leaves the turn open, so the agent never answers if you mute mid-sentence. The delay is `MUTE_RELEASE_DELAY_MS` in [`client/src/components/ConversationComponent.tsx`](./client/src/components/ConversationComponent.tsx).

## Verify

```bash
make fmt
make test              # Go tests and client unit tests
make typecheck-web     # tsc and Biome
make build-backend
make verify-web        # doctor, client tests, API contract check, Next build
make verify-local-go   # Next rewrite to a fake Go server
cd server && go test -run TestDryRunStartBody -v .   # print the resolved start request
```

## Deploy

Deploy `client/` and `server/` separately. Set `AGENT_BACKEND_URL` in the Next.js deployment to the public Go backend URL, and keep `AGORA_APP_CERTIFICATE` and `GRADIUM_API_KEY` on the server. A `Dockerfile` for the backend is in the repo root.

## Troubleshooting

- **`make doctor-local` fails:** confirm Go 1.23+ and non-empty values for all five required variables in `server/.env`.
- **`500` with `missing required Gradium settings`:** set the listed variables in `server/.env` and restart the backend.
- **Frontend cannot reach the backend:** confirm the Go service is running and `AGENT_BACKEND_URL` points to it.
- **Agent does not join:** confirm Conversational AI is enabled on the project and the Gradium key and both voice IDs are valid. Two-voice sessions run only on the preview endpoint, so confirm the SDK is v2.21.0 or later.
- **Agent reads the names aloud or uses one voice:** the LLM dropped the `{Name}` tags. Keep the format rules if you edit the system prompt.
- **Still stuck:** run `agora project doctor --deep`.

## License

[MIT](./LICENSE)
