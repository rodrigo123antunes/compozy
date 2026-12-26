import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";
import { SessionSpeechAction, SessionSpeechControls, SessionSpeechScope } from "../session-speech";
import {
  fetchSpeechStatus,
  SpeechEndpointError,
  synthesizeSpeech,
} from "../../adapters/session-speech-api";
import { speechStatusOptions } from "../../lib/session-speech-query-options";
import { saveSpeechPreferences } from "../../lib/session-speech-preferences";
import { sessionSpeech } from "../../lib/session-speech-coordinator";
import { prepareSpeechMarkdown } from "../../lib/session-speech-text";

vi.mock("../../adapters/session-speech-api", async importOriginal => ({
  ...(await importOriginal<typeof import("../../adapters/session-speech-api")>()),
  fetchSpeechStatus: vi.fn(),
  synthesizeSpeech: vi.fn(),
}));

const destination = {
  enabled: true,
  destination: "https://speech.example.test",
  configurationId: "revision-one",
} as const;

function setup() {
  vi.mocked(fetchSpeechStatus).mockResolvedValue(destination);
  vi.mocked(synthesizeSpeech).mockImplementation(() => new Promise(() => {}));
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const view = render(
    <QueryClientProvider client={client}>
      <SessionSpeechScope sessionId="session" workspaceId="workspace">
        <SessionSpeechAction
          messageId="message"
          prepared={prepareSpeechMarkdown(["Visible **answer**.\n\n```ts\nsecretCode()\n```"])}
        />
        <SessionSpeechControls />
      </SessionSpeechScope>
    </QueryClientProvider>
  );
  return { ...view, client };
}

afterEach(() => {
  sessionSpeech.dispose();
  saveSpeechPreferences({ mode: "local" });
  vi.clearAllMocks();
});

describe("endpoint read aloud consent", () => {
  it("does not fetch an endpoint or send text in the default local mode", () => {
    saveSpeechPreferences({ mode: "local" });
    setup();
    expect(fetchSpeechStatus).not.toHaveBeenCalled();
    expect(synthesizeSpeech).not.toHaveBeenCalled();
  });

  it("sends only the prepared response after explicit consent and stops the request", async () => {
    saveSpeechPreferences({ mode: "endpoint" });
    setup();
    const read = screen.getByTestId("assistant-message-read-aloud");
    await waitFor(() => expect(read).toBeEnabled());
    fireEvent.click(read);
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent(destination.destination);
    expect(synthesizeSpeech).not.toHaveBeenCalled();
    fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(synthesizeSpeech).not.toHaveBeenCalled();
    fireEvent.click(read);
    fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Read aloud" }));
    await waitFor(() => expect(synthesizeSpeech).toHaveBeenCalledOnce());
    expect(synthesizeSpeech).toHaveBeenCalledWith(
      "Visible answer.",
      "revision-one",
      expect.any(AbortSignal),
      "local"
    );
    const signal = vi.mocked(synthesizeSpeech).mock.calls[0]?.[2];
    fireEvent.click(screen.getByRole("button", { name: "Stop reading" }));
    expect(signal?.aborted).toBe(true);
    fireEvent.click(read);
    await waitFor(() => expect(synthesizeSpeech).toHaveBeenCalledTimes(2));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("requires fresh consent after the configuration revision changes", async () => {
    saveSpeechPreferences({ mode: "endpoint" });
    const { client } = setup();
    const read = screen.getByTestId("assistant-message-read-aloud");
    await waitFor(() => expect(read).toBeEnabled());
    fireEvent.click(read);
    fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Read aloud" }));
    await waitFor(() => expect(synthesizeSpeech).toHaveBeenCalledOnce());
    fireEvent.click(screen.getByRole("button", { name: "Stop reading" }));
    const changed = { ...destination, configurationId: "revision-two" };
    act(() => client.setQueryData(speechStatusOptions("local").queryKey, changed));
    await waitFor(() =>
      expect(client.getQueryData(speechStatusOptions("local").queryKey)).toEqual(changed)
    );
    fireEvent.click(read);
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
    expect(synthesizeSpeech).toHaveBeenCalledOnce();
    fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Read aloud" }));
    await waitFor(() =>
      expect(synthesizeSpeech).toHaveBeenCalledWith(
        "Visible answer.",
        "revision-two",
        expect.any(AbortSignal),
        "local"
      )
    );
  });

  it("refreshes availability when synthesis reports a disabled endpoint", async () => {
    saveSpeechPreferences({ mode: "endpoint" });
    setup();
    const read = screen.getByTestId("assistant-message-read-aloud");
    await waitFor(() => expect(read).toBeEnabled());
    vi.mocked(fetchSpeechStatus).mockResolvedValue({ enabled: false });
    vi.mocked(synthesizeSpeech).mockRejectedValue(new SpeechEndpointError("endpoint-unavailable"));
    fireEvent.click(read);
    fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Read aloud" }));
    await waitFor(() => expect(read).toBeDisabled());
    expect(fetchSpeechStatus).toHaveBeenCalledTimes(2);
    expect(synthesizeSpeech).toHaveBeenCalledOnce();
  });
});
