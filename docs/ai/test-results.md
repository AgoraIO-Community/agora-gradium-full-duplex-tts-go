# Test results

Verification record, 2026-12-17.

- Recipe: `agora-gradium-full-duplex-tts-go`
- SDK: Go `github.com/AgoraIO/agora-agents-go/v2` v2.21.0 (pre-release local checkout through the `replace` in `server/go.mod`)
- Update, 2026-12-17: the recipe now builds against the published `github.com/AgoraIO/agora-agents-go/v2` v2.21.0; the `replace` directive is gone from `server/go.mod`

## Automated checks

| Command | Result |
| --- | --- |
| `make fmt` | pass |
| `go vet ./...` (in `server/`) | pass |
| `make test` | pass: Go server tests (including the golden prompt check) and 7 client unit tests (`speaker-tags.test.ts`) |
| `make typecheck-web` | pass (`tsc --noEmit`, Biome) |
| `make build-backend` | pass |
| `make verify-web` | pass |
| `make verify-local-go` | pass |
| `make verify-web-proxy` | pass |

`go test -run TestDryRunStartBody -v .` prints the start request: `asr` ares with `en-US`, `preset: openai_gpt_4o_mini` with no LLM key or URL, `tts` gradium with two `speakers`, sent to the preview base URL with the `PreviewFeatureGradiumSpeakers` gate.

## Startup without Gradium settings

Started the backend with Agora values and no Gradium env. It logged `configuration error: missing required Gradium settings: GRADIUM_API_KEY (set it in server/.env)` and `GET /get_config` returned `500` with the same message.

## Live session

Tested live with a microphone on 2026-12-17, using a real Gradium key:

- Two voices: both hosts spoke in their own Gradium voices.
- The session started and ran on the preview route.
- Issue found: every agent line in the transcript was labelled with the first speaker's name. The transcript text the client receives does not carry the `{Name}` tags, so the client cannot tell which voice spoke. Fixed by labelling every agent line `Agents` and dropping the `speakers` field from the start response.
