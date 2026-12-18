package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/AgoraIO/agora-agents-go/v2/agentkit"
	"github.com/AgoraIO/agora-agents-go/v2/agentkit/vendors"
	"github.com/AgoraIO/agora-agents-go/v2/option"
)

type recordedRequest struct {
	Method  string
	URL     string
	Feature string
	Body    map[string]interface{}
}

// recordingHTTPClient captures requests (after the SDK's preview gate wrapper
// has set its header) and replies with a canned JSON body.
type recordingHTTPClient struct {
	mu       sync.Mutex
	requests []recordedRequest
	status   int
	response string
}

func (c *recordingHTTPClient) Do(req *http.Request) (*http.Response, error) {
	rec := recordedRequest{
		Method:  req.Method,
		URL:     req.URL.String(),
		Feature: req.Header.Get(agentkit.PreviewFeatureHeader),
	}
	if req.Body != nil {
		raw, _ := io.ReadAll(req.Body)
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &rec.Body)
		}
	}
	c.mu.Lock()
	c.requests = append(c.requests, rec)
	c.mu.Unlock()

	status := c.status
	if status == 0 {
		status = http.StatusOK
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(c.response)),
		Request:    req,
	}, nil
}

func newTestClient(httpClient *recordingHTTPClient) *agentkit.AgoraClient {
	return agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
		Area:           option.AreaUS,
		AppID:          strings.Repeat("a", 32),
		AppCertificate: strings.Repeat("b", 32),
		HTTPClient:     httpClient,
	})
}

func setAgoraEnv(t *testing.T) {
	t.Helper()
	t.Setenv("AGORA_APP_ID", strings.Repeat("a", 32))
	t.Setenv("AGORA_APP_CERTIFICATE", strings.Repeat("b", 32))
}

func setGradiumEnv(t *testing.T) {
	t.Helper()
	t.Setenv("GRADIUM_API_KEY", "gradium-key")
	t.Setenv("GRADIUM_VOICE_ID_1", "")
	t.Setenv("GRADIUM_VOICE_ID_2", "")
	t.Setenv("GRADIUM_SPEAKER_1_NAME", "")
	t.Setenv("GRADIUM_SPEAKER_2_NAME", "")
}

func TestNewAgentServiceRequiresGradiumAPIKey(t *testing.T) {
	for _, value := range []string{"", "  "} {
		setAgoraEnv(t)
		setGradiumEnv(t)
		t.Setenv("GRADIUM_API_KEY", value)
		_, err := newAgentService()
		want := "missing required Gradium settings: GRADIUM_API_KEY"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("api key %q: expected %q, got %v", value, want, err)
		}
	}
}

func TestNewAgentServiceDefaultSpeakers(t *testing.T) {
	want := []vendors.GradiumSpeaker{
		{Name: "Sydney", VoiceID: "jtEKaLYNn6iif5PR"},
		{Name: "John", VoiceID: "KWJiFWu2O9nMPYcR"},
	}
	// Unset, empty and whitespace-only values all fall back to the defaults.
	for _, blank := range []string{"", "   "} {
		setAgoraEnv(t)
		setGradiumEnv(t)
		for _, k := range []string{"GRADIUM_VOICE_ID_1", "GRADIUM_VOICE_ID_2", "GRADIUM_SPEAKER_1_NAME", "GRADIUM_SPEAKER_2_NAME"} {
			t.Setenv(k, blank)
		}
		svc, err := newAgentService()
		if err != nil {
			t.Fatalf("newAgentService: %v", err)
		}
		if svc.gradiumAPIKey != "gradium-key" {
			t.Fatalf("api key not captured: %q", svc.gradiumAPIKey)
		}
		if !reflect.DeepEqual(svc.speakers, want) {
			t.Fatalf("blank %q: speakers = %+v, want %+v", blank, svc.speakers, want)
		}
	}
}

func TestNewAgentServiceOverrides(t *testing.T) {
	setAgoraEnv(t)
	setGradiumEnv(t)
	t.Setenv("GRADIUM_VOICE_ID_1", " voice-one ")
	t.Setenv("GRADIUM_VOICE_ID_2", "voice-two")
	t.Setenv("GRADIUM_SPEAKER_1_NAME", " Ivy ")
	t.Setenv("GRADIUM_SPEAKER_2_NAME", "Max")
	svc, err := newAgentService()
	if err != nil {
		t.Fatalf("newAgentService: %v", err)
	}
	want := []vendors.GradiumSpeaker{{Name: "Ivy", VoiceID: "voice-one"}, {Name: "Max", VoiceID: "voice-two"}}
	if !reflect.DeepEqual(svc.speakers, want) {
		t.Fatalf("speakers = %+v, want %+v", svc.speakers, want)
	}
}

func TestNewAgentServiceOverridesAreIndependent(t *testing.T) {
	setAgoraEnv(t)
	setGradiumEnv(t)
	t.Setenv("GRADIUM_VOICE_ID_2", "voice-two")
	svc, err := newAgentService()
	if err != nil {
		t.Fatalf("newAgentService: %v", err)
	}
	want := []vendors.GradiumSpeaker{{Name: "Sydney", VoiceID: "jtEKaLYNn6iif5PR"}, {Name: "John", VoiceID: "voice-two"}}
	if !reflect.DeepEqual(svc.speakers, want) {
		t.Fatalf("speakers = %+v, want %+v", svc.speakers, want)
	}
}

func TestNewAgentServiceRejectsInvalidSpeakerNames(t *testing.T) {
	cases := []struct{ name, first, second, want string }{
		{"braces", "{Ivy}", "Max", "GRADIUM_SPEAKER_1_NAME"},
		{"duplicate", "Max", "Max", "must differ"},
		{"duplicate default", "", "Sydney", "must differ"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setAgoraEnv(t)
			setGradiumEnv(t)
			t.Setenv("GRADIUM_SPEAKER_1_NAME", tc.first)
			t.Setenv("GRADIUM_SPEAKER_2_NAME", tc.second)
			_, err := newAgentService()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestSystemPromptAndGreetingUseSpeakerTags(t *testing.T) {
	prompt := buildSystemPrompt("Ivy", "Max")
	for _, want := range []string{
		"You are Ivy and Max,",
		"plan and brainstorm a voice AI agent",
		"Either of you can speak first",
		"{Ivy} Hi! {Max} Hello.",
		"Start every reply with a speaker tag",
		"Only use the names Ivy and Max in braces.",
		"Write numbers, percentages and units as words.",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, "Sydney") || strings.Contains(prompt, "John") {
		t.Fatalf("prompt should use the configured names only:\n%s", prompt)
	}
	if got := buildGreeting("Sydney", "John"); got != "{Sydney} Hi, I'm Sydney. {John} And I'm John. We help you plan and brainstorm voice agents. What would you like to build?" {
		t.Fatalf("unexpected greeting %q", got)
	}
}

// TestSystemPromptMatchesGolden pins the exact default prompt. The Python and
// Next.js recipes keep a byte-identical copy of testdata/system-prompt.txt.
func TestSystemPromptMatchesGolden(t *testing.T) {
	want, err := os.ReadFile("testdata/system-prompt.txt")
	if err != nil {
		t.Fatalf("read golden prompt: %v", err)
	}
	if got := buildSystemPrompt("Sydney", "John"); got != string(want) {
		t.Fatalf("prompt does not match testdata/system-prompt.txt:\n%s", got)
	}
}

// startFromEnv starts an agent from a service built by newAgentService and
// returns the start result and the recorded join request.
func startFromEnv(t *testing.T) (*startAgentResult, recordedRequest) {
	t.Helper()
	httpClient := &recordingHTTPClient{response: `{"agent_id":"agent-xyz","create_ts":1,"status":"RUNNING"}`}
	setAgoraEnv(t)
	setGradiumEnv(t)
	svc, err := newAgentService()
	if err != nil {
		t.Fatalf("newAgentService: %v", err)
	}
	svc.sessionClient = newTestClient(httpClient)
	result, err := svc.start("room-1", 1234, 5678)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if len(httpClient.requests) != 1 {
		t.Fatalf("expected 1 request, got %d", len(httpClient.requests))
	}
	return result, httpClient.requests[0]
}

func TestStartSendsGradiumFullDuplexTTSPipelineToPreviewEndpoint(t *testing.T) {
	result, req := startFromEnv(t)
	if result.AgentID != "agent-xyz" {
		t.Fatalf("unexpected agent id %q", result.AgentID)
	}

	// Preview route: preview base URL and the Gradium speakers gate.
	if !strings.HasPrefix(req.URL, agentkit.PreviewAPIBaseURL) || !strings.HasSuffix(req.URL, "/join") {
		t.Fatalf("expected preview join URL, got %s", req.URL)
	}
	if req.Feature != agentkit.PreviewFeatureGradiumSpeakers {
		t.Fatalf("expected agora-feature %q, got %q", agentkit.PreviewFeatureGradiumSpeakers, req.Feature)
	}

	props, _ := req.Body["properties"].(map[string]interface{})
	if props == nil {
		t.Fatalf("missing properties in body: %v", req.Body)
	}
	if _, ok := props["mllm"]; ok {
		t.Fatalf("did not expect an mllm block in a cascaded session: %v", props["mllm"])
	}

	// ASR: Agora's built-in Ares, English.
	asr, _ := props["asr"].(map[string]interface{})
	if asr["vendor"] != "ares" || asr["language"] != "en-US" {
		t.Fatalf("unexpected asr block: %v", asr)
	}

	// LLM: Agora-managed OpenAI. The SDK turns the model into a top-level
	// preset and sends no key, URL, vendor or model in the llm block.
	if req.Body["preset"] != "openai_gpt_4o_mini" {
		t.Fatalf("expected preset openai_gpt_4o_mini for %s, got %v", managedLLMModel, req.Body["preset"])
	}
	llm, _ := props["llm"].(map[string]interface{})
	if llm == nil {
		t.Fatalf("missing llm block: %v", props)
	}
	for _, k := range []string{"api_key", "url", "vendor", "params"} {
		if _, ok := llm[k]; ok {
			t.Fatalf("managed llm must not send %s: %v", k, llm)
		}
	}
	if llm["greeting_message"] != buildGreeting("Sydney", "John") {
		t.Fatalf("unexpected greeting: %v", llm["greeting_message"])
	}
	msgs, _ := llm["system_messages"].([]interface{})
	if len(msgs) != 1 {
		t.Fatalf("expected one system message, got %v", llm["system_messages"])
	}
	msg, _ := msgs[0].(map[string]interface{})
	if msg["role"] != "system" || msg["content"] != buildSystemPrompt("Sydney", "John") {
		t.Fatalf("unexpected system message: %v", msg)
	}

	// TTS: Gradium with two speakers in order, and no single voice_id.
	tts, _ := props["tts"].(map[string]interface{})
	if tts["vendor"] != "gradium" {
		t.Fatalf("unexpected tts vendor: %v", tts)
	}
	params, _ := tts["params"].(map[string]interface{})
	if params["api_key"] != "gradium-key" {
		t.Fatalf("unexpected tts api_key: %v", params)
	}
	if _, ok := params["voice_id"]; ok {
		t.Fatalf("full-duplex tts must not send voice_id: %v", params)
	}
	wantSpeakers := `[{"name":"Sydney","voice_id":"jtEKaLYNn6iif5PR"},{"name":"John","voice_id":"KWJiFWu2O9nMPYcR"}]`
	if got := string(mustJSON(t, params["speakers"])); got != wantSpeakers {
		t.Fatalf("speakers = %s, want %s", got, wantSpeakers)
	}

	adv, _ := props["advanced_features"].(map[string]interface{})
	if adv["enable_rtm"] != true {
		t.Fatalf("unexpected advanced_features: %v", adv)
	}
	pr, _ := props["parameters"].(map[string]interface{})
	if pr["data_channel"] != "rtm" || pr["enable_error_message"] != true || pr["enable_metrics"] != true {
		t.Fatalf("unexpected parameters: %v", pr)
	}
}

// TestDryRunStartBody prints the resolved start request without calling
// Agora. Run it with: go test -run TestDryRunStartBody -v
func TestDryRunStartBody(t *testing.T) {
	_, req := startFromEnv(t)
	pretty, err := json.MarshalIndent(req.Body, "", "  ")
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	t.Logf("POST %s\nagora-feature: %s\n%s", req.URL, req.Feature, pretty)
}

func TestPreviewStopperUsesPreviewEndpointAndGate(t *testing.T) {
	httpClient := &recordingHTTPClient{response: `{}`}
	stopper := previewStopper{client: newTestClient(httpClient)}

	if err := stopper.StopAgent(context.Background(), "agent-9"); err != nil {
		t.Fatalf("StopAgent returned error: %v", err)
	}
	if len(httpClient.requests) != 1 {
		t.Fatalf("expected 1 request, got %d", len(httpClient.requests))
	}
	req := httpClient.requests[0]
	if !strings.HasPrefix(req.URL, agentkit.PreviewAPIBaseURL) || !strings.HasSuffix(req.URL, "/agents/agent-9/leave") {
		t.Fatalf("unexpected stop URL %s", req.URL)
	}
	if req.Feature != agentkit.PreviewFeatureGradiumSpeakers {
		t.Fatalf("expected agora-feature %q, got %q", agentkit.PreviewFeatureGradiumSpeakers, req.Feature)
	}
}

func TestPreviewStopperTreatsNotFoundAsStopped(t *testing.T) {
	httpClient := &recordingHTTPClient{status: http.StatusNotFound, response: `{"reason":"NotFound"}`}
	stopper := previewStopper{client: newTestClient(httpClient)}
	if err := stopper.StopAgent(context.Background(), "gone"); err != nil {
		t.Fatalf("expected 404 to be treated as stopped, got %v", err)
	}
}

func mustJSON(t *testing.T, v interface{}) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}
