# agora-gradium-full-duplex-tts-go

A voice agent with two assistants, Sydney and John, who help you plan and brainstorm a voice AI agent of your own, talking together in two different Gradium voices. It is built with the [Agora Go Agent SDK](https://github.com/AgoraIO/agora-agents-go). A Next.js voice client talks to a Go Gin backend that issues Agora tokens and starts a cascaded agent: Agora's built-in speech recognition, an Agora-managed OpenAI model and Gradium text-to-speech with two speakers. The client shows live transcripts, agent state and latency metrics over RTM.

This recipe uses the Agora Conversational AI **v3** platform (`https://agents.api.agora.io`) through `github.com/AgoraIO/agora-agents-go/v3`. Gradium with a speakers list is an early access feature: the SDK runs it as an ephemeral session and adds the `agora-feature: avatar-actions` header for you, so no extra code or headers are needed. The v2 version of this recipe is on the [`v2` branch](https://github.com/AgoraIO-Community/agora-gradium-full-duplex-tts-go/tree/v2).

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
- `github.com/AgoraIO/agora-agents-go/v3` v3.0.0 (`server/go.mod`). The module path is `github.com/AgoraIO/agora-agents-go/v3`.

## Run with the Agora CLI

```bash
curl -fsSL https://raw.githubusercontent.com/AgoraIO/cli/main/install.sh | sh -s -- --add-to-path
agora login
agora init my-full-duplex-tts-agent --recipe agora-gradium-full-duplex-tts-go
cd my-full-duplex-tts-agent
```

`agora init` clones this repository and writes `server/.env` with your Agora App ID and certificate. Add your Gradium API key to `server/.env`:

```bash
GRADIUM_API_KEY=your_gradium_api_key
```

The two assistants, Sydney and John, already have default Gradium voices. They help you plan a voice AI agent: what it is for, its persona and prompt, a cascading pipeline or a speech-to-speech model, vendors and voices, latency and turn-taking, tools, and testing. Sydney is the planner (organised and warm, turns what you want into a goal, constraints and a next step) and John is the ideas person (inventive and a little playful, suggests concrete options or a friendly counterpoint). Either of them can speak first. They talk to each other in short turns, then hand the choice back to you. They have no tools or live data, so they never invent prices or limits and point you to the Agora documentation instead. See [Environment variables](#environment-variables) to override them.

Then install dependencies and start both processes:

```bash
make setup
make dev
```

Open [http://localhost:3000](http://localhost:3000) and click **Start conversation**. Gin listens on `http://localhost:8000`.

## Run from a manual clone

1. `git clone https://github.com/AgoraIO-Community/agora-gradium-full-duplex-tts-go` and `cd agora-gradium-full-duplex-tts-go`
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
| `GRADIUM_SPEAKER_1_NAME` | no | `Sydney` | Name of the first speaker. |
| `GRADIUM_SPEAKER_2_NAME` | no | `John` | Name of the second speaker. |
| `PORT` | no | `8000` | Go backend port. |

Voice IDs are not secrets, so the defaults are hard-coded. Empty or whitespace-only values count as unset. Speaker names must differ and must not contain `{` or `}`. If `GRADIUM_API_KEY` is missing, the server still starts, logs `configuration error: missing required Gradium settings: ...`, and every API route returns `500` with the same message.

Voice selection lives in one function, `gradiumConfigFromEnv` in [`server/agent.go`](./server/agent.go). To choose voices another way (a per-user choice, a database, a UI picker), change that function. The SDK just takes a `speakers` list of names and voice IDs.

The client needs `AGENT_BACKEND_URL` so Next rewrites `/api/*` to the Go backend. `make dev` sets it to `http://localhost:8000`. For client-only runs, see `client/.env.local.example`.

## How it works

1. The browser calls `/api/get_config`. Next rewrites it to Go, which returns the app ID, channel, user UID, agent UID and a combined RTC + RTM token.
2. The browser joins RTC, logs in to RTM and publishes the microphone.
3. The browser calls `/api/startAgent`. The backend builds the cascaded agent (Ares ASR, managed OpenAI, Gradium Full-Duplex TTS) and starts a session. The response carries the agent ID.
4. Transcripts, agent state, metrics and errors reach the browser over RTM.
5. `/api/stopAgent` ends the session. If the in-memory session is gone, for example after a restart, the backend stops it by ID with `client.Sessions.Stop`. A session that has already ended (`404`, or `409 TaskNotRunning`) counts as stopped.

See [ARCHITECTURE.md](./ARCHITECTURE.md) for the request flow and [docs/ai/RECIPE.md](./docs/ai/RECIPE.md) for a guide to adding a Gradium Full-Duplex TTS agent to your own Go app.

## How two voices work

The LLM writes the speaker's name in braces before that speaker's words:

```text
{Sydney} Good question! {John} Short answer: yes.
```

Gradium switches voice at each tag and does not speak the tags. Untagged text is spoken in the first speaker's voice, so the prompt asks for a tag at the start of every reply. Either assistant can open, whoever has the most useful thing to say, which keeps the hand-offs natural. The system prompt in [`server/agent.go`](./server/agent.go) is built from the configured names. It keeps the assistants on planning your voice agent, tells the LLM to tag every turn, and asks for short spoken turns with plain punctuation and no other braces or markdown. The greeting is spoken through the same TTS, so it is tagged too: `{Sydney} Hi, I'm Sydney. {John} And I'm John. We help you plan and brainstorm voice agents. What would you like to build?`

The transcript text the client receives does not say which voice spoke, so the client labels every agent line **Agents**. `stripSpeakerTags` in [`client/src/lib/speaker-tags.ts`](./client/src/lib/speaker-tags.ts) removes any `{Name}` tags that do reach the client, so braces never show.

### Prompting two voices

The prompt follows Gradium's [full-duplex TTS guidance](https://docs.gradium.ai/guides/full-duplex-tts). Keep these in mind if you edit it:

- Keep turns short and switch speakers often: one to three sentences, no more than about thirty-five words a turn.
- Make every line add something. A reply that only agrees sounds empty when spoken.
- Use plain punctuation (full stops, commas, question marks and exclamation marks), contractions, and a plain ending.
- Write numbers, percentages and units as words.
- Avoid quoted example phrases in the prompt, because the model tends to repeat them word for word.
- Give the hosts a clear identity. The prompt tells them to introduce themselves by name and role when asked, lets the host the caller names answer first, and reminds them that earlier replies may appear in the history without the name tags.
- Let them explain the demo. Whenever the caller asks who they are, how they work or how the demo is built, they describe the setup: Ares speech recognition, the Agora-managed OpenAI model writing tagged turns, Gradium Full-Duplex TTS, the Agora Agents SDK server, and RTM transcripts.
- Teach them about the voice model. The prompt includes a short factual summary of Gradium's Full-Duplex TTS (released December 17, 2026): it generates the whole conversation together so the voices hear each other, supports two or three speakers with natural gaps, overlaps and reactions, and streams audio as it is generated. Callers can ask about it without being sent to the docs. See Gradium's [launch post](https://gradium.ai/blog/full-duplex-tts-dec-2026).

Gradium with a `speakers` list is an early access feature. The SDK detects it in the pipeline, starts an ephemeral session (`POST /v1/projects/{appid}/sessions/ephemeral`) and adds `agora-feature: avatar-actions` (`agentkit.PreviewFeatureGradiumSpeakers`). It refuses to save this pipeline as a reusable agent. Single-voice Gradium (`VoiceID`) is generally available and needs no header. Stopping by ID uses the normal `client.Sessions.Stop` call; no header is needed after start.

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
- **Agent does not join:** confirm Conversational AI is enabled on the project and the Gradium key and both voice IDs are valid. Gradium Full-Duplex TTS sessions must be ephemeral sessions with the `avatar-actions` feature, so confirm the SDK is `agora-agents-go/v3` v3.0.0 or later and that the project has early access.
- **Agent reads the names aloud or uses one voice:** the LLM dropped the `{Name}` tags. Keep the format rules if you edit the system prompt.
- **Every agent line is labelled Agents:** this is expected. The transcript does not say which voice spoke.
- **Still stuck:** run `agora project doctor --deep`.

## License

[MIT](./LICENSE)
