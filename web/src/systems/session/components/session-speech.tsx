import * as m from "@compozy/i18n/messages/web_chat";
import { useLocale } from "@compozy/i18n/react";
import type { Locale } from "@compozy/i18n";
import { Button, toast } from "@compozy/ui";
import { Volume2, VolumeOff } from "@compozy/ui/icons";
import { useSelector } from "@xstate/store-react";
import { use, type ReactNode } from "react";

import {
  SpeechEndpointProvider,
  useSpeechModeGuard,
  useSpeechPlaybackRequest,
} from "../hooks/use-speech-endpoint";
import { useSessionSpeechScope, useSpeechHistoryGuard } from "../hooks/use-session-speech-scope";
import { useSpeechAccessGuard } from "../hooks/use-inherited-speech";
import { sessionSpeech } from "../lib/session-speech-coordinator";
import { SpeechContext, SessionSpeechSourceContext } from "../lib/session-speech-context";
import { SessionRuntimeRenderContext } from "../lib/session-runtime-render-context-value";
import { selectLocalSpeechVoice } from "../lib/session-speech-native";
import { segmentSpeechText, type SpeechPreparation } from "../lib/session-speech-text";
import {
  sameSpeechKey,
  sameSpeechScope,
  type SpeechEngine,
  type SpeechKey,
  type SpeechPhase,
  type SpeechPreferences,
} from "../lib/session-speech-types";
import { SessionSpeechControlsView } from "./session-speech-controls-view";

/** Owner lifetime is the pane, not the virtualized message row. */
export function SessionSpeechScope({
  sessionId,
  workspaceId,
  readOnly = false,
  children,
}: {
  sessionId: string;
  workspaceId: string;
  readOnly?: boolean;
  children: ReactNode;
}) {
  const runtime = use(SessionRuntimeRenderContext);
  const ownerWorkspaceId = runtime?.sessionId === sessionId ? runtime.workspaceId : workspaceId;
  const ownerProfileName =
    runtime?.sessionId === sessionId ? runtime.sessionProfileName : undefined;
  const value = useSessionSpeechScope(sessionId, ownerWorkspaceId, readOnly, ownerProfileName);
  return (
    <SpeechContext value={value}>
      <SpeechEndpointProvider>
        <SpeechHistoryGuard />
        {children}
      </SpeechEndpointProvider>
    </SpeechContext>
  );
}

function SpeechHistoryGuard() {
  useSpeechModeGuard();
  useSpeechHistoryGuard();
  useSpeechAccessGuard();
  return null;
}

function speechActionLabel(
  phase: SpeechPhase,
  available: boolean,
  locale: Locale,
  endpoint: boolean
) {
  switch (phase) {
    case "playing":
    case "loading":
      return m.web_chat_speech_pause({}, { locale });
    case "paused":
      return m.web_chat_speech_resume({}, { locale });
    default:
      return available
        ? m.web_chat_speech_read_aloud({}, { locale })
        : endpoint
          ? m.web_chat_speech_endpoint_unavailable({}, { locale })
          : m.web_chat_speech_unavailable({}, { locale });
  }
}

function startSpeech(
  key: SpeechKey,
  prepared: SpeechPreparation,
  preferences: SpeechPreferences,
  locale: Locale,
  engine: SpeechEngine
) {
  if (prepared.kind === "empty") return;
  if (prepared.kind === "too-long") {
    toast.error(m.web_chat_speech_too_long({}, { locale }));
    return;
  }
  if (prepared.kind === "failed") {
    toast.error(m.web_chat_speech_failed({}, { locale }));
    return;
  }
  try {
    const segments = segmentSpeechText(prepared.text, preferences.language || locale);
    sessionSpeech.start({ key, segments, preferences }, engine);
  } catch {
    toast.error(m.web_chat_speech_too_long({}, { locale }));
  }
}

export function SessionSpeechAction({
  messageId,
  prepared,
}: {
  messageId: string;
  prepared: SpeechPreparation;
}) {
  const locale = useLocale();
  const context = use(SpeechContext);
  const source = use(SessionSpeechSourceContext) ?? { sourceSessionId: null };
  const own = useSelector(sessionSpeech.store, snapshot =>
    context !== null &&
    sameSpeechKey(snapshot.context.key, { ...context.scope, messageId, ...source })
      ? snapshot.context.phase
      : "idle"
  );
  const key: SpeechKey | null = context ? { ...context.scope, messageId, ...source } : null;
  const playback = useSpeechPlaybackRequest(prepared.kind === "ready" ? key : null, engine => {
    if (context && key) startSpeech(key, prepared, context.device.preferences, locale, engine);
  });
  if (!context || !key || prepared.kind === "empty") return null;
  const { device } = context;
  const endpointMode = device.preferences.mode === "endpoint";
  const available = endpointMode
    ? playback.endpointAvailable
    : selectLocalSpeechVoice(device.voices, device.preferences, locale) !== null;
  const playing = own === "playing" || own === "loading";
  const active = playing || own === "paused";
  const label = speechActionLabel(own, available, locale, endpointMode);
  return (
    <>
      <Button
        aria-label={label}
        title={label}
        variant="quiet"
        size="icon-xs"
        type="button"
        data-testid="assistant-message-read-aloud"
        disabled={!available && !active}
        aria-pressed={active}
        onClick={
          playing
            ? () => sessionSpeech.pause(key)
            : own === "paused"
              ? () => sessionSpeech.resume(key)
              : () => {
                  if (prepared.kind === "too-long")
                    toast.error(m.web_chat_speech_too_long({}, { locale }));
                  else if (prepared.kind === "failed")
                    toast.error(m.web_chat_speech_failed({}, { locale }));
                  else playback.request();
                }
        }
      >
        {available ? <Volume2 aria-hidden="true" /> : <VolumeOff aria-hidden="true" />}
      </Button>
      {playback.dialog}
    </>
  );
}

export function SessionSpeechControls() {
  const context = use(SpeechContext);
  const state = useSelector(sessionSpeech.store, snapshot => snapshot.context);
  const key = state.key;
  const ownedKey = context && key && sameSpeechScope(key, context.scope) ? key : null;
  const playback = useSpeechPlaybackRequest(ownedKey, engine => {
    if (
      context &&
      ownedKey &&
      sameSpeechKey(sessionSpeech.store.getSnapshot().context.key, ownedKey)
    )
      sessionSpeech.replay(ownedKey, context.device.preferences, engine);
  });
  if (!context || !ownedKey) return null;
  return (
    <>
      <SessionSpeechControlsView
        phase={state.phase}
        failure={state.failure}
        onPause={() => sessionSpeech.pause(ownedKey)}
        onResume={() => sessionSpeech.resume(ownedKey)}
        onStop={() => sessionSpeech.stop(ownedKey)}
        onReplay={playback.request}
      />
      {playback.dialog}
    </>
  );
}
