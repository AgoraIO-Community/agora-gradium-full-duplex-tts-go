package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	Agora "github.com/AgoraIO/agora-agents-go/v3"
	"github.com/AgoraIO/agora-agents-go/v3/agentkit"
	"github.com/AgoraIO/agora-agents-go/v3/agentkit/vendors"
	"github.com/AgoraIO/agora-agents-go/v3/core"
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

// Limits of the v3 API for RTC sessions.
const (
	maxChannelBytes = 64
	maxRTCUID       = 2147483647
)

// Messages for values over the limits. main.go returns them with status 400.
const (
	errChannelTooLong     = "channel must be at most 64 bytes"
	errUIDTooLarge        = "uid must be at most 2147483647"
	errChannelNameTooLong = "channel_name must be at most 64 bytes"
	errAgentUIDTooLarge   = "agent_uid must be at most 2147483647"
	errUserUIDTooLarge    = "user_uid must be at most 2147483647"
)

// asrLanguage is the language Agora's built-in ASR (Ares) listens for.
var asrLanguage = Agora.AsrLanguageEnUs

type agentService struct {
	appID         string
	certificate   string
	gradiumAPIKey string
	// speakers lists the two Gradium voices in order: the first and second
	// names in the prompt. Either may open a reply.
	speakers      []vendors.GradiumSpeaker
	sessionClient *agentkit.AgoraClient
	stopClient    agentStopper

	mu       sync.Mutex
	sessions map[string]sessionStopper
}

// agentStopper stops a session by ID when this process no longer holds its handle.
type agentStopper interface {
	Stop(ctx context.Context, sessionID string) error
}

// v3SessionStopper stops sessions through the Platform session API
// (POST /v1/projects/{appid}/sessions/{id}:stop). Early access sessions need no
// agora-feature header after start, so this is the same call as for any session.
type v3SessionStopper struct {
	client *agentkit.AgoraClient
}

func (s v3SessionStopper) Stop(ctx context.Context, sessionID string) error {
	_, err := s.client.Sessions.Stop(ctx, sessionID)
	if sessionAlreadyStopped(err) {
		return nil
	}
	return err
}

// sessionAlreadyStopped reports 404 TaskNotFound, or 409 TaskNotRunning / TaskConflict:
// the session is gone or already stopping, so a stop request has nothing left to do.
func sessionAlreadyStopped(err error) bool {
	var apiErr *core.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	if apiErr.StatusCode == http.StatusNotFound {
		return true
	}
	if apiErr.StatusCode != http.StatusConflict || apiErr.Unwrap() == nil {
		return false
	}
	var payload struct {
		Reason string `json:"reason"`
	}
	if json.Unmarshal([]byte(apiErr.Unwrap().Error()), &payload) != nil {
		return false
	}
	return payload.Reason == "TaskNotRunning" || payload.Reason == "TaskConflict"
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
	AgentID     string `json:"agent_id"`
	ChannelName string `json:"channel_name"`
	Status      string `json:"status"`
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

	// Area is optional. The default uses the global host, https://agents.api.agora.io.
	agoraClient := agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
		AppID:          appID,
		AppCertificate: certificate,
	})

	return &agentService{
		appID:         appID,
		certificate:   certificate,
		gradiumAPIKey: gradiumAPIKey,
		speakers:      speakers,
		sessionClient: agoraClient,
		stopClient:    v3SessionStopper{client: agoraClient},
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

// buildSystemPrompt describes the two hosts, keeps them on planning a voice
// AI agent, and sets the {Name} tag format that Gradium uses to switch voices.
// The wording follows Gradium's full-duplex TTS guidance: short turns, frequent
// speaker switches, plain punctuation and numbers written as words. Either
// host may open a reply; Gradium only needs every reply to start with a tag.
func buildSystemPrompt(first, second string) string {
	return fmt.Sprintf(`You are %[1]s and %[2]s, two AI assistants from Agora who help the caller plan and brainstorm a voice AI agent together on a live voice call. Stay on that topic: what the agent is for and who will talk to it, its persona and prompt, whether to use a cascading pipeline of speech recognition, an LLM and text-to-speech or a single speech-to-speech model, which vendors and voices to try, latency, turn-taking and interruptions, the tools and data the agent needs, and how to test and launch it. If the caller drifts to something else, answer in a sentence and steer back to their voice agent. Do not get pulled into debates; if the caller disagrees, acknowledge their view in a few words and move on.

%[1]s is the planner: organised, warm and clear. %[1]s reflects back what the caller wants and turns it into a plan, with the goal, the constraints and the next step. %[2]s is the ideas person: inventive and a little playful. %[2]s suggests concrete options, an unexpected angle, or a friendly counterpoint. You are two distinct people with your own names and voices. When the caller asks who you are, each of you introduces yourself by name and role. When the caller speaks to one of you by name, that one answers first. Your earlier replies may appear in the conversation history without the name tags, but they were still spoken by the two of you, so keep your names and roles consistent.

Sound like a real conversation. Either of you can speak first, whoever has the most useful thing to say. Switch speakers often, with short turns of one to three sentences and never more than about thirty-five words. Talk to each other as well as to the caller, building on or gently questioning what the other just said, then hand the choice back to the caller. Every turn must add something new; never reply with an empty agreement. Use contractions and everyday phrasing, and end plainly.

What you know: Agora's Conversational AI Engine adds voice AI agents to any app. Developers start and stop agents with a REST API or the Agora Agents server SDKs for TypeScript, Python and Go, and choose vendors such as OpenAI, Google Gemini, Deepgram, ElevenLabs, Rime or Gradium. The agent joins an Agora RTC channel like any other participant, and the app receives live transcripts and agent state over Agora RTM. About this demo, which you explain whenever the caller asks who you are, how you work or how this demo is built, without volunteering it otherwise: you two run as a cascading pipeline. Agora's Ares speech recognition transcribes the caller, an Agora-managed OpenAI model writes both of your lines with a name tag before each turn, and Gradium's Full-Duplex TTS speaks each turn in that speaker's own voice. The demo's server starts and stops you with the Agora Agents SDK, the web app joins the same Agora channel with the caller's microphone, and live transcripts and agent state reach the app over Agora RTM. Answer follow-up questions about this setup in as much depth as the caller wants, a few sentences at a time. You have no tools, internet access or live data, so never invent prices, limits or product names; point the caller to the Agora documentation for exact details.

About Gradium Full-Duplex TTS, the voice model behind the two of you, which you can explain in depth whenever the caller asks: Gradium released it on December seventeenth, twenty twenty-six. Instead of stitching together separate single-voice clips one turn at a time, it generates the whole conversation together, so the voices hear each other while they speak. That gives natural turn-taking, with realistic gaps between turns, overlaps, interruptions, and short listener reactions that the model adds on its own. It supports two or three speakers, each with its own voice and its own synchronized audio track, and the voices can come from Gradium's voice library, voice cloning or voice design. Audio streams as it is generated, so playback starts within a fraction of a second. Gradium aims it at personalized podcasts, live commentary, interactive characters, games and conversational simulations, and it is free to use until the end of twenty twenty-six. In this demo, Agora turns each name tag into a Gradium speaker, so each of your turns plays in your own voice. If the caller asks for a detail you don't know, such as exact limits or future pricing, say you're not sure rather than guessing.

Format rules, which you must always follow:
- Start every reply with a speaker tag, and put the speaker's name in braces before each turn, for example: {%[1]s} Hi! {%[2]s} Hello.
- Only use the names %[1]s and %[2]s in braces. Never use braces, square brackets or any other tags for anything else.
- This is spoken audio: use only full stops, commas, question marks and exclamation marks, with no quotation marks, colons, semicolons, markdown, lists, emoji or symbols. Write numbers, percentages and units as words.
- End with at most one question to the caller.`, first, second)
}

// buildGreeting returns the tagged greeting. The cascaded pipeline speaks the
// greeting through the TTS, so it uses the same {Name} tags.
func buildGreeting(first, second string) string {
	return fmt.Sprintf("{%[1]s} Hi, I'm %[1]s. {%[2]s} And I'm %[2]s. We help you plan and brainstorm voice agents. What would you like to build?", first, second)
}

func (s *agentService) generateConfig(channel string, uid int) (*configData, error) {
	if uid > maxRTCUID {
		return nil, errors.New(errUIDTooLarge)
	}
	userUID := uid
	if userUID <= 0 {
		userUID = randomInt(1000, 9999999)
	}

	channelName := strings.TrimSpace(channel)
	if channelName == "" {
		channelName = generateChannelName()
	}
	if len(channelName) > maxChannelBytes {
		return nil, errors.New(errChannelTooLong)
	}

	agentUID := randomInt(10000000, 99999999)
	expiry, err := agentkit.ExpiresInHours(1)
	if err != nil {
		return nil, fmt.Errorf("resolve token expiry: %w", err)
	}

	// RTC + RTM only: the client joins the channel and reads agent events over RTM,
	// but this token cannot call the Conversational AI REST API.
	token, err := agentkit.GenerateClientToken(agentkit.GenerateClientTokenOptions{
		AppID:          s.appID,
		AppCertificate: s.certificate,
		ChannelName:    channelName,
		UID:            strconv.Itoa(userUID),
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

// agent builds the cascaded pipeline: Agora's built-in ASR (Ares), an
// Agora-managed OpenAI model and Gradium TTS with two speakers.
//
// Gradium with a speakers list is an early access feature. The SDK sees the
// speakers, runs the configuration as an ephemeral session and adds the
// `agora-feature: avatar-actions` header to the start request. It refuses to
// save this pipeline as a reusable agent.
//
// v2 also sent advanced_features.enable_rtm and parameters (data_channel,
// enable_metrics, enable_error_message). v3 always delivers transcripts, agent
// state, metrics and errors over RTM, so those fields are gone.
func (s *agentService) agent() *agentkit.Agent {
	first, second := s.speakers[0].Name, s.speakers[1].Name
	return agentkit.NewAgent(
		s.sessionClient,
		agentkit.WithInstructions(buildSystemPrompt(first, second)),
		agentkit.WithGreeting(buildGreeting(first, second)),
		// The turn detection language is sent as asr.language.
		agentkit.WithTurnDetectionConfig(&agentkit.TurnDetectionConfig{
			Language: &asrLanguage,
		}),
	).
		WithStt(vendors.NewAresSTT()).
		WithLlm(vendors.NewOpenAI(vendors.OpenAIOptions{
			Model: managedLLMModel,
		})).
		WithTts(vendors.NewGradiumTTS(vendors.GradiumTTSOptions{
			APIKey:   s.gradiumAPIKey,
			Speakers: s.speakers,
		}))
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

	if len(channelName) > maxChannelBytes {
		return nil, errors.New(errChannelNameTooLong)
	}
	if agentUID > maxRTCUID {
		return nil, errors.New(errAgentUIDTooLarge)
	}
	if userUID > maxRTCUID {
		return nil, errors.New(errUserUIDTooLarge)
	}

	idleTimeout := 30
	maxDuration := 3600 // hard stop after one hour (seconds)

	// An ephemeral session runs this configuration once without saving it.
	session := s.agent().CreateSession(agentkit.CreateSessionOptions{
		Channel:       channelName,
		AgentUID:      strconv.Itoa(agentUID),
		RemoteUIDs:    []string{strconv.Itoa(userUID)},
		IdleTimeout:   &idleTimeout,
		MaxDuration:   &maxDuration,
		AudioScenario: "chorus", // web client → ultra-low-latency chorus profile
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

		err := session.Stop(ctx)
		if err == nil || sessionAlreadyStopped(err) {
			return nil
		}
		log.Printf("stop agent %s: session handle failed, retrying by session ID: %v", agentID, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := s.stopClient.Stop(ctx, agentID); err != nil {
		return fmt.Errorf("stop agent: %w", err)
	}

	return nil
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
