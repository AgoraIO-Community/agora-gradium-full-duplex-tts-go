package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/AgoraIO/agora-agents-go/v3/agentkit"
	"github.com/AgoraIO/agora-agents-go/v3/agentkit/vendors"
	"github.com/AgoraIO/agora-agents-go/v3/core"
)

type recordedRequest struct {
	Method  string
	Path    string
	Feature string
	Body    map[string]interface{}
}

// platformStub is a local stand-in for the v3 Platform API. The SDK sends
// requests to it through AGORA_AGENTS_V3_BASE_URL, so the real request path,
// headers and body are recorded.
type platformStub struct {
	mu       sync.Mutex
	requests []recordedRequest
}

func newPlatformStub(t *testing.T) *platformStub {
	t.Helper()
	stub := &platformStub{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := recordedRequest{Method: r.Method, Path: r.URL.Path, Feature: r.Header.Get(agentkit.PreviewFeatureHeader)}
		_ = json.NewDecoder(r.Body).Decode(&rec.Body)
		stub.mu.Lock()
		stub.requests = append(stub.requests, rec)
		stub.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, ":stop") {
			if strings.Contains(r.URL.Path, "/gone:") {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"reason":"TaskNotRunning"}`))
				return
			}
			_, _ = w.Write([]byte(`{"agent_session_id":"sess-1","status":"stopping","create_ts":1,"stop_ts":null,"failure":null}`))
			return
		}
		_, _ = w.Write([]byte(`{"agent_session_id":"sess-1","status":"STARTING","create_ts":1}`))
	}))
	t.Cleanup(server.Close)
	t.Setenv("AGORA_AGENTS_V3_BASE_URL", server.URL)
	return stub
}

func (p *platformStub) find(t *testing.T, method, suffix string) recordedRequest {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, req := range p.requests {
		if req.Method == method && strings.HasSuffix(req.Path, suffix) {
			return req
		}
	}
	t.Fatalf("no %s request ending in %q; got %+v", method, suffix, p.requests)
	return recordedRequest{}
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

// startFromEnv starts an agent from a service built by newAgentService against
// the Platform API stub and returns the start result and the recorded request.
func startFromEnv(t *testing.T) (*startAgentResult, recordedRequest, *agentService, *platformStub) {
	t.Helper()
	stub := newPlatformStub(t)
	setAgoraEnv(t)
	setGradiumEnv(t)
	svc, err := newAgentService()
	if err != nil {
		t.Fatalf("newAgentService: %v", err)
	}
	result, err := svc.start("room-1", 1234, 5678)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	return result, stub.find(t, http.MethodPost, "/sessions/ephemeral"), svc, stub
}

func TestStartSendsGradiumFullDuplexTTSAsEphemeralSession(t *testing.T) {
	result, req, _, _ := startFromEnv(t)
	if result.AgentID != "sess-1" {
		t.Fatalf("unexpected agent id %q", result.AgentID)
	}

	// Early access: an ephemeral session with the avatar-actions feature header.
	wantPath := "/conversational-ai/v1/projects/" + strings.Repeat("a", 32) + "/sessions/ephemeral"
	if req.Path != wantPath {
		t.Fatalf("expected %s, got %s", wantPath, req.Path)
	}
	if req.Feature != agentkit.PreviewFeatureGradiumSpeakers {
		t.Fatalf("expected agora-feature avatar-actions, got %q", req.Feature)
	}

	agent, _ := req.Body["agent"].(map[string]interface{})
	if agent == nil {
		t.Fatalf("missing agent in body: %v", req.Body)
	}
	if agent["instructions"] != buildSystemPrompt("Sydney", "John") {
		t.Fatalf("unexpected instructions: %v", agent["instructions"])
	}
	greeting, _ := agent["greeting"].(map[string]interface{})
	if greeting["text"] != buildGreeting("Sydney", "John") {
		t.Fatalf("unexpected greeting: %v", agent["greeting"])
	}
	pipeline, _ := agent["pipeline"].(map[string]interface{})
	if pipeline == nil {
		t.Fatalf("missing pipeline: %v", agent)
	}
	if _, ok := pipeline["mllm"]; ok {
		t.Fatalf("did not expect an mllm block in a cascaded session: %v", pipeline["mllm"])
	}

	// ASR: Agora's built-in Ares, English.
	asr, _ := pipeline["asr"].(map[string]interface{})
	if asr["vendor"] != "ares" || asr["language"] != "en-US" {
		t.Fatalf("unexpected asr block: %v", asr)
	}

	// LLM: Agora-managed OpenAI, with no key or URL.
	llm, _ := pipeline["llm"].(map[string]interface{})
	if llm == nil {
		t.Fatalf("missing llm block: %v", pipeline)
	}
	for _, k := range []string{"api_key", "url"} {
		if _, ok := llm[k]; ok {
			t.Fatalf("managed llm must not send %s: %v", k, llm)
		}
	}
	raw := string(mustJSON(t, llm))
	if !strings.Contains(raw, managedLLMModel) || !strings.Contains(raw, "managed") {
		t.Fatalf("expected the managed %s model, got %s", managedLLMModel, raw)
	}

	// TTS: Gradium with two speakers in order, and no single voice_id.
	tts, _ := pipeline["tts"].(map[string]interface{})
	if tts["vendor"] != "gradium" {
		t.Fatalf("unexpected tts vendor: %v", tts)
	}
	ttsJSON := string(mustJSON(t, tts))
	if !strings.Contains(ttsJSON, "gradium-key") {
		t.Fatalf("expected the Gradium key in the tts block: %s", ttsJSON)
	}
	params, _ := tts["params"].(map[string]interface{})
	if _, ok := params["voice_id"]; ok {
		t.Fatalf("full-duplex tts must not send voice_id: %v", params)
	}
	wantSpeakers := `[{"name":"Sydney","voice_id":"jtEKaLYNn6iif5PR"},{"name":"John","voice_id":"KWJiFWu2O9nMPYcR"}]`
	if got := string(mustJSON(t, params["speakers"])); got != wantSpeakers {
		t.Fatalf("speakers = %s, want %s", got, wantSpeakers)
	}

	// v2-only fields are gone; RTC settings live on the transport.
	body := string(mustJSON(t, req.Body))
	for _, gone := range []string{"enable_rtm", "data_channel", "enable_metrics", "enable_error_message", "enable_string_uid", "expires_in", "advanced_features"} {
		if strings.Contains(body, gone) {
			t.Fatalf("v3 body must not contain %s: %s", gone, body)
		}
	}
	transport, _ := req.Body["transport"].(map[string]interface{})
	if transport["channel"] != "room-1" || transport["uid"] != "1234" || transport["audio_scenario"] != "chorus" {
		t.Fatalf("unexpected transport: %v", transport)
	}
	if subscribers, _ := transport["subscribe_uids"].([]interface{}); len(subscribers) != 1 || subscribers[0] != "5678" {
		t.Fatalf("expected subscribe_uids [5678], got %v", transport["subscribe_uids"])
	}
	lifecycle, _ := req.Body["lifecycle"].(map[string]interface{})
	if lifecycle["idle_timeout_ms"] != float64(30000) || lifecycle["max_duration_ms"] != float64(3600000) {
		t.Fatalf("unexpected lifecycle: %v", lifecycle)
	}
}

// TestDryRunStartBody prints the resolved start request without calling
// Agora. Run it with: go test -run TestDryRunStartBody -v
func TestDryRunStartBody(t *testing.T) {
	_, req, _, _ := startFromEnv(t)
	redacted := strings.ReplaceAll(string(mustJSON(t, req.Body)), "gradium-key", "<GRADIUM_API_KEY>")
	var body map[string]interface{}
	_ = json.Unmarshal([]byte(redacted), &body)
	if transport, ok := body["transport"].(map[string]interface{}); ok {
		transport["token"] = "<agent token>"
	}
	pretty, err := json.MarshalIndent(body, "", "  ")
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	t.Logf("POST %s\nagora-feature: %s\n%s", req.Path, req.Feature, pretty)
}

func TestStopUsesSessionStopAndTreatsFinishedSessionsAsStopped(t *testing.T) {
	_, _, svc, stub := startFromEnv(t)
	if err := svc.stop("sess-1"); err != nil {
		t.Fatalf("stop: %v", err)
	}
	stub.find(t, http.MethodPost, "/sessions/sess-1:stop")

	// A session this process never started (for example after a restart)
	// that already ended server-side still stops cleanly: 409 TaskNotRunning.
	if err := svc.stop("gone"); err != nil {
		t.Fatalf("stop of a finished session returned error: %v", err)
	}
	stub.find(t, http.MethodPost, "/sessions/gone:stop")
}

func TestSessionAlreadyStopped(t *testing.T) {
	apiError := func(status int, body string) error {
		return core.NewAPIError(status, http.Header{}, errors.New(body))
	}
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"not found", apiError(http.StatusNotFound, `{"reason":"TaskNotFound"}`), true},
		{"not running", apiError(http.StatusConflict, `{"reason":"TaskNotRunning"}`), true},
		{"stopping", apiError(http.StatusConflict, `{"reason":"TaskConflict"}`), true},
		{"other conflict", apiError(http.StatusConflict, `{"reason":"IdempotencyKeyConflict"}`), false},
		{"server error", apiError(http.StatusInternalServerError, `{"reason":"InternalError"}`), false},
		{"transport error", errors.New("connection reset"), false},
		{"nil", nil, false},
	}
	for _, tc := range cases {
		if got := sessionAlreadyStopped(tc.err); got != tc.want {
			t.Errorf("%s: sessionAlreadyStopped = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestStartRejectsValuesOverV3Limits(t *testing.T) {
	setAgoraEnv(t)
	setGradiumEnv(t)
	svc, err := newAgentService()
	if err != nil {
		t.Fatalf("newAgentService: %v", err)
	}
	if _, err := svc.start(strings.Repeat("c", 65), 1, 2); err == nil || err.Error() != errChannelNameTooLong {
		t.Fatalf("expected %q, got %v", errChannelNameTooLong, err)
	}
	if _, err := svc.start("room", maxRTCUID+1, 2); err == nil || err.Error() != errAgentUIDTooLarge {
		t.Fatalf("expected %q, got %v", errAgentUIDTooLarge, err)
	}
	if _, err := svc.generateConfig("room", maxRTCUID+1); err == nil || err.Error() != errUIDTooLarge {
		t.Fatalf("expected %q, got %v", errUIDTooLarge, err)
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
