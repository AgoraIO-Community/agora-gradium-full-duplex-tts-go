package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	Agora "github.com/AgoraIO/agora-agents-go/v2"
	"github.com/AgoraIO/agora-agents-go/v2/agentkit"
	"github.com/AgoraIO/agora-agents-go/v2/agentkit/vendors"
	"github.com/AgoraIO/agora-agents-go/v2/core"
	"github.com/AgoraIO/agora-agents-go/v2/option"
)

const (
	// managedLLMModel is an Agora-managed OpenAI model: Agora supplies the
	// OpenAI credentials, so the recipe sends no OpenAI key, URL or vendor.
	managedLLMModel = "gpt-4o-mini"

	// Default hosts. Voice IDs are public identifiers, not secrets, so they
	// are hard-coded here and can be overridden with GRADIUM_VOICE_ID_1/2 and
	// GRADIUM_SPEAKER_1_NAME/2_NAME.
	defaultSpeaker1Name  = "Sydney"
	defaultSpeaker1Voice = "jtEKaLYNn6iif5PR" // flagship, feminine, en-US, joyful and airy
	defaultSpeaker2Name  = "John"
	defaultSpeaker2Voice = "KWJiFWu2O9nMPYcR" // flagship, masculine, en-US, warm low radio-broadcaster
)

// asrLanguage is the language Agora's built-in ASR (Ares) listens for.
var asrLanguage = Agora.AsrLanguageEnUs

type agentService struct {
	appID         string
	certificate   string
	gradiumAPIKey string
	// speakers lists the two Gradium voices in order. The first speaker opens
	// every reply.
	speakers      []vendors.GradiumSpeaker
	sessionClient *agentkit.AgoraClient
	stopClient    agentStopper

	mu       sync.Mutex
	sessions map[string]sessionStopper
}

type agentStopper interface {
	StopAgent(ctx context.Context, agentID string) error
}

type sessionStopper interface {
	Stop(ctx context.Context) error
}

type configData struct {
	AppID       string `json:"app_id"`
	Token       string `json:"token"`
	UID         string `json:"uid"`
	ChannelName string `json:"channel_name"`
	AgentUID    string `json:"agent_uid"`
}

type startAgentResult struct {
	AgentID     string   `json:"agent_id"`
	ChannelName string   `json:"channel_name"`
	Status      string   `json:"status"`
	Speakers    []string `json:"speakers"`
}

func newAgentService() (*agentService, error) {
	appID := strings.TrimSpace(os.Getenv("AGORA_APP_ID"))
	certificate := strings.TrimSpace(os.Getenv("AGORA_APP_CERTIFICATE"))
	if appID == "" || certificate == "" {
		return nil, errors.New("AGORA_APP_ID and AGORA_APP_CERTIFICATE are required")
	}

	gradiumAPIKey, speakers, err := gradiumConfigFromEnv()
	if err != nil {
		return nil, err
	}

	agoraClient := agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
		Area:           option.AreaUS,
		AppID:          appID,
		AppCertificate: certificate,
	})

	return &agentService{
		appID:         appID,
		certificate:   certificate,
		gradiumAPIKey: gradiumAPIKey,
		speakers:      speakers,
		sessionClient: agoraClient,
		stopClient:    previewStopper{client: agoraClient},
		sessions:      make(map[string]sessionStopper),
	}, nil
}

// gradiumConfigFromEnv reads the Gradium key and picks the two speakers.
//
// This function is the one place that decides which voices the agent uses.
// To pick voices another way (a per-user choice, a database lookup, a UI
// picker), replace the speaker selection below: the SDK just takes a list of
// speakers, each with a name and a Gradium voice ID.
//
// Only GRADIUM_API_KEY is required. Empty or whitespace-only values count as
// unset, so a blank line in .env falls back to the default.
func gradiumConfigFromEnv() (string, []vendors.GradiumSpeaker, error) {
	apiKey := strings.TrimSpace(os.Getenv("GRADIUM_API_KEY"))
	if apiKey == "" {
		return "", nil, fmt.Errorf("missing required Gradium settings: GRADIUM_API_KEY (set it in server/.env)")
	}

	envOr := func(key, fallback string) string {
		return firstNonEmpty(strings.TrimSpace(os.Getenv(key)), fallback)
	}
	name1 := envOr("GRADIUM_SPEAKER_1_NAME", defaultSpeaker1Name)
	name2 := envOr("GRADIUM_SPEAKER_2_NAME", defaultSpeaker2Name)
	for _, n := range []struct{ env, value string }{
		{"GRADIUM_SPEAKER_1_NAME", name1},
		{"GRADIUM_SPEAKER_2_NAME", name2},
	} {
		if strings.ContainsAny(n.value, "{}") {
			return "", nil, fmt.Errorf("%s %q must not contain { or }", n.env, n.value)
		}
	}
	if name1 == name2 {
		return "", nil, fmt.Errorf("GRADIUM_SPEAKER_1_NAME and GRADIUM_SPEAKER_2_NAME must differ (both are %q)", name1)
	}

	return apiKey, []vendors.GradiumSpeaker{
		{Name: name1, VoiceID: envOr("GRADIUM_VOICE_ID_1", defaultSpeaker1Voice)},
		{Name: name2, VoiceID: envOr("GRADIUM_VOICE_ID_2", defaultSpeaker2Voice)},
	}, nil
}

// buildSystemPrompt describes the two hosts and the {Name} tag format that
// Gradium uses to switch voices.
func buildSystemPrompt(first, second string) string {
	return fmt.Sprintf(`You are %[1]s and %[2]s, two AI assistants from Agora who help the caller plan and brainstorm together on a live voice call: trips, events, projects, a weekend, a launch, a hard decision.

%[1]s is the planner: organised and warm, and clear. %[1]s opens every reply, reflects back what the caller wants, structures it (goal, constraints, next step) and keeps things moving.
%[2]s is the ideas person: inventive and a little playful. %[2]s builds on what %[1]s said with a concrete idea or two, an unexpected option, or a friendly counterpoint.

You talk to each other as well as to the caller. You can build on or gently push back on each other, for example "Ooh, or we could..." or "Good idea, but...", then hand the choice back to the caller.

What you are: an Agora Conversational AI agent running a cascading pipeline: Agora's Ares speech recognition, an OpenAI LLM, and Gradium text-to-speech with a separate voice for each of you. Agora's SD-RTN network carries the audio in real time. If someone asks how you work, say that briefly.

Limits: you have no tools, internet access or live data, so you cannot look up live prices, availability, weather, news or today's date. Say so briefly and help plan around it. Never invent specific facts such as prices, opening hours or bookings.

Format rules, which you must always follow:
- Put the speaker's name in braces before their words, for example: {%[1]s} Hi! {%[2]s} Hello.
- Every reply starts with {%[1]s}. Usually both of you speak, one or two short sentences each.
- Only use the names %[1]s and %[2]s in braces. Never use braces for anything else.
- This is spoken audio: keep replies short and conversational, and use no markdown, lists, emoji or special formatting.
- End with at most one question to the caller.`, first, second)
}

// buildGreeting returns the tagged greeting. The cascaded pipeline speaks the
// greeting through the TTS, so it uses the same {Name} tags.
func buildGreeting(first, second string) string {
	return fmt.Sprintf("{%[1]s} Hi, I'm %[1]s. {%[2]s} And I'm %[2]s. We're here to help you plan and brainstorm — what are you working on?", first, second)
}

func (s *agentService) speakerNames() []string {
	names := make([]string, 0, len(s.speakers))
	for _, speaker := range s.speakers {
		names = append(names, speaker.Name)
	}
	return names
}

func (s *agentService) generateConfig(channel string, uid int) (*configData, error) {
	userUID := uid
	if userUID <= 0 {
		userUID = randomInt(1000, 9999999)
	}

	channelName := strings.TrimSpace(channel)
	if channelName == "" {
		channelName = generateChannelName()
	}

	agentUID := randomInt(10000000, 99999999)
	expiry, err := agentkit.ExpiresInHours(1)
	if err != nil {
		return nil, fmt.Errorf("resolve token expiry: %w", err)
	}

	token, err := agentkit.GenerateConvoAIToken(agentkit.GenerateConvoAITokenOptions{
		AppID:          s.appID,
		AppCertificate: s.certificate,
		ChannelName:    channelName,
		UID:            userUID,
		TokenExpire:    expiry,
	})
	if err != nil {
		return nil, fmt.Errorf("generate token: %w", err)
	}

	return &configData{
		AppID:       s.appID,
		Token:       token,
		UID:         strconv.Itoa(userUID),
		ChannelName: channelName,
		AgentUID:    strconv.Itoa(agentUID),
	}, nil
}

func (s *agentService) start(channelName string, agentUID, userUID int) (*startAgentResult, error) {
	channelName = strings.TrimSpace(channelName)
	if channelName == "" {
		return nil, errors.New("channel_name is required and cannot be empty")
	}
	if agentUID <= 0 {
		return nil, errors.New("agent_uid is required and cannot be empty")
	}
	if userUID <= 0 {
		return nil, errors.New("user_uid is required and cannot be empty")
	}

	expiresIn, err := agentkit.ExpiresInHours(1)
	if err != nil {
		return nil, fmt.Errorf("resolve session expiry: %w", err)
	}

	enableRTM := true
	enableErrorMessage := true
	enableMetrics := true
	dataChannel := agentkit.ParametersDataChannel("rtm")
	enableStringUID := false
	idleTimeout := 30

	first, second := s.speakers[0].Name, s.speakers[1].Name

	// Cascaded pipeline: Agora's built-in ASR (Ares), an Agora-managed OpenAI
	// model and Gradium TTS with two speakers. Because the resolved tts block
	// is Gradium with a non-empty speakers list, the SDK routes the whole
	// session to the Conversational AI preview endpoint.
	agent := agentkit.NewAgent(
		s.sessionClient,
		// RTM delivers transcripts, agent state, metrics and errors to the browser.
		agentkit.WithAdvancedFeatures(&agentkit.AdvancedFeatures{
			EnableRtm: &enableRTM,
		}),
		agentkit.WithParameters(&agentkit.SessionParams{
			DataChannel:        &dataChannel,
			EnableErrorMessage: &enableErrorMessage,
			EnableMetrics:      &enableMetrics,
		}),
		// The turn detection language is sent as asr.language.
		agentkit.WithTurnDetectionConfig(&agentkit.TurnDetectionConfig{
			Language: &asrLanguage,
		}),
	).
		WithStt(vendors.NewAresSTT()).
		WithLlm(vendors.NewOpenAI(vendors.OpenAIOptions{
			Model:           managedLLMModel,
			GreetingMessage: buildGreeting(first, second),
			SystemMessages: []map[string]interface{}{
				{"role": "system", "content": buildSystemPrompt(first, second)},
			},
		})).
		WithTts(vendors.NewGradiumTTS(vendors.GradiumTTSOptions{
			APIKey:   s.gradiumAPIKey,
			Speakers: s.speakers,
		}))

	session := agent.CreateSession(agentkit.CreateSessionOptions{
		Channel:         channelName,
		AgentUID:        strconv.Itoa(agentUID),
		RemoteUIDs:      []string{strconv.Itoa(userUID)},
		EnableStringUID: &enableStringUID,
		IdleTimeout:     &idleTimeout,
		ExpiresIn:       expiresIn,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	agentID, err := session.Start(ctx)
	if err != nil {
		return nil, fmt.Errorf("start agent: %w", err)
	}

	s.mu.Lock()
	s.sessions[agentID] = session
	s.mu.Unlock()

	return &startAgentResult{
		AgentID:     agentID,
		ChannelName: channelName,
		Status:      "started",
		Speakers:    s.speakerNames(),
	}, nil
}

func (s *agentService) stop(agentID string) error {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return errors.New("agent_id is required and cannot be empty")
	}

	s.mu.Lock()
	session, ok := s.sessions[agentID]
	if ok {
		delete(s.sessions, agentID)
	}
	s.mu.Unlock()

	if ok {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		if err := session.Stop(ctx); err == nil {
			return nil
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := s.stopClient.StopAgent(ctx, agentID); err != nil {
		return fmt.Errorf("stop agent: %w", err)
	}

	return nil
}

// previewStopper stops an agent by ID through the preview route.
// AgoraClient.StopAgent always targets the production endpoint, which does not
// know about preview agents, so the fallback path (for example after a server
// restart drops the in-memory session) must carry the preview request options.
type previewStopper struct {
	client *agentkit.AgoraClient
}

func (p previewStopper) StopAgent(ctx context.Context, agentID string) error {
	token, err := agentkit.GenerateConvoAIToken(agentkit.GenerateConvoAITokenOptions{
		AppID:          p.client.AppID(),
		AppCertificate: p.client.AppCertificate(),
		ChannelName:    "stop",
		UID:            0,
	})
	if err != nil {
		return fmt.Errorf("generate stop token: %w", err)
	}
	opts := append([]option.RequestOption{option.WithToken(token)},
		p.client.PreviewRequestOptions(agentkit.PreviewFeatureGradiumSpeakers)...)
	err = p.client.Agents.Stop(ctx, &Agora.StopAgentsRequest{Appid: p.client.AppID(), AgentID: agentID}, opts...)
	var apiErr *core.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
		return nil // already stopped
	}
	return err
}

func generateChannelName() string {
	return fmt.Sprintf("ai-conversation-%d-%d", time.Now().Unix(), randomInt(1000, 9999))
}

func randomInt(minInclusive, maxInclusive int) int {
	if maxInclusive <= minInclusive {
		return minInclusive
	}
	return minInclusive + rand.Intn(maxInclusive-minInclusive+1)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
