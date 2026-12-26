import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchSpeechStatus, MAX_SPEECH_AUDIO_BYTES, synthesizeSpeech } from "../session-speech-api";

afterEach(() => vi.unstubAllGlobals());

describe("speech endpoint adapter", () => {
  it("routes status and synthesis through the selected computer, not the provider", async () => {
    const requests: Request[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        requests.push(request);
        return request.method === "GET"
          ? Response.json({
              enabled: true,
              destination: "https://speech.example.test",
              configuration_id: "revision",
            })
          : new Response("ID3fixture", { headers: { "content-type": "audio/mpeg" } });
      })
    );
    const signal = new AbortController().signal;
    expect(await fetchSpeechStatus(signal, "remote-test")).toEqual({
      enabled: true,
      destination: "https://speech.example.test",
      configurationId: "revision",
    });
    const audio = await synthesizeSpeech("Visible response.", "revision", signal, "remote-test");
    expect(audio.type).toBe("audio/mpeg");
    expect(audio.size).toBe(10);
    expect(requests.map(request => new URL(request.url).pathname)).toEqual([
      "/c/remote-test/api/voice/speech",
      "/c/remote-test/api/voice/speech/synthesis",
    ]);
    expect(await requests[1]?.json()).toEqual({
      text: "Visible response.",
      configuration_id: "revision",
    });
  });

  it("rejects oversized chunked audio even without content length", async () => {
    const cancel = vi.fn();
    const stream = new ReadableStream({
      start(controller) {
        controller.enqueue(new Uint8Array(MAX_SPEECH_AUDIO_BYTES + 1));
      },
      cancel,
    });
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(stream, { headers: { "content-type": "audio/mpeg" } }))
    );
    await expect(
      synthesizeSpeech("Visible response.", "revision", new AbortController().signal, "local")
    ).rejects.toMatchObject({ reason: "unsupported-audio" });
    expect(cancel).toHaveBeenCalledOnce();
  });
});
