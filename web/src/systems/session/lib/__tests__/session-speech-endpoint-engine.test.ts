import { describe, expect, it, vi } from "vitest";
import { createEndpointSpeechEngine } from "../session-speech-endpoint-engine";
import { DEFAULT_SPEECH_PREFERENCES } from "../session-speech-preferences";

function setup() {
  const events = { onStarted: vi.fn(), onEnded: vi.fn(), onError: vi.fn() };
  const audio = {
    src: "",
    playbackRate: 1,
    onended: null as (() => void) | null,
    onerror: null as (() => void) | null,
    play: vi.fn(async () => {}),
    pause: vi.fn(),
    removeAttribute: vi.fn(),
    load: vi.fn(),
  };
  const urls = { createObjectURL: vi.fn(() => "blob:voice"), revokeObjectURL: vi.fn() };
  const pending = Promise.withResolvers<Blob>();
  const synthesize = vi.fn((_text: string, _signal: AbortSignal) => pending.promise);
  const engine = createEndpointSpeechEngine(synthesize, {
    makeAudio: () => audio,
    urls,
  });
  const abort = new AbortController();
  const handle = engine.startSegment(
    { index: 0, text: "Visible answer." },
    { ...DEFAULT_SPEECH_PREFERENCES, mode: "endpoint", rate: 1.25 },
    abort.signal,
    events
  );
  return { events, audio, urls, pending, synthesize, abort, handle };
}
const mp3 = () => new Blob(["ID3fixture"], { type: "audio/mpeg" });

async function flush() {
  await Promise.resolve();
  await Promise.resolve();
  await Promise.resolve();
}

describe("endpoint speech engine", () => {
  it("plays the requested segment at the device rate and releases the audio on completion", async () => {
    const run = setup();
    expect(run.synthesize).toHaveBeenCalledWith("Visible answer.", expect.any(AbortSignal));
    run.pending.resolve(mp3());
    await flush();
    expect(run.audio.play).toHaveBeenCalledOnce();
    expect(run.audio.playbackRate).toBe(1.25);
    expect(run.events.onStarted).toHaveBeenCalledOnce();
    const end = run.audio.onended;
    end?.();
    end?.();
    expect(run.events.onEnded).toHaveBeenCalledOnce();
    expect(run.urls.revokeObjectURL).toHaveBeenCalledExactlyOnceWith("blob:voice");
    expect(run.audio.removeAttribute).toHaveBeenCalledWith("src");
    run.handle.stop();
    expect(run.urls.revokeObjectURL).toHaveBeenCalledOnce();
  });
  it("does not play a fetched blob while paused and resumes the same segment", async () => {
    const run = setup();
    run.handle.pause();
    run.pending.resolve(mp3());
    await flush();
    expect(run.audio.play).not.toHaveBeenCalled();
    expect(run.events.onStarted).not.toHaveBeenCalled();
    run.handle.resume();
    await flush();
    expect(run.audio.play).toHaveBeenCalledOnce();
    run.handle.pause();
    expect(run.audio.pause).toHaveBeenCalled();
    run.handle.resume();
    await flush();
    expect(run.audio.play).toHaveBeenCalledTimes(2);
    expect(run.events.onStarted).toHaveBeenCalledOnce();
    run.handle.stop();
    expect(run.urls.revokeObjectURL).toHaveBeenCalledOnce();
  });
  it("aborts synthesis and never creates a URL for late data", async () => {
    const run = setup();
    run.abort.abort();
    expect(run.synthesize.mock.calls[0]?.[1].aborted).toBe(true);
    run.pending.resolve(mp3());
    await flush();
    expect(run.audio.play).not.toHaveBeenCalled();
    expect(run.urls.createObjectURL).not.toHaveBeenCalled();
    expect(run.events.onError).not.toHaveBeenCalled();
  });
  it("cleans up a rejected playback without retrying", async () => {
    const run = setup();
    run.audio.play.mockRejectedValueOnce(new Error("autoplay blocked"));
    run.pending.resolve(mp3());
    await flush();
    expect(run.events.onError).toHaveBeenCalledExactlyOnceWith("playback-rejected");
    expect(run.urls.revokeObjectURL).toHaveBeenCalledOnce();
    expect(run.audio.play).toHaveBeenCalledOnce();
  });
  it("ignores the stale play rejection when the operator pauses during startup", async () => {
    const run = setup();
    const playing = Promise.withResolvers<void>();
    run.audio.play.mockImplementationOnce(() => playing.promise);
    run.pending.resolve(mp3());
    await flush();
    run.handle.pause();
    playing.reject(new Error("pause interrupted play"));
    await flush();
    expect(run.events.onError).not.toHaveBeenCalled();
    run.handle.resume();
    await flush();
    expect(run.events.onStarted).toHaveBeenCalledOnce();
    run.handle.stop();
  });
  it("does not allocate an object URL for unsupported audio", async () => {
    const run = setup();
    run.pending.resolve(new Blob(["html"], { type: "text/html" }));
    await flush();
    expect(run.events.onError).toHaveBeenCalledExactlyOnceWith("unsupported-audio");
    expect(run.urls.createObjectURL).not.toHaveBeenCalled();
  });
});
