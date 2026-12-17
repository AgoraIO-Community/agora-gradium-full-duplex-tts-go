# Test results

Verification record, 2026-12-17.

- Recipe: `agora-gradium-two-voice-go`
- SDK: Go `github.com/AgoraIO/agora-agents-go/v2` v2.21.0 (pre-release local checkout through the `replace` in `server/go.mod`)

## Automated checks

| Command | Result |
| --- | --- |
| `make fmt` | pass |
| `go vet ./...` (in `server/`) | pass |
| `make test` | pass: Go server tests and 9 client unit tests (`speaker-tags.test.ts`) |
| `make typecheck-web` | pass (`tsc --noEmit`, Biome) |
| `make build-backend` | pass |
| `make verify-web` | pass |
| `make verify-local-go` | pass |
| `make verify-web-proxy` | pass |

`go test -run TestDryRunStartBody -v .` prints the start request: `asr` ares with `en-US`, `preset: openai_gpt_4o_mini` with no LLM key or URL, `tts` gradium with two `speakers`, sent to the preview base URL with the `PreviewFeatureGradiumSpeakers` gate.

## Startup without Gradium settings

Started the backend with Agora values and no Gradium env. It logged `configuration error: missing required Gradium settings: GRADIUM_API_KEY, GRADIUM_VOICE_ID_1, GRADIUM_VOICE_ID_2 (set them in server/.env)` and `GET /get_config` returned `500` with the same message.

## Live session

Not run yet: no live two-voice session has been tested with a real Gradium key.
