import type { Locale } from "@compozy/i18n";
import * as m from "@compozy/i18n/messages/web_chat";
import { useLocale } from "@compozy/i18n/react";
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogTitle,
  toast,
} from "@compozy/ui";
import { queryOptions, useQuery, useQueryClient } from "@tanstack/react-query";
import { createContext, use, useLayoutEffect, useState, type ReactNode } from "react";

import { onAccountScopeEvicted, type ComputerId } from "@/lib/computer-scope";
import {
  fetchSpeechStatus,
  SpeechEndpointError,
  synthesizeSpeech,
  type SpeechEndpointStatus,
} from "../adapters/session-speech-api";
import { sessionKeysFor } from "../lib/query-keys";
import { createSpeechAccessGuard } from "../lib/session-speech-access";
import { SpeechContext } from "../lib/session-speech-context";
import { createEndpointSpeechEngine } from "../lib/session-speech-endpoint-engine";
import { nativeSpeechEngine } from "../lib/session-speech-native";
import { sessionSpeech } from "../lib/session-speech-coordinator";
import { sameSpeechKey, type SpeechEngine, type SpeechKey } from "../lib/session-speech-types";

type EnabledEndpoint = Extract<SpeechEndpointStatus, { enabled: true }>;
type Consent = EnabledEndpoint & { computerId: ComputerId };
let consent: Consent | null = null;
let accountEpoch = 0;

function matchesConsent(value: Consent | null, target: Consent) {
  return (
    value?.computerId === target.computerId &&
    value.configurationId === target.configurationId &&
    value.destination === target.destination
  );
}

export const speechStatusOptions = (computerId: ComputerId) =>
  queryOptions({
    queryKey: sessionKeysFor(computerId).speechStatus(),
    queryFn: ({ signal }) => fetchSpeechStatus(signal, computerId),
    retry: false,
  });

const EndpointContext = createContext<SpeechEndpointStatus | undefined>(undefined);

export function SpeechEndpointProvider({ children }: { children: ReactNode }) {
  const context = use(SpeechContext);
  const computerId = context?.scope.computerId ?? "local";
  const endpointMode = context?.device.preferences.mode === "endpoint";
  const status = useQuery({ ...speechStatusOptions(computerId), enabled: endpointMode });
  const endpoint = endpointMode && status.isSuccess ? status.data : undefined;
  useLayoutEffect(() => {
    if (!endpointMode || (consent?.computerId === computerId && !endpoint?.enabled)) consent = null;
    if (
      endpoint?.enabled &&
      consent?.computerId === computerId &&
      !matchesConsent(consent, { ...endpoint, computerId })
    )
      consent = null;
  }, [computerId, endpoint, endpointMode]);
  useLayoutEffect(() => {
    const unregister = onAccountScopeEvicted(() => {
      consent = null;
      accountEpoch++;
    });
    return () => {
      unregister();
      if (consent?.computerId === computerId) consent = null;
    };
  }, [computerId]);
  return <EndpointContext value={endpoint}>{children}</EndpointContext>;
}

function endpointError(locale: Locale) {
  toast.error(m.web_chat_speech_endpoint_unavailable({}, { locale }));
}

/** Consent is transient, scoped to the exact computer and daemon configuration revision. */
export function useSpeechPlaybackRequest(
  key: SpeechKey | null,
  onStart: (engine: SpeechEngine) => void
) {
  const locale = useLocale();
  const client = useQueryClient();
  const context = use(SpeechContext);
  const endpoint = use(EndpointContext);
  const [pending, setPending] = useState<{ key: SpeechKey; target: Consent; epoch: number } | null>(
    null
  );
  const eligible = (candidate: SpeechKey) =>
    context &&
    key &&
    sameSpeechKey(candidate, key) &&
    !createSpeechAccessGuard(client, context.scope)(candidate);

  const startEndpoint = (candidate: SpeechKey, target: Consent) => {
    if (!eligible(candidate)) return;
    const engine = createEndpointSpeechEngine((text, signal) =>
      synthesizeSpeech(text, target.configurationId, signal, target.computerId).catch(error => {
        if (error instanceof SpeechEndpointError && error.reason === "configuration-changed") {
          if (matchesConsent(consent, target)) consent = null;
          void client.invalidateQueries({
            queryKey: speechStatusOptions(target.computerId).queryKey,
          });
        }
        throw error;
      })
    );
    onStart(engine);
  };

  const request = () => {
    if (!context || !key || !eligible(key)) {
      toast.error(m.web_chat_speech_failed({}, { locale }));
      return;
    }
    if (context.device.preferences.mode === "local") {
      const engine = nativeSpeechEngine(locale, context.device.preferences);
      if (engine) onStart(engine);
      else toast.error(m.web_chat_speech_unavailable({}, { locale }));
      return;
    }
    if (!endpoint?.enabled) {
      endpointError(locale);
      return;
    }
    const target = { ...endpoint, computerId: key.computerId };
    if (matchesConsent(consent, target)) startEndpoint(key, target);
    else setPending({ key, target, epoch: accountEpoch });
  };

  const current =
    pending &&
    key &&
    sameSpeechKey(pending.key, key) &&
    context?.device.preferences.mode === "endpoint" &&
    endpoint?.enabled &&
    matchesConsent(pending.target, { ...endpoint, computerId: key.computerId });
  const confirm = () => {
    setPending(null);
    if (!pending || pending.epoch !== accountEpoch || !current || !eligible(pending.key)) {
      endpointError(locale);
      return;
    }
    consent = pending.target;
    startEndpoint(pending.key, pending.target);
  };
  // If the active response, account, mode or endpoint changes, a prior dialog cannot authorize it.
  useLayoutEffect(() => {
    if (pending && !current) setPending(null);
  }, [pending, current]);

  return {
    endpointAvailable: endpoint?.enabled === true,
    request,
    dialog:
      current && pending ? (
        <Dialog
          open
          onOpenChange={open => {
            if (!open) setPending(null);
          }}
        >
          <DialogContent>
            <DialogTitle>{m.web_chat_speech_endpoint_consent_title({}, { locale })}</DialogTitle>
            <DialogDescription>
              {m.web_chat_speech_endpoint_consent_description(
                { destination: pending.target.destination, computer: pending.target.computerId },
                { locale }
              )}
            </DialogDescription>
            <DialogFooter>
              <Button variant="outline" onClick={() => setPending(null)}>
                {m.web_chat_speech_endpoint_cancel({}, { locale })}
              </Button>
              <Button onClick={confirm}>{m.web_chat_speech_read_aloud({}, { locale })}</Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      ) : null,
  };
}

/** Switching engines invalidates an active or replayable run; no fallback transfers text. */
export function useSpeechModeGuard() {
  const context = use(SpeechContext);
  const mode = context?.device.preferences.mode;
  const scope = context?.scope;
  useLayoutEffect(() => {
    if (mode === "local") consent = null;
    return () => {
      if (scope) sessionSpeech.stopScope(scope);
    };
  }, [mode, scope]);
}
