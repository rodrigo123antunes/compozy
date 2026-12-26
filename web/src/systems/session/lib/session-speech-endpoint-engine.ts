import { MAX_SPEECH_AUDIO_BYTES, SpeechEndpointError } from "../adapters/session-speech-api";
import type { SpeechEngine, SpeechFailure } from "./session-speech-types";

const SYNTHESIS_TIMEOUT = 135_000;
const PLAYBACK_START_TIMEOUT = 10_000;
const PLAYBACK_TIMEOUT = 120_000;

interface SpeechAudio {
  src: string;
  playbackRate: number;
  onended: ((event: Event) => void) | null;
  onerror: OnErrorEventHandler;
  play(): Promise<void>;
  pause(): void;
  removeAttribute(name: string): void;
  load(): void;
}
interface EndpointAudioEnvironment {
  makeAudio(): SpeechAudio;
  urls: Pick<typeof URL, "createObjectURL" | "revokeObjectURL">;
}

const browserAudio: EndpointAudioEnvironment = {
  makeAudio: () => new Audio(),
  urls: {
    createObjectURL: blob => URL.createObjectURL(blob),
    revokeObjectURL: url => URL.revokeObjectURL(url),
  },
};

function failureOf(error: unknown): SpeechFailure {
  return error instanceof SpeechEndpointError ? error.reason : "network";
}

/** One request and one audio element per segment; the renderer coordinator owns the queue. */
export function createEndpointSpeechEngine(
  synthesize: (text: string, signal: AbortSignal) => Promise<Blob>,
  environment: EndpointAudioEnvironment = browserAudio
): SpeechEngine {
  return {
    startSegment(segment, preferences, signal, events) {
      const request = new AbortController();
      let active = true;
      let paused = false;
      let started = false;
      let playGeneration = 0;
      let url: string | undefined;
      let audio: SpeechAudio | undefined;
      let watchdog: ReturnType<typeof setTimeout> | undefined;
      const clean = () => {
        active = false;
        playGeneration++;
        clearTimeout(watchdog);
        signal.removeEventListener("abort", stop);
        request.abort();
        try {
          if (audio) {
            audio.onended = audio.onerror = null;
            audio.pause();
            audio.removeAttribute("src");
            audio.load();
          }
        } catch {
          // A detached media element must not prevent disposal or terminal callbacks.
        } finally {
          if (url) environment.urls.revokeObjectURL(url);
          audio = undefined;
          url = undefined;
        }
      };
      const stop = () => {
        if (active) clean();
      };
      const fail = (reason: SpeechFailure) => {
        if (!active) return;
        clean();
        events.onError(reason);
      };
      const armWatchdog = (duration: number) => {
        clearTimeout(watchdog);
        watchdog = setTimeout(() => fail("timeout"), duration);
      };
      const play = () => {
        if (!active || paused || !audio) return;
        const generation = ++playGeneration;
        const current = () => active && !paused && generation === playGeneration;
        armWatchdog(PLAYBACK_START_TIMEOUT);
        try {
          void audio.play().then(
            () => {
              if (!current()) return;
              armWatchdog(PLAYBACK_TIMEOUT);
              if (!started) {
                started = true;
                events.onStarted();
              }
            },
            () => {
              if (current()) fail("playback-rejected");
            }
          );
        } catch {
          fail("playback-rejected");
        }
      };
      const prepare = (blob: Blob) => {
        if (!active) return;
        clearTimeout(watchdog);
        if (blob.type !== "audio/mpeg" || !blob.size || blob.size > MAX_SPEECH_AUDIO_BYTES) {
          fail("unsupported-audio");
          return;
        }
        url = environment.urls.createObjectURL(blob);
        audio = environment.makeAudio();
        audio.src = url;
        audio.playbackRate = preferences.rate;
        audio.onended = () => {
          if (!active) return;
          clean();
          events.onEnded();
        };
        audio.onerror = () => fail("unsupported-audio");
        play();
      };
      if (signal.aborted) stop();
      else {
        signal.addEventListener("abort", stop, { once: true });
        armWatchdog(SYNTHESIS_TIMEOUT);
        try {
          void synthesize(segment.text, request.signal)
            .then(prepare)
            .catch(error => {
              fail(failureOf(error));
            });
        } catch (error) {
          fail(failureOf(error));
        }
      }
      return {
        pause() {
          if (!active || paused) return;
          paused = true;
          playGeneration++;
          if (audio) {
            clearTimeout(watchdog);
            audio.pause();
          }
        },
        resume() {
          if (!active || !paused) return;
          paused = false;
          play();
        },
        stop,
      };
    },
  };
}
