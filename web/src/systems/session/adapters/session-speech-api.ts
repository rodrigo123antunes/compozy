import { apiClientFor, apiRequestFailed } from "@/lib/api-client";
import type { ComputerId } from "@/lib/computer-scope";

export const MAX_SPEECH_AUDIO_BYTES = 4 * 1024 * 1024;
export type SpeechEndpointFailure =
  | "configuration-changed"
  | "endpoint-unavailable"
  | "busy"
  | "network"
  | "timeout"
  | "unsupported-audio";

export class SpeechEndpointError extends Error {
  constructor(readonly reason: SpeechEndpointFailure) {
    super(reason);
    this.name = "SpeechEndpointError";
  }
}
export type SpeechEndpointStatus =
  | { enabled: false }
  | { enabled: true; destination: string; configurationId: string };

function failureForStatus(status: number): SpeechEndpointFailure {
  switch (status) {
    case 409:
      return "configuration-changed";
    case 429:
      return "busy";
    case 503:
      return "endpoint-unavailable";
    case 504:
      return "timeout";
    default:
      return "network";
  }
}

export async function fetchSpeechStatus(
  signal?: AbortSignal,
  computerId?: ComputerId
): Promise<SpeechEndpointStatus> {
  const { data, error, response } = await apiClientFor(computerId).GET("/api/voice/speech", {
    signal,
  });
  if (apiRequestFailed(response, error))
    throw new SpeechEndpointError(failureForStatus(response.status));
  const payload = data;
  if (!payload) throw new SpeechEndpointError("endpoint-unavailable");
  if (!payload.enabled || !payload.destination || !payload.configuration_id)
    return { enabled: false };
  return {
    enabled: true,
    destination: payload.destination,
    configurationId: payload.configuration_id,
  };
}

/** Only the selected daemon receives a segment and revision; the renderer never calls the TTS provider. */
export async function synthesizeSpeech(
  text: string,
  configurationId: string,
  signal: AbortSignal,
  computerId: ComputerId
): Promise<Blob> {
  const { data, response } = await apiClientFor(computerId).POST("/api/voice/speech/synthesis", {
    body: { text, configuration_id: configurationId },
    signal,
    parseAs: "stream",
  });
  if (!response.ok) throw new SpeechEndpointError(failureForStatus(response.status));
  const mime = response.headers.get("content-type")?.split(";")[0]?.trim().toLowerCase();
  const length = Number(response.headers.get("content-length"));
  if (!data || mime !== "audio/mpeg" || length > MAX_SPEECH_AUDIO_BYTES) {
    await data?.cancel().catch(() => undefined);
    throw new SpeechEndpointError("unsupported-audio");
  }
  const reader = data.getReader();
  const parts: ArrayBuffer[] = [];
  let size = 0;
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      if (signal.aborted) throw new SpeechEndpointError("network");
      size += value.byteLength;
      if (size > MAX_SPEECH_AUDIO_BYTES) throw new SpeechEndpointError("unsupported-audio");
      parts.push(Uint8Array.from(value).buffer);
    }
    if (signal.aborted) throw new SpeechEndpointError("network");
    if (!size) throw new SpeechEndpointError("unsupported-audio");
    return new Blob(parts, { type: "audio/mpeg" });
  } finally {
    await reader.cancel().catch(() => undefined);
    reader.releaseLock();
  }
}
